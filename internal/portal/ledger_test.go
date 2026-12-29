package portal

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func mustAppend(t *testing.T, l *Ledger, ev Event, at string) Event {
	t.Helper()
	out, err := l.Append(ev, MustParseDate(at).Time().Add(10*time.Hour))
	if err != nil {
		t.Fatalf("append: %v", err)
	}
	return out
}

func TestAppendStampsAndChains(t *testing.T) {
	l := NewLedger()
	a := mustAppend(t, l, Event{Kind: KindCapture, Key: "e:a@x.com"}, "2026-03-01")
	b := mustAppend(t, l, Event{Kind: KindWithdraw, Key: "e:a@x.com"}, "2026-03-02")
	if a.Seq != 1 || b.Seq != 2 {
		t.Fatalf("seqs: %d %d", a.Seq, b.Seq)
	}
	if a.PrevHash != "" {
		t.Fatalf("first entry should have no prev hash, got %q", a.PrevHash)
	}
	if b.PrevHash != a.Hash {
		t.Fatalf("second entry does not chain to the first")
	}
	if a.Version != entryVersion {
		t.Fatalf("entry not tagged with version, got %q", a.Version)
	}
}

func TestAppendRejectsBadEntry(t *testing.T) {
	l := NewLedger()
	if _, err := l.Append(Event{Kind: KindCapture}, time.Now()); err == nil {
		t.Fatal("an entry with no contact key was accepted")
	}
	if _, err := l.Append(Event{Kind: "nonsense", Key: "e:a@x.com"}, time.Now()); err == nil {
		t.Fatal("an entry with an unknown kind was accepted")
	}
}

func TestVerifyGoodChain(t *testing.T) {
	l := NewLedger()
	mustAppend(t, l, Event{Kind: KindCapture, Key: "e:a@x.com", Marketing: true}, "2026-03-01")
	mustAppend(t, l, Event{Kind: KindCapture, Key: "p:+919876543210"}, "2026-03-02")
	mustAppend(t, l, Event{Kind: KindErase, Key: "e:a@x.com", RetentionDays: 365}, "2026-03-03")
	res := l.Verify()
	if !res.OK || res.BrokenSeq != 0 || res.Entries != 3 {
		t.Fatalf("a good chain did not verify: %+v", res)
	}
}

// M6: the ledger is called tamper-evident, so a change to a saved entry must be
// caught and located. This mutates the SERIALISED entry, as a file editor would.
func TestVerifyCatchesMutatedSerialisedEntry(t *testing.T) {
	l := NewLedger()
	mustAppend(t, l, Event{Kind: KindCapture, Key: "e:a@x.com", Name: "Asha"}, "2026-03-01")
	mustAppend(t, l, Event{Kind: KindCapture, Key: "p:+919876543210", Name: "Ben"}, "2026-03-02")

	raw, err := json.Marshal(l)
	if err != nil {
		t.Fatal(err)
	}
	// Change a stored name in the saved bytes without touching its hash.
	tampered := strings.Replace(string(raw), `"name":"Asha"`, `"name":"Mallory"`, 1)
	if tampered == string(raw) {
		t.Fatal("test did not find the field to mutate")
	}
	var reopened Ledger
	if err := json.Unmarshal([]byte(tampered), &reopened); err != nil {
		t.Fatal(err)
	}
	res := reopened.Verify()
	if res.OK {
		t.Fatal("a mutated entry verified as intact")
	}
	if res.BrokenSeq != 1 {
		t.Fatalf("verify blamed entry %d, expected 1: %s", res.BrokenSeq, res.Reason)
	}
}

func TestVerifyCatchesMissingEntry(t *testing.T) {
	l := NewLedger()
	mustAppend(t, l, Event{Kind: KindCapture, Key: "e:a@x.com"}, "2026-03-01")
	mustAppend(t, l, Event{Kind: KindCapture, Key: "e:b@x.com"}, "2026-03-02")
	mustAppend(t, l, Event{Kind: KindCapture, Key: "e:c@x.com"}, "2026-03-03")
	// Drop the middle entry.
	l.Events = []Event{l.Events[0], l.Events[2]}
	if res := l.Verify(); res.OK {
		t.Fatal("a ledger with a hole verified as intact")
	}
}
