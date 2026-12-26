package grafana

import (
	"strings"
	"testing"

	"grafana-plugin-loader/pkg/testutils"
)

func TestCheckInstallsFactor(t *testing.T) {
	// The factors of the days before installsNow, the latest one first. 1 is a day with different counts.
	tests := map[string]struct {
		factors  []int64
		expected string // empty if there should not be an error
	}{
		"always the usual factor":    {[]int64{3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3}, ""},
		"some unusual days":          {[]int64{4, 1, 4, 3, 1, 6, 3, 1, 3, 1, 4, 3, 1, 3}, ""},
		"as many unusual days":       {[]int64{4, 4, 4, 3, 3, 3}, ""},
		"changed":                    {[]int64{4, 4, 1, 4, 4, 1, 4, 4, 3, 3, 1, 3, 3, 3}, "4 instead of 3 times a day (6 and 5 of"},
		"old days are ignored":       {[]int64{2, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 3, 3}, "2 instead of 3 times a day (1 and 0 of"},
		"only days without a factor": {[]int64{1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 3, 3}, "cannot tell"},
		"no data":                    {nil, "cannot tell"},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			db, databaseLocation := testutils.CreateDatabase(t)
			for i, factor := range test.factors {
				// 100 and 7 have no common divisor
				_, err := db.Exec(
					"INSERT INTO grafana_installs VALUES (strftime('%s', ?), '13-4', ?), (strftime('%s', ?), '12', ?)",
					installsNow.AddDate(0, 0, -i-1).Format("2006-01-02"), 100*factor,
					installsNow.AddDate(0, 0, -i-1).Format("2006-01-02"), 7*factor,
				)
				if err != nil {
					t.Fatalf("Received error: %s", err)
				}
			}

			err := CheckInstallsFactor(databaseLocation, installsNow)

			if test.expected == "" && err != nil {
				t.Errorf("Received error: %s", err)
			}
			if test.expected != "" && (err == nil || !strings.Contains(err.Error(), test.expected)) {
				t.Errorf("Expected an error with '%s'. Got: %v", test.expected, err)
			}
		})
	}
}
