package portal

import (
	"math/rand"
	"testing"
	"time"
)

// ledgerOf appends the given events in order, stamping each on the date in its
// own test-only wrapper. loc for replay is always UTC in these tests, and each
// event is recorded at 10:00 UTC so DateOf lands on the given day.
type ev struct {
	day string
	e   Event
}

func buildLedger(t *testing.T, evs []ev) *Ledger {
	t.Helper()
	l := NewLedger()
	for _, x := range evs {
		if _, err := l.Append(x.e, MustParseDate(x.day).Time().Add(10*time.Hour)); err != nil {
			t.Fatalf("append %s: %v", x.day, err)
		}
	}
	return l
}

func only(t *testing.T, contacts []Contact) Contact {
	t.Helper()
	if len(contacts) != 1 {
		t.Fatalf("expected one contact, got %d", len(contacts))
	}
	return contacts[0]
}

// M1: a WiFi capture is never a marketing contact.
func TestWiFiOnlyIsNotMarketable(t *testing.T) {
	l := buildLedger(t, []ev{
		{"2026-03-01", Event{Kind: KindCapture, Key: "e:a@x.com", Email: "a@x.com", Region: India, EnquiryDays: 7, RetentionDays: 365, Marketing: false}},
	})
	c := only(t, ReplayContacts(l, time.UTC))
	if c.State != StateWiFiOnly {
		t.Fatalf("state = %q, want wifi-only", c.State)
	}
	v := c.Verdict(MustParseDate("2026-03-02"))
	if v.Marketable {
		t.Fatal("a WiFi-only contact was reported marketable")
	}
	if v.RuleName == "" {
		t.Fatal("verdict gave no rule — a bare yes/no")
	}
	if got := MarketingList([]Contact{c}, MustParseDate("2026-03-02")); len(got) != 0 {
		t.Fatalf("a WiFi-only contact leaked into the marketing list (%d)", len(got))
	}
}

func TestMarketingConsentIsMarketable(t *testing.T) {
	l := buildLedger(t, []ev{
		{"2026-03-01", Event{Kind: KindCapture, Key: "e:a@x.com", Email: "a@x.com", Region: India, EnquiryDays: 7, RetentionDays: 365, Marketing: true}},
	})
	c := only(t, ReplayContacts(l, time.UTC))
	if c.State != StateMarketing {
		t.Fatalf("state = %q, want marketing", c.State)
	}
	if !c.Verdict(MustParseDate("2026-03-02")).Marketable {
		t.Fatal("a consented contact was not marketable")
	}
	// M3: the enquiry window is capture + EnquiryDays.
	if want := MustParseDate("2026-03-08"); !c.EnquiryWindowEnds.Equal(want) {
		t.Fatalf("enquiry window ends %s, want %s", c.EnquiryWindowEnds, want)
	}
}

func TestWithdrawStopsMarketing(t *testing.T) {
	l := buildLedger(t, []ev{
		{"2026-03-01", Event{Kind: KindCapture, Key: "e:a@x.com", Email: "a@x.com", Region: India, EnquiryDays: 7, RetentionDays: 365, Marketing: true}},
		{"2026-04-01", Event{Kind: KindWithdraw, Key: "e:a@x.com"}},
	})
	c := only(t, ReplayContacts(l, time.UTC))
	if c.State != StateWithdrawn {
		t.Fatalf("state = %q, want withdrawn", c.State)
	}
	if c.Verdict(MustParseDate("2026-04-02")).Marketable {
		t.Fatal("a withdrawn contact is still marketable")
	}
}

// M4: erasure is not instant deletion. The record stays; a deletion-due date is
// derived as erase + the retention snapshot.
func TestErasureKeepsRecordAndSchedulesDeletion(t *testing.T) {
	l := buildLedger(t, []ev{
		{"2026-03-01", Event{Kind: KindCapture, Key: "e:a@x.com", Email: "a@x.com", Region: India, EnquiryDays: 7, RetentionDays: 365, Marketing: true}},
		{"2026-05-10", Event{Kind: KindErase, Key: "e:a@x.com", RetentionDays: 365}},
	})
	if len(l.Events) != 2 {
		t.Fatalf("erasure should leave the record on the ledger, have %d entries", len(l.Events))
	}
	c := only(t, ReplayContacts(l, time.UTC))
	if c.State != StateErased {
		t.Fatalf("state = %q, want erased", c.State)
	}
	if want := MustParseDate("2027-05-10"); !c.DeletableOn.Equal(want) {
		t.Fatalf("deletable on %s, want %s (erase + 365)", c.DeletableOn, want)
	}
	v := c.Verdict(MustParseDate("2026-06-01"))
	if v.Marketable {
		t.Fatal("an erased contact is still marketable")
	}
	if v.RuleID != "dpdp_retention" {
		t.Fatalf("erased verdict cited %q, want the retention rule", v.RuleID)
	}
}

// An erasure inside the enquiry window must not leave the contact advertising an
// "open until" enquiry window — that would read, on the same card as "stop using
// the data now", as an invitation to send a service message the guest refused.
func TestErasedContactHasNoOpenEnquiryWindow(t *testing.T) {
	l := buildLedger(t, []ev{
		{"2026-03-01", Event{Kind: KindCapture, Key: "e:a@x.com", Email: "a@x.com", Region: India, EnquiryDays: 7, RetentionDays: 365, Marketing: true}},
		{"2026-03-02", Event{Kind: KindErase, Key: "e:a@x.com", RetentionDays: 365}}, // erased within the 7-day window
	})
	c := only(t, ReplayContacts(l, time.UTC))
	if c.State != StateErased {
		t.Fatalf("state = %q, want erased", c.State)
	}
	if !c.EnquiryWindowEnds.Zero() {
		t.Fatalf("an erased contact still shows an enquiry window ending %s; it must show none", c.EnquiryWindowEnds)
	}
}

// M5: state is derived by replaying entries, so the slice order of the stored
// events must not change the answer.
func TestReplayIsOrderIndependent(t *testing.T) {
	l := buildLedger(t, []ev{
		{"2026-03-01", Event{Kind: KindCapture, Key: "e:a@x.com", Email: "a@x.com", Region: India, EnquiryDays: 7, RetentionDays: 365, Marketing: true}},
		{"2026-03-05", Event{Kind: KindCapture, Key: "e:b@x.com", Email: "b@x.com", Region: India, EnquiryDays: 7, RetentionDays: 365, Marketing: false}},
		{"2026-04-01", Event{Kind: KindWithdraw, Key: "e:a@x.com"}},
		{"2026-04-02", Event{Kind: KindErase, Key: "e:b@x.com", RetentionDays: 365}},
	})
	inOrder := ReplayContacts(l, time.UTC)

	shuffled := &Ledger{Events: append([]Event(nil), l.Events...)}
	rng := rand.New(rand.NewSource(42))
	rng.Shuffle(len(shuffled.Events), func(i, j int) {
		shuffled.Events[i], shuffled.Events[j] = shuffled.Events[j], shuffled.Events[i]
	})
	outOfOrder := ReplayContacts(shuffled, time.UTC)

	if len(inOrder) != len(outOfOrder) {
		t.Fatalf("different contact counts: %d vs %d", len(inOrder), len(outOfOrder))
	}
	for i := range inOrder {
		if inOrder[i] != outOfOrder[i] {
			t.Fatalf("contact %d differs when events are reordered:\n in-order: %+v\n shuffled: %+v", i, inOrder[i], outOfOrder[i])
		}
	}
}

// M4/trap 15: each capture carries its own governing windows, so two contacts
// captured under different settings keep different windows.
func TestWindowsAreSnapshotPerCapture(t *testing.T) {
	l := buildLedger(t, []ev{
		{"2026-03-01", Event{Kind: KindCapture, Key: "e:a@x.com", Email: "a@x.com", Region: India, EnquiryDays: 7, RetentionDays: 365, Marketing: true}},
		{"2026-03-01", Event{Kind: KindCapture, Key: "e:b@x.com", Email: "b@x.com", Region: India, EnquiryDays: 3, RetentionDays: 180, Marketing: true}},
	})
	contacts := ReplayContacts(l, time.UTC)
	got := map[string]Date{}
	for _, c := range contacts {
		got[c.Key] = c.EnquiryWindowEnds
	}
	if want := MustParseDate("2026-03-08"); !got["e:a@x.com"].Equal(want) {
		t.Fatalf("a's window %s, want %s", got["e:a@x.com"], want)
	}
	if want := MustParseDate("2026-03-04"); !got["e:b@x.com"].Equal(want) {
		t.Fatalf("b's window %s, want %s", got["e:b@x.com"], want)
	}
}

func TestVerdictRuleByRegion(t *testing.T) {
	in := Contact{Region: India, State: StateMarketing, LastCaptured: MustParseDate("2026-03-01")}
	if in.Verdict(MustParseDate("2026-03-02")).RuleID != "dpdp" {
		t.Fatal("India marketing verdict should cite DPDP consent")
	}
	ph := Contact{Region: Philippines, State: StateMarketing, LastCaptured: MustParseDate("2026-03-01")}
	if ph.Verdict(MustParseDate("2026-03-02")).RuleID != "ra10173" {
		t.Fatal("PH marketing verdict should cite RA 10173")
	}
	phErased := Contact{Region: Philippines, State: StateErased, ErasedOn: MustParseDate("2026-03-01"), DeletableOn: MustParseDate("2027-03-01")}
	if v := phErased.Verdict(MustParseDate("2026-06-01")); v.RuleConfirmed {
		t.Fatal("a PH retention window has no sourced figure; it must read as operator policy, not confirmed")
	}
}

// A capture after an erasure is a fresh lawful basis and restores the contact.
func TestRecaptureAfterErasure(t *testing.T) {
	l := buildLedger(t, []ev{
		{"2026-03-01", Event{Kind: KindCapture, Key: "e:a@x.com", Email: "a@x.com", Region: India, EnquiryDays: 7, RetentionDays: 365, Marketing: true}},
		{"2026-05-10", Event{Kind: KindErase, Key: "e:a@x.com", RetentionDays: 365}},
		{"2026-09-01", Event{Kind: KindCapture, Key: "e:a@x.com", Email: "a@x.com", Region: India, EnquiryDays: 7, RetentionDays: 365, Marketing: true}},
	})
	c := only(t, ReplayContacts(l, time.UTC))
	if c.State != StateMarketing || c.Erased {
		t.Fatalf("re-capture after erasure did not restore the contact: %+v", c)
	}
}
