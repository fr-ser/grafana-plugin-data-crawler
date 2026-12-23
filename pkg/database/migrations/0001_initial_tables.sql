-- IF NOT EXISTS, as databases that were created before there were migrations already have these tables
CREATE TABLE IF NOT EXISTS grafana (timestamp INTEGER, version TEXT, downloads INTEGER);
CREATE TABLE IF NOT EXISTS github_traffic_views (timestamp INTEGER PRIMARY KEY, count INTEGER, uniques INTEGER);
CREATE TABLE IF NOT EXISTS github_releases (timestamp INTEGER, tag TEXT, asset_name TEXT, downloads INTEGER);
