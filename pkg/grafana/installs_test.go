package grafana

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"grafana-plugin-loader/pkg/testutils"
)

var installsNow = time.Date(2026, 12, 25, 2, 0, 0, 0, time.UTC)

// serveInstalls answers all requests with the given response and returns the received requests
func serveInstalls(t *testing.T, status int, body string) *[]*http.Request {
	requests := []*http.Request{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r)
		w.WriteHeader(status)
		testutils.Write(t, w, body)
	}))
	t.Cleanup(server.Close)
	useTestServer(t, server.URL)
	return &requests
}

type installsRow struct {
	day      string
	version  string
	installs int64
}

func readInstalls(t *testing.T, db *sql.DB) []installsRow {
	rows, err := db.Query("SELECT date(day, 'unixepoch'), grafana_version, installs FROM grafana_installs ORDER BY 1, 2")
	if err != nil {
		t.Fatalf("Received error: %s", err)
	}
	defer func() { testutils.CheckError(t, rows.Close()) }()

	result := []installsRow{}
	for rows.Next() {
		var row installsRow
		if err = rows.Scan(&row.day, &row.version, &row.installs); err != nil {
			t.Fatalf("Received error: %s", err)
		}
		result = append(result, row)
	}
	if err = rows.Err(); err != nil {
		t.Fatalf("Received error: %s", err)
	}
	return result
}

func TestUpdateInstallsLoadsTheHistoryFirst(t *testing.T) {
	db, databaseLocation := testutils.CreateDatabase(t)
	requests := serveInstalls(t, http.StatusOK, `{"items": [
		{"installCount": 5184, "grafanaVersion": "13-4", "recordedDate": "2026-12-24", "slug": "frser-sqlite-datasource"},
		{"installCount": 345, "grafanaVersion": "below-8", "recordedDate": "2026-12-23", "slug": "frser-sqlite-datasource"}
	], "total": 2, "pages": 1, "page": 1}`)

	count, err := UpdateInstalls("secret", databaseLocation, installsNow)
	if err != nil {
		t.Fatalf("Received error: %s", err)
	}
	if count != 2 {
		t.Errorf("Expected 2 stored rows. Got: %d", count)
	}

	request := (*requests)[0]
	if request.URL.Path != installsPath {
		t.Errorf("Expected to request '%s', got: %s", installsPath, request.URL.Path)
	}
	if auth := request.Header.Get("Authorization"); auth != "Bearer secret" {
		t.Errorf("Unexpected authorization: %s", auth)
	}
	// without the current day, as it is incomplete
	if query := request.URL.RawQuery; query != "endDate=2026-12-24&pageSize=100000&startDate=2025-01-01" {
		t.Errorf("Unexpected query: %s", query)
	}

	expected := []installsRow{{"2026-12-23", "below-8", 345}, {"2026-12-24", "13-4", 5184}}
	if rows := readInstalls(t, db); !reflect.DeepEqual(rows, expected) {
		t.Errorf("Expected %v. Got: %v", expected, rows)
	}
}

func TestUpdateInstallsReloadsTheLastDays(t *testing.T) {
	db, databaseLocation := testutils.CreateDatabase(t)
	_, err := db.Exec(`INSERT INTO grafana_installs VALUES
		(strftime('%s', '2026-12-01'), '13-4', 1), (strftime('%s', '2026-12-20'), '13-4', 2)`)
	if err != nil {
		t.Fatalf("Received error: %s", err)
	}
	requests := serveInstalls(t, http.StatusOK, `{"items": [
		{"installCount": 30, "grafanaVersion": "13-4", "recordedDate": "2026-12-21"},
		{"installCount": 20, "grafanaVersion": "13-4", "recordedDate": "2026-12-20"}
	], "total": 2}`)

	if _, err := UpdateInstalls("secret", databaseLocation, installsNow); err != nil {
		t.Fatalf("Received error: %s", err)
	}

	if start := (*requests)[0].URL.Query().Get("startDate"); start != "2026-12-13" {
		t.Errorf("Unexpected start: %s", start)
	}
	expected := []installsRow{{"2026-12-01", "13-4", 1}, {"2026-12-20", "13-4", 20}, {"2026-12-21", "13-4", 30}}
	if rows := readInstalls(t, db); !reflect.DeepEqual(rows, expected) {
		t.Errorf("Expected %v. Got: %v", expected, rows)
	}
}

func TestUpdateInstallsErrors(t *testing.T) {
	valid := `{"installCount": 1, "grafanaVersion": "13-4", "recordedDate": "2026-12-24"}`
	tests := map[string]struct {
		status   int
		body     string
		expected string
	}{
		"rejected token":  {http.StatusForbidden, `{"code": "Forbidden"}`, "token was rejected"},
		"server error":    {http.StatusInternalServerError, `{}`, "status code"},
		"no JSON":         {http.StatusOK, `<html>`, "parsing"},
		"no items":        {http.StatusOK, `{"items": [], "total": 0}`, "no installs"},
		"missing items":   {http.StatusOK, `{"items": [` + valid + `], "total": 2}`, "1 of 2"},
		"missing version": {http.StatusOK, `{"items": [` + valid + `, {"recordedDate": "2026-12-24"}], "total": 2}`, "no Grafana version"},
		"invalid day":     {http.StatusOK, `{"items": [` + valid + `, {"grafanaVersion": "12", "recordedDate": "x"}], "total": 2}`, "day"},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			db, databaseLocation := testutils.CreateDatabase(t)
			serveInstalls(t, test.status, test.body)

			_, err := UpdateInstalls("secret", databaseLocation, installsNow)

			if err == nil || !strings.Contains(err.Error(), test.expected) {
				t.Errorf("Expected an error with '%s'. Got: %v", test.expected, err)
			}
			if rows := readInstalls(t, db); len(rows) != 0 {
				t.Errorf("Expected that nothing is stored. Got: %v", rows)
			}
		})
	}
}
