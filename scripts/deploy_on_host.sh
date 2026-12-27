#!/bin/sh
# Installs the files that scripts/deploy.sh copied to the folder .deploy on the host, and updates the database, cron jobs
# and Grafana. With --require-full-setup it fails before any change if it would have to skip the cron jobs or Grafana.
set -eu
cd "$(dirname "$0")/../.."

if [ "${1:-}" = --require-full-setup ]; then
	./.deploy/cron/configure.sh --check
	./.deploy/grafana/configure.sh --check
fi

mv -f .deploy/build/crawler_linux_arm5 build/crawler
rm -rf cron
mv .deploy/cron .
if [ -e .deploy/.telegram_token ]; then mv -f .deploy/.telegram_token .; fi
rm -f Makefile # from previous versions, which needed it for the cron jobs
echo "copied all files"

./build/crawler migrate
./cron/configure.sh --if-configured

# after the database, as the dashboards need its latest version. The folder is replaced to also remove deleted dashboards.
rm -rf grafana
mv .deploy/grafana .
echo "updated the dashboards"
./grafana/configure.sh --if-changed
