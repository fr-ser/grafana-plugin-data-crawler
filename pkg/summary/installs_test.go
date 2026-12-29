package summary

import (
	"fmt"
	"strings"
	"testing"

	"grafana-plugin-loader/pkg/testutils"
)

func TestRefreshInstalls(t *testing.T) {
	db, databaseLocation := testutils.CreateDatabase(t)
	// 1000 and 507 installs have no common divisor
	for i, installs := range [][2]int{
		{3000, 1521}, // three times the same count
		{3000, 1521},
		{3003, 1520}, // three different counts
		{4020, 2028}, // two different counts, each of them twice
		{6000, 3042},
		{2400, 1221}, // three times the same low count
		{1500, 760},  // unclear, as it could be one or two counts
		{1010, 511},  // a single count
		{0, 0},
		{3030, 1533},
	} {
		insert(t, db, "INSERT INTO grafana_installs VALUES (?, '13-4', ?), (?, 'below-8', ?)", i*day, installs[0], i*day, installs[1])
	}

	for range 2 { // refreshing again must not duplicate anything
		if err := RefreshInstalls(databaseLocation); err != nil {
			t.Fatalf("Received error: %s", err)
		}
		assertRows(t, db, `SELECT day / 86400, max(CASE WHEN grafana_version = '13-4' THEN installs END)
			, max(CASE WHEN grafana_version = 'below-8' THEN installs END) FROM grafana_installs_daily GROUP BY day ORDER BY day`,
			[]string{
				"0 1000 507", "1 1000 507", "2 1001 507", "3 1005 507", "4 1000 507",
				"5 800 407", "7 1010 511", "9 1010 511",
			},
		)
	}
	// the original numbers stay the same
	assertRows(t, db, "SELECT installs FROM grafana_installs WHERE day = 0", []string{"3000", "1521"})
}

// TestInstallsCountedOnce checks that the numbers stay correct if grafana.com only counts once a day from now on
func TestInstallsCountedOnce(t *testing.T) {
	db, databaseLocation := testutils.CreateDatabase(t)
	expected := []string{}
	for i := range 400 {
		installs, counts := 1000+5*i, 3
		if i >= 10 {
			counts = 1
		}
		insert(t, db, "INSERT INTO grafana_installs VALUES (?, '13-4', ?), (?, '12', ?)", i*day, installs*counts, i*day, 7*counts)
		expected = append(expected, fmt.Sprint(installs+7))
	}
	if err := RefreshInstalls(databaseLocation); err != nil {
		t.Fatalf("Received error: %s", err)
	}
	assertRows(t, db, "SELECT sum(installs) FROM grafana_installs_daily GROUP BY day ORDER BY day", expected)
}

func TestCheckInstalls(t *testing.T) {
	db, databaseLocation := testutils.CreateDatabase(t)
	check := func(expected string) {
		t.Helper()
		if err := RefreshInstalls(databaseLocation); err != nil {
			t.Fatalf("Received error: %s", err)
		}
		err := CheckInstalls(databaseLocation)
		if expected == "" && err != nil {
			t.Errorf("Received error: %s", err)
		}
		if expected != "" && (err == nil || !strings.Contains(err.Error(), expected)) {
			t.Errorf("Expected an error with '%s'. Got: %v", expected, err)
		}
	}
	check("") // without data

	insert(t, db, "INSERT INTO grafana_installs VALUES (0, '13-4', 3000), (0, '12', 21)")
	check("")
	insert(t, db, "INSERT INTO grafana_installs VALUES (86400, '13-4', 1500), (86400, '12', 11)")
	check("on 1970-01-02")
	// only the latest day matters, as an old one would be reported forever
	insert(t, db, "INSERT INTO grafana_installs VALUES (172800, '13-4', 3000), (172800, '12', 21)")
	check("")
}
