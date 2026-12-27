package backup

import (
	"errors"
	"fmt"

	"grafana-plugin-loader/pkg/database"
)

// CheckDatabaseConsistency returns an error if the database is somehow malformed
func CheckDatabaseConsistency(databaseLocation string) (err error) {
	db, err := database.Open(databaseLocation)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, db.Close()) }()

	rows, err := db.Query("PRAGMA quick_check")
	if err != nil {
		return fmt.Errorf("error executing query: %w", err)
	}
	defer func() { err = errors.Join(err, rows.Close()) }()

	for rows.Next() {
		var result string
		err = rows.Scan(&result)
		if err != nil {
			return fmt.Errorf("error reading row: %w", err)
		}
		if result != "ok" {
			return fmt.Errorf("did not get 'ok' result but: %v", result)
		}
	}
	if err = rows.Err(); err != nil {
		return fmt.Errorf("error iterating rows: %w", err)
	}

	return nil
}
