package main

import (
	"context"
	"time"

	"github.com/google/go-github/v93/github"
	"go.uber.org/zap"

	"grafana-plugin-loader/pkg/backup"
	"grafana-plugin-loader/pkg/github_crawler"
	"grafana-plugin-loader/pkg/grafana"
	"grafana-plugin-loader/pkg/summary"
	"grafana-plugin-loader/pkg/utils"
)

// githubTimeout is the limit for a single request, as the client waits forever by default
const githubTimeout = 30 * time.Second

func loadGrafanaDownloads(config AppConfig, logger *zap.SugaredLogger) error {
	pluginData, err := grafana.GetPluginData()
	if err != nil {
		return err
	}
	logger.Infof("downloaded data with %d items", len(pluginData.Items))

	if err = grafana.SaveToDB(pluginData, config.DatabaseLocation); err != nil {
		return err
	}
	logger.Info("inserted the data into the database")

	if err = summary.RefreshGrafana(config.DatabaseLocation); err != nil {
		return err
	}
	logger.Info("updated the daily summary")
	return nil
}

func loadGrafanaInstalls(config AppConfig, logger *zap.SugaredLogger) error {
	token, err := utils.ReadToken(config.GrafanaTokenLocation)
	if err != nil {
		return err
	}
	count, err := grafana.UpdateInstalls(token, config.DatabaseLocation, time.Now())
	if err != nil {
		return err
	}
	logger.Infof("stored %d rows of the installs by Grafana version", count)

	if err = summary.RefreshInstalls(config.DatabaseLocation); err != nil {
		return err
	}
	logger.Info("updated the daily summary")

	// after everything is stored, as the other days are still fine
	return summary.CheckInstalls(config.DatabaseLocation)
}

func loadGrafanaComparison(config AppConfig, logger *zap.SugaredLogger) error {
	counts, err := grafana.UpdateComparison(config.DatabaseLocation, time.Now())
	if err != nil {
		return err
	}
	logger.Infof("stored the active installs of the compared plugins (counted %d times today)", counts)
	return nil
}

func loadGithubReleases(config AppConfig, logger *zap.SugaredLogger) error {
	// the releases are public, so they do not depend on a valid token
	client, err := github.NewClient(github.WithTimeout(githubTimeout))
	if err != nil {
		return err
	}
	releases, err := github_crawler.GetReleases(context.Background(), client)
	if err != nil {
		return err
	}
	logger.Infof("downloaded %d releases", len(releases))

	if err = github_crawler.StoreReleases(releases, config.DatabaseLocation); err != nil {
		return err
	}
	logger.Info("stored the releases")

	if err = summary.RefreshGithubReleases(config.DatabaseLocation); err != nil {
		return err
	}
	logger.Info("updated the daily summary")
	return nil
}

func loadGithubTraffic(config AppConfig, logger *zap.SugaredLogger) error {
	token, err := utils.ReadToken(config.GithubTokenLocation)
	if err != nil {
		return err
	}
	client, err := github.NewClient(github.WithAuthToken(token), github.WithTimeout(githubTimeout))
	if err != nil {
		return err
	}
	views, err := github_crawler.GetTrafficViews(context.Background(), client)
	if err != nil {
		return err
	}
	logger.Infof("downloaded the traffic views of %d days", len(views))

	if err = github_crawler.StoreTrafficViews(views, config.DatabaseLocation); err != nil {
		return err
	}
	logger.Info("stored the traffic views")
	return nil
}

func backupDatabase(config AppConfig, logger *zap.SugaredLogger) error {
	credentials, err := backup.ReadDropboxCredentials(config.DropboxTokenLocation)
	if err != nil {
		return err
	}
	if err = backup.CheckDatabaseConsistency(config.DatabaseLocation); err != nil {
		return err
	}
	logger.Info("database is valid")

	if err = backup.UploadDatabase(config.DatabaseLocation, credentials); err != nil {
		return err
	}
	logger.Info("database uploaded")
	return nil
}

// refreshSummaries fills new summary tables right after the migration instead of after the next crawl
func refreshSummaries(config AppConfig, logger *zap.SugaredLogger) error {
	if err := summary.RefreshGrafana(config.DatabaseLocation); err != nil {
		return err
	}
	if err := summary.RefreshInstalls(config.DatabaseLocation); err != nil {
		return err
	}
	if err := summary.RefreshGithubReleases(config.DatabaseLocation); err != nil {
		return err
	}
	logger.Info("updated the daily summaries")
	return nil
}
