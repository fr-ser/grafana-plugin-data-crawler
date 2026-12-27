package summary

import (
	"database/sql"
	"fmt"
	"reflect"
	"testing"

	"grafana-plugin-loader/pkg/testutils"
)

const day = 86400

// readRows returns every row as text, e.g. "86400 1.0.0 10 <nil>"
func readRows(t *testing.T, db *sql.DB, query string) []string {
	t.Helper()
	rows, err := db.Query(query)
	if err != nil {
		t.Fatalf("Received error: %s", err)
	}
	defer func() { testutils.CheckError(t, rows.Close()) }()

	columns, err := rows.Columns()
	if err != nil {
		t.Fatalf("Received error: %s", err)
	}
	result := []string{}
	for rows.Next() {
		values := make([]any, len(columns))
		pointers := make([]any, len(columns))
		for i := range values {
			pointers[i] = &values[i]
		}
		if err = rows.Scan(pointers...); err != nil {
			t.Fatalf("Received error: %s", err)
		}
		line := fmt.Sprintln(values...)
		result = append(result, line[:len(line)-1])
	}
	if err = rows.Err(); err != nil {
		t.Fatalf("Received error: %s", err)
	}
	return result
}

func insert(t *testing.T, db *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := db.Exec(query, args...); err != nil {
		t.Fatalf("Received error: %s", err)
	}
}

func assertRows(t *testing.T, db *sql.DB, query string, expected []string) {
	t.Helper()
	if rows := readRows(t, db, query); !reflect.DeepEqual(rows, expected) {
		t.Errorf("Expected %q. Got: %q", expected, rows)
	}
}

func TestRefreshGrafana(t *testing.T) {
	db, databaseLocation := testutils.CreateDatabase(t)

	const night = 2 * 3600 // belongs to the day before
	const query = "INSERT INTO grafana (timestamp, version, downloads) VALUES (?, ?, ?)"
	insert(t, db, query, 11*day+night, "1.0.0", 100)
	insert(t, db, query, 12*day+night, "1.0.0", 110)
	insert(t, db, query, 12*day+night+60, "1.0.0", 111) // a second crawl on the same day
	insert(t, db, query, 12*day+night, "1.1.0", 5)      // a new version
	insert(t, db, query, 15*day+night, "1.0.0", 105)    // after missed crawls, and the total got lower
	insert(t, db, query, 15*day+night, "1.1.0", 25)

	const summaryQuery = "SELECT day / 86400, version, total, downloads, last_crawl FROM grafana_daily ORDER BY 1, 2"
	expected := []string{
		fmt.Sprintf("10 1.0.0 100 <nil> %d", 11*day+night),
		fmt.Sprintf("11 1.0.0 111 11 %d", 12*day+night+60),
		fmt.Sprintf("11 1.1.0 5 5 %d", 12*day+night),
		fmt.Sprintf("14 1.0.0 105 0 %d", 15*day+night),
		fmt.Sprintf("14 1.1.0 25 20 %d", 15*day+night),
	}
	for range 2 { // refreshing again must not duplicate anything
		if err := RefreshGrafana(databaseLocation); err != nil {
			t.Fatalf("Received error: %s", err)
		}
		assertRows(t, db, summaryQuery, expected)
	}
}

func TestRefreshGithubReleases(t *testing.T) {
	db, databaseLocation := testutils.CreateDatabase(t)

	const query = "INSERT INTO github_releases (timestamp, tag, asset_name, downloads) VALUES (?, ?, ?, ?)"
	insert(t, db, query, 11*day, "v1.0.0", "plugin.zip", 10)
	insert(t, db, query, 11*day, "v1.0.0", "plugin.zip.md5", 99)
	insert(t, db, query, 12*day, "v1.0.0", "plugin.zip", 13)
	insert(t, db, query, 12*day, "v1.0.0", "other.zip", 2)

	if err := RefreshGithubReleases(databaseLocation); err != nil {
		t.Fatalf("Received error: %s", err)
	}
	assertRows(t, db,
		"SELECT day / 86400, tag, asset_name, total, downloads, last_crawl FROM github_releases_daily ORDER BY 1, 3",
		[]string{
			fmt.Sprintf("10 v1.0.0 plugin.zip 10 <nil> %d", 11*day),
			fmt.Sprintf("11 v1.0.0 other.zip 2 2 %d", 12*day),
			fmt.Sprintf("11 v1.0.0 plugin.zip 13 3 %d", 12*day),
		},
	)
}

func TestRefreshWithoutData(t *testing.T) {
	db, databaseLocation := testutils.CreateDatabase(t)

	if err := RefreshGrafana(databaseLocation); err != nil {
		t.Errorf("Received error: %s", err)
	}
	if err := RefreshGithubReleases(databaseLocation); err != nil {
		t.Errorf("Received error: %s", err)
	}
	assertRows(t, db, "SELECT * FROM grafana_daily UNION ALL SELECT day, tag, total, downloads, last_crawl FROM github_releases_daily", []string{})
}
