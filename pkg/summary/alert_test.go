package summary

import (
	"encoding/json"
	"os"
	"testing"
	"time"

	"grafana-plugin-loader/pkg/testutils"
)

// TestFailedRunsAlert checks for which commands the query of the alert returns failed runs
func TestFailedRunsAlert(t *testing.T) {
	db, _ := testutils.CreateDatabase(t)
	now := time.Now().Unix()
	for _, run := range []struct {
		command string
		age     int64
		status  string
	}{
		{"aborted", 2 * 3600, "running"},
		{"failed", 3600, "failed"},
		{"failed", 60, "success"},
		{"failed_long_ago", day + 60, "failed"},
		{"running", 60, "running"},
		{"success", 60, "success"},
	} {
		insert(t, db, "INSERT INTO crawler_runs (command, timestamp, status) VALUES (?, ?, ?)", run.command, now-run.age, run.status)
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

	query := alerting.Groups[0].Rules[0].Data[0].Model
	if query.QueryText != query.RawQueryText {
		t.Errorf("Expected queryText and rawQueryText to be the same")
	}
	assertRows(t, db, query.QueryText+" ORDER BY command", []string{
		"aborted 1", "failed 1", "failed_long_ago 0", "running 0", "success 0",
	})
}
