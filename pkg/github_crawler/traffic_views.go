package github_crawler

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/go-github/v93/github"

	"grafana-plugin-loader/pkg/database"
)

// GetTrafficViews returns the page views of the past 14 days. The client needs a token with access to the repository.
func GetTrafficViews(ctx context.Context, client *github.Client) ([]*github.TrafficData, error) {
	traffic, _, err := client.Repositories.ListTrafficViews(ctx, repositoryOwner, repositoryName, nil)
	if err != nil {
		return nil, fmt.Errorf("error during traffic view retrieval: %w", err)
	}
	return traffic.Views, nil
}

// StoreTrafficViews stores page views from Github in the SQLite database
func StoreTrafficViews(views []*github.TrafficData, databaseLocation string) (err error) {
	db, err := database.Open(databaseLocation)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, db.Close()) }()

	for _, item := range views {
		_, err = db.Exec(
			`INSERT INTO github_traffic_views (timestamp, count, uniques) VALUES (?, ?, ?)
			ON CONFLICT(timestamp) DO UPDATE SET count=excluded.count, uniques = excluded.uniques`,
			item.Timestamp.Unix(), item.Count, item.Uniques,
		)
		if err != nil {
			return fmt.Errorf("error inserting row: %w", err)
		}
	}

	return nil
}
