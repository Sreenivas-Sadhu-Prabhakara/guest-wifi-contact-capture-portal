package portal

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"time"
)

// The ledger is the heart of the tool and the reason it can be trusted with
// consent. Consent — given, withdrawn, erased — is a legally significant record,
// so the ledger is append-only: there is no edit and no delete and no
// back-dating. A correction is a NEW entry that supersedes an earlier one and
// says so. Every derived figure (who may be marketed, who is due for erasure)
// is computed by replaying the entries, never stored as a mutable total that
// could drift out of step with the events.
//
// Each entry is also hash-chained: its hash covers the previous entry's hash
// plus its own content, so changing a saved entry breaks every entry after it
// and Verify names where. The canonical form carries a version tag, so a later
// build that adds a field can keep old entries hashing under their original
// version instead of reading them all as broken.

// entryVersion tags the canonical form the hash is computed over. Freeze v1:
// any field added later must come with a v2 and a branch here, so entries
// written today keep verifying.
const entryVersion = "guest-wifi-entry-v1"

// Kind is what an entry records.
type Kind string

const (
	// KindCapture: a guest completed the splash and a contact was taken.
	KindCapture Kind = "capture"
	// KindWithdraw: the person withdrew marketing consent. The contact stays
	// on the ledger; it is simply no longer marketable.
	KindWithdraw Kind = "withdraw"
	// KindErase: the person asked for erasure. Under DPDP this means stop using
	// now and delete after the minimum retention, so the entry records the
	// request and the derived deletion-due date; it does not wipe the record.
	KindErase Kind = "erase"
)

// Event is one append-only entry. For a capture it carries the contact and the
// windows that governed it at the moment it was taken (EnquiryDays,
// RetentionDays, Region), so a later change to the operator's settings can
// never rewrite how a past capture is read.
type Event struct {
	Seq        int       `json:"seq"`
	RecordedAt time.Time `json:"recordedAt"`
	Kind       Kind      `json:"kind"`
	Version    string    `json:"version"`
	Key        string    `json:"key"`

	// capture content
	Name           string `json:"name,omitempty"`
	Email          string `json:"email,omitempty"`
	Phone          string `json:"phone,omitempty"`
	Site           string `json:"site,omitempty"`
	Marketing      bool   `json:"marketing"`
	ConsentText    string `json:"consentText,omitempty"`
	ReviewPrompted bool   `json:"reviewPrompted"`
	Region         Region `json:"region,omitempty"`
	EnquiryDays    int    `json:"enquiryDays"`
	RetentionDays  int    `json:"retentionDays"`

	// withdraw / erase content
	Note       string `json:"note,omitempty"`
	Supersedes int    `json:"supersedes,omitempty"`

	// chain
	PrevHash string `json:"prevHash"`
	Hash     string `json:"hash"`
}

// Ledger is the ordered list of entries. Entries are kept in the order they
// were appended, which is also Seq order.
type Ledger struct {
	Events []Event `json:"events"`
}

// NewLedger starts an empty ledger.
func NewLedger() *Ledger { return &Ledger{Events: []Event{}} }

// canonicalBytes is the exact bytes the hash is taken over: the entry with its
// own Hash zeroed but its PrevHash kept, so the hash chains the entries
// together. Field order is the struct's declaration order, which json.Marshal
// keeps stable.
func canonicalBytes(ev Event) []byte {
	ev.Hash = ""
	raw, _ := json.Marshal(ev)
	return raw
}

// hashOf computes the hex SHA-256 of an entry's canonical bytes.
func hashOf(ev Event) string {
	sum := sha256.Sum256(canonicalBytes(ev))
	return hex.EncodeToString(sum[:])
}

// Append adds an entry to the end of the ledger, stamping it with the next Seq,
// the recording instant, the version tag and the hash-chain links. now is
// passed in so the server owns the one clock. The stored entry is returned.
func (l *Ledger) Append(ev Event, now time.Time) (Event, error) {
	if ev.Kind != KindCapture && ev.Kind != KindWithdraw && ev.Kind != KindErase {
		return Event{}, fmt.Errorf("unknown ledger entry kind %q", ev.Kind)
	}
	if ev.Key == "" {
		return Event{}, fmt.Errorf("a ledger entry needs a contact key")
	}
	ev.Seq = len(l.Events) + 1
	ev.RecordedAt = now.UTC().Round(0)
	ev.Version = entryVersion
	ev.Hash = ""
	ev.PrevHash = ""
	if len(l.Events) > 0 {
		ev.PrevHash = l.Events[len(l.Events)-1].Hash
	}
	ev.Hash = hashOf(ev)
	l.Events = append(l.Events, ev)
	return ev, nil
}

// bySeq returns the entries sorted by Seq, so replay and verification give the
// same answer whatever order the file happened to hold them in.
func (l *Ledger) bySeq() []Event {
	out := make([]Event, len(l.Events))
	copy(out, l.Events)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Seq < out[j].Seq })
	return out
}

// VerifyResult is the outcome of re-walking the hash chain.
type VerifyResult struct {
	OK      bool `json:"ok"`
	Entries int  `json:"entries"`
	// BrokenSeq is the Seq of the first entry that does not verify, 0 when OK.
	BrokenSeq int    `json:"brokenSeq"`
	Reason    string `json:"reason"`
}

// Verify re-walks the chain in Seq order and reports the first entry whose
// stored hash, previous-hash link or sequence does not hold. A verify that
// passes is evidence the saved entries are exactly as written; a verify that
// fails names where.
func (l *Ledger) Verify() VerifyResult {
	events := l.bySeq()
	res := VerifyResult{OK: true, Entries: len(events)}
	prev := ""
	for i, ev := range events {
		want := i + 1
		if ev.Seq != want {
			return VerifyResult{Entries: len(events), BrokenSeq: ev.Seq,
				Reason: fmt.Sprintf("entry is numbered %d where %d was expected — an entry is missing or duplicated", ev.Seq, want)}
		}
		if ev.PrevHash != prev {
			return VerifyResult{Entries: len(events), BrokenSeq: ev.Seq,
				Reason: fmt.Sprintf("entry %d does not link to the one before it", ev.Seq)}
		}
		if ev.Version != entryVersion {
			return VerifyResult{Entries: len(events), BrokenSeq: ev.Seq,
				Reason: fmt.Sprintf("entry %d was written under an unknown format %q", ev.Seq, ev.Version)}
		}
		if hashOf(ev) != ev.Hash {
			return VerifyResult{Entries: len(events), BrokenSeq: ev.Seq,
				Reason: fmt.Sprintf("entry %d has been changed since it was written", ev.Seq)}
		}
		prev = ev.Hash
	}
	return res
}
