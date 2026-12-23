// Package testutils contains helpers that are only used by the tests
package testutils

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"grafana-plugin-loader/pkg/database"
)

// schemaPath is relative to the folder of the tested package, which is where go runs its tests
const schemaPath = "../../schema.sql"

// CreateDatabase creates a temporary database with the tables from schema.sql.
// It returns an open connection (closed after the test) and the location of the database.
func CreateDatabase(t *testing.T) (db *sql.DB, databaseLocation string) {
	t.Helper()

	schema, err := os.ReadFile(schemaPath)
	if err != nil {
		t.Fatalf("Error reading the schema: %s", err)
	}

	databaseLocation = filepath.Join(t.TempDir(), "plugin.db")
	db, err = database.Open(databaseLocation)
	if err != nil {
		t.Fatalf("Error opening the database: %s", err)
	}
	t.Cleanup(func() { db.Close() })

	if _, err = db.Exec(string(schema)); err != nil {
		t.Fatalf("Error creating the tables: %s", err)
	}
	return db, databaseLocation
}
