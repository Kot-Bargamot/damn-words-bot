package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"engbot/internal/domain"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pressly/goose/v3"
)

func createV1DB(t *testing.T) *sql.DB {
	t.Helper()
	return createV1DBAtPath(t, filepath.Join(t.TempDir(), "engbot.db"))
}

// createV1DBAtPath creates a version-1 DB at the specified path.
func createV1DBAtPath(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	db.SetMaxOpenConns(1)

	sub, err := fs.Sub(migrationFS, "migrations")
	if err != nil {
		db.Close()
		t.Fatalf("migration fs: %v", err)
	}
	provider, err := goose.NewProvider(goose.DialectSQLite3, db, sub, goose.WithLogger(goose.NopLogger()))
	if err != nil {
		db.Close()
		t.Fatalf("goose provider: %v", err)
	}

	if _, err := provider.UpTo(context.Background(), 1); err != nil {
		db.Close()
		t.Fatalf("goose UpTo 1: %v", err)
	}

	var version int64
	if err := db.QueryRowContext(context.Background(), `SELECT version_id FROM goose_db_version ORDER BY version_id DESC LIMIT 1`).Scan(&version); err != nil {
		db.Close()
		t.Fatalf("goose_db_version: %v", err)
	}
	if version != 1 {
		db.Close()
		t.Fatalf("goose version = %d, want 1", version)
	}

	return db
}

func insertOldKeyData(t *testing.T, db *sql.DB) {
	t.Helper()

	// Insert lexical_items row with meaning_ru column
	const meaningRu = "тестовое значение"
	if _, err := db.Exec(`INSERT INTO lexical_items(canonical_form, form_key, meaning_ru, usage_note, example, example_origin, tags, ambiguous, status, created_at, updated_at) VALUES (?,?,?,?,?,?,?,?,?,?,?)`,
		"test word", "test_word", meaningRu, "usage note", "example sentence", "origin", "[]", 0, "active", 1000, 1000); err != nil {
		t.Fatalf("insert lexical_items: %v", err)
	}

	// Insert pending_grammar row with proposal_json using old keys
	// clarification_question_ru, conflicts with description_ru
	// Real shape: GProposal marshaled to JSON (no wrapper)
	oldProposalJSON := `{"points":[{"section":"section1","text":"point 1"}],` +
		`"conflicts":[{"existing_index":0,"new_text":"new text 1","description_ru":"description 1"},` +
		`{"existing_index":1,"new_text":"new text 2","description_ru":"description 2"}],` +
		`"insufficient":false,` +
		`"clarification_question_ru":"clarification question"}`

	if _, err := db.Exec(`INSERT INTO pending_grammar(topic_id, title, proposal_json, chat_id, message_id, source_url, created_at) VALUES (?,?,?,?,?,?,?)`,
		"topic-1", "Test Topic", oldProposalJSON, 123, 456, "https://example.com", 2000); err != nil {
		t.Fatalf("insert pending_grammar: %v", err)
	}

	// Insert sessions row with current_exercise_json using old keys
	// Real shape: Exercise marshaled to JSON with "gen" wrapper containing ExerciseGen
	oldExerciseJSON := `{"kind":"situation","item_id":1,"gen":{"situation_ru":"a","task_ru":"b","hint_ru":"c","model_answer_en":"d","target_form_en":"e"},"targets":[]}`
	if _, err := db.Exec(`INSERT INTO sessions(status, current_step, plan_json, current_exercise_json, started_at, finished_at) VALUES (?,?,?,?,?,?)`,
		"active", 1, "[]", oldExerciseJSON, 3000, nil); err != nil {
		t.Fatalf("insert sessions: %v", err)
	}
}

func TestMigration00002Up(t *testing.T) {
	db := createV1DB(t)
	defer db.Close()

	insertOldKeyData(t, db)

	sub, err := fs.Sub(migrationFS, "migrations")
	if err != nil {
		t.Fatalf("migration fs: %v", err)
	}
	provider, err := goose.NewProvider(goose.DialectSQLite3, db, sub, goose.WithLogger(goose.NopLogger()))
	if err != nil {
		t.Fatalf("goose provider: %v", err)
	}

	if _, err := provider.Up(context.Background()); err != nil {
		t.Fatalf("goose Up: %v", err)
	}

	// Verify version is now 2
	var version int64
	if err := db.QueryRowContext(context.Background(), `SELECT version_id FROM goose_db_version ORDER BY version_id DESC LIMIT 1`).Scan(&version); err != nil {
		t.Fatalf("goose_db_version: %v", err)
	}
	if version != 2 {
		t.Errorf("goose version = %d, want 2", version)
	}

	// Create a Store to use real read paths
	store := &Store{DB: db}

	// Verify lexical_items: translation column holds original meaning_ru value
	item, err := store.Item(1)
	if err != nil {
		t.Fatalf("store.Item: %v", err)
	}
	if item.Translation != "тестовое значение" {
		t.Errorf("lexical_items.translation = %q, want %q", item.Translation, "тестовое значение")
	}

	// Verify pending_grammar: read through TakePending (unmarshals into domain.GProposal)
	pending, err := store.TakePending(1)
	if err != nil {
		t.Fatalf("store.TakePending: %v", err)
	}
	if pending == nil {
		t.Fatal("pending_grammar row not found")
	}
	if pending.Proposal.Question != "clarification question" {
		t.Errorf("proposal.Question = %q, want %q", pending.Proposal.Question, "clarification question")
	}
	if len(pending.Proposal.Conflicts) != 2 {
		t.Errorf("proposal.Conflicts length = %d, want 2", len(pending.Proposal.Conflicts))
	}
	expectedDescriptions := []string{"description 1", "description 2"}
	for i, c := range pending.Proposal.Conflicts {
		if c.Description == "" {
			t.Errorf("proposal.Conflicts[%d].Description is empty", i)
		}
		if i < len(expectedDescriptions) && c.Description != expectedDescriptions[i] {
			t.Errorf("proposal.Conflicts[%d].Description = %q, want %q", i, c.Description, expectedDescriptions[i])
		}
	}

	// Verify sessions: read through ActiveSession
	session, err := store.ActiveSession()
	if err != nil {
		t.Fatalf("store.ActiveSession: %v", err)
	}
	if session == nil {
		t.Fatal("sessions row not found")
	}

	// Unmarshal into domain.Exercise to verify fields (real shape with "gen" wrapper)
	var exercise domain.Exercise
	if err := json.Unmarshal([]byte(session.Exercise), &exercise); err != nil {
		t.Fatalf("unmarshal exercise: %v", err)
	}

	if exercise.Gen.Situation != "a" {
		t.Errorf("exercise.Gen.Situation = %q, want %q", exercise.Gen.Situation, "a")
	}
	if exercise.Gen.Task != "b" {
		t.Errorf("exercise.Gen.Task = %q, want %q", exercise.Gen.Task, "b")
	}
	if exercise.Gen.Hint != "c" {
		t.Errorf("exercise.Gen.Hint = %q, want %q", exercise.Gen.Hint, "c")
	}
	if exercise.Gen.ModelAnswer != "d" {
		t.Errorf("exercise.Gen.ModelAnswer = %q, want %q", exercise.Gen.ModelAnswer, "d")
	}
	if exercise.Gen.TargetForm != "e" {
		t.Errorf("exercise.Gen.TargetForm = %q, want %q", exercise.Gen.TargetForm, "e")
	}

	// Verify no old keys remain in pending_grammar.proposal_json
	// Check exact old-key substrings followed by '":' to avoid false positives from LIKE wildcards
	oldPgKeys := []string{`"clarification_question_ru":`, `"description_ru":`}
	for _, key := range oldPgKeys {
		var cnt int
		err = db.QueryRow(`SELECT COUNT(*) FROM pending_grammar WHERE instr(proposal_json, ?) > 0`, key).Scan(&cnt)
		if err != nil {
			t.Fatalf("check old key %s in pending_grammar: %v", key, err)
		}
		if cnt != 0 {
			t.Errorf("pending_grammar.proposal_json still contains %d rows with old key %s", cnt, key)
		}
	}

	// Verify no old keys remain in sessions.current_exercise_json
	oldSessKeys := []string{`"situation_ru":`, `"task_ru":`, `"hint_ru":`, `"model_answer_en":`, `"target_form_en":`}
	for _, key := range oldSessKeys {
		var cnt int
		err = db.QueryRow(`SELECT COUNT(*) FROM sessions WHERE instr(current_exercise_json, ?) > 0`, key).Scan(&cnt)
		if err != nil {
			t.Fatalf("check old key %s in sessions: %v", key, err)
		}
		if cnt != 0 {
			t.Errorf("sessions.current_exercise_json still contains %d rows with old key %s", cnt, key)
		}
	}
}

func TestMigration00002Down(t *testing.T) {
	db := createV1DB(t)
	defer db.Close()

	insertOldKeyData(t, db)

	sub, err := fs.Sub(migrationFS, "migrations")
	if err != nil {
		t.Fatalf("migration fs: %v", err)
	}
	provider, err := goose.NewProvider(goose.DialectSQLite3, db, sub, goose.WithLogger(goose.NopLogger()))
	if err != nil {
		t.Fatalf("goose provider: %v", err)
	}

	// Apply migration up to version 2
	if _, err := provider.Up(context.Background()); err != nil {
		t.Fatalf("goose Up: %v", err)
	}

	// Verify version is 2
	var version int64
	if err := db.QueryRowContext(context.Background(), `SELECT version_id FROM goose_db_version ORDER BY version_id DESC LIMIT 1`).Scan(&version); err != nil {
		t.Fatalf("goose_db_version: %v", err)
	}
	if version != 2 {
		t.Errorf("goose version before Down = %d, want 2", version)
	}

	// Apply migration down to version 1
	if _, err := provider.Down(context.Background()); err != nil {
		t.Fatalf("goose Down: %v", err)
	}

	// Verify version is now 1
	if err := db.QueryRowContext(context.Background(), `SELECT version_id FROM goose_db_version ORDER BY version_id DESC LIMIT 1`).Scan(&version); err != nil {
		t.Fatalf("goose_db_version after Down: %v", err)
	}
	if version != 1 {
		t.Errorf("goose version after Down = %d, want 1", version)
	}

	// Verify lexical_items has meaning_ru column and no translation column
	// Check by querying the column directly
	var meaningRu string
	err = db.QueryRow(`SELECT meaning_ru FROM lexical_items WHERE id=1`).Scan(&meaningRu)
	if err != nil {
		t.Fatalf("meaning_ru column not found after Down: %v", err)
	}
	if meaningRu != "тестовое значение" {
		t.Errorf("meaning_ru = %q, want %q", meaningRu, "тестовое значение")
	}

	// Verify translation column does not exist using PRAGMA table_info
	var translationExists int
	err = db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('lexical_items') WHERE name='translation'`).Scan(&translationExists)
	if err != nil {
		t.Fatalf("pragma_table_info: %v", err)
	}
	if translationExists > 0 {
		t.Error("translation column should not exist after Down")
	}

	// Verify all eight old keys are back in the JSON columns
	// pending_grammar: clarification_question_ru, description_ru
	oldPgKeys := []string{`"clarification_question_ru":`, `"description_ru":`}
	for _, key := range oldPgKeys {
		var cnt int
		err = db.QueryRow(`SELECT COUNT(*) FROM pending_grammar WHERE instr(proposal_json, ?) > 0`, key).Scan(&cnt)
		if err != nil {
			t.Fatalf("check old key %s in pending_grammar after Down: %v", key, err)
		}
		if cnt == 0 {
			t.Errorf("pending_grammar.proposal_json missing old key %s after Down", key)
		}
	}

	// sessions: situation_ru, task_ru, hint_ru, model_answer_en, target_form_en
	oldSessKeys := []string{`"situation_ru":`, `"task_ru":`, `"hint_ru":`, `"model_answer_en":`, `"target_form_en":`}
	for _, key := range oldSessKeys {
		var cnt int
		err = db.QueryRow(`SELECT COUNT(*) FROM sessions WHERE instr(current_exercise_json, ?) > 0`, key).Scan(&cnt)
		if err != nil {
			t.Fatalf("check old key %s in sessions after Down: %v", key, err)
		}
		if cnt == 0 {
			t.Errorf("sessions.current_exercise_json missing old key %s after Down", key)
		}
	}

	// Verify new keys are gone
	newPgKeys := []string{`"clarification_question":`, `"description":`}
	for _, key := range newPgKeys {
		var cnt int
		err = db.QueryRow(`SELECT COUNT(*) FROM pending_grammar WHERE instr(proposal_json, ?) > 0`, key).Scan(&cnt)
		if err != nil {
			t.Fatalf("check new key %s in pending_grammar after Down: %v", key, err)
		}
		if cnt != 0 {
			t.Errorf("pending_grammar.proposal_json still contains new key %s after Down", key)
		}
	}

	newSessKeys := []string{`"situation":`, `"task":`, `"hint":`, `"model_answer":`, `"target_form":`}
	for _, key := range newSessKeys {
		var cnt int
		err = db.QueryRow(`SELECT COUNT(*) FROM sessions WHERE instr(current_exercise_json, ?) > 0`, key).Scan(&cnt)
		if err != nil {
			t.Fatalf("check new key %s in sessions after Down: %v", key, err)
		}
		if cnt != 0 {
			t.Errorf("sessions.current_exercise_json still contains new key %s after Down", key)
		}
	}

	// Verify plain text value task_ru is unchanged (still "b")
	var sessJSON string
	err = db.QueryRow(`SELECT current_exercise_json FROM sessions WHERE id=1`).Scan(&sessJSON)
	if err != nil {
		t.Fatalf("get sessJSON after Down: %v", err)
	}
	// The value for task_ru should still be "b"
	if !strings.Contains(sessJSON, `"task_ru":"b"`) {
		t.Errorf("task_ru plain text value changed after Down: %s", sessJSON)
	}
}

func TestOpenStoreMigration00002CreatesBackup(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "engbot.db")

	// Create a version-1 DB at the specified path
	db := createV1DBAtPath(t, path)
	// Insert test data so backup has it
	insertOldKeyData(t, db)
	if err := db.Close(); err != nil {
		t.Fatalf("close v1 DB: %v", err)
	}

	// Call OpenStore on it - this should apply migration 00002 and create a backup
	store, err := OpenStore(t.Context(), path)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	defer store.DB.Close()

	// Verify main DB is at version 2
	var version int64
	if err := store.DB.QueryRowContext(t.Context(), `SELECT version_id FROM goose_db_version ORDER BY version_id DESC LIMIT 1`).Scan(&version); err != nil {
		t.Fatalf("goose_db_version: %v", err)
	}
	if version != 2 {
		t.Errorf("main DB goose version = %d, want 2", version)
	}

	// Verify exactly one backup file exists matching the pattern
	backupsDir := filepath.Join(dir, "backups")
	entries, err := os.ReadDir(backupsDir)
	if err != nil {
		t.Fatalf("read backups dir: %v", err)
	}

	backupCount := 0
	var backupPath string
	for _, entry := range entries {
		if !entry.IsDir() && entry.Type().IsRegular() {
			name := entry.Name()
			if strings.HasPrefix(name, "engbot-pre-migration-v00001-") && strings.HasSuffix(name, ".db") {
				backupCount++
				backupPath = filepath.Join(backupsDir, name)
			}
		}
	}
	if backupCount != 1 {
		t.Errorf("expected exactly 1 backup file matching 'engbot-pre-migration-v00001-*.db', got %d", backupCount)
	}

	// Verify the backup opens, has goose version 1 and the meaning_ru column
	if backupPath != "" {
		backupDB, err := sql.Open("sqlite", "file:"+backupPath+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
		if err != nil {
			t.Fatalf("open backup DB: %v", err)
		}
		defer backupDB.Close()

		// Check goose version is 1
		var bVersion int64
		if err := backupDB.QueryRowContext(t.Context(), `SELECT version_id FROM goose_db_version ORDER BY version_id DESC LIMIT 1`).Scan(&bVersion); err != nil {
			t.Fatalf("backup goose_db_version: %v", err)
		}
		if bVersion != 1 {
			t.Errorf("backup goose version = %d, want 1", bVersion)
		}

		// Check meaning_ru column exists
		var bMeaningRu string
		if err := backupDB.QueryRowContext(t.Context(), `SELECT meaning_ru FROM lexical_items WHERE id=1`).Scan(&bMeaningRu); err != nil {
			t.Errorf("backup missing meaning_ru column: %v", err)
		}
		if bMeaningRu != "тестовое значение" {
			t.Errorf("backup meaning_ru = %q, want %q", bMeaningRu, "тестовое значение")
		}
	}
}

func TestOpenStoreLegacyPreGooseDB(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "engbot.db")

	// Create a version-1 DB using createV1DBAtPath (applies 00001 schema)
	db := createV1DBAtPath(t, path)
	// Insert some data
	if _, err := db.Exec(`INSERT INTO lexical_items(canonical_form, form_key, meaning_ru, usage_note, example, example_origin, tags, ambiguous, status, created_at, updated_at) VALUES (?,?,?,?,?,?,?,?,?,?,?)`,
		"test", "test", "тест", "", "", "origin", "[]", 0, "active", 1000, 1000); err != nil {
		db.Close()
		t.Fatalf("insert lexical_items: %v", err)
	}

	// Drop goose_db_version to simulate a pre-goose (legacy) DB
	_, _ = db.Exec(`DROP TABLE goose_db_version`)
	if err := db.Close(); err != nil {
		t.Fatalf("close legacy DB: %v", err)
	}

	// Call OpenStore - should migrate to latest version and create backup
	store, err := OpenStore(t.Context(), path)
	if err != nil {
		t.Fatalf("OpenStore on legacy DB: %v", err)
	}
	defer store.DB.Close()

	// Verify main DB is at latest version (2)
	var version int64
	if err := store.DB.QueryRowContext(t.Context(), `SELECT version_id FROM goose_db_version ORDER BY version_id DESC LIMIT 1`).Scan(&version); err != nil {
		t.Fatalf("goose_db_version: %v", err)
	}
	if version != 2 {
		t.Errorf("main DB goose version = %d, want 2", version)
	}

	// Verify backup was created (legacy DB gets version 0 backup)
	backupsDir := filepath.Join(dir, "backups")
	entries, err := os.ReadDir(backupsDir)
	if err != nil {
		t.Fatalf("read backups dir: %v", err)
	}

	backupCount := 0
	for _, entry := range entries {
		if !entry.IsDir() && entry.Type().IsRegular() {
			name := entry.Name()
			if strings.HasPrefix(name, "engbot-pre-migration-v00000-") && strings.HasSuffix(name, ".db") {
				backupCount++
			}
		}
	}
	if backupCount != 1 {
		t.Errorf("expected exactly 1 legacy backup file matching 'engbot-pre-migration-v00000-*.db', got %d", backupCount)
	}

	// Verify translation column exists and meaning_ru is gone
	var translation string
	if err := store.DB.QueryRowContext(t.Context(), `SELECT translation FROM lexical_items WHERE id=1`).Scan(&translation); err != nil {
		t.Errorf("translation column missing after migration: %v", err)
	}
	if translation != "тест" {
		t.Errorf("translation = %q, want %q", translation, "тест")
	}

	// Verify meaning_ru column does not exist using PRAGMA table_info
	var meaningRuExists int
	err = store.DB.QueryRowContext(t.Context(), `SELECT COUNT(*) FROM pragma_table_info('lexical_items') WHERE name='meaning_ru'`).Scan(&meaningRuExists)
	if err != nil {
		t.Fatalf("pragma_table_info: %v", err)
	}
	if meaningRuExists > 0 {
		t.Error("meaning_ru column should not exist after migration")
	}
}
