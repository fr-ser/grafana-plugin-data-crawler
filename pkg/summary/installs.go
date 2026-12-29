package summary

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"slices"
	"time"

	"grafana-plugin-loader/pkg/database"
)

// the number of previous days that show how many installs to expect in a single count
const previousDays = 7

// How far the total of a day can be away from a multiple of the expected installs. It was at most 0.08 until December 2026.
const countsTolerance = 0.25

type installsDay struct {
	day      int64
	versions map[string]int64
	total    int64
	divisor  int64 // the greatest common divisor of the installs of all versions
}

// RefreshInstalls rebuilds the table grafana_installs_daily from the table grafana_installs.
//
// grafana.com counts the installs several times a day (mostly three times) and adds up the results. The summary contains
// the average of the counts, i.e. the real installs. Days with an unclear number of counts are left out.
func RefreshInstalls(databaseLocation string) (err error) {
	db, err := database.Open(databaseLocation)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, db.Close()) }()

	// in a transaction, so that the dashboards never see an empty table
	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("error starting the refresh of the installs: %w", err)
	}
	defer func() { err = errors.Join(err, database.Rollback(tx)) }() // does nothing after the commit

	// the delete comes first to get the write lock right away
	if _, err = tx.Exec("DELETE FROM grafana_installs_daily"); err != nil {
		return fmt.Errorf("error clearing the daily installs: %w", err)
	}
	days, err := readInstallsDays(tx)
	if err != nil {
		return err
	}
	if err = insertDailyInstalls(tx, days); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("error committing the daily installs: %w", err)
	}
	return nil
}

// CheckInstalls returns an error if the latest day is missing in the summary, as its number of counts is unclear
func CheckInstalls(databaseLocation string) (err error) {
	db, err := database.Open(databaseLocation)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, db.Close()) }()

	var latest, latestDaily sql.NullInt64
	err = db.QueryRow(
		"SELECT (SELECT max(day) FROM grafana_installs), (SELECT max(day) FROM grafana_installs_daily)",
	).Scan(&latest, &latestDaily)
	if err != nil {
		return fmt.Errorf("error reading the latest day of the installs: %w", err)
	}
	if latest != latestDaily {
		return fmt.Errorf(
			"cannot tell how many times grafana.com counted the installs on %s, so the dashboards do not show this day",
			time.Unix(latest.Int64, 0).UTC().Format(time.DateOnly),
		)
	}
	return nil
}

func readInstallsDays(tx *sql.Tx) (days []installsDay, err error) {
	rows, err := tx.Query("SELECT day, grafana_version, installs FROM grafana_installs ORDER BY day")
	if err != nil {
		return nil, fmt.Errorf("error reading the installs: %w", err)
	}
	defer func() { err = errors.Join(err, rows.Close()) }()

	for rows.Next() {
		var day, installs int64
		var version string
		if err = rows.Scan(&day, &version, &installs); err != nil {
			return nil, fmt.Errorf("error reading the installs: %w", err)
		}
		if len(days) == 0 || days[len(days)-1].day != day {
			days = append(days, installsDay{day: day, versions: map[string]int64{}})
		}
		current := &days[len(days)-1]
		current.versions[version] = installs
		current.total += installs
		current.divisor = greatestCommonDivisor(current.divisor, installs)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("error reading the installs: %w", err)
	}
	return days, nil
}

func insertDailyInstalls(tx *sql.Tx, days []installsDay) (err error) {
	statement, err := tx.Prepare("INSERT INTO grafana_installs_daily (day, grafana_version, installs) VALUES (?, ?, ?)")
	if err != nil {
		return fmt.Errorf("error preparing the daily installs: %w", err)
	}
	defer func() { err = errors.Join(err, statement.Close()) }()

	// the installs of a single count on the previous days, at first estimated with the divisors of the first days
	previous := []float64{}
	for _, day := range days[:min(previousDays, len(days))] {
		if day.total > 0 {
			previous = append(previous, float64(day.total)/float64(day.divisor))
		}
	}

	for _, day := range days {
		if day.total == 0 {
			continue
		}
		counts, clear := getCounts(day.total, day.divisor, median(previous))
		if !clear {
			continue
		}
		for version, installs := range day.versions {
			_, err = statement.Exec(day.day, version, int64(math.Round(float64(installs)/float64(counts))))
			if err != nil {
				return fmt.Errorf("error storing the daily installs: %w", err)
			}
		}
		previous = append(previous, float64(day.total)/float64(counts))
		previous = previous[max(0, len(previous)-previousDays):]
	}
	return nil
}

// getCounts returns how many times grafana.com counted the installs of a day, and whether this is clear.
//
// If all counts of the day are the same, the installs of all versions are multiples of the number of counts, which is then
// their greatest common divisor. It can also be a part of it, e.g. 2 if there were two different results, each of them twice.
// Otherwise the divisor is usually 1 and only the total shows the number of counts.
func getCounts(total int64, divisor int64, expected float64) (counts int64, clear bool) {
	exact := float64(total) / expected
	if divisor > 1 {
		counts = divisor * max(1, int64(math.Round(exact/float64(divisor))))
		if math.Abs(exact-float64(counts)) < 1 {
			return counts, true
		}
	}
	counts = int64(math.Round(exact))
	return counts, counts >= 1 && math.Abs(exact-float64(counts)) <= countsTolerance
}

func median(values []float64) float64 {
	sorted := slices.Sorted(slices.Values(values))
	return (sorted[(len(sorted)-1)/2] + sorted[len(sorted)/2]) / 2
}

func greatestCommonDivisor(a int64, b int64) int64 {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}
