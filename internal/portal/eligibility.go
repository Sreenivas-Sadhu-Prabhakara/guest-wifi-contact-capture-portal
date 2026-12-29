package portal

import (
	"fmt"
	"sort"
	"time"
)

// This file turns the append-only ledger into the answer the operator actually
// needs: for each guest, may I market to them today, and if not, why not. Every
// figure here is DERIVED by replaying the entries in Seq order — nothing is read
// from a stored total — so a correction entered late gives the same result as
// one entered in order.
//
// The most dangerous mistake this tool could make is to treat a contact
// captured for WiFi as a marketing contact. It does not: marketing consent is a
// separate, explicit tick recorded on the capture, and a contact without it is
// reported as "WiFi only — not a marketing contact", never silently exportable.

// State is a contact's standing, derived from its entries.
type State string

const (
	// StateWiFiOnly: captured for WiFi, no marketing consent on record.
	StateWiFiOnly State = "wifi-only"
	// StateMarketing: marketing consent given and still standing.
	StateMarketing State = "marketing"
	// StateWithdrawn: marketing consent was given and then withdrawn.
	StateWithdrawn State = "withdrawn"
	// StateErased: the guest asked for erasure; data must not be used.
	StateErased State = "erased"
)

// Contact is one guest's derived standing. The display name/email/phone are the
// most recent capture's; Key is the stable identity a withdrawal or erasure
// targets (see normalise.go).
type Contact struct {
	Key   string `json:"key"`
	Name  string `json:"name"`
	Email string `json:"email"`
	Phone string `json:"phone"`
	Site  string `json:"site"`

	CaptureCount  int    `json:"captureCount"`
	FirstCaptured Date   `json:"firstCaptured"`
	LastCaptured  Date   `json:"lastCaptured"`
	Region        Region `json:"region"`
	EnquiryDays   int    `json:"enquiryDays"`
	RetentionDays int    `json:"retentionDays"`

	State     State `json:"state"`
	Withdrawn bool  `json:"withdrawn"`
	Erased    bool  `json:"erased"`
	ErasedOn  Date  `json:"erasedOn"`

	// EnquiryWindowEnds is the last day a bare WiFi enquiry can be acted on at
	// all (service messaging only); DeletableOn is the earliest day an erased
	// contact may actually be deleted. Both are zero when they do not apply.
	EnquiryWindowEnds Date `json:"enquiryWindowEnds"`
	DeletableOn       Date `json:"deletableOn"`
}

// MarketVerdict is never a bare yes/no: it names the rule it rests on and marks
// whether that figure is sourced or the operator's own policy.
type MarketVerdict struct {
	Marketable    bool   `json:"marketable"`
	State         State  `json:"state"`
	Reason        string `json:"reason"`
	RuleID        string `json:"ruleId"`
	RuleName      string `json:"ruleName"`
	RuleConfirmed bool   `json:"ruleConfirmed"`
}

// ReplayContacts derives every contact from the ledger. loc is the operator's
// zone, used to decide which calendar day a capture instant fell on.
func ReplayContacts(l *Ledger, loc *time.Location) []Contact {
	type acc struct {
		c            Contact
		optIn        bool
		erasedRetain int
	}
	byKey := map[string]*acc{}
	order := []string{}

	for _, ev := range l.bySeq() {
		a := byKey[ev.Key]
		if a == nil {
			a = &acc{c: Contact{Key: ev.Key}}
			byKey[ev.Key] = a
			order = append(order, ev.Key)
		}
		day := DateOf(ev.RecordedAt, loc)
		switch ev.Kind {
		case KindCapture:
			// A fresh capture refreshes the display details and the governing
			// windows, and re-asserts the marketing choice made this time. A
			// capture is a new lawful basis, so it clears a prior withdrawal or
			// erasure — the guest is present and choosing again.
			a.c.Name, a.c.Email, a.c.Phone, a.c.Site = ev.Name, ev.Email, ev.Phone, ev.Site
			a.c.Region = ev.Region
			a.c.EnquiryDays, a.c.RetentionDays = ev.EnquiryDays, ev.RetentionDays
			a.c.CaptureCount++
			if a.c.FirstCaptured.Zero() {
				a.c.FirstCaptured = day
			}
			a.c.LastCaptured = day
			a.optIn = ev.Marketing
			a.c.Withdrawn = false
			a.c.Erased = false
			a.c.ErasedOn = Date{}
		case KindWithdraw:
			a.c.Withdrawn = true
			a.optIn = false
		case KindErase:
			a.c.Erased = true
			a.optIn = false
			a.c.ErasedOn = day
			a.erasedRetain = ev.RetentionDays
		}
	}

	out := make([]Contact, 0, len(order))
	for _, key := range order {
		a := byKey[key]
		switch {
		case a.c.Erased:
			a.c.State = StateErased
			a.c.DeletableOn = AddDays(a.c.ErasedOn, a.erasedRetain)
		case a.c.Withdrawn:
			a.c.State = StateWithdrawn
		case a.optIn:
			a.c.State = StateMarketing
		default:
			a.c.State = StateWiFiOnly
		}
		// An erased contact must not advertise an open enquiry window. Erasure
		// means stop using the data for any purpose, so a window still "open
		// until" a date would invite a service message the guest refused —
		// contradicting the erasure verdict shown on the same card.
		if !a.c.LastCaptured.Zero() && a.c.EnquiryDays > 0 && !a.c.Erased {
			a.c.EnquiryWindowEnds = AddDays(a.c.LastCaptured, a.c.EnquiryDays)
		}
		out = append(out, a.c)
	}

	// Newest capture first, then by key for a stable order.
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].LastCaptured.Equal(out[j].LastCaptured) {
			return out[i].LastCaptured.After(out[j].LastCaptured)
		}
		return out[i].Key < out[j].Key
	})
	return out
}

// consentRule is the rule a marketing verdict rests on in a contact's region.
func consentRule(r Region) (id, name string, confirmed bool) {
	if r == Philippines {
		rule := Rules["ra10173"]
		return rule.ID, rule.Name, rule.Confirmed
	}
	rule := Rules["dpdp"]
	return rule.ID, rule.Name, rule.Confirmed
}

// Verdict answers "may I market to this contact today?" against the derived
// state, always naming the rule. Promotional messaging in India additionally
// needs recorded DLT consent (TCCCPR); that caveat is carried in the UI's rule
// panel, because this tool cannot see the operator's DLT registration.
func (c Contact) Verdict(asOf Date) MarketVerdict {
	id, name, confirmed := consentRule(c.Region)
	v := MarketVerdict{State: c.State, RuleID: id, RuleName: name, RuleConfirmed: confirmed}
	switch c.State {
	case StateMarketing:
		v.Marketable = true
		v.Reason = fmt.Sprintf("Gave marketing consent at capture on %s and has not withdrawn it. "+
			"In India a promotional SMS still needs the number's consent recorded on the DLT system; "+
			"a WiFi sign-in is not that.", c.LastCaptured)
	case StateWithdrawn:
		v.Reason = "Withdrew marketing consent. Do not send marketing of any kind."
	case StateErased:
		rid, rname, rconf := c.retentionBasis()
		v.RuleID, v.RuleName, v.RuleConfirmed = rid, rname, rconf
		v.Reason = fmt.Sprintf("Asked to be erased on %s. Stop using the data now. "+
			"Keep the record until %s, then delete it.", c.ErasedOn, c.DeletableOn)
	default: // StateWiFiOnly
		v.Reason = "Captured for WiFi only — no marketing consent was given. " +
			"A WiFi sign-in is not consent to market. Do not add this contact to a marketing list."
	}
	return v
}

// retentionBasis returns the rule the erasure-retention window rests on for a
// contact's region. In the Philippines no statutory minimum is cited, so it is
// the operator's own policy.
func (c Contact) retentionBasis() (id, name string, confirmed bool) {
	if c.Region == Philippines {
		return "operator_policy", "Operator's own retention policy (no PH statutory minimum cited)", false
	}
	rule := Rules["dpdp_retention"]
	return rule.ID, rule.Name, rule.Confirmed
}
