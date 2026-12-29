// Package summary precalculates the daily downloads and installs, so that the dashboards do not have to do it in every panel
package summary

import (
	"errors"
	"fmt"

	"grafana-plugin-loader/pkg/database"
)

// The stored download counts are totals per crawl. The summaries contain for each day:
//   - day: start of the day (UTC). A nightly run mostly reflects the day before, hence the shift by 12 hours
//   - total: the highest total of the day
//   - downloads: the difference to the previous total. Something that appears after the first crawl is new,
//     so all of its downloads count. On the day of the first crawl it is unknown (NULL)
//   - last_crawl: time of the last crawl that belongs to the day
const grafanaQuery = `
	WITH snapshots AS (
		SELECT (CAST(timestamp AS INTEGER) - 43200) / 86400 * 86400 AS day, version
		, max(downloads) AS total, max(timestamp) AS last_crawl
		FROM grafana
		WHERE version IS NOT NULL
		GROUP BY 1, version
	)
	INSERT INTO grafana_daily (day, version, total, downloads, last_crawl)
	SELECT day, version, total, max(0, total - coalesce(
		lag(total) OVER (PARTITION BY version ORDER BY day)
		, CASE WHEN day > (SELECT min(day) FROM snapshots) THEN 0 END
	)), last_crawl
	FROM snapshots`

// only the zip files are the plugin itself, the other assets are e.g. checksums
const githubReleasesQuery = `
	WITH snapshots AS (
		SELECT (CAST(timestamp AS INTEGER) - 43200) / 86400 * 86400 AS day, tag, asset_name
		, max(downloads) AS total, max(timestamp) AS last_crawl
		FROM github_releases
		WHERE asset_name LIKE '%.zip' AND tag IS NOT NULL
		GROUP BY 1, tag, asset_name
	)
	INSERT INTO github_releases_daily (day, tag, asset_name, total, downloads, last_crawl)
	SELECT day, tag, asset_name, total, max(0, total - coalesce(
		lag(total) OVER (PARTITION BY tag, asset_name ORDER BY day)
		, CASE WHEN day > (SELECT min(day) FROM snapshots) THEN 0 END
	)), last_crawl
	FROM snapshots`

// RefreshGrafana rebuilds the table grafana_daily from the table grafana
func RefreshGrafana(databaseLocation string) error {
	return refresh(databaseLocation, "grafana_daily", grafanaQuery)
}

// RefreshGithubReleases rebuilds the table github_releases_daily from the table github_releases
func RefreshGithubReleases(databaseLocation string) error {
	return refresh(databaseLocation, "github_releases_daily", githubReleasesQuery)
}

// refresh replaces the whole table. That takes a moment but it is only done once a day, and the summary is always
// correct, even if the source data was changed by hand or a previous refresh failed.
func refresh(databaseLocation string, table string, insertQuery string) (err error) {
	db, err := database.Open(databaseLocation)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, db.Close()) }()

	// in a transaction, so that the dashboards never see an empty table
	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("error starting the refresh of %s: %w", table, err)
	}
	defer func() { err = errors.Join(err, database.Rollback(tx)) }() // does nothing after the commit

	// the delete comes first to get the write lock right away
	if _, err = tx.Exec("DELETE FROM " + table); err != nil {
		return fmt.Errorf("error clearing %s: %w", table, err)
	}
	if _, err = tx.Exec(insertQuery); err != nil {
		return fmt.Errorf("error filling %s: %w", table, err)
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("error committing %s: %w", table, err)
	}
	return nil
}
