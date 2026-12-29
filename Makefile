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

# the released binary, as golangci-lint advises against building it from source (which is also slow)
# the version is part of the path, so that a new version is downloaded after changing it
golangci_lint = bin/golangci-lint-$(GOLANGCI_LINT_VERSION)/golangci-lint
$(golangci_lint):
	@echo "Downloading golangci-lint $(GOLANGCI_LINT_VERSION)"
	@mkdir -p $(@D)
	@curl -sSfL -o $(@D).tar.gz https://github.com/golangci/golangci-lint/releases/download/$(GOLANGCI_LINT_VERSION)/golangci-lint-$(GOLANGCI_LINT_VERSION:v%=%)-$$(go env GOOS)-$$(go env GOARCH).tar.gz
	@tar -xzf $(@D).tar.gz -C $(@D) --strip-components=1

#: Run the linting tests
test-lint: $(golangci_lint)
	@echo "Linting Checks:"
	@$(golangci_lint) run ./... && echo "Linting passed!\n"

#: Run the unit tests
test-unit:
	go tool gotestsum --format testname -- -count=1 -cover ./...

#: Check the dependencies and the Go version for known vulnerabilities that affect the code
audit:
	go run golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION) ./...

#: Run all tests
test: test-lint test-unit

# log more details when running the commands by hand, can be changed with e.g. LOG_LEVEL=info make run-load-github
load_targets = run-load-grafana-downloads run-load-grafana-installs run-load-grafana-comparison run-load-github-releases run-load-github-traffic
$(load_targets) migrate-db: export LOG_LEVEL ?= debug

#: Load all data sets from Grafana (or only one of them, e.g. make run-load-grafana-installs)
run-load-grafana: run-load-grafana-downloads run-load-grafana-installs run-load-grafana-comparison

#: Load all data sets from GitHub (or only one of them, e.g. make run-load-github-traffic)
run-load-github: run-load-github-releases run-load-github-traffic

$(load_targets): run-%:
	go run ./pkg/crawler $(subst -, ,$*)

#: Create the file with the Dropbox credentials for the backup (asks for the app key and secret of a Dropbox app)
dropbox-login:
	go run ./pkg/dropbox_login

#: Add the cron jobs to the crontab, replacing the existing entries for this folder
configure-cron:
	./cron/configure.sh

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

#: Build for the raspberry and copy the executable, cron jobs and Grafana files (dashboards and configuration) to the host (the DB and tokens are not copied, except for .telegram_token), then update its database, cron jobs and Grafana
deploy: check-host-settings build-raspberry
	./scripts/deploy.sh

#: Run the initial installation (database and cron jobs) on the host
deploy-install: check-host-settings
	./scripts/deploy.sh --install
