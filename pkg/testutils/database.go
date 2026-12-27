// Package testutils contains helpers that are only used by the tests
package testutils

import (
	"database/sql"
	"path/filepath"
	"testing"

	"grafana-plugin-loader/pkg/database"
)

// CreateDatabase creates a temporary database with the tables from the migrations.
// It returns an open connection (closed after the test) and the location of the database.
func CreateDatabase(t *testing.T) (db *sql.DB, databaseLocation string) {
	t.Helper()

	databaseLocation = filepath.Join(t.TempDir(), "plugin.db")
	if _, _, err := database.Migrate(databaseLocation); err != nil {
		t.Fatalf("Error creating the tables: %s", err)
	}

	db, err := database.Open(databaseLocation)
	if err != nil {
		t.Fatalf("Error opening the database: %s", err)
	}
	t.Cleanup(func() { CheckError(t, db.Close()) })
	return db, databaseLocation
}
