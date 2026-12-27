# matches all existing files, so that a file or folder with the name of a target (e.g. build) does not stop it from running
.PHONY: *

# prints the targets that have a comment starting with "#:" in the line above
help:
	@awk '/^#: / { text = substr($$0, 4); next } \
		text && /^[a-zA-Z0-9_-]+:/ { sub(/:.*/, ""); printf "%-22s %s\n", $$0, text } \
		{ text = "" }' Makefile

GOLANGCI_LINT_VERSION = v2.16.0
GOVULNCHECK_VERSION = v1.11.0

#: Install go dependencies
install-dependencies:
	go mod download
	go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)

#: Run the linting tests
test-lint:
	@echo "Linting Checks:"
	@golangci-lint run ./... && echo "Linting passed!\n"

#: Run the unit tests
test-unit:
	go tool gotestsum --format testname -- -count=1 -cover ./...

#: Check the dependencies and the Go version for known vulnerabilities that affect the code
audit:
	go run golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION) ./...

#: Run all tests
test: test-lint test-unit

# log more details when running the commands by hand, can be changed with e.g. LOG_LEVEL=info make run-load-github
load_targets = run-load-grafana-downloads run-load-grafana-installs run-load-github-releases run-load-github-traffic
$(load_targets) migrate-db: export LOG_LEVEL ?= debug

#: Load all data sets from Grafana (or only one of them, e.g. make run-load-grafana-installs)
run-load-grafana: run-load-grafana-downloads run-load-grafana-installs

#: Load all data sets from GitHub (or only one of them, e.g. make run-load-github-traffic)
run-load-github: run-load-github-releases run-load-github-traffic

$(load_targets): run-%:
	go run ./pkg/crawler $(subst -, ,$*)

#: Create the file with the Dropbox credentials for the backup (asks for the app key and secret of a Dropbox app)
dropbox-login:
	go run ./pkg/dropbox_login

# One job per data set, so that they do not affect each other. Not at the same time, as the device has little memory.
# It stops if the crontab cannot be read, as it would otherwise delete all other cron jobs. Having no crontab yet is fine.
#: Add the commands to the crontab, replacing the existing entries for this folder
configure-cron:
	@current=$$(crontab -l 2>/dev/null) || { \
		error=$$(LC_ALL=C crontab -l 2>&1 >/dev/null); \
		case "$$error" in \
			*"no crontab for "*) current= ;; \
			*) echo "did not change the cron jobs, as reading them failed: $$error" >&2; exit 1 ;; \
		esac; \
	}; \
	([ -z "$$current" ] || printf '%s\n' "$$current" | grep -vF "cd $${PWD} && ./build/"; \
		echo "0 3 * * * cd $${PWD} && ./build/crawler load grafana downloads"; \
		echo "5 3 * * * cd $${PWD} && ./build/crawler load grafana installs"; \
		echo "10 3 * * * cd $${PWD} && ./build/crawler load github releases"; \
		echo "15 3 * * * cd $${PWD} && ./build/crawler load github traffic"; \
		echo "0 4 * * * cd $${PWD} && ./build/crawler backup") | crontab -
	@echo "updated the cron jobs"

#: Update the cron jobs if this folder has some already (used by the deployment)
update-cron:
	@if crontab -l | grep -qF "cd $${PWD} && ./build/"; then $(MAKE) --no-print-directory configure-cron; \
		else echo "skipped the cron jobs, as make configure-cron never ran in this folder"; fi

# Used by the deployment with REQUIRE_FULL_SETUP. The new files are still in the folder .deploy at that point.
check-setup:
	@crontab -l | grep -qF "cd $${PWD} && ./build/" || \
		{ echo "there are no cron jobs for this folder: run make configure-cron on this machine" >&2; exit 1; }
	@./.deploy/grafana/configure.sh --check

#: Set up the Grafana server on this machine: settings, data source, dashboards and alert of this folder (needs sudo)
configure-grafana:
	./grafana/configure.sh

#: Create the database or update it to the latest version (locally)
migrate-db:
	go run ./pkg/crawler migrate

#: perform all initial steps to setup the tool on a new machine
install-configure: configure-cron
	./build/crawler migrate

#: builds the executable for the local and raspberry pi zero architecture
build: build-local build-raspberry

#: builds the executable for the local architecture
build-local:
	go build -o build/crawler ./pkg/crawler

#: builds the executable for the raspberry pi zero architecture
build-raspberry:
	GOOS=linux GOARCH=arm GOARM=5 go build -o build/crawler_linux_arm5 ./pkg/crawler

# stops before anything is built or changed in the wrong folder
missing_host_settings = $(strip $(foreach name,HOST_IP HOST_USER HOST_DIR,$(if $($(name)),,$(name))))
check-host-settings:
	$(if $(missing_host_settings),$(error $(missing_host_settings) not set, see docs/host_setup.md))

#: Open an interactive ssh session on the host machine
ssh: check-host-settings
	ssh $(HOST_USER)@$(HOST_IP)

# stop after about 30 seconds without an answer from the host instead of waiting for minutes
ssh_options = -o ConnectTimeout=30 -o ServerAliveInterval=10 -o ServerAliveCountMax=3
files_to_deploy = build/crawler_linux_arm5 Makefile grafana $(wildcard .telegram_token)

# Everything uses a single connection, as every additional login can fail.
# The files are unpacked to the folder .deploy first, so that an interrupted copy does not break the installation.
# The folder grafana comes after the database, as the dashboards need its latest version. It is replaced to also remove deleted dashboards.
# With REQUIRE_FULL_SETUP (used by GitHub Actions) it fails before it changes the installation instead of skipping the cron jobs or Grafana.
# pipefail (needs bash) also fails the deployment if a file to copy is missing
deploy: SHELL = bash
#: Build for the raspberry and copy the executable, Grafana files (dashboards and configuration) and Makefile to the host (the DB and tokens are not copied, except for .telegram_token), then update its database, cron jobs and Grafana
deploy: check-host-settings build-raspberry
	set -o pipefail; tar -czf - $(files_to_deploy) | ssh $(ssh_options) $(HOST_USER)@$(HOST_IP) 'set -e; \
		mkdir -p $(HOST_DIR)/build $(HOST_DIR)/.deploy; \
		cd $(HOST_DIR); \
		rm -rf .deploy/grafana .deploy/.telegram_token; \
		tar -xzf - -C .deploy; \
		$(if $(REQUIRE_FULL_SETUP),make --no-print-directory -f .deploy/Makefile check-setup;) \
		mv -f .deploy/build/crawler_linux_arm5 build/crawler; \
		mv -f .deploy/Makefile .; \
		if [ -e .deploy/.telegram_token ]; then mv -f .deploy/.telegram_token .; fi; \
		echo "copied all files"; \
		./build/crawler migrate; \
		make --no-print-directory update-cron; \
		rm -rf grafana; \
		mv .deploy/grafana .; \
		echo "updated the dashboards"; \
		./grafana/configure.sh --if-changed'

#: Run the initial installation (database and cron jobs) on the host
deploy-install: check-host-settings
	ssh $(ssh_options) $(HOST_USER)@$(HOST_IP) 'cd $(HOST_DIR) && make install-configure'
