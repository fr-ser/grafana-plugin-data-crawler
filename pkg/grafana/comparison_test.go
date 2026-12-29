package grafana

import (
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"grafana-plugin-loader/pkg/testutils"
)

// serveComparison answers the requests for the compared plugins with the given active installs
func serveComparison(t *testing.T, sqlite, clickhouse, mqtt string) {
	installs := map[string]string{
		"/api/plugins/frser-sqlite-datasource":       sqlite,
		"/api/plugins/grafana-clickhouse-datasource": clickhouse,
		"/api/plugins/grafana-mqtt-datasource":       mqtt,
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		value, found := installs[r.URL.Path]
		if !found || value == "" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		testutils.Write(t, w, fmt.Sprintf(`{"slug": "other", "activeInstances": %s}`, value))
	}))
	t.Cleanup(server.Close)
	useTestServer(t, server.URL)
}

// insertDailyInstalls stores the installs of the SQLite plugin for the days before installsNow, the latest one first
func insertDailyInstalls(t *testing.T, db *sql.DB, days ...int64) {
	for i, installs := range days {
		// half of them for each of two versions
		_, err := db.Exec(
			"INSERT INTO grafana_installs_daily VALUES (strftime('%s', ?1), '13-4', ?2 / 2), (strftime('%s', ?1), '12', ?2 / 2)",
			installsNow.AddDate(0, 0, -i-1).Format("2006-01-02"), installs,
		)
		if err != nil {
			t.Fatalf("Received error: %s", err)
		}
	}
}

func readComparison(t *testing.T, db *sql.DB) []string {
	rows, err := db.Query("SELECT date(day, 'unixepoch') || ' ' || plugin || ' ' || original_installs || ' ' || installs FROM plugin_installs ORDER BY day, installs")
	if err != nil {
		t.Fatalf("Received error: %s", err)
	}
	defer func() { testutils.CheckError(t, rows.Close()) }()

	result := []string{}
	for rows.Next() {
		var row string
		if err = rows.Scan(&row); err != nil {
			t.Fatalf("Received error: %s", err)
		}
		result = append(result, row)
	}
	if err = rows.Err(); err != nil {
		t.Fatalf("Received error: %s", err)
	}
	return result
}

// TestUpdateComparison checks that the stored numbers do not depend on how often the installs were counted already
func TestUpdateComparison(t *testing.T) {
	db, databaseLocation := testutils.CreateDatabase(t)
	insertDailyInstalls(t, db, 1000, 800, 998, 1002, 1000, 1000, 1000, 30000, 30000)
	for i, installs := range [][]string{
		{"1020", "5000", "700"},
		{"2040", "10000", "1400"},
		{"3060", "15000", "2100"}, // replaces the previous numbers of the day
	} {
		serveComparison(t, installs[0], installs[1], installs[2])
		expected := []string{
			fmt.Sprintf("2026-12-25 grafana-mqtt-datasource %s 700", installs[2]),
			fmt.Sprintf("2026-12-25 frser-sqlite-datasource %s 1020", installs[0]),
			fmt.Sprintf("2026-12-25 grafana-clickhouse-datasource %s 5000", installs[1]),
		}

		counts, err := UpdateComparison(databaseLocation, installsNow)

		if err != nil {
			t.Fatalf("Received error: %s", err)
		}
		if counts != int64(i+1) {
			t.Errorf("Expected %d counts. Got: %d", i+1, counts)
		}
		if rows := readComparison(t, db); !reflect.DeepEqual(rows, expected) {
			t.Errorf("Expected %v. Got: %v", expected, rows)
		}
	}
}

func TestUpdateComparisonErrors(t *testing.T) {
	tests := map[string]struct {
		dailyInstalls            []int64
		sqlite, clickhouse, mqtt string
		expected                 string
	}{
		"no known installs":  {nil, "1000", "5000", "700", "load grafana installs"},
		"unknown plugin":     {[]int64{1000}, "1000", "5000", "", "status code for the plugin grafana-mqtt-datasource: 404"},
		"unpublished number": {[]int64{1000}, "1000", "null", "700", "no active installs for the plugin grafana-clickhouse-datasource"},
		"no JSON":            {[]int64{1000}, "1000", "<html>", "700", "parsing the plugin grafana-clickhouse-datasource"},
		"incomplete count":   {[]int64{1000}, "1500", "5000", "700", "1500, which is 1.50 times the 1000 installs"},
		"less than a count":  {[]int64{1000}, "100", "5000", "700", "0.10 times"},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			db, databaseLocation := testutils.CreateDatabase(t)
			insertDailyInstalls(t, db, test.dailyInstalls...)
			serveComparison(t, test.sqlite, test.clickhouse, test.mqtt)

			_, err := UpdateComparison(databaseLocation, installsNow)

			if err == nil || !strings.Contains(err.Error(), test.expected) {
				t.Errorf("Expected an error with '%s'. Got: %v", test.expected, err)
			}
			if rows := readComparison(t, db); len(rows) != 0 {
				t.Errorf("Expected that nothing is stored. Got: %v", rows)
			}
		})
	}
}
