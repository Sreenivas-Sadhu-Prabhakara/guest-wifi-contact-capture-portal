package portal

import "testing"

func readyConfig() Config {
	c := DefaultConfig()
	c.BusinessName = "Seaview Homestay"
	c.ConsentText = "We store your contact to give you WiFi and, if you tick below, to tell you about offers. You can ask us to stop or to delete it."
	return c
}

// M1: marketing is recorded only when the splash actually offered it. A posted
// marketing=true with no opt-in text configured must not become consent.
func TestCaptureIgnoresMarketingWhenNotOffered(t *testing.T) {
	c := readyConfig()
	c.MarketingOptInText = "" // marketing not offered
	ev, err := BuildCapture(c, CaptureInput{Email: "a@x.com", Marketing: true})
	if err != nil {
		t.Fatal(err)
	}
	if ev.Marketing {
		t.Fatal("marketing consent was recorded though the splash never offered it")
	}
}

func TestCaptureRequiresConsentNotice(t *testing.T) {
	c := readyConfig()
	c.ConsentText = ""
	if _, err := BuildCapture(c, CaptureInput{Email: "a@x.com"}); err == nil {
		t.Fatal("a capture with no privacy notice was allowed")
	}
}

func TestCaptureRequiresContact(t *testing.T) {
	if _, err := BuildCapture(readyConfig(), CaptureInput{Name: "Asha"}); err == nil {
		t.Fatal("a capture with no email or phone was allowed")
	}
}

func TestCaptureIgnoresFieldsNotAsked(t *testing.T) {
	c := readyConfig()
	c.AskPhone = false
	ev, err := BuildCapture(c, CaptureInput{Email: "a@x.com", Phone: "999"})
	if err != nil {
		t.Fatal(err)
	}
	if ev.Phone != "" {
		t.Fatalf("a phone was stored though the splash does not ask for one: %q", ev.Phone)
	}
}

func TestCaptureSnapshotsWindows(t *testing.T) {
	c := readyConfig()
	c.EnquiryDays = 5
	c.RetentionDays = 400
	ev, err := BuildCapture(c, CaptureInput{Email: "a@x.com", Marketing: true})
	if err != nil {
		t.Fatal(err)
	}
	if ev.EnquiryDays != 5 || ev.RetentionDays != 400 || ev.Region != India {
		t.Fatalf("capture did not snapshot the governing windows: %+v", ev)
	}
	if ev.ConsentText == "" {
		t.Fatal("capture did not snapshot the consent notice shown")
	}
}
