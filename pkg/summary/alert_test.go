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
		{"failed", 4 * day, "success", nil},
		{"failed", 3 * day, "failed", "old error"},
		{"failed", 2 * day, "failed", "latest error"},
		{"failed", 60, "running", nil},
		{"fixed", 3600, "failed", "error"},
		{"fixed", 60, "success", nil},
		{"load_github", 3600, "failed", "the command was renamed"},
		{"only_running", 60, "running", nil},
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
		"aborted 1", "failed 1", "fixed 0",
	})

	// not formatted with Go, as SQLite handles the variable TZ differently
	localTime := func(age int64) string {
		return readRows(t, db, fmt.Sprintf("SELECT strftime('%%Y-%%m-%%d %%H:%%M', %d, 'unixepoch', 'localtime')", now-age))[0]
	}
	assertRows(t, db, queries[2].Model.QueryText+" ORDER BY command", []string{
		fmt.Sprintf("aborted aborted before it finished %s none 1", localTime(2*3600)),
		fmt.Sprintf("failed latest error %s %s 2", localTime(2*day), localTime(4*day)),
		fmt.Sprintf("fixed none %s %[1]s 0", localTime(60)),
	})
}
