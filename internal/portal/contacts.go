package portal

// This file assembles the views the dashboard shows over the replayed contacts:
// the look-alike pairs a human must judge, the headline counts, and the one
// list that may ever be exported for marketing.

// LookAlikes returns, for each contact key, the other keys that are plausibly
// the same person written two ways (see looksLike in normalise.go). The UI
// shows these beside the contact so a withdrawal or erasure is never quietly
// defeated by a second spelling. It is deliberately conservative: it never
// merges, it only flags, because a wrong merge here is worse than a missed one.
func LookAlikes(contacts []Contact) map[string][]string {
	out := map[string][]string{}
	for i := range contacts {
		for j := range contacts {
			if i == j {
				continue
			}
			if looksLike(contacts[i].Key, contacts[j].Key) {
				out[contacts[i].Key] = append(out[contacts[i].Key], contacts[j].Key)
			}
		}
	}
	return out
}

// Counts is the headline strip. DueForDeletion counts erased contacts whose
// minimum retention has now passed, so the operator knows there is real
// deletion work to do rather than reading the screen as "all clear".
type Counts struct {
	Total          int `json:"total"`
	Marketing      int `json:"marketing"`
	WiFiOnly       int `json:"wifiOnly"`
	Withdrawn      int `json:"withdrawn"`
	Erased         int `json:"erased"`
	DueForDeletion int `json:"dueForDeletion"`
}

// Summarise counts contacts by state as of a day.
func Summarise(contacts []Contact, asOf Date) Counts {
	var c Counts
	c.Total = len(contacts)
	for _, ct := range contacts {
		switch ct.State {
		case StateMarketing:
			c.Marketing++
		case StateWithdrawn:
			c.Withdrawn++
		case StateErased:
			c.Erased++
			if !ct.DeletableOn.Zero() && !ct.DeletableOn.After(asOf) {
				c.DueForDeletion++
			}
		default:
			c.WiFiOnly++
		}
	}
	return c
}

// MarketingList is the only set of contacts the tool will export for marketing:
// those whose verdict, as of the day asked about, is marketable. A WiFi-only,
// withdrawn or erased contact can never appear here. The caller decides what to
// do with an empty list — the UI says plainly "no contact has given marketing
// consent", never "all clear".
func MarketingList(contacts []Contact, asOf Date) []Contact {
	out := []Contact{}
	for _, c := range contacts {
		if c.Verdict(asOf).Marketable {
			out = append(out, c)
		}
	}
	return out
}
