# Database

The tables are created by the [migrations](#migrations) in `pkg/database/migrations/`, which also show the columns:

| Table                                    | Content                                                                          |
| ---------------------------------------- | -------------------------------------------------------------------------------- |
| `grafana`                                | total downloads on grafana.com, one row per plugin version and run               |
| `grafana_installs`                       | [installs by Grafana version](#installs-by-grafana-version), one row per version and day |
| `github_traffic_views`                   | page views of the GitHub repository, one row per day                             |
| `github_releases`                        | total downloads on GitHub, one row per release asset and run                     |
| `grafana_daily`, `github_releases_daily` | downloads per day, calculated from `grafana` and `github_releases`               |
| `crawler_runs`, `crawler_logs`           | runs of the commands and their log lines, kept for a year                        |

Timestamps are Unix timestamps in seconds, except for `timestamp_ms` (milliseconds).
In an uploaded backup the last run is always unfinished, as the upload is part of it.

The `*_daily` tables exist because calculating the downloads in every panel is too slow on a Raspberry Pi.
They are rebuilt after each run, so never change them by hand. `pkg/summary/summary.go` describes the calculation.

## Installs by Grafana version

The data comes from the API behind the
[plugin statistics](https://grafana.com/orgs/frser/plugin-stats/frser-sqlite-datasource) on grafana.com and starts in April 2025.

- The API is not documented. If it changes, `load grafana installs` fails, which does not affect the downloads.
- The numbers are about three times the real installs, as grafana.com adds up several counts per day (mostly three). They
  jump on days with more or fewer counts. The shares of the versions are not affected.
- The growth of the installs is only correct while the usual number of counts stays the same. `load grafana installs` checks this for
  the past 14 days and fails if it changed. In this case adjust `installsFactor` in `pkg/grafana/installs_factor.go` and the
  panel "Growth of Active Installs", which would show a jump.
- The versions are named as on grafana.com, e.g. `13-4`, `11` or `below-8`. Which minor versions are listed separately has
  changed over time.

## Migrations

`make deploy` and all `load` commands apply pending migrations automatically, all in one transaction.
Executables that are older than the database refuse to load data into it.

**To change the tables**, add a file with the next number, e.g. `0005_add_country.sql`. Never change a migration that was
already deployed, as it does not run again.

**To go back**, stop the cron jobs, replace `plugin.db` with the copy `plugin.db.backup-v<old version>` and deploy the previous
version of the executable. The copy is made before existing data is migrated and is not deleted automatically.
