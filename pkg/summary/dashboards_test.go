package summary

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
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
		insert(t, db, "INSERT INTO grafana_installs_daily VALUES (?, '13-4', ?)", timestamp, i*10)
		insert(t, db, "INSERT INTO plugin_installs VALUES (?, 'frser-sqlite-datasource', ?, ?)", timestamp, i*30, i*10)
		insert(t, db, "INSERT INTO github_releases VALUES (?, 'v1.0.0', 'plugin.zip', ?)", timestamp, i*10)
		insert(t, db, "INSERT INTO github_traffic_views VALUES (?, 2, 1)", timestamp)
		insert(t, db, "INSERT INTO crawler_runs VALUES (?, 'load_grafana_downloads', ?, 1000, 'success', NULL)", i+1, timestamp)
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
		"${log_command:singlequote}", "'load_grafana_downloads'", "${log_level:singlequote}", "'info'",
	)

	files, err := filepath.Glob("../../grafana/dashboards/*.json")
	if err != nil {
		t.Fatalf("Received error: %s", err)
	}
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

// TestOverTimeBars checks that the charts have a readable number of bars for every time range
func TestOverTimeBars(t *testing.T) {
	db, _ := testutils.CreateDatabase(t)
	const lastDay = 4000
	days := "WITH RECURSIVE days(day) AS (SELECT 0 UNION ALL SELECT day + 86400 FROM days LIMIT ?) "
	insert(t, db, days+"INSERT INTO grafana_daily SELECT day, '1.12.0', 1, 1, 1 FROM days", lastDay)
	insert(t, db, days+"INSERT INTO grafana_installs_daily SELECT day, '13-4', 1 FROM days", lastDay)
	insert(t, db, days+"INSERT INTO github_traffic_views SELECT day, 2, 1 FROM days", lastDay)

	content, err := os.ReadFile("../../grafana/dashboards/over_time_dashboard.json")
	if err != nil {
		t.Fatalf("Received error: %s", err)
	}
	var dashboard struct {
		Panels []struct {
			Title   string
			Type    string
			Targets []struct{ RawQueryText string }
		}
	}
	if err = json.Unmarshal(content, &dashboard); err != nil {
		t.Fatalf("Error parsing the dashboard: %s", err)
	}

	for _, panel := range dashboard.Panels {
		if panel.Type != "barchart" {
			continue
		}
		// weeks, months, quarters and years
		for _, days := range []int{30, 100, 101, 365, 560, 561, 1700, 1701, 3650} {
			t.Run(fmt.Sprintf("%s/%d days", panel.Title, days), func(t *testing.T) {
				query := strings.NewReplacer(
					"$__from", strconv.Itoa((lastDay-days)*day*1000), "$__to", strconv.Itoa(lastDay*day*1000),
				).Replace(panel.Targets[0].RawQueryText)
				var bars int
				if err := db.QueryRow("SELECT count(DISTINCT period) FROM (" + query + ")").Scan(&bars); err != nil {
					t.Fatalf("Received error: %s", err)
				}
				if bars < 2 || bars > 20 {
					t.Errorf("Expected 2 to 20 bars. Got: %d", bars)
				}
			})
		}
	}
}
