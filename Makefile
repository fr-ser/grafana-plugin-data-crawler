.PHONY: build

help:
	@grep -B1 -E "^[a-zA-Z0-9_-]+\:([^\=]|$$)" Makefile \
		| grep -v -- -- \
		| sed 'N;s/\n/###/' \
		| sed -n 's/^#: \(.*\)###\(.*\):.*/\2:###\1/p' \
		| column -t  -s '###'

GOLANGCI_LINT_VERSION = v2.16.0
GOVULNCHECK_VERSION = v1.11.0

#: Install go dependencies
install-dependencies:
	go mod download
	@echo Installing tools from tools.go
	@cat tools.go | grep _ | awk -F'"' '{print $$2}' | xargs -tI % go install %
	go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)

#: Run the linting tests
test-lint:
	@echo "Linting Checks:"
	@golangci-lint run ./... && echo "Linting passed!\n"

#: Run the unit tests
test-unit:
	gotestsum --format testname -- -count=1 -cover ./...

#: Check the dependencies and the Go version for known vulnerabilities that affect the code
audit:
	go run golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION) ./...

#: Run all tests
test: test-lint test-unit

# log more details when running the commands by hand, can be changed with e.g. LOG_LEVEL=info make run-load-github
run-load-grafana run-load-github migrate-db: export LOG_LEVEL ?= debug

#: Run the command to load data from Grafana
run-load-grafana:
	go run ./pkg/commands/load_grafana/load_grafana.go

#: Run the command to load data from Github
run-load-github:
	go run ./pkg/commands/load_github/load_github.go

#: Create the file with the Dropbox credentials for the backup (asks for the app key and secret of a Dropbox app)
dropbox-login:
	go run ./pkg/dropbox_login

#: Add the commands to the crontab
configure-cron:
	(crontab -l ; echo "0 3 * * * cd $${PWD} && ./build/load_grafana") | sort - | uniq - | crontab -
	(crontab -l ; echo "0 3 * * * cd $${PWD} && ./build/load_github") | sort - | uniq - | crontab -
	(crontab -l ; echo "0 4 * * * cd $${PWD} && ./build/backup_database") | sort - | uniq - | crontab -

grafana_provisioning = /etc/grafana/provisioning
grafana_service_settings = /etc/systemd/system/grafana-server.service.d
grafana_provisioning_files = datasources/plugin-data-crawler.yaml dashboards/plugin-data-crawler.yaml alerting/plugin-data-crawler.json

#: Set up the Grafana server on this machine: settings, data source, dashboards and alert of this folder (needs sudo)
configure-grafana:
	for f in $(grafana_provisioning_files); do \
		sed 's#CRAWLER_DIR#$(CURDIR)#' grafana/provisioning/$$f | sudo tee $(grafana_provisioning)/$$f >/dev/null || exit 1; \
	done
	sudo mkdir -p $(grafana_service_settings)
	sudo install -m 644 grafana/grafana-server.conf $(grafana_service_settings)/plugin-data-crawler.conf
	sudo systemctl daemon-reload
	sudo systemctl restart grafana-server

# Restarting Grafana takes a while, so this only does it for changes or if Grafana is not running,
# e.g. as the last restart failed. It uses sudo -n, as nobody can enter a password
# in a deployment.
#: Run configure-grafana again if the files in grafana/ changed (part of the deployment, does nothing if it never ran)
update-grafana:
	@if [ ! -e $(grafana_provisioning)/dashboards/plugin-data-crawler.yaml ]; then \
		echo "skipped the Grafana configuration, as make configure-grafana never ran on this machine"; exit 0; \
	fi; \
	if ! sudo -n true; then \
		echo "sudo needs a password: run make configure-grafana on this machine if the files in grafana/ changed"; exit 0; \
	fi; \
	changed=; \
	for f in $(grafana_provisioning_files); do \
		sed 's#CRAWLER_DIR#$(CURDIR)#' grafana/provisioning/$$f | sudo -n cmp -s - $(grafana_provisioning)/$$f || changed=yes; \
	done; \
	sudo -n cmp -s grafana/grafana-server.conf $(grafana_service_settings)/plugin-data-crawler.conf || changed=yes; \
	systemctl is-active --quiet grafana-server || changed=yes; \
	if [ -z "$$changed" ]; then echo "the Grafana configuration did not change"; exit 0; fi; \
	$(MAKE) configure-grafana && echo "updated the Grafana configuration"

#: Create the database or update it to the latest version (locally)
migrate-db:
	go run ./pkg/commands/migrate_database

#: perform all initial steps to setup the tool on a new machine
install-configure: configure-cron
	./build/migrate_database

commands_to_build = $(subst pkg/commands/,,$(wildcard pkg/commands/*))
#: builds executable files for the local and respberry pi zero architecture
build: build-local build-raspberry

build_prefixed_commands = $(addprefix build-,$(commands_to_build))
#: builds executable files for the commands for the local architecture
build-local: $(build_prefixed_commands)

$(build_prefixed_commands): build-%:
	@rm -f build/$*
	go build -o build/$* ./pkg/commands/$*

build_raspberry_prefixed_commands = $(addprefix build-raspberry-,$(commands_to_build))
#: builds executable files for the commands for the raspberry pi zero architecture
build-raspberry: $(build_raspberry_prefixed_commands)

$(build_raspberry_prefixed_commands): build-raspberry-%:
	@rm -f build/$*_linux_arm5
	GOOS=linux GOARCH=arm GOARM=5 go build -o build/$*_linux_arm5 ./pkg/commands/$*

#: Open an interactive ssh session on the host machine
ssh:
	ssh $(HOST_USER)@$(HOST_IP)

# stop after about 30 seconds without an answer from the host instead of waiting for minutes
ssh_options = -o ConnectTimeout=30 -o ServerAliveInterval=10 -o ServerAliveCountMax=3
files_to_deploy = $(addsuffix _linux_arm5,$(addprefix build/,$(commands_to_build))) Makefile dashboards grafana

# Everything uses a single connection, as every additional login can fail.
# The files are unpacked to the folder .deploy first, so that an interrupted copy does not break the installation.
# The dashboards come after the database, as they need its latest version. The folder is replaced to also remove deleted dashboards.
#: Build for the raspberry and copy executables, dashboards, Grafana configuration and Makefile to the host (tokens/DB are not copied), then update its database and Grafana
deploy: build-raspberry
	tar -czf - $(files_to_deploy) | ssh $(ssh_options) $(HOST_USER)@$(HOST_IP) 'set -e; \
		mkdir -p $(HOST_DIR)/build $(HOST_DIR)/.deploy; \
		cd $(HOST_DIR); \
		rm -rf .deploy/dashboards .deploy/grafana; \
		tar -xzf - -C .deploy; \
		for c in $(commands_to_build); do mv -f .deploy/build/$${c}_linux_arm5 build/$$c; done; \
		mv -f .deploy/Makefile .; \
		rm -rf grafana; \
		mv .deploy/grafana .; \
		echo "copied all files"; \
		./build/migrate_database; \
		rm -rf dashboards; \
		mv .deploy/dashboards .; \
		echo "updated the dashboards"; \
		make --no-print-directory update-grafana'

#: Run the initial installation (database and cron jobs) on the host
deploy-install:
	ssh $(ssh_options) $(HOST_USER)@$(HOST_IP) 'cd $(HOST_DIR) && make install-configure'
