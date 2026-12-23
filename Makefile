include .env
export $(shell sed 's/=.*//' .env)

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

#: Run the command to load data from Grafana
run-load-grafana:
	go run ./pkg/commands/load_grafana/load_grafana.go

#: Run the command to load data from Github
run-load-github:
	go run ./pkg/commands/load_github/load_github.go

#: Add the commands to the crontab
configure-cron:
	(crontab -l ; echo "0 3 * * * cd $${PWD} && ./build/load_grafana") | sort - | uniq - | crontab -
	(crontab -l ; echo "0 3 * * * cd $${PWD} && ./build/load_github") | sort - | uniq - | crontab -
	(crontab -l ; echo "0 4 * * * cd $${PWD} && ./build/backup_database") | sort - | uniq - | crontab -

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

#: Build for the raspberry and copy executables, Makefile and .env to the host (tokens/DB are not copied), then update its database
deploy: build-raspberry
	ssh $(HOST_USER)@$(HOST_IP) mkdir -p $(HOST_DIR)/build
	for c in $(commands_to_build); do \
		scp build/$${c}_linux_arm5 $(HOST_USER)@$(HOST_IP):$(HOST_DIR)/build/$$c || exit 1; \
	done
	scp Makefile .env $(HOST_USER)@$(HOST_IP):$(HOST_DIR)/
	ssh $(HOST_USER)@$(HOST_IP) 'cd $(HOST_DIR) && ./build/migrate_database'

#: Run the initial installation (database and cron jobs) on the host
deploy-install:
	ssh $(HOST_USER)@$(HOST_IP) 'cd $(HOST_DIR) && make install-configure'
