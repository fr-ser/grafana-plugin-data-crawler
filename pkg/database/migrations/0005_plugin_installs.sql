-- Active installs per day of the SQLite plugin and the plugins it is compared with, see pkg/grafana/comparison.go.
CREATE TABLE plugin_installs (
    day INTEGER, plugin TEXT, original_installs INTEGER, installs INTEGER,
    PRIMARY KEY (day, plugin)
) WITHOUT ROWID;
