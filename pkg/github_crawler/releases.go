package github_crawler

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/go-github/v93/github"

	"grafana-plugin-loader/pkg/database"
)

// the repository of the plugin
const (
	repositoryOwner = "fr-ser"
	repositoryName  = "grafana-sqlite-datasource"
)

// GetReleases returns all releases of the plugin
func GetReleases(ctx context.Context, client *github.Client) ([]*github.RepositoryRelease, error) {
	releases := []*github.RepositoryRelease{}
	options := &github.ListOptions{PerPage: 50}
	for {
		page, response, err := client.Repositories.ListReleases(ctx, repositoryOwner, repositoryName, options)
		if err != nil {
			return nil, fmt.Errorf("error during release retrieval: %w", err)
		}
		releases = append(releases, page...)

		if response.NextPage == 0 {
			return releases, nil
		}
		options.Page = response.NextPage
	}
}

// StoreReleases stores the download count for releases from Github in the SQLite database
func StoreReleases(releases []*github.RepositoryRelease, databaseLocation string) (err error) {
	db, err := database.Open(databaseLocation)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, db.Close()) }()

	for _, release := range releases {
		for _, asset := range release.Assets {
			_, err = db.Exec(
				`INSERT INTO github_releases (timestamp, tag, asset_name, downloads) VALUES (?, ?, ?, ?)`,
				time.Now().Unix(), release.TagName, asset.Name, asset.DownloadCount,
			)
			if err != nil {
				return fmt.Errorf("error inserting row: %w", err)
			}
		}
	}

	return nil
}
