package database

import (
	"database/sql"
	"errors"
	"fmt"

	// register the SQL driver
	_ "modernc.org/sqlite"
)

// BusyTimeoutMs is how long a connection waits for a lock held by another process
// (e.g. a second loader writing or updating its summary at the same time) before failing with "database is locked"
const BusyTimeoutMs = 60000

// Open opens the SQLite database at the given location with a busy timeout set
func Open(databaseLocation string) (*sql.DB, error) {
	dsn := fmt.Sprintf("%s?_pragma=busy_timeout(%d)", databaseLocation, BusyTimeoutMs)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("error opening the database: %w", err)
	}
	return db, nil
}

// Rollback undoes the transaction. It does nothing if the transaction is already finished, e.g. after the commit.
func Rollback(tx *sql.Tx) error {
	if err := tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
		return fmt.Errorf("error rolling back: %w", err)
	}
	return nil
}
