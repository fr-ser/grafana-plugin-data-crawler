package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"go.uber.org/zap"
)

func TestFindCommand(t *testing.T) {
	command, err := findCommand([]string{"load", "grafana", "installs"})
	if err != nil {
		t.Fatalf("Received error: %s", err)
	}
	if command.name != "load_grafana_installs" {
		t.Errorf("Unexpected command: %s", command.name)
	}

	for _, arguments := range [][]string{{}, {"load"}, {"load", "grafana"}, {"backup", "now"}, {"--help"}} {
		// the error lists the commands
		if _, err = findCommand(arguments); err == nil || !strings.Contains(err.Error(), "load github traffic") {
			t.Errorf("Expected an error with the commands for %v. Got: %v", arguments, err)
		}
	}
}

func TestLogDestination(t *testing.T) {
	command, err := findCommand([]string{"backup"})
	if err != nil {
		t.Fatalf("Received error: %s", err)
	}
	for value, expected := range map[string]string{"": "./backup_database.log", "/tmp/other.log": "/tmp/other.log"} {
		t.Setenv("LOG_DESTINATION", value)
		config, err := loadConfig(command)
		if err != nil {
			t.Fatalf("Received error: %s", err)
		}
		if config.LogDestination != expected {
			t.Errorf("Expected '%s'. Got: %s", expected, config.LogDestination)
		}
	}
}

// TestMissingTokens checks that the commands with a token fail without it, before they send or store anything
func TestMissingTokens(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	config := AppConfig{GrafanaTokenLocation: missing, GithubTokenLocation: missing, DropboxTokenLocation: missing}
	for _, arguments := range []string{"load grafana installs", "load github traffic", "backup"} {
		command, err := findCommand(strings.Fields(arguments))
		if err != nil {
			t.Fatalf("Received error: %s", err)
		}
		if err = command.execute(config, zap.NewNop().Sugar()); err == nil || !strings.Contains(err.Error(), missing) {
			t.Errorf("Expected '%s' to report the missing file. Got: %v", arguments, err)
		}
	}
}

// TestCommandsAreUsed checks that no command is forgotten in the cron jobs and the dashboards
func TestCommandsAreUsed(t *testing.T) {
	read := func(location string) string {
		content, err := os.ReadFile("../../" + location)
		if err != nil {
			t.Fatalf("Received error: %s", err)
		}
		return string(content)
	}
	cronJobs := read("cron/configure.sh")
	monitoring := read("grafana/dashboards/crawler_dashboard.json")
	weekly := read("grafana/dashboards/weekly_dashboard.json")

	jobs := 0
	for _, command := range commands {
		if !strings.Contains(monitoring, command.name) {
			t.Errorf("Expected '%s' in the crawler dashboard", command.name)
		}
		if command.name == "migrate_database" {
			continue // only runs with a deployment
		}
		jobs++
		if !strings.Contains(cronJobs, "* * * ${prefix}crawler "+command.arguments+"\n") {
			t.Errorf("Expected a cron job for '%s'", command.arguments)
		}
		if !strings.Contains(weekly, "'"+command.name+"'") {
			t.Errorf("Expected '%s' in the weekly dashboard", command.name)
		}
	}
	if found := len(regexp.MustCompile(`\* \* \* \$\{prefix\}`).FindAllString(cronJobs, -1)); found != jobs {
		t.Errorf("Expected %d cron jobs. Got: %d", jobs, found)
	}
}
