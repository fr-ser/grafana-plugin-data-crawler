-- The history of the commands for the monitoring dashboard, see pkg/crawler_run.
CREATE TABLE crawler_runs (
    id INTEGER PRIMARY KEY, command TEXT, timestamp INTEGER, duration_ms INTEGER, status TEXT, error TEXT
);
CREATE TABLE crawler_logs (
    run_id INTEGER, line INTEGER, timestamp_ms INTEGER, level TEXT, message TEXT,
    PRIMARY KEY (run_id, line)
) WITHOUT ROWID;
