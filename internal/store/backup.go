package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// createPreMigrationBackup makes a consistent pre-migration copy of the DB using
// VACUUM INTO. It is called only when migrations are pending and the DB file
// already existed with content. Each call creates a new backup, then removes
// older pre-migration backups so only the latest one is kept; there is no
// rotation of other files.
func createPreMigrationBackup(ctx context.Context, db *sql.DB, path string, version int64) error {
	dir := filepath.Dir(path)
	backupsDir := filepath.Join(dir, "backups")

	// Same permission bits as the DB's parent directory.
	dirInfo, err := os.Stat(dir)
	if err != nil {
		return fmt.Errorf("stat db parent directory %s: %w", dir, err)
	}
	dirPerm := dirInfo.Mode().Perm()
	if err := os.MkdirAll(backupsDir, dirPerm); err != nil {
		return fmt.Errorf("create backups directory %s: %w", backupsDir, err)
	}

	// Best-effort cleanup of stale temporary files from interrupted backups.
	// A killed process can leave a ".tmp" with a different timestamp.
	removeStaleTmpFiles(backupsDir)

	finalName := fmt.Sprintf("engbot-pre-migration-v%05d-%s.db",
		version, time.Now().UTC().Format("20060102T150405Z"))
	finalPath := filepath.Join(backupsDir, finalName)
	tmpPath := finalPath + ".tmp"

	// Never overwrite an existing backup.
	if _, err := os.Stat(finalPath); err == nil {
		return fmt.Errorf("backup %s already exists", finalPath)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("stat backup %s: %w", finalPath, err)
	}

	// Remove a stale temporary file for the current name left by a previous
	// failed attempt.
	if err := removeTmp(tmpPath); err != nil {
		return err
	}

	// VACUUM INTO runs outside a transaction and requires a non-existing target.
	// The driver supports the target path as a bound parameter.
	if _, err := db.ExecContext(ctx, `VACUUM INTO ?`, tmpPath); err != nil {
		return errors.Join(fmt.Errorf("vacuum into backup %s: %w", tmpPath, err), removeTmp(tmpPath))
	}

	// Verify the copy with a separate read-only connection.
	if err := verifyBackupIntegrity(ctx, tmpPath); err != nil {
		return errors.Join(fmt.Errorf("verify backup %s: %w", tmpPath, err), removeTmp(tmpPath))
	}

	// Match the main DB file's permission bits.
	dbInfo, err := os.Stat(path)
	if err != nil {
		return errors.Join(fmt.Errorf("stat db file %s: %w", path, err), removeTmp(tmpPath))
	}
	if err := os.Chmod(tmpPath, dbInfo.Mode().Perm()); err != nil {
		return errors.Join(fmt.Errorf("set backup file mode %s: %w", tmpPath, err), removeTmp(tmpPath))
	}

	// Re-check before renaming: never overwrite.
	if _, err := os.Stat(finalPath); err == nil {
		return errors.Join(fmt.Errorf("backup %s already exists", finalPath), removeTmp(tmpPath))
	} else if !errors.Is(err, fs.ErrNotExist) {
		return errors.Join(fmt.Errorf("stat backup %s: %w", finalPath, err), removeTmp(tmpPath))
	}

	if err := os.Rename(tmpPath, finalPath); err != nil {
		return errors.Join(fmt.Errorf("rename backup %s to %s: %w", tmpPath, finalPath, err), removeTmp(tmpPath))
	}

	// Remove older pre-migration backups, keeping only the latest one.
	// This runs only after the new backup is fully in place; if the backup
	// failed at any earlier step, nothing is deleted. Deletion is best-effort:
	// a failure to remove an old backup must not fail OpenStore or block the
	// migration, so the error is logged and not returned.
	removeOldPreMigrationBackups(backupsDir, finalName)
	return nil
}

// removeTmp removes a temporary backup file, ignoring fs.ErrNotExist.
func removeTmp(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// removeStaleTmpFiles removes regular files in the backups directory whose
// names match "engbot-pre-migration-*.db.tmp", left over by interrupted backups.
//
// Cleanup is best-effort: failures are logged as warnings but not returned,
// because a stale temporary file with another name does not prevent a new
// backup and must not block OpenStore.
func removeStaleTmpFiles(backupsDir string) {
	entries, err := os.ReadDir(backupsDir)
	if err != nil {
		log.Printf("backup cleanup: read backups directory %s: %v", backupsDir, err)
		return
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasPrefix(name, "engbot-pre-migration-") || !strings.HasSuffix(name, ".db.tmp") {
			continue
		}
		path := filepath.Join(backupsDir, name)
		if err := os.Remove(path); err != nil {
			log.Printf("backup cleanup: remove stale temporary file %s: %v", path, err)
		}
	}
}

// removeOldPreMigrationBackups deletes older pre-migration backups from the
// backups directory, keeping keepName. It matches only regular files whose
// names start with "engbot-pre-migration-" and end with ".db". Other files,
// directories, symlinks, and ".tmp" files are never deleted.
//
// Deletion is best-effort: failures are logged as warnings but not returned,
// because a failure to remove an old backup must not fail OpenStore or block
// the migration once the new backup is already in place.
func removeOldPreMigrationBackups(backupsDir, keepName string) {
	entries, err := os.ReadDir(backupsDir)
	if err != nil {
		log.Printf("backup cleanup: read backups directory %s: %v", backupsDir, err)
		return
	}
	for _, entry := range entries {
		if !entry.Type().IsRegular() {
			continue
		}
		name := entry.Name()
		if name == keepName {
			continue
		}
		if !strings.HasPrefix(name, "engbot-pre-migration-") || !strings.HasSuffix(name, ".db") {
			continue
		}
		if err := os.Remove(filepath.Join(backupsDir, name)); err != nil {
			log.Printf("backup cleanup: remove old backup %s: %v", filepath.Join(backupsDir, name), err)
			continue
		}
	}
}

// verifyBackupIntegrity opens the copy read-only and requires PRAGMA integrity_check
// to return the single result "ok".
func verifyBackupIntegrity(ctx context.Context, path string) (retErr error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("absolute path of backup %s: %w", path, err)
	}
	u := url.URL{
		Scheme:   "file",
		Path:     absPath,
		RawQuery: "mode=ro&_pragma=busy_timeout(5000)",
	}
	testDB, err := sql.Open("sqlite", u.String())
	if err != nil {
		return err
	}
	defer func() {
		if cerr := testDB.Close(); cerr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("close backup integrity check connection: %w", cerr))
		}
	}()

	var result string
	if err := testDB.QueryRowContext(ctx, `PRAGMA integrity_check`).Scan(&result); err != nil {
		return err
	}
	if result != "ok" {
		return fmt.Errorf("integrity_check = %q, want %q", result, "ok")
	}
	return nil
}

// dbContentInfo reports whether the DB already contains any table other than the
// sqlite_ internal tables, and whether the goose version table exists. The query is
// read-only and have does not run migrations on the database.
func dbContentInfo(ctx context.Context, db *sql.DB) (hasContent bool, gooseTable bool, retErr error) {
	rows, err := db.QueryContext(ctx, `SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%'`)
	if err != nil {
		return false, false, err
	}
	defer func() {
		if cerr := rows.Close(); cerr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("close db content info rows: %w", cerr))
		}
	}()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return false, false, err
		}
		hasContent = true
		if name == "goose_db_version" {
			gooseTable = true
		}
	}
	return hasContent, gooseTable, rows.Err()
}
