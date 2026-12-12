package store

import (
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// createLegacyDB creates a legacy DB (schema before goose, no goose_db_version table)
// with rows in kv and grammar_topics, as in TestStoreMigrationsLegacyDB.
func createLegacyDB(t *testing.T, path string) {
	t.Helper()
	legacySchema := `
CREATE TABLE IF NOT EXISTS kv (k TEXT PRIMARY KEY, v TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS grammar_topics (
  id TEXT PRIMARY KEY, title TEXT NOT NULL, repository_path TEXT NOT NULL,
  points_json TEXT NOT NULL DEFAULT '[]', content_markdown TEXT NOT NULL DEFAULT '',
  repository_revision TEXT NOT NULL DEFAULT '', sync_status TEXT NOT NULL DEFAULT 'pending',
  created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL);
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
}

func TestOpenStoreFreshDBNoBackup(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "engbot.db")

	// No file before open.
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("unexpected stat result: %v", err)
	}

	store, err := OpenStore(t.Context(), path)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	defer store.DB.Close()

	// Migrations applied.
	var version int
	if err := store.DB.QueryRow(`SELECT version_id FROM goose_db_version ORDER BY version_id DESC LIMIT 1`).Scan(&version); err != nil {
		t.Fatalf("goose_db_version: %v", err)
	}
	if version != 1 {
		t.Errorf("goose version = %d, want 1", version)
	}

	// No backups directory, no backup files.
	backupsDir := filepath.Join(dir, "backups")
	if _, err := os.Stat(backupsDir); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("backups dir should not exist for a fresh DB: %v", err)
	}
}

func TestOpenStoreLegacyDBCreatesBackup(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "engbot.db")

	createLegacyDB(t, path)

	store, err := OpenStore(t.Context(), path)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	defer store.DB.Close()

	// Exactly one backup file, matching the pattern.
	backupsDir := filepath.Join(dir, "backups")
	entries, err := os.ReadDir(backupsDir)
	if err != nil {
		t.Fatalf("read backups dir: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("expected 1 backup file, got %d: %v", len(entries), entries)
	}
	pattern := `^engbot-pre-migration-v00000-\d{8}T\d{6}Z\.db$`
	if matched, _ := regexp.MatchString(pattern, entries[0].Name()); !matched {
		t.Errorf("backup name %q does not match %q", entries[0].Name(), pattern)
	}

	if !strings.HasSuffix(entries[0].Name(), ".db") {
		t.Errorf("backup file %q does not end with .db", entries[0].Name())
	}
	err = filepath.WalkDir(backupsDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		name := d.Name()
		if strings.HasSuffix(name, ".tmp") || strings.HasSuffix(name, "-wal") || strings.HasSuffix(name, "-shm") {
			return fmt.Errorf("unexpected file in backups dir: %s", p)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("%v", err)
	}

	backupPath := filepath.Join(backupsDir, entries[0].Name())

	// Open the backup read-only.
	backupDB, err := sql.Open("sqlite", "file:"+backupPath+"?mode=ro&_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatalf("open backup: %v", err)
	}
	defer backupDB.Close()

	// integrity_check is ok.
	var integrity string
	if err := backupDB.QueryRow(`PRAGMA integrity_check`).Scan(&integrity); err != nil {
		t.Fatalf("integrity_check: %v", err)
	}
	if integrity != "ok" {
		t.Errorf("integrity_check = %q, want %q", integrity, "ok")
	}

	// Contains the original rows.
	var v string
	if err := backupDB.QueryRow(`SELECT v FROM kv WHERE k=?`, "legacy_key").Scan(&v); err != nil {
		t.Fatalf("kv data missing in backup: %v", err)
	}
	if v != "legacy_value" {
		t.Errorf("kv value = %q, want %q", v, "legacy_value")
	}
	var title string
	if err := backupDB.QueryRow(`SELECT title FROM grammar_topics WHERE id=?`, "topic-1").Scan(&title); err != nil {
		t.Fatalf("grammar_topics data missing in backup: %v", err)
	}
	if title != "Test Topic" {
		t.Errorf("title = %q, want %q", title, "Test Topic")
	}

	// The backup must not contain goose_db_version (a copy of the original legacy state).
	var backupGooseTable bool
	if err := backupDB.QueryRow("SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE type='table' AND name='goose_db_version')").Scan(&backupGooseTable); err != nil {
		t.Fatalf("check backup goose_db_version: %v", err)
	}
	if backupGooseTable {
		t.Errorf("backup should not contain goose_db_version table, but it does")
	}

	// Main DB was migrated.
	var gooseVersion int
	if err := store.DB.QueryRow(`SELECT version_id FROM goose_db_version ORDER BY version_id DESC LIMIT 1`).Scan(&gooseVersion); err != nil {
		t.Fatalf("goose_db_version: %v", err)
	}
	if gooseVersion != 1 {
		t.Errorf("goose version = %d, want 1", gooseVersion)
	}
}

func TestOpenStoreRemovesOldBackups(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "engbot.db")

	createLegacyDB(t, path)

	// Pre-create the backups directory with an old pre-migration backup and
	// an unrelated file.
	backupsDir := filepath.Join(dir, "backups")
	if err := os.MkdirAll(backupsDir, 0o700); err != nil {
		t.Fatalf("mkdir backups: %v", err)
	}
	oldBackup := filepath.Join(backupsDir, "engbot-pre-migration-v00000-20200101T000000Z.db")
	if err := os.WriteFile(oldBackup, []byte("old backup"), 0o600); err != nil {
		t.Fatalf("write old backup: %v", err)
	}
	unrelated := filepath.Join(backupsDir, "manual-backup.db")
	if err := os.WriteFile(unrelated, []byte("manual backup"), 0o600); err != nil {
		t.Fatalf("write unrelated backup: %v", err)
	}

	store, err := OpenStore(t.Context(), path)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	defer store.DB.Close()

	// The old pre-migration backup must be gone.
	if _, err := os.Stat(oldBackup); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("old pre-migration backup still exists: %v", err)
	}

	// The unrelated file must still be there.
	if _, err := os.Stat(unrelated); err != nil {
		t.Errorf("unrelated file missing: %v", err)
	}

	// Exactly one new engbot-pre-migration-*.db must exist.
	entries, err := os.ReadDir(backupsDir)
	if err != nil {
		t.Fatalf("read backups dir: %v", err)
	}
	var newBackups []string
	for _, entry := range entries {
		if !entry.Type().IsRegular() {
			continue
		}
		if strings.HasPrefix(entry.Name(), "engbot-pre-migration-") && strings.HasSuffix(entry.Name(), ".db") {
			newBackups = append(newBackups, entry.Name())
		}
	}
	if len(newBackups) != 1 {
		t.Fatalf("expected 1 new pre-migration backup, got %d: %v", len(newBackups), newBackups)
	}

	// The new backup must pass integrity_check.
	newBackupPath := filepath.Join(backupsDir, newBackups[0])
	backupDB, err := sql.Open("sqlite", "file:"+newBackupPath+"?mode=ro&_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatalf("open backup: %v", err)
	}
	defer backupDB.Close()
	var integrity string
	if err := backupDB.QueryRow(`PRAGMA integrity_check`).Scan(&integrity); err != nil {
		t.Fatalf("integrity_check: %v", err)
	}
	if integrity != "ok" {
		t.Errorf("integrity_check = %q, want %q", integrity, "ok")
	}
}

func TestOpenStoreRemovesStaleTmpFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "engbot.db")

	createLegacyDB(t, path)

	// Pre-create the backups directory with a stale ".tmp" (different timestamp)
	// and an unrelated ".tmp".
	backupsDir := filepath.Join(dir, "backups")
	if err := os.MkdirAll(backupsDir, 0o700); err != nil {
		t.Fatalf("mkdir backups: %v", err)
	}
	staleTmp := filepath.Join(backupsDir, "engbot-pre-migration-v00000-20200101T000000Z.db.tmp")
	if err := os.WriteFile(staleTmp, []byte("stale tmp"), 0o600); err != nil {
		t.Fatalf("write stale tmp: %v", err)
	}
	otherTmp := filepath.Join(backupsDir, "other.tmp")
	if err := os.WriteFile(otherTmp, []byte("other tmp"), 0o600); err != nil {
		t.Fatalf("write other tmp: %v", err)
	}

	store, err := OpenStore(t.Context(), path)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	defer store.DB.Close()

	// The stale ".tmp" must be gone.
	if _, err := os.Stat(staleTmp); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("stale .tmp file still exists: %v", err)
	}

	// The unrelated ".tmp" must still be there.
	if _, err := os.Stat(otherTmp); err != nil {
		t.Errorf("unrelated .tmp file missing: %v", err)
	}

	// Exactly one new engbot-pre-migration-*.db must exist.
	entries, err := os.ReadDir(backupsDir)
	if err != nil {
		t.Fatalf("read backups dir: %v", err)
	}
	var newBackups []string
	for _, entry := range entries {
		if !entry.Type().IsRegular() {
			continue
		}
		if strings.HasPrefix(entry.Name(), "engbot-pre-migration-") && strings.HasSuffix(entry.Name(), ".db") {
			newBackups = append(newBackups, entry.Name())
		}
	}
	if len(newBackups) != 1 {
		t.Fatalf("expected 1 new pre-migration backup, got %d: %v", len(newBackups), newBackups)
	}
}

func TestOpenStoreSkipsNonRegularFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "engbot.db")

	createLegacyDB(t, path)

	// Pre-create the backups directory with a subdirectory named like a backup
	// and, if possible, a symlink named like a backup.
	backupsDir := filepath.Join(dir, "backups")
	if err := os.MkdirAll(backupsDir, 0o700); err != nil {
		t.Fatalf("mkdir backups: %v", err)
	}
	subdir := filepath.Join(backupsDir, "engbot-pre-migration-x.db")
	if err := os.MkdirAll(subdir, 0o700); err != nil {
		t.Fatalf("mkdir subdir: %v", err)
	}

	symlinkPath := filepath.Join(backupsDir, "engbot-pre-migration-link.db")
	if err := os.Symlink(path, symlinkPath); err != nil {
		t.Logf("skip symlink test: cannot create symlink: %v", err)
	}

	store, err := OpenStore(t.Context(), path)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	defer store.DB.Close()

	// The subdirectory must not be removed.
	if _, err := os.Stat(subdir); err != nil {
		t.Errorf("subdirectory was removed: %v", err)
	}

	// The symlink must not be removed.
	if _, err := os.Lstat(symlinkPath); err != nil {
		t.Errorf("symlink was removed: %v", err)
	}

	// Exactly one new engbot-pre-migration-*.db must exist.
	entries, err := os.ReadDir(backupsDir)
	if err != nil {
		t.Fatalf("read backups dir: %v", err)
	}
	var newBackups []string
	for _, entry := range entries {
		if !entry.Type().IsRegular() {
			continue
		}
		if strings.HasPrefix(entry.Name(), "engbot-pre-migration-") && strings.HasSuffix(entry.Name(), ".db") {
			newBackups = append(newBackups, entry.Name())
		}
	}
	if len(newBackups) != 1 {
		t.Fatalf("expected 1 new pre-migration backup, got %d: %v", len(newBackups), newBackups)
	}
}

func TestVerifyBackupIntegrityWithSpecialChars(t *testing.T) {
	dir := t.TempDir()
	// Directory name contains a space and a '#'.
	specialDir := filepath.Join(dir, "my dir#with special chars")
	if err := os.MkdirAll(specialDir, 0o700); err != nil {
		t.Fatalf("mkdir special dir: %v", err)
	}
	copyPath := filepath.Join(specialDir, "engbot-pre-migration-v00000-20200101T000000Z.db")

	// Create a valid SQLite DB at copyPath.
	src, err := sql.Open("sqlite", "file:"+filepath.Join(dir, "src.db"))
	if err != nil {
		t.Fatalf("sql.Open src: %v", err)
	}
	defer src.Close()
	if _, err := src.Exec(`CREATE TABLE t (k TEXT PRIMARY KEY, v TEXT NOT NULL)`); err != nil {
		t.Fatalf("create table: %v", err)
	}
	if _, err := src.Exec(`INSERT INTO t(k,v) VALUES(?,?)`, "k1", "v1"); err != nil {
		t.Fatalf("insert: %v", err)
	}
	if _, err := src.Exec(`VACUUM INTO ?`, copyPath); err != nil {
		t.Fatalf("vacuum into: %v", err)
	}
	src.Close()

	if err := verifyBackupIntegrity(t.Context(), copyPath); err != nil {
		t.Fatalf("verifyBackupIntegrity: %v", err)
	}
}

func TestOpenStoreBackupFailure(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "engbot.db")

	createLegacyDB(t, path)

	// Make "backups" a regular file so os.MkdirAll(backupsDir) fails.
	backupsDir := filepath.Join(dir, "backups")
	if err := os.WriteFile(backupsDir, []byte("not a directory"), 0o600); err != nil {
		t.Fatalf("write backups file: %v", err)
	}

	store, err := OpenStore(t.Context(), path)
	if err == nil {
		t.Fatal("expected OpenStore to fail")
	}
	if store != nil {
		store.DB.Close()
	}
	errMsg := err.Error()
	if !strings.Contains(errMsg, backupsDir) {
		t.Errorf("error %q does not contain backups path %q", errMsg, backupsDir)
	}

	// Migrations were NOT applied: legacy DB unchanged (no goose_db_version table).
	legacyDB, err := sql.Open("sqlite", "file:"+path+"?mode=ro&_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatalf("open legacy db: %v", err)
	}
	defer legacyDB.Close()

	var gooseTableExists bool
	err = legacyDB.QueryRow("SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE type='table' AND name='goose_db_version')").Scan(&gooseTableExists)
	if err != nil {
		t.Fatalf("check goose_db_version: %v", err)
	}
	if gooseTableExists {
		t.Errorf("expected no goose_db_version table, but it exists")
	}

	// Original rows still present.
	var v string
	if err := legacyDB.QueryRow(`SELECT v FROM kv WHERE k=?`, "legacy_key").Scan(&v); err != nil {
		t.Fatalf("kv data missing: %v", err)
	}
	if v != "legacy_value" {
		t.Errorf("kv value = %q, want %q", v, "legacy_value")
	}

	// No .tmp file remains anywhere under the DB directory.
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(d.Name(), ".tmp") {
			return fmt.Errorf("stale tmp file remains: %s", p)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("%v", err)
	}
}

func TestOpenStoreBackupFailureKeepsOldBackup(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "engbot.db")

	createLegacyDB(t, path)

	// Pre-create the backups directory with an old pre-migration backup.
	backupsDir := filepath.Join(dir, "backups")
	if err := os.MkdirAll(backupsDir, 0o700); err != nil {
		t.Fatalf("mkdir backups: %v", err)
	}
	oldBackup := filepath.Join(backupsDir, "engbot-pre-migration-v00000-20200101T000000Z.db")
	if err := os.WriteFile(oldBackup, []byte("old backup"), 0o600); err != nil {
		t.Fatalf("write old backup: %v", err)
	}

	// Make VACUUM INTO fail by making the backups directory non-writable.
	if err := os.Chmod(backupsDir, 0o500); err != nil {
		t.Fatalf("chmod backups dir: %v", err)
	}
	defer os.Chmod(backupsDir, 0o700) // restore for cleanup on some systems

	store, err := OpenStore(t.Context(), path)
	if err == nil {
		t.Fatal("expected OpenStore to fail")
	}
	if store != nil {
		store.DB.Close()
	}

	// The old backup must NOT be deleted.
	if _, err := os.Stat(oldBackup); err != nil {
		t.Errorf("old pre-migration backup was deleted: %v", err)
	}

	// Migrations were NOT applied: legacy DB unchanged.
	legacyDB, err := sql.Open("sqlite", "file:"+path+"?mode=ro&_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatalf("open legacy db: %v", err)
	}
	defer legacyDB.Close()

	var gooseTableExists bool
	err = legacyDB.QueryRow("SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE type='table' AND name='goose_db_version')").Scan(&gooseTableExists)
	if err != nil {
		t.Fatalf("check goose_db_version: %v", err)
	}
	if gooseTableExists {
		t.Errorf("expected no goose_db_version table, but it exists")
	}
}

func TestOpenStoreReopenNoNewBackup(t *testing.T) {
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
	if err := reopened.DB.QueryRow(`SELECT version_id FROM goose_db_version ORDER BY version_id DESC LIMIT 1`).Scan(&version); err != nil {
		t.Fatalf("goose_db_version: %v", err)
	}
	if version != 1 {
		t.Errorf("goose version = %d, want 1", version)
	}

	// No new backup file on reopen of an up-to-date DB.
	backupsDir := filepath.Join(dir, "backups")
	entries, err := os.ReadDir(backupsDir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		// No backups directory at all: correct.
	case err != nil:
		t.Fatalf("read backups dir: %v", err)
	case len(entries) != 0:
		t.Errorf("expected no backup files on reopen, got %d", len(entries))
	}
}
