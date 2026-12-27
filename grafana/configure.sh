#!/bin/sh
# Sets up the Grafana server on this machine: settings, data source, dashboards and alert. It needs sudo and restarts Grafana.
# With --if-changed (used by the deployment) it only updates an existing setup, and only if that is necessary.
set -eu
cd "$(dirname "$0")/.."

provisioning=${GRAFANA_PROVISIONING:-/etc/grafana/provisioning}
service_settings=${GRAFANA_SERVICE_SETTINGS:-/etc/systemd/system/grafana-server.service.d}
files="datasources/plugin-data-crawler.yaml dashboards/plugin-data-crawler.yaml alerting/plugin-data-crawler.json"

# Grafana does not start without a token and a chat, so these values are used until there are real ones
token=not-configured
chat=0
if [ -e .telegram_token ]; then
	token=$(sed -n 's/^TELEGRAM_BOT_TOKEN=//p' .telegram_token | tr -d '[:space:]')
	chat=$(sed -n 's/^TELEGRAM_CHAT_ID=//p' .telegram_token | tr -d '[:space:]')
	if ! echo "$token" | grep -qE '^[0-9]+:[A-Za-z0-9_-]+$' || ! echo "$chat" | grep -qE '^(-?[0-9]+|@[A-Za-z0-9_]+)$'; then
		echo "TELEGRAM_BOT_TOKEN or TELEGRAM_CHAT_ID in .telegram_token is not valid, see docs/host_setup.md" >&2
		exit 1
	fi
fi

# prints a provisioning file with the values of this machine. The token is not an argument, as every user can see those.
render() {
	sed -f /dev/stdin "grafana/provisioning/$1" <<-EOF
		s#CRAWLER_DIR#$PWD#
		s#TELEGRAM_BOT_TOKEN#$token#
		s#TELEGRAM_CHAT_ID#$chat#
	EOF
}

is_up_to_date() {
	for file in $files; do
		render "$file" | sudo -n cmp -s - "$provisioning/$file" || return 1
	done
	sudo -n cmp -s grafana/grafana-server.conf "$service_settings/plugin-data-crawler.conf" || return 1
	is_listening
}

# systemd reports Grafana as started right away, but it only listens after it loaded the whole configuration
is_listening() {
	sudo -n ss -ltnp | grep -q '"grafana"'
}

if [ "${1:-}" = --if-changed ]; then
	if [ ! -e "$provisioning/dashboards/plugin-data-crawler.yaml" ]; then
		echo "skipped the Grafana configuration, as make configure-grafana never ran on this machine"
		exit 0
	fi
	# nobody can enter a password in a deployment
	if ! sudo -n true; then
		echo "sudo needs a password: run make configure-grafana on this machine if files in grafana/ other than the dashboards changed"
		exit 0
	fi
	if is_up_to_date; then
		echo "the Grafana configuration did not change"
		exit 0
	fi
fi

for file in $files; do
	# only readable for Grafana, as one of them contains the token
	render "$file" | sudo install -m 640 -g grafana /dev/stdin "$provisioning/$file"
done
sudo mkdir -p "$service_settings"
sudo install -m 644 grafana/grafana-server.conf "$service_settings/plugin-data-crawler.conf"
sudo systemctl daemon-reload
sudo systemctl restart grafana-server

echo "waiting for Grafana to start"
seconds=0
until is_listening; do
	if [ "$seconds" -ge "${GRAFANA_START_TIMEOUT:-180}" ]; then
		echo "Grafana did not start, check journalctl -u grafana-server" >&2
		exit 1
	fi
	sleep 2
	seconds=$((seconds + 2))
done
echo "updated the Grafana configuration"
