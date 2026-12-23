# Grafana Plugin Data Crawler

[![CI](https://github.com/fr-ser/grafana-plugin-data-crawler/actions/workflows/ci_cd.yml/badge.svg)](https://github.com/fr-ser/grafana-plugin-data-crawler/actions/workflows/ci_cd.yml)

A small hobby project that collects download and traffic numbers for the
[frser-sqlite-datasource](https://grafana.com/grafana/plugins/frser-sqlite-datasource/) Grafana plugin
and stores them in a SQLite database.
The data can then be charted in Grafana (with the SQLite plugin itself) using the dashboards in `dashboards/`.

It is meant to run once a day via cron, e.g. on a Raspberry Pi Zero.

## Commands

The project consists of three independent commands (in `pkg/commands/`):

| Command           | What it does                                                                                                                                                                                                        |
| ----------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `load_grafana`    | Downloads the total downloads per plugin version from the [Grafana API](https://grafana.com/api/plugins/frser-sqlite-datasource/versions) and appends them to the `grafana` table.                                  |
| `load_github`     | Downloads data for the [grafana-sqlite-datasource](https://github.com/fr-ser/grafana-sqlite-datasource) repository: the daily page views of the last 14 days (`github_traffic_views`, updated in place per day) and the download counts of all release assets (`github_releases`, appended). |
| `backup_database` | Checks the database for consistency (`PRAGMA quick_check`) and uploads it to Dropbox as `/backup/plugin.db`, replacing the previous backup.                                                                       |

The plugin and repository names are currently hardcoded in `pkg/grafana/grafana.go` and
`pkg/commands/load_github/load_github.go`.

### Database tables

The tables are defined in `schema.sql` (also used by the tests) and created with `make create-db`:

| Table                  | Columns                                                          | Notes                                    |
| ---------------------- | ---------------------------------------------------------------- | ---------------------------------------- |
| `grafana`              | `timestamp INTEGER, version TEXT, downloads INTEGER`             | one row per version and run              |
| `github_traffic_views` | `timestamp INTEGER PRIMARY KEY, count INTEGER, uniques INTEGER`  | one row per day (timestamp of the day)   |
| `github_releases`      | `timestamp INTEGER, tag TEXT, asset_name TEXT, downloads INTEGER` | one row per release asset and run        |

All timestamps are Unix timestamps in seconds. The download counts are totals, so the dashboards
calculate the daily downloads from the difference between days.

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

The `.env` file is only read by `make`: its values are exported for the `make run-*` and `make create-db`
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
- sqlite3 (only for `make create-db`)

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
make create-db         # once, creates ./plugin.db with the tables
make run-load-grafana
make run-load-github   # needs ./.github_token
```

There is no `make` target to run the backup; use `go run ./pkg/commands/backup_database` (needs
`./.dropbox_token`).

## Deployment

### Prerequisites on the target device

- `make`, `sqlite3` and `cron` installed (on Raspberry Pi OS: `sudo apt install make sqlite3`).
- SSH access.
  The `make ssh` and `deploy*` targets need the environment variables `HOST_IP`, `HOST_USER` and `HOST_DIR`
  (the target folder relative to the home folder), e.g. set in a `.envrc` (direnv) or on the command line.
- The device's timezone is set as intended (`timedatectl`), as the cron times are in local time.

### Steps

1. Run `make deploy`.
   It builds the executables for the Raspberry Pi Zero and copies them (renamed without the `_linux_arm5` suffix,
   as the cron jobs expect), the `Makefile`, `schema.sql` and `.env` to `~/$(HOST_DIR)` on the device.
   Without `make`, do the same manually: run `make build`, copy the `build/*_linux_arm5` files to a `build/` folder
   on the device and rename them, and copy the `Makefile`, `schema.sql` and `.env` next to it.
2. Copy the token files (`.github_token`, `.dropbox_token`) next to the `build/` folder on the device.
   They are not part of the repository.
3. If the data of an existing installation should be kept, copy its `plugin.db` into the folder.
   Otherwise `make create-db` (part of the next step) creates an empty one, and
   `create-db` fails when the tables already exist: then run `make configure-cron` instead.
4. Run `make deploy-install` (or `make install-configure` in the folder on the device).
   This creates the database (`make create-db`) and adds these cron jobs (`make configure-cron`):
   - 03:00: `load_grafana` and `load_github`
   - 04:00: `backup_database`

   The commands run in that folder, so the database, logs and token files are all found at their defaults.
5. Verify: run `./build/load_grafana` once by hand, then check `crontab -l` and the log files.
   Running `make configure-cron` twice does not duplicate the entries.
   When moving to a new device, remove the cron jobs from the old one (`crontab -e`) so that only one device writes
   the backup and data.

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
