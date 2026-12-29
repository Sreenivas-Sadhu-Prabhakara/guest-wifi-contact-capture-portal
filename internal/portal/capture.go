package portal

import (
	"fmt"
	"strings"
)

// CaptureInput is what a guest typed on the splash. The server passes it here
// with the operator's live config; BuildCapture turns the two into a capture
// entry ready to append, enforcing the rules that keep the capture lawful:
// a contact must have an email or a phone, the portal must have a consent
// notice, and marketing is recorded only if it was actually offered and ticked.
type CaptureInput struct {
	Name      string `json:"name"`
	Email     string `json:"email"`
	Phone     string `json:"phone"`
	Site      string `json:"site"`
	Marketing bool   `json:"marketing"`
}

// BuildCapture validates the input against the config and returns the capture
// Event. The returned event has no Seq/hash yet — Ledger.Append stamps those.
// The config's windows and region are snapshotted into the event, so a later
// settings change cannot rewrite how this capture is read.
func BuildCapture(cfg Config, in CaptureInput) (Event, error) {
	if strings.TrimSpace(cfg.ConsentText) == "" {
		return Event{}, fmt.Errorf("this portal has no privacy notice set, so it will not capture a contact")
	}

	// A field the splash does not ask for is ignored even if something posted
	// it, rather than silently stored.
	name, email, phone := strings.TrimSpace(in.Name), strings.TrimSpace(in.Email), strings.TrimSpace(in.Phone)
	if !cfg.AskName {
		name = ""
	}
	if !cfg.AskEmail {
		email = ""
	}
	if !cfg.AskPhone {
		phone = ""
	}

	key, ok := ContactKey(email, phone)
	if !ok {
		return Event{}, fmt.Errorf("please give an email address or a phone number so we can reach you")
	}

	// Marketing consent counts only if the splash offered it; a WiFi sign-in is
	// never by itself marketing consent.
	marketing := in.Marketing && cfg.OffersMarketing()

	return Event{
		Kind:           KindCapture,
		Key:            key,
		Name:           name,
		Email:          email,
		Phone:          phone,
		Site:           strings.TrimSpace(in.Site),
		Marketing:      marketing,
		ConsentText:    cfg.ConsentText,
		ReviewPrompted: strings.TrimSpace(cfg.ReviewPrompt) != "" || strings.TrimSpace(cfg.ReviewURL) != "",
		Region:         cfg.Region,
		EnquiryDays:    cfg.EnquiryDays,
		RetentionDays:  cfg.RetentionDays,
	}, nil
}
