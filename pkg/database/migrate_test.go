package database

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
)

func openTestDatabase(t *testing.T, databaseLocation string) *sql.DB {
	t.Helper()
	db, err := Open(databaseLocation)
	if err != nil {
		t.Fatalf("Received error: %s", err)
	}
	t.Cleanup(func() { closeDatabase(t, db) })
	return db
}

func closeDatabase(t *testing.T, db *sql.DB) {
	t.Helper()
	if err := db.Close(); err != nil {
		t.Errorf("Error closing the database: %s", err)
	}
}

func execute(t *testing.T, databaseLocation string, query string) {
	t.Helper()
	if _, err := openTestDatabase(t, databaseLocation).Exec(query); err != nil {
		t.Fatalf("Received error: %s", err)
	}
}

func assertInt(t *testing.T, databaseLocation string, query string, expected int) {
	t.Helper()
	var value int
	if err := openTestDatabase(t, databaseLocation).QueryRow(query).Scan(&value); err != nil {
		t.Fatalf("Received error for %q: %s", query, err)
	}
	if value != expected {
		t.Errorf("Expected %d for %q. Got: %d", expected, query, value)
	}
}

func assertBackups(t *testing.T, databaseLocation string, expected ...string) {
	t.Helper()
	backups, err := filepath.Glob(databaseLocation + ".backup*")
	if err != nil {
		t.Fatalf("Received error: %s", err)
	}
	for i := range backups {
		backups[i] = strings.TrimPrefix(backups[i], databaseLocation)
	}
	if strings.Join(backups, " ") != strings.Join(expected, " ") {
		t.Errorf("Expected the backups %v. Got: %v", expected, backups)
	}
}

func migrationFiles(contents map[string]string) fstest.MapFS {
	files := fstest.MapFS{}
	for name, content := range contents {
		files[name] = &fstest.MapFile{Data: []byte(content)}
	}
	return files
}

func TestMigrateCreatesNewDatabase(t *testing.T) {
	databaseLocation := t.TempDir() + "/plugin.db"

	oldVersion, newVersion, err := Migrate(databaseLocation)
	if err != nil {
		t.Fatalf("Received error: %s", err)
	}
	if oldVersion != 0 || newVersion < 2 {
		t.Errorf("Expected a migration from 0 to the latest version. Got: %d to %d", oldVersion, newVersion)
	}
	assertInt(t, databaseLocation, "PRAGMA user_version", newVersion)
	assertInt(t, databaseLocation, "SELECT count(*) FROM grafana_daily", 0)
	assertBackups(t, databaseLocation)

	// a second run has nothing to do
	oldVersion, secondVersion, err := Migrate(databaseLocation)
	if err != nil {
		t.Fatalf("Received error: %s", err)
	}
	if oldVersion != newVersion || secondVersion != newVersion {
		t.Errorf("Expected no migration from version %d. Got: %d to %d", newVersion, oldVersion, secondVersion)
	}
	assertBackups(t, databaseLocation)
}

func TestMigrateKeepsDataFromBeforeMigrations(t *testing.T) {
	databaseLocation := t.TempDir() + "/plugin.db"
	// the tables as they were created before there were migrations
	execute(t, databaseLocation, `
		CREATE TABLE grafana (timestamp INTEGER, version TEXT, downloads INTEGER);
		CREATE TABLE github_traffic_views (timestamp INTEGER PRIMARY KEY, count INTEGER, uniques INTEGER);
		CREATE TABLE github_releases (timestamp INTEGER, tag TEXT, asset_name TEXT, downloads INTEGER);
		INSERT INTO grafana VALUES (123, '1.0.0', 42);`)

	if _, _, err := Migrate(databaseLocation); err != nil {
		t.Fatalf("Received error: %s", err)
	}

	assertInt(t, databaseLocation, "SELECT downloads FROM grafana", 42)
	assertInt(t, databaseLocation, "SELECT count(*) FROM grafana_daily", 0)
	assertBackups(t, databaseLocation, ".backup-v0")
	assertInt(t, databaseLocation+".backup-v0", "SELECT downloads FROM grafana", 42)
	assertInt(t, databaseLocation+".backup-v0", "SELECT count(*) FROM sqlite_master WHERE name = 'grafana_daily'", 0)
}

func TestMigrateOnlyRunsPendingMigrations(t *testing.T) {
	databaseLocation := t.TempDir() + "/plugin.db"
	files := map[string]string{"0001_a.sql": "CREATE TABLE a (value INTEGER); INSERT INTO a VALUES (1);"}
	if _, _, err := migrate(databaseLocation, migrationFiles(files)); err != nil {
		t.Fatalf("Received error: %s", err)
	}

	files["0002_b.sql"] = "INSERT INTO a VALUES (2);"
	oldVersion, newVersion, err := migrate(databaseLocation, migrationFiles(files))
	if err != nil {
		t.Fatalf("Received error: %s", err)
	}
	if oldVersion != 1 || newVersion != 2 {
		t.Errorf("Expected a migration from 1 to 2. Got: %d to %d", oldVersion, newVersion)
	}
	assertInt(t, databaseLocation, "SELECT sum(value) FROM a", 3)
	assertBackups(t, databaseLocation, ".backup-v1")
}

func TestMigrateFailureLeavesDatabaseUnchanged(t *testing.T) {
	databaseLocation := t.TempDir() + "/plugin.db"
	execute(t, databaseLocation, "CREATE TABLE a (value INTEGER); INSERT INTO a VALUES (1);")
	files := migrationFiles(map[string]string{
		"0001_works.sql": "INSERT INTO a VALUES (2);",
		"0002_fails.sql": "INSERT INTO a VALUES (3); INSERT INTO missing VALUES (1);",
	})

	for range 2 { // the second attempt must not fail because of the existing backup
		_, _, err := migrate(databaseLocation, files)
		if err == nil || !strings.Contains(err.Error(), "0002_fails.sql") {
			t.Errorf("Expected an error that names the failed migration. Got: %v", err)
		}
	}

	assertInt(t, databaseLocation, "PRAGMA user_version", 0)
	assertInt(t, databaseLocation, "SELECT sum(value) FROM a", 1)
	assertBackups(t, databaseLocation, ".backup-v0", ".backup-v0-2")
}

func TestMigrateRefusesNewerDatabase(t *testing.T) {
	databaseLocation := t.TempDir() + "/plugin.db"
	execute(t, databaseLocation, "PRAGMA user_version = 999")

	if _, _, err := Migrate(databaseLocation); err == nil {
		t.Errorf("Expected an error for a database from a newer program")
	}
	assertInt(t, databaseLocation, "PRAGMA user_version", 999)
}

func TestMigrateConcurrently(t *testing.T) {
	databaseLocation := t.TempDir() + "/plugin.db"
	execute(t, databaseLocation, "CREATE TABLE a (value INTEGER);")
	files := migrationFiles(map[string]string{"0001_a.sql": "INSERT INTO a VALUES (1);"})

	// both loaders start at the same time
	var wg sync.WaitGroup
	for range 5 {
		wg.Go(func() {
			if _, _, err := migrate(databaseLocation, files); err != nil {
				t.Errorf("Received error: %s", err)
			}
		})
	}
	wg.Wait()

	assertInt(t, databaseLocation, "SELECT count(*) FROM a", 1)
	assertBackups(t, databaseLocation, ".backup-v0")
}

func TestReadMigrationsChecksNumbers(t *testing.T) {
	for _, names := range [][]string{
		{"0002_starts_too_late.sql"},
		{"0001_a.sql", "0003_gap.sql"},
		{"0001_a.sql", "0001_duplicate.sql"},
		{"no_number.sql"},
	} {
		files := map[string]string{}
		for _, name := range names {
			files[name] = "SELECT 1"
		}
		if _, err := readMigrations(migrationFiles(files)); err == nil {
			t.Errorf("Expected an error for the migrations %v", names)
		}
	}
}

func TestMigrateDoesNotCreateBackupOfUnreadableFile(t *testing.T) {
	databaseLocation := t.TempDir() + "/plugin.db"
	if err := os.WriteFile(databaseLocation, []byte(strings.Repeat("not a database", 100)), 0600); err != nil {
		t.Fatalf("Received error: %s", err)
	}
	if _, _, err := Migrate(databaseLocation); err == nil {
		t.Errorf("Expected an error for a file that is not a database")
	}
	assertBackups(t, databaseLocation)
}
