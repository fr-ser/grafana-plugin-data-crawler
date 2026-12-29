# Grafana Plugin Data Crawler

[![CI](https://github.com/fr-ser/grafana-plugin-data-crawler/actions/workflows/ci_cd.yml/badge.svg)](https://github.com/fr-ser/grafana-plugin-data-crawler/actions/workflows/ci_cd.yml)

A small hobby project, mainly to test the
[frser-sqlite-datasource](https://grafana.com/grafana/plugins/frser-sqlite-datasource/) Grafana plugin
([source code](https://github.com/fr-ser/grafana-sqlite-datasource)) with real data: it stores the download and
traffic numbers of the plugin in a SQLite database and charts them with the dashboards in `grafana/dashboards/`.

It is meant to run once a day via cron, e.g. on a Raspberry Pi Zero.

## Commands

The project is a single executable (`pkg/crawler/`). Each command does one thing, e.g. loads one data set, so that a failure
does not affect the others:

| Command                  | What it does                                                                                       | Token            | Name of the runs         |
| ------------------------ | -------------------------------------------------------------------------------------------------- | ---------------- | ------------------------ |
| `load grafana downloads` | Loads the total downloads per plugin version from grafana.com                                      |                  | `load_grafana_downloads` |
| `load grafana installs`  | Loads the [installs by Grafana version](docs/database.md#installs-by-grafana-version) from grafana.com | `.grafana_token` | `load_grafana_installs`  |
| `load grafana comparison` | Loads the [active installs](docs/database.md#comparison-with-other-plugins) of this and two other plugins from grafana.com |  | `load_grafana_comparison` |
| `load github releases`   | Loads the download counts of all release assets on GitHub                                          |                  | `load_github_releases`   |
| `load github traffic`    | Loads the page views of the GitHub repository in the past 14 days                                  | `.github_token`  | `load_github_traffic`    |
| `backup`                 | Checks the database for consistency and uploads it to Dropbox, replacing the previous backup       | `.dropbox_token` | `backup_database`        |
| `migrate`                | Creates the database or updates it to the latest version (see [Migrations](docs/database.md#migrations)) and rebuilds the daily summaries | | `migrate_database` |

The plugin and repository names are currently hardcoded in `pkg/grafana/` and `pkg/github_crawler/releases.go`.

To add a data set, add a command to `pkg/crawler/`, a cron job to `cron/configure.sh` and its name to the dashboards.
The tests check that none of them is forgotten.

### Database

[docs/database.md](docs/database.md) describes the tables, what to know about the data, and how to change the tables or go
back to an older version.

### Monitoring

Every command stores its runs and log lines in the database, which the dashboard `grafana/dashboards/crawler_dashboard.json` shows.
An optional [Grafana alert](docs/host_setup.md#alert-for-failed-runs) reports failed runs. If a run is missing in the
dashboard, check the log files, as they do not depend on the database.

## Configuration

The commands are configured with environment variables. All of them have defaults, so usually nothing
needs to be set when the commands run from the folder that contains the database.

| Variable             | Default                                                          | Used by           |
| -------------------- | ---------------------------------------------------------------- | ----------------- |
| `DB_LOCATION`        | `./plugin.db`                                                    | all               |
| `LOG_LEVEL`          | `info` (`debug`, `info`, `warn`, `error`)                        | all               |
| `LOG_DESTINATION`    | `./<name of the runs>.log`, e.g. `./load_grafana_installs.log`   | all               |
| `LOG_MAX_SIZE_BYTES` | `5000000`                                                        | all               |
| `GRAFANA_TOKEN`      | `./.grafana_token` (path to a file containing the token)         | `load grafana installs` |
| `GITHUB_TOKEN`       | `./.github_token` (path to a file containing the token)          | `load github traffic` |
| `DROPBOX_TOKEN`      | `./.dropbox_token` (path to the file of the [Dropbox login](#dropbox-login)) | `backup`          |

Logs are written to stderr and to the log file. When a command starts and its log file is bigger than
`LOG_MAX_SIZE_BYTES`, the file is moved to `<log file>.backup` (replacing an older backup).

The `make run-*` and `make migrate-db` targets use the `LOG_LEVEL` `debug` unless it is set, e.g. with
`LOG_LEVEL=info make run-load-github`.

### Tokens

The token files are listed in `.gitignore` and must never be committed.

- **`.grafana_token`**: a token of an
  [access policy](https://grafana.com/orgs/frser/access-policies) on grafana.com. The realm of the policy has to be the
  whole organization, not the stack with the same name. It only needs the scope `orgs:read`, which is not listed for stacks.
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

Run `make install-dependencies` to download the Go dependencies. The development tools do not need to be installed:
the `make` targets run them with the versions from `go.mod` and the `Makefile`.

### Testing

`make test` runs the linter (including a `gofmt` check) and the unit tests (`make test-lint` and `make test-unit` run them separately).
CI runs the same commands and also checks that the executable builds.

`make audit` checks the dependencies and the Go version for known vulnerabilities with
[govulncheck](https://go.dev/doc/security/vuln/). It fails only for vulnerabilities in code that is actually called.
CI runs it as a separate job.

### Running the commands locally

```sh
make migrate-db        # creates ./plugin.db with the tables or updates it
make run-load-grafana  # needs ./.grafana_token for the installs by Grafana version
make run-load-github   # needs ./.github_token for the traffic
```

A single data set can be loaded with e.g. `make run-load-grafana-downloads`. There is no `make` target to run the backup;
use `go run ./pkg/crawler backup` (needs `./.dropbox_token`, see [Dropbox login](#dropbox-login)).

## Host setup

[docs/host_setup.md](docs/host_setup.md) describes how to deploy the crawler to a device (by hand or with GitHub Actions),
load the dashboards into Grafana and run Grafana on a Raspberry Pi Zero 2.

## License

[MIT](LICENSE)
