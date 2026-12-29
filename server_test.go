package main

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/guest-wifi-contact-capture-portal/internal/portal"
)

func testServer(t *testing.T) (*Server, *Store) {
	t.Helper()
	store, err := OpenStore(filepath.Join(t.TempDir(), "data.json"))
	if err != nil {
		t.Fatal(err)
	}
	store.loc = time.UTC
	now := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	store.clock = func() time.Time { return now }
	ui, err := fs.Sub(webFiles, "web")
	if err != nil {
		t.Fatal(err)
	}
	return NewServer(store, ui), store
}

func do(t *testing.T, s *Server, method, path, body string) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	var r *http.Request
	if body == "" {
		r = httptest.NewRequest(method, path, nil)
	} else {
		r = httptest.NewRequest(method, path, strings.NewReader(body))
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	var payload map[string]any
	if strings.Contains(w.Header().Get("Content-Type"), "application/json") {
		_ = json.Unmarshal(w.Body.Bytes(), &payload)
	}
	return w, payload
}

func configure(t *testing.T, s *Server) {
	t.Helper()
	cfg := portal.DefaultConfig()
	cfg.BusinessName = "Seaview Homestay"
	cfg.ConsentText = "We store your contact for WiFi and, if you tick below, offers. Ask us to stop any time."
	cfg.WifiInstructions = "Network: Seaview. Password: sunrise123"
	raw, _ := json.Marshal(cfg)
	w, _ := do(t, s, "PUT", "/api/config", string(raw))
	if w.Code != 200 {
		t.Fatalf("configure failed: %d %s", w.Code, w.Body.String())
	}
}

func TestCaptureBeforeConfiguredIsRefused(t *testing.T) {
	s, _ := testServer(t)
	w, p := do(t, s, "POST", "/api/capture", `{"email":"a@x.com"}`)
	if w.Code != 400 {
		t.Fatalf("capture on an unconfigured portal returned %d, want 400", w.Code)
	}
	if p["error"] == nil {
		t.Fatal("no error message on refused capture")
	}
}

func TestCaptureAndLifecycle(t *testing.T) {
	s, _ := testServer(t)
	configure(t, s)

	// A WiFi-only capture (no marketing tick).
	if w, _ := do(t, s, "POST", "/api/capture", `{"email":"ben@x.com","marketing":false}`); w.Code != 200 {
		t.Fatalf("wifi-only capture: %d %s", w.Code, w.Body.String())
	}
	// A marketing capture.
	if w, _ := do(t, s, "POST", "/api/capture", `{"email":"asha@x.com","marketing":true}`); w.Code != 200 {
		t.Fatalf("marketing capture: %d %s", w.Code, w.Body.String())
	}

	// State: two contacts, one marketable.
	w, _ := do(t, s, "GET", "/api/state", "")
	var st stateResponse
	if err := json.Unmarshal(w.Body.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	if st.Counts.Total != 2 || st.Counts.Marketing != 1 || st.Counts.WiFiOnly != 1 {
		t.Fatalf("counts wrong: %+v", st.Counts)
	}
	var ashaKey string
	for _, c := range st.Contacts {
		if c.Email == "asha@x.com" {
			ashaKey = c.Key
			if !c.Verdict.Marketable {
				t.Fatal("the consented contact is not marketable")
			}
		}
		if c.Email == "ben@x.com" && c.Verdict.Marketable {
			t.Fatal("the WiFi-only contact is marketable")
		}
	}

	// Export before withdrawal has the consented contact.
	ew, _ := do(t, s, "GET", "/api/export.csv", "")
	if !strings.Contains(ew.Body.String(), "asha@x.com") || strings.Contains(ew.Body.String(), "ben@x.com") {
		t.Fatalf("export should contain only the consented contact:\n%s", ew.Body.String())
	}

	// Withdraw the consented contact.
	if w, _ := do(t, s, "POST", "/api/withdraw", `{"key":"`+ashaKey+`","note":"asked at desk"}`); w.Code != 200 {
		t.Fatalf("withdraw: %d %s", w.Code, w.Body.String())
	}
	// Now the export is empty of contacts.
	ew2, _ := do(t, s, "GET", "/api/export.csv", "")
	if strings.Contains(ew2.Body.String(), "asha@x.com") {
		t.Fatal("a withdrawn contact is still in the export")
	}

	// Verify the chain.
	vw, _ := do(t, s, "GET", "/api/verify", "")
	var vr portal.VerifyResult
	_ = json.Unmarshal(vw.Body.Bytes(), &vr)
	if !vr.OK || vr.Entries != 3 {
		t.Fatalf("verify: %+v", vr)
	}
}

func TestWithdrawUnknownKeyRefused(t *testing.T) {
	s, _ := testServer(t)
	configure(t, s)
	w, _ := do(t, s, "POST", "/api/withdraw", `{"key":"e:nobody@x.com"}`)
	if w.Code != 400 {
		t.Fatalf("withdrawing an unknown key returned %d, want 400", w.Code)
	}
}

func TestEraseKeepsRecordAndSchedulesDeletion(t *testing.T) {
	s, store := testServer(t)
	configure(t, s)
	do(t, s, "POST", "/api/capture", `{"email":"asha@x.com","marketing":true}`)
	w, _ := do(t, s, "GET", "/api/state", "")
	var st stateResponse
	_ = json.Unmarshal(w.Body.Bytes(), &st)
	key := st.Contacts[0].Key

	if w, _ := do(t, s, "POST", "/api/erase", `{"key":"`+key+`"}`); w.Code != 200 {
		t.Fatalf("erase: %d %s", w.Code, w.Body.String())
	}
	n := 0
	store.Read(func(d *Data) { n = len(d.Ledger.Events) })
	if n != 2 {
		t.Fatalf("erasure should leave the record (2 entries), got %d", n)
	}
	w, _ = do(t, s, "GET", "/api/state", "")
	_ = json.Unmarshal(w.Body.Bytes(), &st)
	c := st.Contacts[0]
	if c.State != portal.StateErased {
		t.Fatalf("state %q, want erased", c.State)
	}
	// clock is 2026-03-01; 365 days later is 2027-03-01.
	if c.DeletableOn.String() != "2027-03-01" {
		t.Fatalf("deletable on %s, want 2027-03-01", c.DeletableOn)
	}
}
