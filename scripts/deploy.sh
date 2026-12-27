#!/bin/bash
# Copies the executable for the Raspberry Pi (make build-raspberry) and the files for cron and Grafana to the host. Then
# scripts/deploy_on_host.sh installs them there. The DB and tokens are not copied, except for .telegram_token.
# With --install it instead does the initial installation (cron jobs and database) after the first deployment.
# With REQUIRE_FULL_SETUP (used by GitHub Actions) it fails before it changes the installation instead of skipping the
# cron jobs or Grafana.
set -euo pipefail # pipefail also fails the deployment if a file to copy is missing
cd "$(dirname "$0")/.."

: "${HOST_IP:?see docs/host_setup.md}" "${HOST_USER:?see docs/host_setup.md}" "${HOST_DIR:?see docs/host_setup.md}"

# stops after about 30 seconds without an answer from the host instead of waiting for minutes
run_on_host() {
	ssh -o ConnectTimeout=30 -o ServerAliveInterval=10 -o ServerAliveCountMax=3 "$HOST_USER@$HOST_IP" "$1"
}

if [ "${1:-}" = --install ]; then
	run_on_host "cd $HOST_DIR && ./cron/configure.sh && ./build/crawler migrate"
	exit 0
fi

files=(build/crawler_linux_arm5 cron grafana scripts/deploy_on_host.sh)
if [ -e .telegram_token ]; then
	files+=(.telegram_token)
fi

# Everything uses a single connection, as every additional login can fail.
# The files are unpacked to the folder .deploy first, so that an interrupted copy does not break the installation. It is
# emptied before, so that no files of a previous deployment that failed are installed.
tar -czf - "${files[@]}" | run_on_host "set -e
	mkdir -p $HOST_DIR/build
	cd $HOST_DIR
	rm -rf .deploy
	mkdir .deploy
	tar -xzf - -C .deploy
	./.deploy/scripts/deploy_on_host.sh ${REQUIRE_FULL_SETUP:+--require-full-setup}"
