package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/legal-metrology-verification-stamping/internal/metrology"
)

func TestStoreSaveAndReload(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "reg-data.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Write(func(r *metrology.Register) error {
		_, err := r.Put(metrology.Instrument{Client: "Acme", Type: metrology.TypeWeighbridge, Serial: "WB-1", LastVerifiedOn: metrology.MustParseDate("2026-01-15")}, metrology.Today())
		return err
	}); err != nil {
		t.Fatal(err)
	}

	// A fresh Store over the same file must see the saved instrument.
	again, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	var n int
	again.Read(func(r *metrology.Register) { n = len(r.Instruments) })
	if n != 1 {
		t.Fatalf("reloaded register holds %d, want 1", n)
	}
}

// A damaged (empty) file must be refused, not opened as a new register, so a
// cut-off file can never silently wipe the register (brief trap 23).
func TestStoreRefusesEmptyFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "reg-data.json")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(path); err == nil {
		t.Error("an empty data file must be refused, not opened as empty")
	}
}

func TestStoreRefusesBadJSON(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "reg-data.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(path); err == nil {
		t.Error("an unreadable data file must be refused")
	}
}
