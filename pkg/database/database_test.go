package database

import (
	"database/sql"
	"testing"
	"time"
)

func TestOpenSetsBusyTimeout(t *testing.T) {
	db, err := Open(t.TempDir() + "/plugin.db")
	if err != nil {
		t.Fatalf("Received error: %s", err)
	}
	defer func() { _ = db.Close() }()

	var timeout int
	err = db.QueryRow("PRAGMA busy_timeout").Scan(&timeout)
	if err != nil {
		t.Fatalf("Received error: %s", err)
	}
	if timeout != BusyTimeoutMs {
		t.Errorf("Expected busy_timeout of %d. Got: %d", BusyTimeoutMs, timeout)
	}
}

func TestOpenUsesGivenLocation(t *testing.T) {
	databaseLocation := t.TempDir() + "/plugin.db"
	db, err := Open(databaseLocation)
	if err != nil {
		t.Fatalf("Received error: %s", err)
	}
	defer func() { _ = db.Close() }()

	var file string
	err = db.QueryRow("SELECT file FROM pragma_database_list WHERE name = 'main'").Scan(&file)
	if err != nil {
		t.Fatalf("Received error: %s", err)
	}
	if file != databaseLocation {
		t.Errorf("Expected database file %s. Got: %s", databaseLocation, file)
	}
}

func TestOpenWaitsForLockFromOtherConnection(t *testing.T) {
	databaseLocation := t.TempDir() + "/plugin.db"

	// a plain connection without busy timeout, standing in for another process
	lockingDB, err := sql.Open("sqlite", databaseLocation)
	if err != nil {
		t.Fatalf("Received error: %s", err)
	}
	defer func() { _ = lockingDB.Close() }()
	_, err = lockingDB.Exec("CREATE TABLE test (value INTEGER)")
	if err != nil {
		t.Fatalf("Received error: %s", err)
	}

	tx, err := lockingDB.Begin()
	if err != nil {
		t.Fatalf("Received error: %s", err)
	}
	_, err = tx.Exec("INSERT INTO test (value) VALUES (1)")
	if err != nil {
		t.Fatalf("Received error: %s", err)
	}
	go func() {
		time.Sleep(300 * time.Millisecond)
		_ = tx.Commit()
	}()

	db, err := Open(databaseLocation)
	if err != nil {
		t.Fatalf("Received error: %s", err)
	}
	defer func() { _ = db.Close() }()

	// without a busy timeout this fails immediately with "database is locked"
	_, err = db.Exec("INSERT INTO test (value) VALUES (2)")
	if err != nil {
		t.Errorf("Expected the write to wait for the lock. Received error: %s", err)
	}
}
