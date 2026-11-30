package store

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStoreKVRoundTripReopen(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "engbot.db")

	// OpenStore on a new file.
	store, err := OpenStore(path)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("DB file was not created: %v", err)
	}

	// KVSet/KVGet round trip.
	store.KVSet("greeting", "hello")
	if got := store.KVGet("greeting"); got != "hello" {
		t.Errorf("KVGet = %q, want %q", got, "hello")
	}

	// Close and reopen the same file.
	if err := store.DB.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	reopened, err := OpenStore(path)
	if err != nil {
		t.Fatalf("reopen OpenStore: %v", err)
	}
	defer reopened.DB.Close()

	if got := reopened.KVGet("greeting"); got != "hello" {
		t.Errorf("after reopen KVGet = %q, want %q", got, "hello")
	}

	// PRAGMA journal_mode must be WAL on the reopened DB.
	var mode string
	if err := reopened.DB.QueryRow(`PRAGMA journal_mode`).Scan(&mode); err != nil {
		t.Fatalf("PRAGMA journal_mode: %v", err)
	}
	if mode != "wal" {
		t.Errorf("journal_mode = %q, want %q", mode, "wal")
	}
}
