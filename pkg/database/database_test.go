package database

import (
	"testing"
)

func TestOpenSetsBusyTimeout(t *testing.T) {
	db, err := Open(t.TempDir() + "/plugin.db")
	if err != nil {
		t.Fatalf("Received error: %s", err)
	}
	defer db.Close()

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
	defer db.Close()

	var file string
	err = db.QueryRow("SELECT file FROM pragma_database_list WHERE name = 'main'").Scan(&file)
	if err != nil {
		t.Fatalf("Received error: %s", err)
	}
	if file != databaseLocation {
		t.Errorf("Expected database file %s. Got: %s", databaseLocation, file)
	}
}
