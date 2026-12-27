package github_crawler

import (
	"reflect"
	"testing"
	"time"

	"github.com/google/go-github/v93/github"

	"grafana-plugin-loader/pkg/testutils"
)

func TestGetAndStoreTrafficViews(t *testing.T) {
	db, databaseLocation := testutils.CreateDatabase(t)

	testViews := []*github.TrafficData{
		{Count: new(33), Uniques: new(22), Timestamp: &github.Timestamp{Time: time.Unix(123456789, 0)}},
		{Count: new(55), Uniques: new(44), Timestamp: &github.Timestamp{Time: time.Unix(223456789, 0)}},
	}

	err := StoreTrafficViews(testViews, databaseLocation)

	if err != nil {
		t.Errorf("Received error: %s", err)
	}

	rows, err := db.Query(
		"SELECT timestamp, count, uniques FROM github_traffic_views ORDER BY timestamp ASC",
	)
	if err != nil {
		t.Fatalf("Received error: %s", err)
	}
	defer func() { testutils.CheckError(t, rows.Close()) }()
	storedViews := []*github.TrafficData{}

	for rows.Next() {
		var timestamp int64
		item := github.TrafficData{}
		if err = rows.Scan(&timestamp, &item.Count, &item.Uniques); err != nil {
			t.Fatalf("Received error: %s", err)
		}

		item.Timestamp = &github.Timestamp{Time: time.Unix(timestamp, 0)}

		storedViews = append(storedViews, &item)
	}
	if err = rows.Err(); err != nil {
		t.Fatalf("Received error: %s", err)
	}

	if !reflect.DeepEqual(storedViews, testViews) {
		t.Errorf("Expected %+v items. Got: %+v", testViews, storedViews)
	}
}

func TestGetAndStoreTrafficViewsUpdate(t *testing.T) {
	db, databaseLocation := testutils.CreateDatabase(t)
	_, err := db.Exec(
		"INSERT INTO github_traffic_views (timestamp, count, uniques) VALUES (123, 2, 1)",
	)
	if err != nil {
		t.Fatalf("Received error: %s", err)
	}

	testViews := []*github.TrafficData{
		{Count: new(33), Uniques: new(22), Timestamp: &github.Timestamp{Time: time.Unix(123, 0)}},
		{Count: new(55), Uniques: new(44), Timestamp: &github.Timestamp{Time: time.Unix(456, 0)}},
	}

	err = StoreTrafficViews(testViews, databaseLocation)

	if err != nil {
		t.Errorf("Received error: %s", err)
	}

	rows, err := db.Query(
		"SELECT timestamp, count, uniques FROM github_traffic_views ORDER BY timestamp ASC",
	)
	if err != nil {
		t.Fatalf("Received error: %s", err)
	}
	defer func() { testutils.CheckError(t, rows.Close()) }()
	storedViews := []*github.TrafficData{}

	for rows.Next() {
		var timestamp int64
		item := github.TrafficData{}
		if err = rows.Scan(&timestamp, &item.Count, &item.Uniques); err != nil {
			t.Fatalf("Received error: %s", err)
		}

		item.Timestamp = &github.Timestamp{Time: time.Unix(timestamp, 0)}

		storedViews = append(storedViews, &item)
	}
	if err = rows.Err(); err != nil {
		t.Fatalf("Received error: %s", err)
	}

	if !reflect.DeepEqual(storedViews, testViews) {
		t.Errorf("Expected %+v items. Got: %+v", testViews, storedViews)
	}
}
