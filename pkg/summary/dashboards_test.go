package summary

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"grafana-plugin-loader/pkg/testutils"
)

// TestDashboardQueries checks that the queries of the dashboards fit to the tables of the latest database version
func TestDashboardQueries(t *testing.T) {
	db, databaseLocation := testutils.CreateDatabase(t)
	for i := range 10 {
		timestamp := (i + 1) * day
		insert(t, db, "INSERT INTO grafana VALUES (?, '1.0.0', ?)", timestamp, i*10)
		insert(t, db, "INSERT INTO grafana_installs VALUES (?, '13-4', ?)", timestamp, i*10)
		insert(t, db, "INSERT INTO github_releases VALUES (?, 'v1.0.0', 'plugin.zip', ?)", timestamp, i*10)
		insert(t, db, "INSERT INTO github_traffic_views VALUES (?, 2, 1)", timestamp)
		insert(t, db, "INSERT INTO crawler_runs VALUES (?, 'load_grafana', ?, 1000, 'success', NULL)", i+1, timestamp)
		insert(t, db, "INSERT INTO crawler_logs VALUES (?, 1, ?, 'info', 'app started')", i+1, timestamp*1000)
	}
	if err := RefreshGrafana(databaseLocation); err != nil {
		t.Fatalf("Received error: %s", err)
	}
	if err := RefreshGithubReleases(databaseLocation); err != nil {
		t.Fatalf("Received error: %s", err)
	}
	variables := strings.NewReplacer(
		"$__from", "0", "$__to", "864000000",
		"${log_command:singlequote}", "'load_grafana'", "${log_level:singlequote}", "'info'",
	)

	files, _ := filepath.Glob("../../dashboards/*.json")
	if len(files) == 0 {
		t.Fatal("Expected to find dashboards")
	}
	for _, file := range files {
		content, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("Received error: %s", err)
		}
		var dashboard struct {
			Panels []struct {
				Title   string
				Targets []struct{ QueryText, RawQueryText string }
			}
		}
		if err = json.Unmarshal(content, &dashboard); err != nil {
			t.Fatalf("Error parsing %s: %s", file, err)
		}

		for _, panel := range dashboard.Panels {
			for _, target := range panel.Targets {
				t.Run(filepath.Base(file)+"/"+panel.Title, func(t *testing.T) {
					if target.QueryText != target.RawQueryText {
						t.Errorf("Expected queryText and rawQueryText to be the same")
					}
					if rows := readRows(t, db, variables.Replace(target.RawQueryText)); len(rows) == 0 {
						t.Errorf("Expected the query to return data")
					}
				})
			}
		}
	}
}
