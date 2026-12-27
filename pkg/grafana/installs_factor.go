package grafana

import (
	"errors"
	"fmt"
	"time"

	"grafana-plugin-loader/pkg/database"
)

// how many times a day grafana.com usually counts the installs and adds up the results
const installsFactor = 3

// Long enough to ignore the days with a different number of counts (up to 4 of them in 14 days so far),
// but a permanent change is still found after about 8 days (at most 11)
const installsFactorDays = 14

// CheckInstallsFactor returns an error if grafana.com changed how many times a day it usually counts the installs.
// The numbers would then jump, which looks like growth in the dashboards.
//
// Most of the time all counts of a day are the same, so the numbers of all versions are multiples of the factor and it is
// their greatest common divisor. If the counts of a day differ, the divisor is usually 1 and the day is ignored.
func CheckInstallsFactor(databaseLocation string, now time.Time) error {
	divisors, err := getInstallsDivisors(databaseLocation, now.UTC().AddDate(0, 0, -installsFactorDays))
	if err != nil {
		return err
	}

	days := map[int64]int{}
	for _, divisor := range divisors {
		if divisor > 1 {
			days[divisor]++
		}
	}
	if len(days) == 0 {
		return fmt.Errorf(
			"cannot tell how many times a day grafana.com counts the installs (usually %d), "+
				"as no day of the past %d days has a common divisor", installsFactor, installsFactorDays,
		)
	}
	for factor, count := range days {
		if count > days[installsFactor] {
			return fmt.Errorf(
				"grafana.com seems to count the installs %d instead of %d times a day (%d and %d of the past %d days), "+
					"so the growth of the installs is wrong", factor, installsFactor, count, days[installsFactor], installsFactorDays,
			)
		}
	}
	return nil
}

// getInstallsDivisors returns the greatest common divisor of the installs of each day since the start day
func getInstallsDivisors(databaseLocation string, startDay time.Time) (divisors map[int64]int64, err error) {
	db, err := database.Open(databaseLocation)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, db.Close()) }()

	rows, err := db.Query(
		"SELECT day, installs FROM grafana_installs WHERE day >= ?", startDay.Truncate(24*time.Hour).Unix(),
	)
	if err != nil {
		return nil, fmt.Errorf("error reading the installs: %w", err)
	}
	defer func() { err = errors.Join(err, rows.Close()) }()

	divisors = map[int64]int64{}
	for rows.Next() {
		var day, installs int64
		if err = rows.Scan(&day, &installs); err != nil {
			return nil, fmt.Errorf("error reading the installs: %w", err)
		}
		divisors[day] = greatestCommonDivisor(divisors[day], installs)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("error reading the installs: %w", err)
	}
	return divisors, nil
}

func greatestCommonDivisor(a int64, b int64) int64 {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}
