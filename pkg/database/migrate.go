package database

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strconv"
	"strings"
)

//go:embed migrations/*.sql
var embeddedMigrations embed.FS

// Migrate updates the database to the latest version and creates it if it does not exist.
//
// The migrations are the numbered files in the migrations folder. The number of the last applied one is
// stored in the database (PRAGMA user_version). All pending migrations run in one transaction, so a failure
// leaves the database unchanged. Before existing data is migrated, a copy of the database is saved next to it
// as "<database>.backup-v<old version>".
//
// It is safe to call this from several processes at the same time.
func Migrate(databaseLocation string) (oldVersion int, newVersion int, err error) {
	migrations, err := fs.Sub(embeddedMigrations, "migrations")
	if err != nil {
		return 0, 0, fmt.Errorf("error reading the migrations: %w", err)
	}
	return migrate(databaseLocation, migrations)
}

func migrate(databaseLocation string, files fs.FS) (oldVersion int, newVersion int, err error) {
	migrations, err := readMigrations(files)
	if err != nil {
		return 0, 0, err
	}
	latestVersion := len(migrations)

	db, err := Open(databaseLocation)
	if err != nil {
		return 0, 0, err
	}
	defer func() { err = errors.Join(err, db.Close()) }()

	// a transaction belongs to one connection, so all of its statements need to use the same one
	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		return 0, 0, fmt.Errorf("error connecting to the database: %w", err)
	}
	defer func() { err = errors.Join(err, conn.Close()) }()

	// check without a lock first, as there is usually nothing to do
	oldVersion, err = readVersion(ctx, conn)
	if err != nil {
		return 0, 0, err
	}
	if oldVersion == latestVersion {
		return oldVersion, oldVersion, nil
	}

	// IMMEDIATE takes the write lock right away, so that only one process migrates
	if _, err = conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return 0, 0, fmt.Errorf("error locking the database: %w", err)
	}
	defer func() {
		if err != nil {
			_, rollbackErr := conn.ExecContext(ctx, "ROLLBACK")
			err = errors.Join(err, rollbackErr)
		}
	}()

	// another process could have migrated the database while this one waited for the lock
	oldVersion, err = readVersion(ctx, conn)
	if err != nil {
		return 0, 0, err
	}
	if oldVersion > latestVersion {
		return oldVersion, oldVersion, fmt.Errorf(
			"the database has version %d but this program only knows version %d: deploy the latest version",
			oldVersion, latestVersion,
		)
	}

	if oldVersion < latestVersion {
		if err = backupBeforeMigration(ctx, db, databaseLocation, oldVersion); err != nil {
			return oldVersion, oldVersion, err
		}
	}
	for i := oldVersion; i < latestVersion; i++ {
		if _, err = conn.ExecContext(ctx, migrations[i].content); err != nil {
			return oldVersion, oldVersion, fmt.Errorf("error in the migration %s: %w", migrations[i].name, err)
		}
	}

	// PRAGMA does not support parameters
	if _, err = conn.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", latestVersion)); err != nil {
		return oldVersion, oldVersion, fmt.Errorf("error storing the database version: %w", err)
	}
	if _, err = conn.ExecContext(ctx, "COMMIT"); err != nil {
		return oldVersion, oldVersion, fmt.Errorf("error committing the migrations: %w", err)
	}
	return oldVersion, latestVersion, nil
}

type migration struct {
	name    string
	content string
}

// readMigrations returns the migrations in order: the migration to version 1 has the index 0
func readMigrations(files fs.FS) ([]migration, error) {
	names, err := fs.Glob(files, "*.sql") // sorted by name
	if err != nil {
		return nil, fmt.Errorf("error listing the migrations: %w", err)
	}

	migrations := []migration{}
	for i, name := range names {
		prefix, _, _ := strings.Cut(name, "_")
		number, err := strconv.Atoi(prefix)
		if err != nil || number != i+1 {
			return nil, fmt.Errorf("expected the migration %q to have the number %04d", name, i+1)
		}
		content, err := fs.ReadFile(files, name)
		if err != nil {
			return nil, fmt.Errorf("error reading the migration %q: %w", name, err)
		}
		migrations = append(migrations, migration{name: name, content: string(content)})
	}
	return migrations, nil
}

func readVersion(ctx context.Context, conn *sql.Conn) (version int, err error) {
	if err = conn.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return 0, fmt.Errorf("error reading the database version: %w", err)
	}
	return version, nil
}

// backupBeforeMigration copies the database unless it is empty.
// It has to be called while the write lock is held but before anything is written. The copy is made by
// another connection, as VACUUM is not possible inside of a transaction.
func backupBeforeMigration(ctx context.Context, db *sql.DB, databaseLocation string, version int) error {
	var tables int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master").Scan(&tables); err != nil {
		return fmt.Errorf("error listing the tables: %w", err)
	}
	if tables == 0 {
		return nil
	}

	backupLocation, err := unusedBackupLocation(fmt.Sprintf("%s.backup-v%d", databaseLocation, version))
	if err != nil {
		return err
	}
	if _, err := db.ExecContext(ctx, "VACUUM INTO ?", backupLocation); err != nil {
		return fmt.Errorf("error creating the backup %s: %w", backupLocation, err)
	}
	return nil
}

// unusedBackupLocation adds a number if there is a backup already, e.g. from a migration that failed
func unusedBackupLocation(location string) (string, error) {
	candidate := location
	for i := 2; ; i++ {
		_, err := os.Stat(candidate)
		if os.IsNotExist(err) {
			return candidate, nil
		}
		if err != nil {
			return "", fmt.Errorf("error checking for the backup %s: %w", candidate, err)
		}
		candidate = fmt.Sprintf("%s-%d", location, i)
	}
}
