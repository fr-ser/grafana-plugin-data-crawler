// Package crawler_run stores the runs of the commands and their log lines in the database for the monitoring dashboard
package crawler_run

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	"grafana-plugin-loader/pkg/database"
)

// The states of a run. A run that was killed (e.g. by a power cut) keeps the status "running".
const (
	statusRunning = "running"
	statusSuccess = "success"
	statusFailed  = "failed"
)

// keepRunsFor limits the size of the history
const keepRunsFor = 365 * 24 * time.Hour

// Run is a single execution of a command
type Run struct {
	command          string
	databaseLocation string
	startedAt        time.Time

	db      *sql.DB // nil until the run is stored
	id      int64
	line    int
	pending []zapcore.Entry // logged before the run was stored
}

// New starts the run of a command. Nothing is written to the database before Store.
func New(command string, databaseLocation string) *Run {
	return &Run{command: command, databaseLocation: databaseLocation, startedAt: time.Now()}
}

// AttachTo returns a logger that also adds its lines to the run. A fatal line marks the run as failed.
func (r *Run) AttachTo(logger *zap.SugaredLogger) *zap.SugaredLogger {
	return logger.Desugar().WithOptions(zap.WrapCore(func(core zapcore.Core) zapcore.Core {
		return zapcore.NewTee(core, &logCore{LevelEnabler: core, run: r})
	})).Sugar()
}

// Store writes the run and the lines logged so far to the database. Later lines are written right away, so that
// they are not lost if the command is killed. It needs the tables from the migrations.
func (r *Run) Store() (err error) {
	if r.db != nil {
		return nil
	}

	db, err := database.Open(r.databaseLocation)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			db.Close()
		}
	}()

	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("error starting to store the run: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // does nothing after the commit

	result, err := tx.Exec(
		"INSERT INTO crawler_runs (command, timestamp, status) VALUES (?, ?, ?)",
		r.command, r.startedAt.Unix(), statusRunning,
	)
	if err != nil {
		return fmt.Errorf("error storing the run: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return fmt.Errorf("error reading the ID of the run: %w", err)
	}
	for i, entry := range r.pending {
		if err = insertLine(tx, id, i+1, entry); err != nil {
			return err
		}
	}

	oldest := r.startedAt.Add(-keepRunsFor).Unix()
	_, err = tx.Exec("DELETE FROM crawler_logs WHERE run_id IN (SELECT id FROM crawler_runs WHERE timestamp < ?)", oldest)
	if err != nil {
		return fmt.Errorf("error deleting old log lines: %w", err)
	}
	if _, err = tx.Exec("DELETE FROM crawler_runs WHERE timestamp < ?", oldest); err != nil {
		return fmt.Errorf("error deleting old runs: %w", err)
	}

	if err = tx.Commit(); err != nil {
		return fmt.Errorf("error committing the run: %w", err)
	}
	r.db, r.id, r.line, r.pending = db, id, len(r.pending), nil
	return nil
}

// Finish marks the run as successful
func (r *Run) Finish() error {
	return r.finish(statusSuccess, nil)
}

func (r *Run) finish(status string, message *string) error {
	if r.db == nil {
		return nil // storing the run failed, which was already reported
	}
	_, err := r.db.Exec(
		"UPDATE crawler_runs SET status = ?, error = ?, duration_ms = ? WHERE id = ?",
		status, message, time.Since(r.startedAt).Milliseconds(), r.id,
	)
	if err != nil {
		return fmt.Errorf("error storing the result of the run: %w", err)
	}
	return nil
}

func (r *Run) log(entry zapcore.Entry) error {
	if r.db == nil {
		r.pending = append(r.pending, entry)
		if entry.Level < zapcore.FatalLevel {
			return nil
		}
		// the last chance to store the run. It fails if e.g. the tables are missing.
		if err := r.Store(); err != nil {
			return err
		}
		return r.finish(statusFailed, &entry.Message)
	}

	r.line++
	err := insertLine(r.db, r.id, r.line, entry)
	if entry.Level >= zapcore.FatalLevel {
		err = errors.Join(err, r.finish(statusFailed, &entry.Message))
	}
	return err
}

type executor interface {
	Exec(query string, args ...any) (sql.Result, error)
}

func insertLine(db executor, runID int64, line int, entry zapcore.Entry) error {
	_, err := db.Exec(
		"INSERT INTO crawler_logs (run_id, line, timestamp_ms, level, message) VALUES (?, ?, ?, ?, ?)",
		runID, line, entry.Time.UnixMilli(), entry.Level.String(), entry.Message,
	)
	if err != nil {
		return fmt.Errorf("error storing the log line: %w", err)
	}
	return nil
}

// logCore passes the log lines to the run. zap prints the errors of Write to stderr.
type logCore struct {
	zapcore.LevelEnabler
	run *Run
}

// With ignores the fields, as the commands only log messages
func (c *logCore) With([]zapcore.Field) zapcore.Core { return c }

func (c *logCore) Check(entry zapcore.Entry, checked *zapcore.CheckedEntry) *zapcore.CheckedEntry {
	if c.Enabled(entry.Level) {
		return checked.AddCore(entry, c)
	}
	return checked
}

func (c *logCore) Write(entry zapcore.Entry, _ []zapcore.Field) error { return c.run.log(entry) }

func (c *logCore) Sync() error { return nil }
