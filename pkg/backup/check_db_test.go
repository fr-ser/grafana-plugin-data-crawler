package backup

import (
	"os"
	"testing"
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
	_ = os.WriteFile(databaseLocation, []byte("this is not a sqlite database"), 0644)

	err := CheckDatabaseConsistency(databaseLocation)

	if err == nil {
		t.Errorf("Expected an error for a malformed database")
	}
}
