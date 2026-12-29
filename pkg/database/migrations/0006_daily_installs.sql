-- The installs from grafana_installs without the multiple counting of grafana.com, see pkg/summary/installs.go.
CREATE TABLE grafana_installs_daily (
    day INTEGER, grafana_version TEXT, installs INTEGER,
    PRIMARY KEY (day, grafana_version)
) WITHOUT ROWID;
