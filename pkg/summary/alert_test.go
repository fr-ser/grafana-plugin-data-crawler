package summary

import (
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"

	"grafana-plugin-loader/pkg/testutils"
)

// TestFailedRunsAlert checks for which commands the alert finds failed runs and which details it adds to the message
func TestFailedRunsAlert(t *testing.T) {
	db, _ := testutils.CreateDatabase(t)
	now := time.Now().Unix()
	for _, run := range []struct {
		command string
		age     int64
		status  string
		err     any
	}{
		{"aborted", 2 * 3600, "running", nil},
		{"failed", 7200, "failed", "old error"},
		{"failed", 3600, "failed", "latest error"},
		{"failed", 60, "success", nil},
		{"failed_long_ago", day + 60, "failed", "error"},
		{"running", 60, "running", nil},
		{"success", 60, "success", nil},
	} {
		insert(
			t, db, "INSERT INTO crawler_runs (command, timestamp, status, error) VALUES (?, ?, ?, ?)",
			run.command, now-run.age, run.status, run.err,
		)
	}

	content, err := os.ReadFile("../../grafana/provisioning/alerting/plugin-data-crawler.json")
	if err != nil {
		t.Fatalf("Received error: %s", err)
	}
	var alerting struct {
		Groups []struct {
			Rules []struct {
				Data []struct {
					Model struct{ QueryText, RawQueryText string }
				}
			}
		}
	}
	if err = json.Unmarshal(content, &alerting); err != nil {
		t.Fatalf("Error parsing the alert: %s", err)
	}

	queries := alerting.Groups[0].Rules[0].Data
	for _, query := range queries {
		if query.Model.QueryText != query.Model.RawQueryText {
			t.Errorf("Expected queryText and rawQueryText to be the same")
		}
	}
	assertRows(t, db, queries[0].Model.QueryText+" ORDER BY command", []string{
		"aborted 1", "failed 2", "failed_long_ago 0", "running 0", "success 0",
	})

	// not formatted with Go, as SQLite handles the variable TZ differently
	localTime := func(age int64) string {
		return readRows(t, db, fmt.Sprintf("SELECT strftime('%%Y-%%m-%%d %%H:%%M', %d, 'unixepoch', 'localtime')", now-age))[0]
	}
	assertRows(t, db, queries[2].Model.QueryText+" ORDER BY command", []string{
		fmt.Sprintf("aborted aborted before it finished %s none 1", localTime(2*3600)),
		fmt.Sprintf("failed latest error %s %s 2", localTime(3600), localTime(60)),
		"failed_long_ago none none none 0",
		"running none none none 0",
		fmt.Sprintf("success none none %s 0", localTime(60)),
	})
}
