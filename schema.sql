-- The tables of the database. Used by `make create-db` and by the tests.
CREATE TABLE grafana (timestamp INTEGER, version TEXT, downloads INTEGER);
CREATE TABLE github_traffic_views (timestamp INTEGER PRIMARY KEY, count INTEGER, uniques INTEGER);
CREATE TABLE github_releases (timestamp INTEGER, tag TEXT, asset_name TEXT, downloads INTEGER);
