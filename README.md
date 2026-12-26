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
| `load_grafana`    | Downloads the total downloads per plugin version from the [Grafana API](https://grafana.com/api/plugins/frser-sqlite-datasource/versions) and appends them to the `grafana` table. Also loads the [installs by Grafana version](#installs-by-grafana-version) into `grafana_installs`, if there is a token. |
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
| `grafana_installs`     | `day INTEGER, grafana_version TEXT, installs INTEGER`            | one row per day and version of Grafana, see [below](#installs-by-grafana-version) |
| `github_traffic_views` | `timestamp INTEGER PRIMARY KEY, count INTEGER, uniques INTEGER`  | one row per day (timestamp of the day)   |
| `github_releases`      | `timestamp INTEGER, tag TEXT, asset_name TEXT, downloads INTEGER` | one row per release asset and run        |
| `grafana_daily`         | `day, version, total, downloads, last_crawl`                    | summary of `grafana`, one row per version and day |
| `github_releases_daily` | `day, tag, asset_name, total, downloads, last_crawl`            | summary of the `.zip` files in `github_releases`, one row per asset and day |
| `crawler_runs`          | `id, command, timestamp, duration_ms, status, error`            | one row per run of a command, see [Monitoring](#monitoring) |
| `crawler_logs`          | `run_id, line, timestamp_ms, level, message`                    | the log lines of the runs                |

All timestamps are Unix timestamps in seconds, except for `timestamp_ms` (milliseconds).
The crawled download counts are totals.

The daily downloads are the difference between the totals of two days. Calculating them needs the whole history, which
is slow on a Raspberry Pi when every panel of a dashboard does it. The `*_daily` tables therefore contain the result.
`load_grafana` and `load_github` rebuild them from the crawled data after each run, so they never have to be
changed by hand. The details are described in `pkg/summary/summary.go`.

### Installs by Grafana version

The [plugin statistics](https://grafana.com/orgs/frser/plugin-stats/frser-sqlite-datasource) in the grafana.com account
show which versions of Grafana the plugin is installed on. `load_grafana` loads this data from the API behind that page.
The code is in `pkg/grafana/installs.go`.

- The API is not documented, so it can change at any time. The run fails in this case, but only after the downloads were
  stored.
- The first run loads the whole history (since April 2025). Later runs load the days since the last stored one and the
  7 days before it again. The current day (UTC) is incomplete and therefore skipped.
- grafana.com counts the active installs several times a day (mostly three times) and adds up the results. The numbers are
  therefore about three times the real installs, and jump on days with more or fewer counts. The shares of the versions are
  not affected.
- The versions are stored as grafana.com names them, e.g. `13-4`, `11` or `below-8`. Which minor versions are listed
  separately has changed over time.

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

To change the tables, add a file with the next number, e.g. `0005_add_country.sql`. Never change a migration that was
already deployed, as it does not run again. The tests check the numbering and that all dashboard queries work
with the latest tables.

### Monitoring

Every command stores its runs and log lines in the database, which the dashboard `dashboards/crawler_dashboard.json`
shows. The code is in `pkg/crawler_run/`.

- The `status` of a run is `running`, `success` or `failed` (with the `error`). A run that was killed, e.g. by a power
  cut, stays at `running`. The dashboard shows it as aborted after an hour.
- An optional [Grafana alert](docs/host_setup.md#alert-for-failed-runs) reports failed runs, also in Telegram.
- Runs are deleted after a year, together with their log lines. That is about 0.3 MB in total. There are also hard limits,
  which keep the history below about 20 MB if something goes wrong: 5,000 runs, 20,000 log lines, 1,000 lines per run and
  500 bytes per message. The log files are not affected by them.
- If a run cannot be stored, the command continues. The log files contain everything in any case, so check them if a run
  is missing in the dashboard, e.g. because the database is damaged or a command could not start.
- The backup is uploaded while `backup_database` is running, so the last run in the uploaded database is unfinished.

## Configuration

The commands are configured with environment variables. All of them have defaults, so usually nothing
needs to be set when the commands run from the folder that contains the database.

| Variable             | Default                                                          | Used by           |
| -------------------- | ---------------------------------------------------------------- | ----------------- |
| `DB_LOCATION`        | `./plugin.db`                                                    | all               |
| `LOG_LEVEL`          | `info` (`debug`, `info`, `warn`, `error`)                        | all               |
| `LOG_DESTINATION`    | `./load_grafana.log`, `./load_github.log`, `./backup.log` or `./migrate_database.log` | all               |
| `LOG_MAX_SIZE_BYTES` | `5000000`                                                        | all               |
| `GRAFANA_TOKEN`      | `./.grafana_token` (path to a file containing the token)         | `load_grafana`    |
| `GITHUB_TOKEN`       | `./.github_token` (path to a file containing the token)          | `load_github`     |
| `DROPBOX_TOKEN`      | `./.dropbox_token` (path to the file of the [Dropbox login](#dropbox-login)) | `backup_database` |

Logs are written to stderr and to the log file. When a command starts and its log file is bigger than
`LOG_MAX_SIZE_BYTES`, the file is moved to `<log file>.backup` (replacing an older backup).

The `make run-*` and `make migrate-db` targets use the `LOG_LEVEL` `debug` unless it is set, e.g. with
`LOG_LEVEL=info make run-load-github`.

### Tokens

The token files are listed in `.gitignore` and must never be committed.

- **`.grafana_token`**: a token of an
  [access policy](https://grafana.com/orgs/frser/access-policies) on grafana.com. The realm of the policy has to be the
  whole organization, not the stack with the same name. It only needs the scope `orgs:read`, which is not listed for stacks.
  Without the file, `load_grafana` logs a warning and skips the installs by Grafana version.
- **`.github_token`**: a GitHub token of an account with push access to the repository, as the traffic API
  is not available otherwise. A fine-grained token needs read access to the repository permission
  "Administration".
- **`.dropbox_token`**: a JSON file with the `app_key`, `app_secret` and `refresh_token` of a Dropbox app, see
  [Dropbox login](#dropbox-login). The backup goes to `/backup/plugin.db` (inside the app folder for apps with
  "App folder" access).

### Dropbox login

Dropbox access tokens are only valid for a few hours, so `backup_database` requests a new one for every backup.
The refresh token it needs for that does not expire unless it is revoked, so this is a one-time setup:

1. Open an app in the [Dropbox app console](https://www.dropbox.com/developers/apps) or create one ("Scoped access", "App folder").
2. Enable the permission `files.content.write` in the tab "Permissions" and submit it. This has to happen before the login,
   as a refresh token only has the permissions from the time of its login.
3. Run `make dropbox-login`. It asks for the app key and secret (in the tab "Settings"), prints a link to allow the access,
   asks for the code that Dropbox shows afterwards and creates `./.dropbox_token`.

[How to get a Dropbox refresh token for a server app](https://gist.github.com/fr-ser/bf34fdc2ca83a05618d12080d059d0cb)
describes the same steps without `make dropbox-login` and helps with errors. To use its result, create `./.dropbox_token` by hand
(only `files.content.write` is needed for the backup):

```json
{
  "app_key": "<DROPBOX_CLIENT_ID>",
  "app_secret": "<DROPBOX_CLIENT_SECRET>",
  "refresh_token": "<DROPBOX_REFRESH_TOKEN>"
}
```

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
make run-load-grafana  # needs ./.grafana_token for the installs by Grafana version
make run-load-github   # needs ./.github_token
```

There is no `make` target to run the backup; use `go run ./pkg/commands/backup_database` (needs
`./.dropbox_token`, see [Dropbox login](#dropbox-login)).

## Host setup

[docs/host_setup.md](docs/host_setup.md) describes how to deploy the crawler to a device (by hand or with GitHub Actions),
load the dashboards into Grafana, handle Wi-Fi crashes and run Grafana on a Raspberry Pi Zero 2.

## License

[MIT](LICENSE)
