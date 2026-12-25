package main

import (
	"fmt"
	"os"

	"github.com/caarlos0/env/v6"

	"grafana-plugin-loader/pkg/crawler_run"
	"grafana-plugin-loader/pkg/database"
	"grafana-plugin-loader/pkg/grafana"
	"grafana-plugin-loader/pkg/summary"
	"grafana-plugin-loader/pkg/utils"
)

type AppConfig struct {
	DatabaseLocation string `env:"DB_LOCATION" envDefault:"./plugin.db"`

	LogDestination  string `env:"LOG_DESTINATION" envDefault:"./load_grafana.log"`
	LogMaxSizeBytes int64  `env:"LOG_MAX_SIZE_BYTES" envDefault:"5000000"`
	LogLevel        string `env:"LOG_LEVEL" envDefault:"info"`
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
	run := crawler_run.New("load_grafana", appConfig.DatabaseLocation)
	logger = run.AttachTo(logger)

	logger.Info("app started")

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

	pluginData, err := grafana.GetPluginData()
	if err != nil {
		logger.Fatalf("Error: %s", err)
	}
	logger.Infof("downloaded data with %d items", len(pluginData.Items))

	err = grafana.SaveToDB(pluginData, appConfig.DatabaseLocation)
	if err != nil {
		logger.Fatalf("Error: %s", err)
	}
	logger.Info("inserted the data into the database")

	err = summary.RefreshGrafana(appConfig.DatabaseLocation)
	if err != nil {
		logger.Fatalf("Error: %s", err)
	}
	logger.Info("updated the daily summary")

	logger.Info("app finished")
	if err = run.Finish(); err != nil {
		logger.Warnf("this run is unfinished in the monitoring: %v", err)
	}

	_ = logger.Sync()
}
