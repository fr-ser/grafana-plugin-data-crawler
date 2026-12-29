// The crawler is a single executable. Its arguments select what it does, e.g. "crawler load grafana downloads".
package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/caarlos0/env/v6"
	"go.uber.org/zap"

	"grafana-plugin-loader/pkg/crawler_run"
	"grafana-plugin-loader/pkg/database"
	"grafana-plugin-loader/pkg/utils"
)

type AppConfig struct {
	DatabaseLocation string `env:"DB_LOCATION" envDefault:"./plugin.db"`

	LogDestination  string `env:"LOG_DESTINATION"` // the default depends on the command
	LogMaxSizeBytes int64  `env:"LOG_MAX_SIZE_BYTES" envDefault:"5000000"`
	LogLevel        string `env:"LOG_LEVEL" envDefault:"info"`

	// only the locations, so that a missing file is reported in the log and only by the commands that need it
	GrafanaTokenLocation string `env:"GRAFANA_TOKEN" envDefault:"./.grafana_token"`
	GithubTokenLocation  string `env:"GITHUB_TOKEN" envDefault:"./.github_token"`
	DropboxTokenLocation string `env:"DROPBOX_TOKEN" envDefault:"./.dropbox_token"`
}

// A command does one thing, e.g. load a single data set, so that a failure does not affect anything else
type command struct {
	arguments   string
	name        string // of its runs in the database (used by the dashboards) and of its log file
	description string
	migrates    bool // whether it updates the database first
	execute     func(config AppConfig, logger *zap.SugaredLogger) error
}

var commands = []command{
	{"load grafana downloads", "load_grafana_downloads", "downloads per plugin version (public)", true, loadGrafanaDownloads},
	{"load grafana installs", "load_grafana_installs", "installs per Grafana version (needs a token)", true, loadGrafanaInstalls},
	{"load grafana comparison", "load_grafana_comparison", "active installs compared with other plugins (public)", true, loadGrafanaComparison},
	{"load github releases", "load_github_releases", "downloads per release (public)", true, loadGithubReleases},
	{"load github traffic", "load_github_traffic", "page views of the repository (needs a token)", true, loadGithubTraffic},
	{"backup", "backup_database", "upload the database to Dropbox (needs a token)", false, backupDatabase},
	{"migrate", "migrate_database", "create the database or update it to the latest version", true, refreshSummaries},
}

func findCommand(arguments []string) (command, error) {
	for _, command := range commands {
		if strings.Join(arguments, " ") == command.arguments {
			return command, nil
		}
	}

	var usage strings.Builder
	usage.WriteString("expected one of these commands:\n")
	for _, command := range commands {
		fmt.Fprintf(&usage, "  %-24s%s\n", command.arguments, command.description)
	}
	return command{}, fmt.Errorf("%s", usage.String())
}

func loadConfig(command command) (config AppConfig, err error) {
	if err := env.Parse(&config); err != nil {
		return config, fmt.Errorf("error loading configuration: %w", err)
	}
	if config.LogDestination == "" {
		config.LogDestination = "./" + command.name + ".log"
	}
	return config, nil
}

func main() {
	command, err := findCommand(os.Args[1:])
	if err != nil {
		fmt.Fprint(os.Stderr, err)
		os.Exit(2)
	}
	config, err := loadConfig(command)
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	logger, err := utils.GetLogger(config.LogDestination, config.LogMaxSizeBytes, config.LogLevel)
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}

	run := crawler_run.New(command.name, config.DatabaseLocation)
	logger = run.AttachTo(logger)
	logger.Info("app started")

	if command.migrates {
		if err = migrate(config, logger); err != nil {
			logger.Fatal(err)
		}
	}
	if err = run.Store(); err != nil {
		logger.Warnf("this run is missing in the monitoring: %v", err)
	}

	// a fatal line also marks the run as failed
	if err = command.execute(config, logger); err != nil {
		logger.Fatal(err)
	}

	logger.Info("app finished")
	if err = run.Finish(); err != nil {
		logger.Warnf("this run is unfinished in the monitoring: %v", err)
	}
}

func migrate(config AppConfig, logger *zap.SugaredLogger) error {
	oldVersion, newVersion, err := database.Migrate(config.DatabaseLocation)
	if err != nil {
		return fmt.Errorf("error migrating the database: %w", err)
	}
	if oldVersion != newVersion {
		logger.Infof("migrated the database from version %d to %d", oldVersion, newVersion)
	}
	return nil
}
