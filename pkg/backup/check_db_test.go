package backup

import (
	"testing"

	"grafana-plugin-loader/pkg/testutils"
)

func TestCheckDatabaseConsistencyValid(t *testing.T) {
	databaseLocation := t.TempDir() + "/plugin.db"

	err := CheckDatabaseConsistency(databaseLocation)

	if err != nil {
		t.Errorf("Received error: %s", err)
	}
}

func TestCheckDatabaseConsistencyInvalid(t *testing.T) {
	databaseLocation := t.TempDir() + "/plugin.db"
	testutils.WriteFile(t, databaseLocation, "this is not a sqlite database", 0644)

	err := CheckDatabaseConsistency(databaseLocation)

	if err == nil {
		t.Errorf("Expected an error for a malformed database")
	}
}
