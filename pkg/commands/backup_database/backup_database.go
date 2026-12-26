package main

import (
	"fmt"
	"os"

	"github.com/caarlos0/env/v6"

	"grafana-plugin-loader/pkg/backup"
	"grafana-plugin-loader/pkg/crawler_run"
	"grafana-plugin-loader/pkg/utils"
)

type AppConfig struct {
	DatabaseLocation string `env:"DB_LOCATION" envDefault:"./plugin.db"`

	LogDestination  string `env:"LOG_DESTINATION" envDefault:"./backup.log"`
	LogMaxSizeBytes int64  `env:"LOG_MAX_SIZE_BYTES" envDefault:"5000000"`
	LogLevel        string `env:"LOG_LEVEL" envDefault:"info"`

	// only the location, so that a missing file is reported in the log
	DropboxTokenLocation string `env:"DROPBOX_TOKEN" envDefault:"./.dropbox_token"`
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
	run := crawler_run.New("backup_database", appConfig.DatabaseLocation)
	logger = run.AttachTo(logger)

	logger.Info("app started")
	if err = run.Store(); err != nil {
		logger.Warnf("this run is missing in the monitoring: %v", err)
	}

	dropboxCredentials, err := backup.ReadDropboxCredentials(appConfig.DropboxTokenLocation)
	if err != nil {
		logger.Fatal(err)
	}

	err = backup.CheckDatabaseConsistency(appConfig.DatabaseLocation)
	if err != nil {
		logger.Fatal(err)
	}
	logger.Info("database is valid")

	err = backup.UploadDatabase(appConfig.DatabaseLocation, dropboxCredentials)
	if err != nil {
		logger.Fatal(err)
	}
	logger.Info("database uploaded")

	logger.Info("app finished")
	if err = run.Finish(); err != nil {
		logger.Warnf("this run is unfinished in the monitoring: %v", err)
	}

	_ = logger.Sync()
}
