-- Installs of the plugin per day and version of Grafana, see pkg/grafana/installs.go.
CREATE TABLE grafana_installs (
    day INTEGER, grafana_version TEXT, installs INTEGER,
    PRIMARY KEY (day, grafana_version)
) WITHOUT ROWID;
