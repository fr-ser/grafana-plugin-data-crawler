# Grafana Plugin Data Crawler

[![CI](https://github.com/fr-ser/grafana-plugin-data-crawler/actions/workflows/ci_cd.yml/badge.svg)](https://github.com/fr-ser/grafana-plugin-data-crawler/actions/workflows/ci_cd.yml)

A small hobby project, mainly to test the
[frser-sqlite-datasource](https://grafana.com/grafana/plugins/frser-sqlite-datasource/) Grafana plugin
([source code](https://github.com/fr-ser/grafana-sqlite-datasource)) with real data: it stores the download and
traffic numbers of the plugin in a SQLite database and charts them with the dashboards in `dashboards/`.

It is meant to run once a day via cron, e.g. on a Raspberry Pi Zero.

## Commands

The project consists of four independent commands (in `pkg/commands/`):

| Command           | What it does                                                                                                                                                                                                        |
| ----------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `load_grafana`    | Downloads the total downloads per plugin version from the [Grafana API](https://grafana.com/api/plugins/frser-sqlite-datasource/versions) and appends them to the `grafana` table. Also loads the [installs by Grafana version](docs/database.md#installs-by-grafana-version) into `grafana_installs`, if there is a token. |
| `load_github`     | Downloads data for the [grafana-sqlite-datasource](https://github.com/fr-ser/grafana-sqlite-datasource) repository: the daily page views of the last 14 days (`github_traffic_views`, updated in place per day) and the download counts of all release assets (`github_releases`, appended). |
| `backup_database` | Checks the database for consistency (`PRAGMA quick_check`) and uploads it to Dropbox as `/backup/plugin.db`, replacing the previous backup.                                                                       |
| `migrate_database` | Creates the database or updates it to the latest version (see [Migrations](docs/database.md#migrations)) and rebuilds the daily summaries.                                                                                       |

The plugin and repository names are currently hardcoded in `pkg/grafana/grafana.go` and
`pkg/commands/load_github/load_github.go`.

### Database

[docs/database.md](docs/database.md) describes the tables, what to know about the data, and how to change the tables or go
back to an older version.

### Monitoring

Every command stores its runs and log lines in the database, which the dashboard `dashboards/crawler_dashboard.json` shows.
An optional [Grafana alert](docs/host_setup.md#alert-for-failed-runs) reports failed runs. If a run is missing in the
dashboard, check the log files, as they do not depend on the database.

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

`make dropbox-login` creates `./.dropbox_token`. It asks for the key and secret of a Dropbox app, which needs the permission
`files.content.write` before the login. This is only needed once, as the refresh token in the file does not expire.

[How to get a Dropbox refresh token for a server app](https://gist.github.com/fr-ser/bf34fdc2ca83a05618d12080d059d0cb)
describes how to create the app and helps with errors.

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
load the dashboards into Grafana and run Grafana on a Raspberry Pi Zero 2.

## License

[MIT](LICENSE)
