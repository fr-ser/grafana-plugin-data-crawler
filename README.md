# Grafana Plugin Data Crawler

[![CI](https://github.com/fr-ser/grafana-plugin-data-crawler/actions/workflows/ci_cd.yml/badge.svg)](https://github.com/fr-ser/grafana-plugin-data-crawler/actions/workflows/ci_cd.yml)

A small hobby project that collects download and traffic numbers for the
[frser-sqlite-datasource](https://grafana.com/grafana/plugins/frser-sqlite-datasource/) Grafana plugin
and stores them in a SQLite database.
The data can then be charted in Grafana (with the SQLite plugin itself) using the dashboards in `dashboards/`.

It is meant to run once a day via cron, e.g. on a Raspberry Pi Zero.

## Commands

The project consists of four independent commands (in `pkg/commands/`):

| Command           | What it does                                                                                                                                                                                                        |
| ----------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `load_grafana`    | Downloads the total downloads per plugin version from the [Grafana API](https://grafana.com/api/plugins/frser-sqlite-datasource/versions) and appends them to the `grafana` table.                                  |
| `load_github`     | Downloads data for the [grafana-sqlite-datasource](https://github.com/fr-ser/grafana-sqlite-datasource) repository: the daily page views of the last 14 days (`github_traffic_views`, updated in place per day) and the download counts of all release assets (`github_releases`, appended). |
| `backup_database` | Checks the database for consistency (`PRAGMA quick_check`) and uploads it to Dropbox as `/backup/plugin.db`, replacing the previous backup.                                                                       |
| `migrate_database` | Creates the database or updates it to the latest version (see [Migrations](#migrations)) and rebuilds the daily summaries.                                                                                       |

The plugin and repository names are currently hardcoded in `pkg/grafana/grafana.go` and
`pkg/commands/load_github/load_github.go`.

### Database tables

The tables are defined by the [migrations](#migrations):

| Table                  | Columns                                                          | Notes                                    |
| ---------------------- | ---------------------------------------------------------------- | ---------------------------------------- |
| `grafana`              | `timestamp INTEGER, version TEXT, downloads INTEGER`             | one row per version and run              |
| `github_traffic_views` | `timestamp INTEGER PRIMARY KEY, count INTEGER, uniques INTEGER`  | one row per day (timestamp of the day)   |
| `github_releases`      | `timestamp INTEGER, tag TEXT, asset_name TEXT, downloads INTEGER` | one row per release asset and run        |
| `grafana_daily`         | `day, version, total, downloads, last_crawl`                    | summary of `grafana`, one row per version and day |
| `github_releases_daily` | `day, tag, asset_name, total, downloads, last_crawl`            | summary of the `.zip` files in `github_releases`, one row per asset and day |

All timestamps are Unix timestamps in seconds. The crawled download counts are totals.

The daily downloads are the difference between the totals of two days. Calculating them needs the whole history, which
is slow on a Raspberry Pi when every panel of a dashboard does it. The `*_daily` tables therefore contain the result.
`load_grafana` and `load_github` rebuild them from the crawled data after each run, so they never have to be
changed by hand. The details are described in `pkg/summary/summary.go`.

### Migrations

Changes to the tables are numbered SQL files in `pkg/database/migrations/`, which are part of the built executables.
The database stores the number of the last applied migration (`PRAGMA user_version`).

`migrate_database` applies the pending ones. `make deploy` runs it on the device, and `load_grafana` and `load_github`
also do it when they start, so a forgotten migration does not stop the crawling.

- All pending migrations run in one transaction: if one fails, the database stays as it was.
- Before existing data is migrated, a copy is saved as `plugin.db.backup-v<old version>` next to the database.
  To go back, stop the cron jobs, replace `plugin.db` with the copy and deploy the previous version of the commands.
  The copies are not deleted automatically.
- Commands that are older than the database refuse to load data into it.

To change the tables, add a file with the next number, e.g. `0003_add_country.sql`. Never change a migration that was
already deployed, as it does not run again. The tests check the numbering and that all dashboard queries work
with the latest tables.

## Configuration

The commands are configured with environment variables. All of them have defaults, so usually nothing
needs to be set when the commands run from the folder that contains the database.

| Variable             | Default                                                          | Used by           |
| -------------------- | ---------------------------------------------------------------- | ----------------- |
| `DB_LOCATION`        | `./plugin.db`                                                    | all               |
| `LOG_LEVEL`          | `info` (`debug`, `info`, `warn`, `error`)                        | all               |
| `LOG_DESTINATION`    | `./load_grafana.log`, `./load_github.log` or `./backup.log`      | all               |
| `LOG_MAX_SIZE_BYTES` | `5000000`                                                        | all               |
| `GITHUB_TOKEN`       | `./.github_token` (path to a file containing the token)          | `load_github`     |
| `DROPBOX_TOKEN`      | `./.dropbox_token` (path to a file containing the token)         | `backup_database` |

Logs are written to stderr and to the log file. When a command starts and its log file is bigger than
`LOG_MAX_SIZE_BYTES`, the file is moved to `<log file>.backup` (replacing an older backup).

The `.env` file is only read by `make`: its values are exported for the `make run-*` and `make migrate-db`
targets. The built executables do not read it.

### Tokens

The token files are listed in `.gitignore` and must never be committed.

- **`.github_token`**: a GitHub token of an account with push access to the repository, as the traffic API
  is not available otherwise. A fine-grained token needs read access to the repository permission
  "Administration".
- **`.dropbox_token`**: an access token of a Dropbox app. The backup goes to `/backup/plugin.db`
  (inside the app folder for apps with "App folder" access).
  Note that Dropbox has issued only short-lived access tokens (valid for a few hours) since 2021, and the
  command does not refresh them, so the backup only keeps working with an older long-lived token.

## Development

`make` is used as a task runner. Run `make help` to see the available commands or check the `Makefile`.

### Requirements

- make
- Go (the version in `go.mod`, currently 1.26 or newer)

### Setup

Run `make install-dependencies` to download the Go dependencies and install the development tools
(`gotestsum` and `golangci-lint`) into your Go bin folder (`go env GOPATH`/bin), which needs to be on
your `PATH`.

### Testing

`make test` runs the linter (including a `gofmt` check) and the unit tests (`make test-lint` and `make test-unit` run them separately).
CI runs the same commands and also checks that the commands build.

`make audit` checks the dependencies and the Go version for known vulnerabilities with
[govulncheck](https://go.dev/doc/security/vuln/). It fails only for vulnerabilities in code that is actually called.
CI runs it as a separate job.

### Running the commands locally

```sh
make migrate-db        # creates ./plugin.db with the tables or updates it
make run-load-grafana
make run-load-github   # needs ./.github_token
```

There is no `make` target to run the backup; use `go run ./pkg/commands/backup_database` (needs
`./.dropbox_token`).

## Deployment

### Prerequisites on the target device

- `make` and `cron` installed (on Raspberry Pi OS: `sudo apt install make`).
- SSH access.
  The `make ssh` and `deploy*` targets need the environment variables `HOST_IP`, `HOST_USER` and `HOST_DIR`
  (the target folder relative to the home folder), e.g. set in a `.envrc` (direnv) or on the command line.
- The device's timezone is set as intended (`timedatectl`), as the cron times are in local time.

### Steps

1. Run `make deploy`.
   It builds the executables for the Raspberry Pi Zero and copies them (renamed without the `_linux_arm5` suffix,
   as the cron jobs expect), the `Makefile` and `.env` to `~/$(HOST_DIR)` on the device.
   Afterwards it creates or updates the database on the device with `migrate_database`.
   Without `make`, do the same manually: run `make build`, copy the `build/*_linux_arm5` files to a `build/` folder
   on the device and rename them, and copy the `Makefile` and `.env` next to it.
2. Copy the token files (`.github_token`, `.dropbox_token`) next to the `build/` folder on the device.
   They are not part of the repository.
3. If the data of an existing installation should be kept, copy its `plugin.db` into the folder, replacing the
   empty one. The next step updates it to the latest version.
4. Run `make deploy-install` (or `make install-configure` in the folder on the device).
   This adds these cron jobs (`make configure-cron`) and creates or updates the database:
   - 03:00: `load_grafana` and `load_github`
   - 04:00: `backup_database`

   The commands run in that folder, so the database, logs and token files are all found at their defaults.
5. Verify: run `./build/load_grafana` once by hand, then check `crontab -l` and the log files.
   Running `make configure-cron` twice does not duplicate the entries.
   When moving to a new device, remove the cron jobs from the old one (`crontab -e`) so that only one device writes
   the backup and data.

### Updates

Run `make deploy` again. It also updates the database. If the dashboards changed, import them again afterwards
(see [Dashboards](#dashboards)).

## Dashboards

`dashboards/` contains the Grafana dashboards for the collected data:

- `overview_dashboard.json`: totals, trends, release comparison, GitHub traffic and the age of the latest data.
- `grafana_dashboard.json`: cumulative and daily Grafana downloads for each version.
- `github_dashboard.json`: repository views and daily downloads for each GitHub release.

They are tested with Grafana 8.5, 11.6 and 12.0. Days are in UTC, and the downloads found by a nightly crawl
count for the day before.

To use them, add a data source of the
[SQLite plugin](https://grafana.com/grafana/plugins/frser-sqlite-datasource/) named **`PluginDB`** that
points to the database (the dashboards select that name by default, another one can be picked at the top),
then import the JSON files in Grafana (Dashboards > New > Import).

Alternatively, import all of them from the command line on the device that runs Grafana. This asks for the password of
the Grafana user `admin` once per dashboard and overwrites dashboards that were imported before:

```sh
for d in overview grafana github; do (echo '{"overwrite":true,"dashboard":'; curl -s https://raw.githubusercontent.com/fr-ser/grafana-plugin-data-crawler/main/dashboards/${d}_dashboard.json; echo '}') | curl -s -u admin -H 'Content-Type: application/json' -d @- http://localhost:3000/api/dashboards/db; echo; done
```

## Deploying with GitHub Actions

The `deploy` job in `.github/workflows/ci_cd.yml` runs `make deploy` after every push to `main` that passes the tests.
It can also be started by hand (Actions > CI > Run workflow). It is skipped until it is set up as follows.

It updates an existing installation, so do the [first deployment](#deployment) by hand. The dashboards still have to be
imported into Grafana by hand when they change.

1. **Access**: SSH on the device has to be reachable from the internet. As anybody can then try to log in, only allow
   keys: set `PasswordAuthentication no` in `/etc/ssh/sshd_config`, after checking that the login with your own key works.
2. **SSH key**: create a key that is only used for this, on your computer:

   ```sh
   ssh-keygen -t ed25519 -N '' -C github-deploy -f github-deploy
   ```

   Add the content of `github-deploy.pub` as a line to `~/.ssh/authorized_keys` on the device, with `restrict ` in front
   of it. This turns off everything that the deployment does not need, e.g. port forwarding.
3. **GitHub**: create the environment `raspberry-pi` (Settings > Environments), limit its deployment branches to `main`
   and add these secrets to it:

   | Secret            | Value                                                                                |
   | ----------------- | ------------------------------------------------------------------------------------ |
   | `SSH_PRIVATE_KEY` | Content of the file `github-deploy`. Delete the file afterwards                      |
   | `SSH_KNOWN_HOSTS` | Output of `ssh-keyscan -t ed25519 -p <port> <HOST_IP>`                               |
   | `SSH_PORT`        | Public SSH port. Only needed if it is not 22                                         |
   | `HOST_IP`         | Public address or host name of the device                                            |
   | `HOST_USER`       | User on the device                                                                   |
   | `HOST_DIR`        | Folder of the installation, relative to the home folder                              |

4. Set the repository **variable** `DEPLOY_ENABLED` to `true` (Settings > Secrets and variables > Actions > Variables).
   Remove it to turn the deployment off again.

## Running Grafana on a Raspberry Pi Zero 2

The crawler itself needs little memory (`load_grafana` peaks at about 16 MB), but Grafana is a tight fit for the
512 MB of a Raspberry Pi Zero 2. The version and the settings below keep its memory usage low.

### Version

Grafana 12.4 is recommended: of the versions still receiving patches in December 2026, it needed the least memory.
Memory in MB while running the queries of the Grafana and GitHub dashboards (measured before the overview dashboard
was added):

| Version | Default settings | Settings below |
| ------- | ---------------- | -------------- |
| 10.4.19 | 73               | 61             |
| 11.6.16 | 109              | 82             |
| 12.4.18 | 142              | 118            |
| 13.0.16 | 182              | 142            |
| 13.4.1  | 264              | 140            |

This is the memory that cannot be reclaimed. Grafana's program files take another 120-210 MB, which Linux can drop
and read again from the (slow) SD card. The numbers were measured on an x86 machine with a generated database,
not on a Raspberry Pi, so treat them as a comparison rather than exact values.

Back up `grafana.db` before changing the version, as Grafana does not support downgrading an existing database.

### Installation

Install the wanted version from its `.deb` file (use `armhf` instead of `arm64` on a 32-bit system, see
`dpkg --print-architecture`), then the SQLite plugin:

```sh
wget https://dl.grafana.com/oss/release/grafana_12.4.18_arm64.deb
sudo apt install ./grafana_12.4.18_arm64.deb
sudo grafana-cli plugins install frser-sqlite-datasource
```

After applying the settings below, `sudo systemctl enable --now grafana-server` starts Grafana now and on every boot.

Grafana's apt repository is not needed for this. If it is configured, `apt upgrade` updates to the newest version, i.e.
13 or later. Without it there are no automatic updates, so install new 12.4 patch releases the same way.

### Settings

In `/etc/grafana/grafana.ini` (merge them into the sections that already exist):

```ini
[plugins]
preinstall_disabled = true
# only needed for Grafana 13
disable_plugins = cloudwatch,elasticsearch,grafana-azure-monitor-datasource,grafana-postgresql-datasource,grafana-pyroscope-datasource,influxdb,jaeger,loki,mssql,mysql,opentsdb,prometheus,stackdriver,tempo,zipkin

[unified_alerting]
enabled = false

[live]
max_connections = 0

[server]
enable_gzip = true
```

Run `sudo systemctl edit grafana-server` and add:

```ini
[Service]
Environment=GOGC=50 GOMEMLIMIT=150MiB
ProtectHome=read-only
```

Then restart Grafana with `sudo systemctl restart grafana-server`.

| Setting                    | Why                                                                                                                                                                                                                      |
| -------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `preinstall_disabled`      | Grafana otherwise downloads and loads extra apps (e.g. for exploring logs, traces and profiles) that the dashboards do not use.                                                                                              |
| `disable_plugins`          | Grafana 13.4 starts 15 bundled data sources as separate processes, even when they are unused. This is the most important setting for 13.4. Remove a data source from the list if you use it.                                |
| `unified_alerting.enabled` | Stops the alerting engine from running in the background. Leave this out if you use Grafana alerts.                                                                                                                      |
| `live.max_connections`     | Turns off Grafana Live (streaming updates to the browser). The data changes once a day, so it is not needed.                                                                                                             |
| `GOGC=50`                  | Makes the Go garbage collector run more often (default: 100), trading some CPU time for less memory.                                                                                                                     |
| `GOMEMLIMIT=150MiB`        | Makes the garbage collector work harder when a Go process gets close to this size. It is a soft limit: Grafana is not stopped when it needs more. It applies to Grafana and to each plugin process separately.             |
| `server.enable_gzip`       | Not about memory: compresses the files sent to the browser, which are uncompressed by default. The first visit of the overview dashboard loads 3.5 MB instead of 11.8 MB. It costs a little CPU time.                       |
| `ProtectHome=read-only`    | Not about memory: the Grafana service cannot access `/home` by default, but `make deploy` puts the database there. This allows reading it, see [Access to the database](#access-to-the-database).                           |

The memory settings were measured together, so the effect of each one is not known, except for `disable_plugins`, which made
the biggest difference on 13.4.

### Access to the database

Besides `ProtectHome=read-only`, the `grafana` user needs permission to reach the database when it is in a home folder,
as home folders can be closed to other users. With the crawler in `~/$(HOST_DIR)`, run on the device:

```sh
chmod o+x ~
chmod 600 ~/<HOST_DIR>/.github_token ~/<HOST_DIR>/.dropbox_token
```

The first command lets other users pass through the home folder without listing its content. They can then open files
in it that are readable for everyone, so the second one restricts the token files to their owner.

To check the access, run `sudo -u grafana wc -c ~/<HOST_DIR>/plugin.db`. It prints the size of the database, or
`Permission denied` if the access is still missing.

### Checking the memory

To check the memory on the device, run `free -m` and `vmstat 1 10` while a dashboard is open. Values in the `si` and
`so` columns that stay above 0 mean that the device is swapping and is short on memory.

For comparison: a Raspberry Pi Zero 2 W with Grafana 12.4.18 and these settings had 165 MB available (`free -m`) with
the overview dashboard open, and only swapped in briefly while the page loaded.
