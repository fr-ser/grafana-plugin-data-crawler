package crawler_run

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	"grafana-plugin-loader/pkg/testutils"
)

// createLogger returns a logger that panics after a fatal line instead of exiting
func createLogger(run *Run, level zapcore.Level) *zap.SugaredLogger {
	core := zapcore.NewCore(
		zapcore.NewConsoleEncoder(zap.NewProductionEncoderConfig()), zapcore.AddSync(&strings.Builder{}), level,
	)
	return run.AttachTo(zap.New(core, zap.OnFatal(zapcore.WriteThenPanic)).Sugar())
}

func logFatal(t *testing.T, logger *zap.SugaredLogger, message string) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Error("Expected the fatal line to stop the command")
		}
	}()
	logger.Fatal(message)
}

func readString(t *testing.T, db *sql.DB, query string) string {
	t.Helper()
	var value sql.NullString
	if err := db.QueryRow(query).Scan(&value); err != nil {
		t.Fatalf("Received error for %q: %s", query, err)
	}
	return value.String
}

func assertString(t *testing.T, db *sql.DB, query string, expected string) {
	t.Helper()
	if value := readString(t, db, query); value != expected {
		t.Errorf("Expected %q for %q. Got: %q", expected, query, value)
	}
}

const runQuery = "SELECT command || ' ' || status || ' ' || coalesce(error, '-') FROM crawler_runs"
const linesQuery = `SELECT group_concat(line || ' ' || level || ' ' || message, ', ')
	FROM (SELECT * FROM crawler_logs ORDER BY run_id, line)`

func TestSuccessfulRun(t *testing.T) {
	db, databaseLocation := testutils.CreateDatabase(t)
	run := New("load_grafana", databaseLocation)
	logger := createLogger(run, zap.InfoLevel)

	logger.Info("before")
	logger.Debug("hidden")
	assertString(t, db, "SELECT count(*) FROM crawler_runs", "0")

	if err := run.Store(); err != nil {
		t.Fatalf("Received error: %s", err)
	}
	logger.Warnf("after %d", 1)
	assertString(t, db, runQuery, "load_grafana running -")
	assertString(t, db, linesQuery, "1 info before, 2 warn after 1")
	assertString(t, db, "SELECT duration_ms IS NULL FROM crawler_runs", "1")

	if err := run.Finish(); err != nil {
		t.Fatalf("Received error: %s", err)
	}
	assertString(t, db, runQuery, "load_grafana success -")
	assertString(t, db, "SELECT duration_ms BETWEEN 0 AND 60000 FROM crawler_runs", "1")
	assertString(t, db, "SELECT abs(timestamp - strftime('%s', 'now')) < 60 FROM crawler_runs", "1")
	assertString(t, db, "SELECT abs(timestamp_ms / 1000 - strftime('%s', 'now')) < 60 FROM crawler_logs LIMIT 1", "1")
}

func TestFailedRun(t *testing.T) {
	db, databaseLocation := testutils.CreateDatabase(t)
	run := New("load_github", databaseLocation)
	logger := createLogger(run, zap.InfoLevel)
	if err := run.Store(); err != nil {
		t.Fatalf("Received error: %s", err)
	}

	logFatal(t, logger, "no network")

	assertString(t, db, runQuery, "load_github failed no network")
	assertString(t, db, linesQuery, "1 fatal no network")
	assertString(t, db, "SELECT duration_ms IS NOT NULL FROM crawler_runs", "1")
}

func TestFailureBeforeTheRunIsStored(t *testing.T) {
	db, databaseLocation := testutils.CreateDatabase(t)
	logger := createLogger(New("load_github", databaseLocation), zap.InfoLevel)

	logger.Info("app started")
	logFatal(t, logger, "no token")

	assertString(t, db, runQuery, "load_github failed no token")
	assertString(t, db, linesQuery, "1 info app started, 2 fatal no token")
}

func TestMissingTablesDoNotStopTheCommand(t *testing.T) {
	run := New("backup_database", filepath.Join(t.TempDir(), "plugin.db"))
	logger := createLogger(run, zap.InfoLevel)

	if err := run.Store(); err == nil {
		t.Error("Expected an error, as there are no tables")
	}
	logger.Info("still running")
	if err := run.Finish(); err != nil {
		t.Errorf("Received error: %s", err)
	}
	logFatal(t, logger, "the original error")
}

func TestOldRunsAreDeleted(t *testing.T) {
	db, databaseLocation := testutils.CreateDatabase(t)
	for id, age := range map[int]time.Duration{1: keepRunsFor + time.Hour, 2: keepRunsFor - time.Hour} {
		_, err := db.Exec(
			`INSERT INTO crawler_runs (id, command, timestamp, status) VALUES (?1, 'load_grafana', ?2, 'success');
			INSERT INTO crawler_logs VALUES (?1, 1, ?2 * 1000, 'info', 'line')`, id, time.Now().Add(-age).Unix(),
		)
		if err != nil {
			t.Fatalf("Received error: %s", err)
		}
	}

	if err := New("load_grafana", databaseLocation).Store(); err != nil {
		t.Fatalf("Received error: %s", err)
	}

	assertString(t, db, "SELECT group_concat(id) FROM crawler_runs", "2,3")
	assertString(t, db, "SELECT group_concat(run_id) FROM crawler_logs", "2")
}

func TestTheHistoryIsLimited(t *testing.T) {
	db, databaseLocation := testutils.CreateDatabase(t)
	_, err := db.Exec(
		`WITH RECURSIVE numbers AS (SELECT 1 AS i UNION ALL SELECT i + 1 FROM numbers WHERE i < ?1)
		INSERT INTO crawler_runs SELECT i, 'load_grafana', ?2, 1, 'success', NULL FROM numbers;
		INSERT INTO crawler_logs SELECT id, line, 0, 'info', 'line'
		FROM crawler_runs, (SELECT 1 AS line UNION SELECT 2 UNION SELECT 3 UNION SELECT 4 UNION SELECT 5)`,
		maxRuns+10, time.Now().Unix(),
	)
	if err != nil {
		t.Fatalf("Received error: %s", err)
	}

	if err := New("load_grafana", databaseLocation).Store(); err != nil {
		t.Fatalf("Received error: %s", err)
	}

	assertString(t, db, "SELECT count(*) || ' ' || max(id) FROM crawler_runs", "5000 5011")
	assertString(t, db, "SELECT count(*) || ' ' || max(run_id) FROM crawler_logs", "20000 5010")
}

func TestASingleRunIsLimited(t *testing.T) {
	db, databaseLocation := testutils.CreateDatabase(t)
	run := New("load_grafana", databaseLocation)
	logger := createLogger(run, zap.InfoLevel)
	if err := run.Store(); err != nil {
		t.Fatalf("Received error: %s", err)
	}

	for range maxLinesPerRun + 10 {
		logger.Info(strings.Repeat("ä", maxMessageBytes))
	}
	logFatal(t, logger, "x"+strings.Repeat("ä", maxMessageBytes))

	assertString(t, db, "SELECT count(*) FROM crawler_logs", "1001")
	assertString(t, db, "SELECT message FROM crawler_logs WHERE line = 1000",
		"too many lines, the next ones are only in the log file")
	assertString(t, db, "SELECT message FROM crawler_logs WHERE line = 1", strings.Repeat("ä", 250)+"...")
	// the last character is removed, as only the half of it fits
	assertString(t, db, "SELECT error FROM crawler_runs", "x"+strings.Repeat("ä", 249)+"...")
}
