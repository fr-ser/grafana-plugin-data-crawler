package grafana

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"slices"
	"time"

	"grafana-plugin-loader/pkg/database"
)

const sqlitePlugin = "frser-sqlite-datasource"

// ClickHouse is an established data source and MQTT has a similar number of installs as the SQLite plugin.
// Both have to be installed by hand, unlike the most popular data sources, which are part of Grafana.
var comparedPlugins = []string{sqlitePlugin, "grafana-clickhouse-datasource", "grafana-mqtt-datasource"}

// the number of days used to find out how many installs grafana.com finds in a single count
const singleCountDays = 7

// how far the number of counts can be away from a whole number, e.g. because of the growth since the last known day
const countsTolerance = 0.2

type pluginStruct struct {
	ActiveInstalls int64 `json:"activeInstances"`
}

// UpdateComparison stores the current active installs of the SQLite plugin and the plugins it is compared with.
// It returns how many times grafana.com already counted the installs today.
//
// The public number is the sum of all counts of the current day (UTC) so far, so it depends on the time of the day.
// The number of counts is the same for all plugins and known from the SQLite plugin, as its installs of the past days
// are in the database. The numbers are divided by it, so the stored ones are the installs of a single count.
func UpdateComparison(databaseLocation string, now time.Time) (counts int64, err error) {
	db, err := database.Open(databaseLocation)
	if err != nil {
		return 0, err
	}
	defer func() { err = errors.Join(err, db.Close()) }()

	installs := map[string]int64{}
	for _, plugin := range comparedPlugins {
		if installs[plugin], err = getActiveInstalls(plugin); err != nil {
			return 0, err
		}
	}
	singleCount, err := getSingleCount(db)
	if err != nil {
		return 0, err
	}

	exactCounts := float64(installs[sqlitePlugin]) / singleCount
	roundedCounts := math.Round(exactCounts)
	if roundedCounts < 1 || math.Abs(exactCounts-roundedCounts) > countsTolerance {
		return 0, fmt.Errorf(
			"cannot tell how many times grafana.com counted the installs today: "+
				"the SQLite plugin has %d, which is %.2f times the %.0f installs of a single count in the past days",
			installs[sqlitePlugin], exactCounts, singleCount,
		)
	}

	for plugin := range installs {
		installs[plugin] = int64(math.Round(float64(installs[plugin]) / roundedCounts))
	}
	if err = saveComparison(db, now, installs); err != nil {
		return 0, err
	}
	return int64(roundedCounts), nil
}

func getActiveInstalls(plugin string) (installs int64, err error) {
	httpClient := http.Client{Timeout: time.Second * 30}
	res, err := httpClient.Get(pluginDataBaseURL + "/api/plugins/" + plugin)
	if err != nil {
		return 0, fmt.Errorf("error requesting the plugin %s: %w", plugin, err)
	}
	defer func() { err = errors.Join(err, res.Body.Close()) }()

	if res.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("unexpected status code for the plugin %s: %d", plugin, res.StatusCode)
	}
	var data pluginStruct
	if err = json.NewDecoder(res.Body).Decode(&data); err != nil {
		return 0, fmt.Errorf("error parsing the plugin %s: %w", plugin, err)
	}
	// grafana.com does not publish the number for all plugins
	if data.ActiveInstalls <= 0 {
		return 0, fmt.Errorf("the Grafana API returned no active installs for the plugin %s", plugin)
	}
	return data.ActiveInstalls, nil
}

// getSingleCount returns how many installs of the SQLite plugin grafana.com found in a single count of the past days.
// It is the median, as there are days with an unusual number of counts.
func getSingleCount(db *sql.DB) (installs float64, err error) {
	rows, err := db.Query(
		"SELECT sum(installs) FROM grafana_installs GROUP BY day ORDER BY day DESC LIMIT ?", singleCountDays,
	)
	if err != nil {
		return 0, fmt.Errorf("error reading the installs: %w", err)
	}
	defer func() { err = errors.Join(err, rows.Close()) }()

	days := []int64{}
	for rows.Next() {
		var day int64
		if err = rows.Scan(&day); err != nil {
			return 0, fmt.Errorf("error reading the installs: %w", err)
		}
		days = append(days, day)
	}
	if err = rows.Err(); err != nil {
		return 0, fmt.Errorf("error reading the installs: %w", err)
	}
	if len(days) == 0 {
		return 0, errors.New("there are no installs by Grafana version yet: run load grafana installs first")
	}
	slices.Sort(days)
	return float64(days[len(days)/2]) / installsFactor, nil
}

func saveComparison(db *sql.DB, now time.Time, installs map[string]int64) (err error) {
	// all plugins or none, as they are only useful together
	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("error starting to store the comparison: %w", err)
	}
	defer func() { err = errors.Join(err, database.Rollback(tx)) }() // does nothing after the commit

	day := now.UTC().Truncate(24 * time.Hour).Unix()
	for plugin, count := range installs {
		_, err = tx.Exec(
			`INSERT INTO plugin_installs (day, plugin, installs) VALUES (?, ?, ?)
			ON CONFLICT (day, plugin) DO UPDATE SET installs = excluded.installs`,
			day, plugin, count,
		)
		if err != nil {
			return fmt.Errorf("error storing the comparison: %w", err)
		}
	}

	if err = tx.Commit(); err != nil {
		return fmt.Errorf("error committing the comparison: %w", err)
	}
	return nil
}
