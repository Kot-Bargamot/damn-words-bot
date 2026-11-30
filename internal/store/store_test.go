package store

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

func TestStoreKVRoundTripReopen(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "engbot.db")

	// OpenStore on a new file.
	store, err := OpenStore(t.Context(), path)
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

	reopened, err := OpenStore(t.Context(), path)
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

func TestStoreMigrationsFreshDB(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "engbot.db")

	store, err := OpenStore(t.Context(), path)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	defer store.DB.Close()

	expectedTables := []string{
		"kv", "message_refs", "lexical_items", "lexical_item_sources",
		"add_batches", "grammar_topics", "grammar_topic_sources",
		"pending_grammar", "sessions", "attempts", "attempt_targets",
		"review_state", "jobs",
	}
	for _, table := range expectedTables {
		var name string
		err := store.DB.QueryRow(`SELECT name FROM sqlite_master WHERE type='table' AND name=?`, table).Scan(&name)
		if err != nil {
			t.Errorf("table %q missing: %v", table, err)
		}
	}

	var idxName string
	err = store.DB.QueryRow(`SELECT name FROM sqlite_master WHERE type='index' AND name='lex_form'`).Scan(&idxName)
	if err != nil {
		t.Errorf("index lex_form missing: %v", err)
	}

	var version int
	err = store.DB.QueryRow(`SELECT version_id FROM goose_db_version ORDER BY version_id DESC LIMIT 1`).Scan(&version)
	if err != nil {
		t.Fatalf("goose_db_version: %v", err)
	}
	if version != 1 {
		t.Errorf("goose version = %d, want 1", version)
	}
}

func TestStoreMigrationsLegacyDB(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "engbot.db")

	// Create a legacy DB with the original schema SQL executed directly.
	legacySchema := `
CREATE TABLE IF NOT EXISTS kv (k TEXT PRIMARY KEY, v TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS message_refs (
  id INTEGER PRIMARY KEY, chat_id INTEGER NOT NULL, message_id INTEGER NOT NULL,
  source_url TEXT, material_type TEXT NOT NULL, created_at INTEGER NOT NULL,
  UNIQUE(chat_id, message_id));
CREATE TABLE IF NOT EXISTS lexical_items (
  id INTEGER PRIMARY KEY, canonical_form TEXT NOT NULL, form_key TEXT NOT NULL,
  meaning_ru TEXT NOT NULL, usage_note TEXT NOT NULL DEFAULT '', example TEXT NOT NULL DEFAULT '',
  example_origin TEXT NOT NULL, tags TEXT NOT NULL DEFAULT '[]', ambiguous INTEGER NOT NULL DEFAULT 0,
  status TEXT NOT NULL DEFAULT 'active', created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS lex_form ON lexical_items(form_key);
CREATE TABLE IF NOT EXISTS lexical_item_sources (
  lexical_item_id INTEGER NOT NULL, message_ref_id INTEGER NOT NULL,
  PRIMARY KEY(lexical_item_id, message_ref_id));
CREATE TABLE IF NOT EXISTS add_batches (
  batch_id TEXT NOT NULL, lexical_item_id INTEGER NOT NULL, created_new INTEGER NOT NULL,
  message_ref_id INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS grammar_topics (
  id TEXT PRIMARY KEY, title TEXT NOT NULL, repository_path TEXT NOT NULL,
  points_json TEXT NOT NULL DEFAULT '[]', content_markdown TEXT NOT NULL DEFAULT '',
  repository_revision TEXT NOT NULL DEFAULT '', sync_status TEXT NOT NULL DEFAULT 'pending',
  created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS grammar_topic_sources (
  grammar_topic_id TEXT NOT NULL, message_ref_id INTEGER NOT NULL,
  PRIMARY KEY(grammar_topic_id, message_ref_id));
CREATE TABLE IF NOT EXISTS pending_grammar (
  id INTEGER PRIMARY KEY, topic_id TEXT NOT NULL, title TEXT NOT NULL, proposal_json TEXT NOT NULL,
  chat_id INTEGER NOT NULL, message_id INTEGER NOT NULL, source_url TEXT, created_at INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS sessions (
  id INTEGER PRIMARY KEY, status TEXT NOT NULL, current_step INTEGER NOT NULL DEFAULT 0,
  plan_json TEXT NOT NULL, current_exercise_json TEXT NOT NULL DEFAULT '',
  started_at INTEGER NOT NULL, finished_at INTEGER);
CREATE TABLE IF NOT EXISTS attempts (
  id INTEGER PRIMARY KEY, session_id INTEGER NOT NULL, message_ref_id INTEGER,
  exercise_type TEXT NOT NULL, attempt_no INTEGER NOT NULL, result TEXT NOT NULL,
  grammar_result TEXT NOT NULL DEFAULT '', used_hint INTEGER NOT NULL DEFAULT 0,
  meaning_ok INTEGER, target_produced INTEGER, form_ok INTEGER, grammar_ok TEXT,
  confidence TEXT, error_codes TEXT NOT NULL DEFAULT '[]', correction TEXT NOT NULL DEFAULT '',
  spontaneous_usage INTEGER NOT NULL DEFAULT 0, srs_snapshot TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS attempt_targets (
  attempt_id INTEGER NOT NULL, target_type TEXT NOT NULL, target_id TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS review_state (
  target_type TEXT NOT NULL, target_id TEXT NOT NULL, stage INTEGER NOT NULL DEFAULT -1,
  next_due_at INTEGER NOT NULL, last_reviewed_at INTEGER NOT NULL DEFAULT 0,
  independent_count INTEGER NOT NULL DEFAULT 0, hinted_count INTEGER NOT NULL DEFAULT 0,
  failed_count INTEGER NOT NULL DEFAULT 0, spontaneous_count INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY(target_type, target_id));
CREATE TABLE IF NOT EXISTS jobs (
  id INTEGER PRIMARY KEY, type TEXT NOT NULL, derived_payload_json TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'pending', retry_count INTEGER NOT NULL DEFAULT 0,
  next_attempt_at INTEGER NOT NULL, last_error_code TEXT NOT NULL DEFAULT '', created_at INTEGER NOT NULL);
`

	legacyDB, err := sql.Open("sqlite", "file:"+path+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	legacyDB.SetMaxOpenConns(1)
	if _, err := legacyDB.Exec(legacySchema); err != nil {
		legacyDB.Close()
		t.Fatalf("legacy schema: %v", err)
	}
	if _, err := legacyDB.Exec(`INSERT INTO kv(k,v) VALUES(?,?)`, "legacy_key", "legacy_value"); err != nil {
		legacyDB.Close()
		t.Fatalf("insert kv: %v", err)
	}
	if _, err := legacyDB.Exec(`INSERT INTO grammar_topics(id,title,repository_path,points_json,content_markdown,repository_revision,sync_status,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?)`, "topic-1", "Test Topic", "/path", "[]", "", "", "pending", 1000, 1000); err != nil {
		legacyDB.Close()
		t.Fatalf("insert grammar_topics: %v", err)
	}
	if err := legacyDB.Close(); err != nil {
		t.Fatalf("close legacy: %v", err)
	}

	store, err := OpenStore(t.Context(), path)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	defer store.DB.Close()

	var v string
	err = store.DB.QueryRow(`SELECT v FROM kv WHERE k=?`, "legacy_key").Scan(&v)
	if err != nil {
		t.Fatalf("kv data missing: %v", err)
	}
	if v != "legacy_value" {
		t.Errorf("kv value = %q, want %q", v, "legacy_value")
	}

	var title string
	err = store.DB.QueryRow(`SELECT title FROM grammar_topics WHERE id=?`, "topic-1").Scan(&title)
	if err != nil {
		t.Fatalf("grammar_topics data missing: %v", err)
	}
	if title != "Test Topic" {
		t.Errorf("title = %q, want %q", title, "Test Topic")
	}

	var version int
	err = store.DB.QueryRow(`SELECT version_id FROM goose_db_version ORDER BY version_id DESC LIMIT 1`).Scan(&version)
	if err != nil {
		t.Fatalf("goose_db_version: %v", err)
	}
	if version != 1 {
		t.Errorf("goose version = %d, want 1", version)
	}
}

func TestStoreMigrationsReopen(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "engbot.db")

	store, err := OpenStore(t.Context(), path)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	if err := store.DB.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	reopened, err := OpenStore(t.Context(), path)
	if err != nil {
		t.Fatalf("reopen OpenStore: %v", err)
	}
	defer reopened.DB.Close()

	var version int
	err = reopened.DB.QueryRow(`SELECT version_id FROM goose_db_version ORDER BY version_id DESC LIMIT 1`).Scan(&version)
	if err != nil {
		t.Fatalf("goose_db_version: %v", err)
	}
	if version != 1 {
		t.Errorf("goose version = %d, want 1", version)
	}
}
