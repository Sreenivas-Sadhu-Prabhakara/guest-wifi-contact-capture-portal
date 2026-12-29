package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"sort"
	"strings"

	"github.com/sreenivas-sadhu-prabhakara/guest-wifi-contact-capture-portal/internal/portal"
)

const maxBodyBytes = 1 << 20 // 1 MiB; the interface never sends anything large

// Server wires the local web interface, the guest splash and the JSON API over
// one Store. Everything is same-origin and served from the binary; there is no
// outbound request of any kind.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
}

func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.Handle("GET /", http.FileServerFS(s.ui))
	s.mux.HandleFunc("GET /portal", s.handlePortalPage)

	// operator
	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/ledger", s.handleLedger)
	s.mux.HandleFunc("GET /api/verify", s.handleVerify)
	s.mux.HandleFunc("GET /api/export.csv", s.handleExportMarketing)
	s.mux.HandleFunc("GET /api/ledger.csv", s.handleExportLedger)
	s.mux.HandleFunc("PUT /api/config", s.handlePutConfig)
	s.mux.HandleFunc("POST /api/withdraw", s.handleWithdraw)
	s.mux.HandleFunc("POST /api/erase", s.handleErase)

	// guest
	s.mux.HandleFunc("GET /api/splash", s.handleSplash)
	s.mux.HandleFunc("POST /api/capture", s.handleCapture)
}

func (s *Server) handlePortalPage(w http.ResponseWriter, r *http.Request) {
	raw, err := fs.ReadFile(s.ui, "portal.html")
	if err != nil {
		http.Error(w, "splash page not found", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(raw)
}

func (s *Server) today() portal.Date {
	return portal.DateOf(s.store.Now(), s.store.Loc())
}

// ---------- operator reads ----------

type basisInfo struct {
	RuleID  string `json:"ruleId"`
	Sourced bool   `json:"sourced"`
	Days    int    `json:"days"`
}

type contactView struct {
	portal.Contact
	Verdict   portal.MarketVerdict `json:"verdict"`
	LookAlike []string             `json:"lookAlike"`
}

type stateResponse struct {
	Today          portal.Date         `json:"today"`
	DataFile       string              `json:"dataFile"`
	Config         portal.Config       `json:"config"`
	Ready          bool                `json:"ready"`
	RegionLabel    string              `json:"regionLabel"`
	EnquiryBasis   basisInfo           `json:"enquiryBasis"`
	RetentionBasis basisInfo           `json:"retentionBasis"`
	Counts         portal.Counts       `json:"counts"`
	Contacts       []contactView       `json:"contacts"`
	Rules          []portal.Rule       `json:"rules"`
	Verify         portal.VerifyResult `json:"verify"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	asOf, err := s.asOf(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	out := stateResponse{Today: s.today(), DataFile: s.store.Path(), Rules: portal.RuleList(), Contacts: []contactView{}}
	s.store.Read(func(d *Data) {
		out.Config = d.Config
		out.Ready = d.Config.Ready()
		out.RegionLabel = d.Config.Region.Label()
		eid, esrc := d.Config.EnquiryBasis()
		rid, rsrc := d.Config.RetentionBasis()
		out.EnquiryBasis = basisInfo{RuleID: eid, Sourced: esrc, Days: d.Config.EnquiryDays}
		out.RetentionBasis = basisInfo{RuleID: rid, Sourced: rsrc, Days: d.Config.RetentionDays}

		contacts := portal.ReplayContacts(d.Ledger, s.store.Loc())
		look := portal.LookAlikes(contacts)
		for _, c := range contacts {
			la := look[c.Key]
			if la == nil {
				la = []string{}
			}
			out.Contacts = append(out.Contacts, contactView{Contact: c, Verdict: c.Verdict(asOf), LookAlike: la})
		}
		out.Counts = portal.Summarise(contacts, asOf)
		out.Verify = d.Ledger.Verify()
	})
	writeJSON(w, http.StatusOK, out)
}

type ledgerResponse struct {
	Events []portal.Event      `json:"events"`
	Verify portal.VerifyResult `json:"verify"`
}

func (s *Server) handleLedger(w http.ResponseWriter, r *http.Request) {
	out := ledgerResponse{Events: []portal.Event{}}
	s.store.Read(func(d *Data) {
		// newest first for display
		evs := append([]portal.Event{}, d.Ledger.Events...)
		sort.SliceStable(evs, func(i, j int) bool { return evs[i].Seq > evs[j].Seq })
		out.Events = evs
		out.Verify = d.Ledger.Verify()
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleVerify(w http.ResponseWriter, r *http.Request) {
	var res portal.VerifyResult
	s.store.Read(func(d *Data) { res = d.Ledger.Verify() })
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleExportMarketing(w http.ResponseWriter, r *http.Request) {
	asOf, err := s.asOf(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="marketing-contacts.csv"`)
	s.store.Read(func(d *Data) {
		list := portal.MarketingList(portal.ReplayContacts(d.Ledger, s.store.Loc()), asOf)
		_ = portal.WriteMarketingCSV(w, list)
	})
}

func (s *Server) handleExportLedger(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="consent-ledger.csv"`)
	s.store.Read(func(d *Data) { _ = portal.WriteLedgerCSV(w, d.Ledger) })
}

// ---------- operator writes ----------

func (s *Server) handlePutConfig(w http.ResponseWriter, r *http.Request) {
	var cfg portal.Config
	if err := decodeBody(r, &cfg); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.UpdateConfig(cfg); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

type keyRequest struct {
	Key  string `json:"key"`
	Note string `json:"note"`
}

func (s *Server) handleWithdraw(w http.ResponseWriter, r *http.Request) {
	var in keyRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Withdraw(strings.TrimSpace(in.Key), strings.TrimSpace(in.Note)); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

func (s *Server) handleErase(w http.ResponseWriter, r *http.Request) {
	var in keyRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Erase(strings.TrimSpace(in.Key), strings.TrimSpace(in.Note)); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

// ---------- guest ----------

type splashResponse struct {
	BusinessName       string `json:"businessName"`
	Tagline            string `json:"tagline"`
	Region             string `json:"region"`
	ConsentText        string `json:"consentText"`
	MarketingOptInText string `json:"marketingOptInText"`
	OffersMarketing    bool   `json:"offersMarketing"`
	AskName            bool   `json:"askName"`
	AskEmail           bool   `json:"askEmail"`
	AskPhone           bool   `json:"askPhone"`
	ReviewPrompt       string `json:"reviewPrompt"`
	Ready              bool   `json:"ready"`
}

func (s *Server) handleSplash(w http.ResponseWriter, r *http.Request) {
	var out splashResponse
	s.store.Read(func(d *Data) {
		c := d.Config
		out = splashResponse{
			BusinessName: c.BusinessName, Tagline: c.Tagline, Region: string(c.Region),
			ConsentText: c.ConsentText, MarketingOptInText: c.MarketingOptInText,
			OffersMarketing: c.OffersMarketing(), AskName: c.AskName, AskEmail: c.AskEmail,
			AskPhone: c.AskPhone, ReviewPrompt: c.ReviewPrompt, Ready: c.Ready(),
		}
	})
	writeJSON(w, http.StatusOK, out)
}

type captureResponse struct {
	OK               bool   `json:"ok"`
	Marketing        bool   `json:"marketing"`
	WifiInstructions string `json:"wifiInstructions"`
	ReviewURL        string `json:"reviewUrl"`
	ReviewPrompt     string `json:"reviewPrompt"`
}

func (s *Server) handleCapture(w http.ResponseWriter, r *http.Request) {
	var in portal.CaptureInput
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	cfg, err := s.store.Capture(in)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, captureResponse{
		OK: true, Marketing: in.Marketing && cfg.OffersMarketing(),
		WifiInstructions: cfg.WifiInstructions, ReviewURL: cfg.ReviewURL, ReviewPrompt: cfg.ReviewPrompt,
	})
}

// ---------- plumbing ----------

func (s *Server) asOf(r *http.Request) (portal.Date, error) {
	raw := strings.TrimSpace(r.URL.Query().Get("asOf"))
	if raw == "" {
		return s.today(), nil
	}
	parsed, err := portal.ParseDate(raw)
	if err != nil {
		return portal.Date{}, err
	}
	if parsed.Zero() {
		return s.today(), nil
	}
	return parsed, nil
}

func decodeBody(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("could not read the request: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(true)
	_ = enc.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
