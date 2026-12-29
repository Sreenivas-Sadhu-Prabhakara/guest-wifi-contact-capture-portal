package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// trap 23: an empty, cut-off file must be refused, not opened as a fresh portal
// (which would silently discard a real consent ledger).
func TestEmptyDataFileIsRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.json")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(path); err == nil {
		t.Fatal("an empty data file opened as a new portal")
	}
}

func TestCorruptDataFileIsRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(path); err == nil {
		t.Fatal("a corrupt data file opened without complaint")
	}
}

// A rejected edit or a failed save must leave memory and disk untouched.
func TestFailedWriteChangesNothing(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	s, err := OpenStore(filepath.Join(dir, "data.json"))
	if err != nil {
		t.Fatal(err)
	}
	name := func() (n string) { s.Read(func(d *Data) { n = d.Config.BusinessName }); return }

	if err := s.Write(func(d *Data) error { d.Config.BusinessName = "Good"; return nil }); err != nil {
		t.Fatal(err)
	}
	if err := s.Write(func(d *Data) error { d.Config.BusinessName = "Rejected"; return errors.New("no") }); err == nil || name() != "Good" {
		t.Fatalf("a rejected edit left %q in memory (err %v)", name(), err)
	}
	// Make every save fail by turning the data directory into a file.
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.Write(func(d *Data) error { d.Config.BusinessName = "Unsaved"; return nil }); err == nil || name() != "Good" {
		t.Fatalf("a failed save left %q in memory (err %v)", name(), err)
	}
}
