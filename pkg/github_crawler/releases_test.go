package github_crawler

import (
	"database/sql"
	"math"
	"testing"
	"time"

	"github.com/google/go-github/v43/github"

	"grafana-plugin-loader/pkg/testutils"
)

func strPointer(x string) *string {
	return &x
}

// assertStoredReleases compares the stored rows (ordered by orderBy) with the expected releases.
// Every expected release must have exactly one asset, as the database has one row per asset.
func assertStoredReleases(t *testing.T, db *sql.DB, orderBy string, now int64, expected []*github.RepositoryRelease) {
	t.Helper()
	rows, err := db.Query(
		"SELECT timestamp, tag, asset_name, downloads FROM github_releases ORDER BY " + orderBy,
	)
	if err != nil {
		t.Fatalf("Received error: %s", err)
	}
	defer rows.Close()

	count := 0
	for rows.Next() {
		if count >= len(expected) {
			t.Fatalf("Got more than the expected %d rows", len(expected))
		}
		want := expected[count]
		count++

		var timestamp int64
		item := github.RepositoryRelease{Assets: []*github.ReleaseAsset{{}}}
		err = rows.Scan(&timestamp, &item.TagName, &item.Assets[0].Name, &item.Assets[0].DownloadCount)
		if err != nil {
			t.Fatalf("Received error: %s", err)
		}

		// as the content contains a timestamp we cannot "naively" compare for whole struct equality
		if math.Abs(float64(now-timestamp)) > 1 {
			t.Errorf("Expected timestamp of roughly %+v. Got: %+v", now, timestamp)
		}
		if *item.TagName != *want.TagName {
			t.Errorf("Expected tag of %+v. Got: %+v", *want.TagName, *item.TagName)
		}
		if *item.Assets[0].Name != *want.Assets[0].Name {
			t.Errorf("Expected asset name of %+v. Got: %+v", *want.Assets[0].Name, *item.Assets[0].Name)
		}
		if *item.Assets[0].DownloadCount != *want.Assets[0].DownloadCount {
			t.Errorf("Expected asset DownloadCount of %+v. Got: %+v", *want.Assets[0].DownloadCount, *item.Assets[0].DownloadCount)
		}
	}
	if err = rows.Err(); err != nil {
		t.Fatalf("Received error: %s", err)
	}
	if count != len(expected) {
		t.Errorf("Expected %d rows. Got: %d", len(expected), count)
	}
}

func TestGetAndStoreReleasesMultiReleases(t *testing.T) {
	db, databaseLocation := testutils.CreateDatabase(t)

	testReleases := []*github.RepositoryRelease{
		{
			TagName: strPointer("1.0.0"),
			Assets:  []*github.ReleaseAsset{{Name: strPointer("asset.zip"), DownloadCount: intPointer(5)}},
		},
		{
			TagName: strPointer("1.1.0"),
			Assets:  []*github.ReleaseAsset{{Name: strPointer("asset.zip"), DownloadCount: intPointer(7)}},
		},
	}

	now := time.Now().Unix()
	err := StoreReleases(testReleases, databaseLocation)
	if err != nil {
		t.Fatalf("Received error: %s", err)
	}

	assertStoredReleases(t, db, "tag ASC", now, testReleases)
}

func TestGetAndStoreReleasesMultiAssets(t *testing.T) {
	db, databaseLocation := testutils.CreateDatabase(t)

	testReleases := []*github.RepositoryRelease{
		{
			TagName: strPointer("1.0.0"),
			Assets: []*github.ReleaseAsset{
				{Name: strPointer("asset1.zip"), DownloadCount: intPointer(5)},
				{Name: strPointer("asset2.zip"), DownloadCount: intPointer(7)},
			},
		},
	}

	// as the database has one row per asset, we use the below structure for the comparison
	expectedStoredReleases := []*github.RepositoryRelease{
		{
			TagName: strPointer("1.0.0"),
			Assets:  []*github.ReleaseAsset{{Name: strPointer("asset1.zip"), DownloadCount: intPointer(5)}},
		},
		{
			TagName: strPointer("1.0.0"),
			Assets:  []*github.ReleaseAsset{{Name: strPointer("asset2.zip"), DownloadCount: intPointer(7)}},
		},
	}

	now := time.Now().Unix()
	err := StoreReleases(testReleases, databaseLocation)
	if err != nil {
		t.Fatalf("Received error: %s", err)
	}

	assertStoredReleases(t, db, "asset_name ASC", now, expectedStoredReleases)
}

func TestGetAndStoreReleasesWithoutAssets(t *testing.T) {
	db, databaseLocation := testutils.CreateDatabase(t)

	testReleases := []*github.RepositoryRelease{{TagName: strPointer("1.0.0")}}

	err := StoreReleases(testReleases, databaseLocation)
	if err != nil {
		t.Fatalf("Received error: %s", err)
	}

	assertStoredReleases(t, db, "tag ASC", 0, nil)
}
