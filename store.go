package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/guest-wifi-contact-capture-portal/internal/portal"
)

// Data is everything the tool keeps: the operator's portal config and the
// append-only consent ledger. One plain JSON file holds it, wherever -data
// points, so it can sit in a backed-up folder. It holds guests' contacts and
// consent and is never committed or sent anywhere.
type Data struct {
	Config portal.Config  `json:"config"`
	Ledger *portal.Ledger `json:"ledger"`
}

func newData() *Data {
	return &Data{Config: portal.DefaultConfig(), Ledger: portal.NewLedger()}
}

// Store keeps Data in memory and on disk. Writes go to a temporary file in the
// same directory and are renamed over the old one, so a crash or full disk
// leaves the previous good file intact rather than half of a new one. Memory is
// changed only after the save succeeds.
type Store struct {
	mu    sync.RWMutex
	path  string
	data  *Data
	loc   *time.Location
	clock func() time.Time
}

// OpenStore loads the data file, or starts empty if there is not one yet. It
// refuses an empty or unreadable file rather than opening it as a fresh portal,
// which would hide the loss of a real one.
func OpenStore(path string) (*Store, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("data file %s: %w", path, err)
	}
	s := &Store{path: absolute, data: newData(), loc: time.Local, clock: time.Now}

	raw, err := os.ReadFile(absolute)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("could not read the data file %s: %w", absolute, err)
	}
	if len(raw) == 0 {
		return nil, fmt.Errorf("the data file %s is empty: put your backup copy in its place, or delete the file to start fresh", absolute)
	}
	loaded := newData()
	if err := json.Unmarshal(raw, loaded); err != nil {
		return nil, fmt.Errorf("the data file %s is not valid JSON: %w", absolute, err)
	}
	if loaded.Ledger == nil {
		loaded.Ledger = portal.NewLedger()
	}
	s.data = loaded
	return s, nil
}

// Path is where the data file lives.
func (s *Store) Path() string { return s.path }

// Now is the store's clock, used for stamping entries and for "today".
func (s *Store) Now() time.Time { return s.clock() }

// Loc is the operator's zone, used to decide which calendar day an instant is.
func (s *Store) Loc() *time.Location { return s.loc }

// Read runs fn under a read lock. fn must not keep the pointer.
func (s *Store) Read(fn func(d *Data)) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	fn(s.data)
}

// Write runs fn against a deep copy under a write lock, saves the copy, and
// only then makes it live. A failure in fn or the save leaves memory and disk
// both holding what they held before.
func (s *Store) Write(fn func(d *Data) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next, err := clone(s.data)
	if err != nil {
		return err
	}
	if err := fn(next); err != nil {
		return err
	}
	if err := s.save(next); err != nil {
		return err
	}
	s.data = next
	return nil
}

func clone(d *Data) (*Data, error) {
	raw, err := json.Marshal(d)
	if err != nil {
		return nil, fmt.Errorf("could not copy the data: %w", err)
	}
	next := newData()
	if err := json.Unmarshal(raw, next); err != nil {
		return nil, fmt.Errorf("could not copy the data: %w", err)
	}
	if next.Ledger == nil {
		next.Ledger = portal.NewLedger()
	}
	return next, nil
}

func (s *Store) save(d *Data) error {
	raw, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return fmt.Errorf("could not encode the data: %w", err)
	}
	raw = append(raw, '\n')

	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("could not create %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(s.path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("could not write beside %s: %w", s.path, err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	// The file holds guests' contacts and consent. Owner-only.
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return fmt.Errorf("could not set permissions on %s: %w", tmpName, err)
	}
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return fmt.Errorf("could not write %s: %w", tmpName, err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("could not flush %s: %w", tmpName, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("could not close %s: %w", tmpName, err)
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		return fmt.Errorf("could not replace %s: %w", s.path, err)
	}
	return nil
}

// --- the operations the server exposes ---

// Capture builds a capture from the live config and appends it. It returns the
// stored entry and the config (for the WiFi/review screen the splash shows).
func (s *Store) Capture(in portal.CaptureInput) (portal.Config, error) {
	var cfg portal.Config
	err := s.Write(func(d *Data) error {
		ev, err := portal.BuildCapture(d.Config, in)
		if err != nil {
			return err
		}
		if _, err := d.Ledger.Append(ev, s.clock()); err != nil {
			return err
		}
		cfg = d.Config
		return nil
	})
	return cfg, err
}

// recordAgainstKey appends a withdraw or erase, refusing a key that names no
// captured contact so the operator cannot silently "withdraw" a stranger.
func (s *Store) recordAgainstKey(kind portal.Kind, key, note string) error {
	return s.Write(func(d *Data) error {
		known := false
		for _, c := range portal.ReplayContacts(d.Ledger, s.loc) {
			if c.Key == key {
				known = true
				break
			}
		}
		if !known {
			return fmt.Errorf("no captured contact matches that identity")
		}
		_, err := d.Ledger.Append(portal.Event{Kind: kind, Key: key, Note: note, RetentionDays: d.Config.RetentionDays, Region: d.Config.Region}, s.clock())
		return err
	})
}

// Withdraw records a withdrawal of marketing consent.
func (s *Store) Withdraw(key, note string) error {
	return s.recordAgainstKey(portal.KindWithdraw, key, note)
}

// Erase records an erasure request.
func (s *Store) Erase(key, note string) error {
	return s.recordAgainstKey(portal.KindErase, key, note)
}

// UpdateConfig validates and stores a new portal configuration. Because every
// capture snapshots the windows that governed it, changing them here never
// rewrites a past contact.
func (s *Store) UpdateConfig(cfg portal.Config) error {
	return s.Write(func(d *Data) error {
		if err := cfg.Validate(); err != nil {
			return err
		}
		d.Config = cfg
		return nil
	})
}
