package portal

import (
	"encoding/csv"
	"io"
	"strconv"
)

// These are THIS TOOL'S OWN column layouts, not a prescribed statutory format —
// there is no official layout for a marketing list or a consent ledger. The UI
// and README say so. Keep both layouts here, in one file, so there is one place
// to change if they ever need to match something.

// WriteMarketingCSV writes only the contacts handed to it — the caller passes
// MarketingList, so a WiFi-only, withdrawn or erased contact can never reach
// this file. "consent_given_on" is the day the standing consent was captured.
func WriteMarketingCSV(w io.Writer, contacts []Contact) error {
	cw := csv.NewWriter(w)
	if err := cw.Write([]string{"name", "email", "phone", "site", "region", "consent_given_on"}); err != nil {
		return err
	}
	for _, c := range contacts {
		if err := cw.Write([]string{
			c.Name, c.Email, c.Phone, c.Site, string(c.Region), c.LastCaptured.String(),
		}); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

// WriteLedgerCSV writes the whole append-only record, newest-numbered last, with
// the hash chain included so the export can be verified against the live one.
func WriteLedgerCSV(w io.Writer, l *Ledger) error {
	cw := csv.NewWriter(w)
	header := []string{
		"seq", "recorded_at_utc", "kind", "key", "name", "email", "phone", "site",
		"marketing", "review_prompted", "note", "supersedes", "prev_hash", "hash",
	}
	if err := cw.Write(header); err != nil {
		return err
	}
	for _, ev := range l.bySeq() {
		supersedes := ""
		if ev.Supersedes > 0 {
			supersedes = strconv.Itoa(ev.Supersedes)
		}
		if err := cw.Write([]string{
			strconv.Itoa(ev.Seq),
			ev.RecordedAt.Format("2006-01-02T15:04:05Z"),
			string(ev.Kind),
			ev.Key,
			ev.Name, ev.Email, ev.Phone, ev.Site,
			strconv.FormatBool(ev.Marketing),
			strconv.FormatBool(ev.ReviewPrompted),
			ev.Note,
			supersedes,
			ev.PrevHash,
			ev.Hash,
		}); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}
