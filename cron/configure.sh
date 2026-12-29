#!/bin/sh
# Adds the cron jobs of this folder to the crontab, replacing its existing entries. Other cron jobs do not change.
# With --if-configured (used by the deployment) it only does so if this folder has some already.
# With --check it changes nothing and fails if --if-configured would skip the update.
set -eu
cd "$(dirname "$0")/.."

# the deployment runs the check before the installation, when this script is still in the folder .deploy
folder=${PWD%/.deploy}
prefix="cd $folder && ./build/"

# It stops if the crontab cannot be read, as it would otherwise delete all other cron jobs. Having no crontab yet is fine.
current=$(crontab -l 2>/dev/null) || {
	error=$(LC_ALL=C crontab -l 2>&1 >/dev/null) || true
	case "$error" in
	*"no crontab for "*) current= ;;
	*)
		echo "did not change the cron jobs, as reading them failed: $error" >&2
		exit 1
		;;
	esac
}

is_configured() {
	printf '%s\n' "$current" | grep -qF "$prefix"
}

if [ "${1:-}" = --check ]; then
	if ! is_configured; then
		echo "there are no cron jobs for this folder: run ./cron/configure.sh on this machine" >&2
		exit 1
	fi
	exit 0
fi

if [ "${1:-}" = --if-configured ] && ! is_configured; then
	echo "skipped the cron jobs, as ./cron/configure.sh never ran in this folder"
	exit 0
fi

# One job per data set, so that they do not affect each other. Not at the same time, as the device has little memory.
# The comparison runs at noon, as grafana.com may not have counted the installs of the current day (UTC) at night yet.
{
	[ -z "$current" ] || printf '%s\n' "$current" | grep -vF "$prefix" || true
	cat <<-EOF
		0 3 * * * ${prefix}crawler load grafana downloads
		5 3 * * * ${prefix}crawler load grafana installs
		10 3 * * * ${prefix}crawler load github releases
		15 3 * * * ${prefix}crawler load github traffic
		0 4 * * * ${prefix}crawler backup
		0 12 * * * ${prefix}crawler load grafana comparison
	EOF
} | crontab -
echo "updated the cron jobs"
