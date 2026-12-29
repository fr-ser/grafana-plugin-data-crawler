package grafana

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"grafana-plugin-loader/pkg/database"
)

// The API behind the plugin statistics in the grafana.com account. It is not documented and needs a token.
var installsPath = "/api/orgs/frser/plugin-stats/frser-sqlite-datasource/installs-by-version"

// everything in one page, as the order of the items within a day is not defined and could differ between the pages
const installsPageSize = "100000"

// before the first day with data (2025-04-01)
var installsFirstDay = time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)

// the last days are loaded again in case they were changed afterwards
const installsReloadedDays = 7

type installsItem struct {
	Installs       int64  `json:"installCount"`
	GrafanaVersion string `json:"grafanaVersion"`
	Date           string `json:"recordedDate"`
}

type installsStruct struct {
	Items []installsItem `json:"items"`
	Total int            `json:"total"`
}

// UpdateInstalls loads the installs per Grafana version since the last stored day (at first the whole history)
// and stores them. It returns the number of stored rows.
//
// grafana.com counts the active installs several times a day (mostly three times) and adds up the results.
// The numbers of a day are therefore a multiple of the real installs. The summary corrects this, see pkg/summary/installs.go.
// The current day (UTC) is incomplete and skipped.
func UpdateInstalls(token string, databaseLocation string, now time.Time) (count int, err error) {
	db, err := database.Open(databaseLocation)
	if err != nil {
		return 0, err
	}
	defer func() { err = errors.Join(err, db.Close()) }()

	startDay := installsFirstDay
	var lastDay sql.NullInt64
	if err = db.QueryRow("SELECT max(day) FROM grafana_installs").Scan(&lastDay); err != nil {
		return 0, fmt.Errorf("error reading the last day of the installs: %w", err)
	}
	if lastDay.Valid {
		startDay = time.Unix(lastDay.Int64, 0).UTC().AddDate(0, 0, -installsReloadedDays)
	}

	items, err := getInstalls(token, startDay, now.UTC().AddDate(0, 0, -1))
	if err != nil {
		return 0, err
	}
	if err = saveInstalls(db, items); err != nil {
		return 0, err
	}
	return len(items), nil
}

func getInstalls(token string, startDay time.Time, endDay time.Time) (items []installsItem, err error) {
	query := url.Values{
		"startDate": {startDay.Format(time.DateOnly)},
		"endDate":   {endDay.Format(time.DateOnly)},
		"pageSize":  {installsPageSize},
	}
	req, err := http.NewRequest(http.MethodGet, pluginDataBaseURL+installsPath+"?"+query.Encode(), nil)
	if err != nil {
		return nil, fmt.Errorf("error creating the request for the installs: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)

	httpClient := http.Client{Timeout: time.Second * 30}
	res, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("error requesting the installs: %w", err)
	}
	defer func() { err = errors.Join(err, res.Body.Close()) }()

	if res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden {
		return nil, fmt.Errorf("the Grafana token was rejected (status code %d): is it expired?", res.StatusCode)
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status code for the installs: %d", res.StatusCode)
	}

	var installs installsStruct
	if err = json.NewDecoder(res.Body).Decode(&installs); err != nil {
		return nil, fmt.Errorf("error parsing the installs: %w", err)
	}
	// the API can change at any time, which should not go unnoticed
	if len(installs.Items) == 0 {
		return nil, fmt.Errorf("the Grafana API returned no installs")
	}
	if len(installs.Items) != installs.Total {
		return nil, fmt.Errorf("the Grafana API returned %d of %d installs", len(installs.Items), installs.Total)
	}
	return installs.Items, nil
}

func saveInstalls(db *sql.DB, items []installsItem) (err error) {
	// a single transaction, as thousands of them would take very long on an SD card
	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("error starting to store the installs: %w", err)
	}
	defer func() { err = errors.Join(err, database.Rollback(tx)) }() // does nothing after the commit

	for _, item := range items {
		day, err := time.Parse(time.DateOnly, item.Date)
		if err != nil {
			return fmt.Errorf("error parsing the day of the installs: %w", err)
		}
		if item.GrafanaVersion == "" {
			return fmt.Errorf("the installs of %s have no Grafana version", item.Date)
		}
		_, err = tx.Exec(
			`INSERT INTO grafana_installs (day, grafana_version, installs) VALUES (?, ?, ?)
			ON CONFLICT (day, grafana_version) DO UPDATE SET installs = excluded.installs`,
			day.Unix(), item.GrafanaVersion, item.Installs,
		)
		if err != nil {
			return fmt.Errorf("error storing the installs: %w", err)
		}
	}

	if err = tx.Commit(); err != nil {
		return fmt.Errorf("error committing the installs: %w", err)
	}
	return nil
}
