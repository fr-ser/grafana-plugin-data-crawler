-- Precalculated data for the dashboards, see pkg/summary. The content can be rebuilt from the other tables.
-- WITHOUT ROWID, as the primary key would otherwise be a separate index that stores most of the data twice.
CREATE TABLE grafana_daily (
    day INTEGER, version TEXT, total INTEGER, downloads INTEGER, last_crawl INTEGER,
    PRIMARY KEY (day, version)
) WITHOUT ROWID;
CREATE TABLE github_releases_daily (
    day INTEGER, tag TEXT, asset_name TEXT, total INTEGER, downloads INTEGER, last_crawl INTEGER,
    PRIMARY KEY (day, tag, asset_name)
) WITHOUT ROWID;
