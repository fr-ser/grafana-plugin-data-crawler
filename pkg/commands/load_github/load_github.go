package main

import (
	"context"
	"fmt"
	"os"

	"github.com/caarlos0/env/v6"
	"github.com/google/go-github/v93/github"

	"grafana-plugin-loader/pkg/crawler_run"
	"grafana-plugin-loader/pkg/database"
	"grafana-plugin-loader/pkg/github_crawler"
	"grafana-plugin-loader/pkg/summary"
	"grafana-plugin-loader/pkg/utils"
)

type AppConfig struct {
	DatabaseLocation string `env:"DB_LOCATION" envDefault:"./plugin.db"`

	LogDestination  string `env:"LOG_DESTINATION" envDefault:"./load_github.log"`
	LogMaxSizeBytes int64  `env:"LOG_MAX_SIZE_BYTES" envDefault:"5000000"`
	LogLevel        string `env:"LOG_LEVEL" envDefault:"info"`

	// only the location, so that a missing file is reported in the log
	GithubTokenLocation string `env:"GITHUB_TOKEN" envDefault:"./.github_token"`
}

func loadConfig() (config AppConfig, err error) {
	if err := env.Parse(&config); err != nil {
		return config, fmt.Errorf("error loading configuration: %v", err)
	}

	return config, nil
}

func main() {
	appConfig, err := loadConfig()
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}

	logger, err := utils.GetLogger(appConfig.LogDestination, appConfig.LogMaxSizeBytes, appConfig.LogLevel)
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	run := crawler_run.New("load_github", appConfig.DatabaseLocation)
	logger = run.AttachTo(logger)

	logger.Info("app started")

	githubToken, err := utils.ReadToken(appConfig.GithubTokenLocation)
	if err != nil {
		logger.Fatal(err)
	}

	oldVersion, newVersion, err := database.Migrate(appConfig.DatabaseLocation)
	if err != nil {
		logger.Fatalf("error migrating the database: %v", err)
	}
	if oldVersion != newVersion {
		logger.Infof("migrated the database from version %d to %d", oldVersion, newVersion)
	}
	if err = run.Store(); err != nil {
		logger.Warnf("this run is missing in the monitoring: %v", err)
	}

	ctx := context.Background()

	client, err := github.NewClient(github.WithAuthToken(githubToken))
	if err != nil {
		logger.Fatalf("error creating the github client: %v", err)
	}

	pages, _, err := client.Repositories.ListTrafficViews(ctx, "fr-ser", "grafana-sqlite-datasource", nil)
	if err != nil {
		logger.Fatalf("error during traffic view retrieval: %v", err)
	}
	logger.Info("Traffic Views downloaded")

	err = github_crawler.StoreTrafficViews(pages.Views, appConfig.DatabaseLocation)
	if err != nil {
		logger.Fatalf("%v", err)
	}
	logger.Info("Traffic Views stored")

	listOptions := &github.ListOptions{PerPage: 50}
	for {
		releases, resp, err := client.Repositories.ListReleases(ctx, "fr-ser", "grafana-sqlite-datasource", listOptions)
		if err != nil {
			logger.Fatalf("error during release retrieval: %v", err)
		}
		logger.Infof("Releases downloaded. Page %v", listOptions.Page)

		err = github_crawler.StoreReleases(releases, appConfig.DatabaseLocation)
		if err != nil {
			logger.Fatalf("%v", err)
		}
		logger.Infof("Releases stored. Count %d", len(releases))

		if resp.NextPage == 0 {
			break
		}
		listOptions.Page = resp.NextPage
	}

	err = summary.RefreshGithubReleases(appConfig.DatabaseLocation)
	if err != nil {
		logger.Fatalf("%v", err)
	}
	logger.Info("updated the daily summary")

	logger.Info("app finished")
	if err = run.Finish(); err != nil {
		logger.Warnf("this run is unfinished in the monitoring: %v", err)
	}

	_ = logger.Sync()
}
