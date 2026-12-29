package portal

import (
	"strings"
	"testing"
	"time"
)

// M2: a withdrawal must reach every spelling of a contact. Two captures of the
// same email typed differently are ONE contact, so one withdrawal stops it.
func TestWithdrawalReachesEverySpelling(t *testing.T) {
	l := buildLedger(t, []ev{
		{"2026-03-01", Event{Kind: KindCapture, Key: mustKey("  Asha@X.com ", ""), Email: "Asha@X.com", Region: India, EnquiryDays: 7, RetentionDays: 365, Marketing: true}},
		{"2026-03-02", Event{Kind: KindCapture, Key: mustKey("asha@x.com", ""), Email: "asha@x.com", Region: India, EnquiryDays: 7, RetentionDays: 365, Marketing: true}},
		{"2026-04-01", Event{Kind: KindWithdraw, Key: mustKey("ASHA@x.com", "")}},
	})
	contacts := ReplayContacts(l, time.UTC)
	if len(contacts) != 1 {
		t.Fatalf("the same email in three spellings made %d contacts, want 1", len(contacts))
	}
	if contacts[0].State != StateWithdrawn {
		t.Fatalf("the withdrawal did not reach the contact: state %q", contacts[0].State)
	}
}

func mustKey(email, phone string) string {
	k, ok := ContactKey(email, phone)
	if !ok {
		panic("no key")
	}
	return k
}

// M2: a bare number and its +country-code twin are DISTINCT contacts (guessing
// a country could merge two people), but they are surfaced as look-alikes for a
// human to judge.
func TestPhoneLookAlikesAreFlaggedNotMerged(t *testing.T) {
	l := buildLedger(t, []ev{
		{"2026-03-01", Event{Kind: KindCapture, Key: mustKey("", "9876543210"), Phone: "9876543210", Region: India, EnquiryDays: 7, RetentionDays: 365}},
		{"2026-03-02", Event{Kind: KindCapture, Key: mustKey("", "+91 98765 43210"), Phone: "+91 98765 43210", Region: India, EnquiryDays: 7, RetentionDays: 365}},
	})
	contacts := ReplayContacts(l, time.UTC)
	if len(contacts) != 2 {
		t.Fatalf("bare and +91 numbers were merged into %d contact(s); guessing a country is wrong here", len(contacts))
	}
	look := LookAlikes(contacts)
	if len(look) == 0 {
		t.Fatal("the bare/+91 pair was not surfaced as look-alikes")
	}
}

func TestSummariseCounts(t *testing.T) {
	l := buildLedger(t, []ev{
		{"2026-03-01", Event{Kind: KindCapture, Key: "e:a@x.com", Region: India, EnquiryDays: 7, RetentionDays: 365, Marketing: true}},
		{"2026-03-01", Event{Kind: KindCapture, Key: "e:b@x.com", Region: India, EnquiryDays: 7, RetentionDays: 365, Marketing: false}},
		{"2026-03-01", Event{Kind: KindCapture, Key: "e:c@x.com", Region: India, EnquiryDays: 7, RetentionDays: 365, Marketing: true}},
		{"2026-03-02", Event{Kind: KindWithdraw, Key: "e:c@x.com"}},
		{"2026-03-03", Event{Kind: KindErase, Key: "e:a@x.com", RetentionDays: 365}},
	})
	contacts := ReplayContacts(l, time.UTC)
	// As of a day BEFORE the retention passes: erased=1 but none due yet.
	c := Summarise(contacts, MustParseDate("2026-06-01"))
	if c.Total != 3 || c.Marketing != 0 || c.WiFiOnly != 1 || c.Withdrawn != 1 || c.Erased != 1 {
		t.Fatalf("counts wrong: %+v", c)
	}
	if c.DueForDeletion != 0 {
		t.Fatalf("nothing is due for deletion yet, got %d", c.DueForDeletion)
	}
	// As of a day AFTER erase + 365: now due.
	c = Summarise(contacts, MustParseDate("2027-06-01"))
	if c.DueForDeletion != 1 {
		t.Fatalf("one erased contact should be due for deletion, got %d", c.DueForDeletion)
	}
}

// M3: an empty marketing list must be empty, never a reassuring "all clear".
// Here no one consented, so the list is empty and the caller must say so.
func TestMarketingListEmptyWhenNoConsent(t *testing.T) {
	l := buildLedger(t, []ev{
		{"2026-03-01", Event{Kind: KindCapture, Key: "e:a@x.com", Region: India, EnquiryDays: 7, RetentionDays: 365, Marketing: false}},
	})
	got := MarketingList(ReplayContacts(l, time.UTC), MustParseDate("2026-03-02"))
	if len(got) != 0 {
		t.Fatalf("marketing list should be empty, got %d", len(got))
	}
}

func TestMarketingCSVOnlyConsented(t *testing.T) {
	l := buildLedger(t, []ev{
		{"2026-03-01", Event{Kind: KindCapture, Key: "e:a@x.com", Email: "a@x.com", Name: "Asha", Region: India, EnquiryDays: 7, RetentionDays: 365, Marketing: true}},
		{"2026-03-01", Event{Kind: KindCapture, Key: "e:b@x.com", Email: "b@x.com", Name: "Ben", Region: India, EnquiryDays: 7, RetentionDays: 365, Marketing: false}},
	})
	contacts := ReplayContacts(l, time.UTC)
	var sb strings.Builder
	if err := WriteMarketingCSV(&sb, MarketingList(contacts, MustParseDate("2026-03-02"))); err != nil {
		t.Fatal(err)
	}
	out := sb.String()
	if !strings.Contains(out, "a@x.com") {
		t.Fatal("the consented contact is missing from the export")
	}
	if strings.Contains(out, "b@x.com") {
		t.Fatal("a non-consented contact leaked into the marketing export")
	}
}
