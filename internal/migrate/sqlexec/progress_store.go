// Copyright 2026 PolitePixels Limited
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// This project stands against fascism, authoritarianism, and all forms of
// oppression. We built this to empower people, not to enable those who would
// strip others of their rights and dignity.

package sqlexec

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"seagull.sh/seagull/internal/logging"
	"seagull.sh/seagull/internal/migrate"
)

// progressStore records progress for migrations outside a transaction.
type progressStore interface {
	// validate reports what the store needs from the engine that it lacks.
	//
	// Takes candidate (*engine) which is the engine.
	//
	// Returns error which wraps migrate.ErrInvalidConfig, or nil.
	validate(candidate *engine) error

	// ensure creates the tables the store keeps beside the history table.
	//
	// Takes session (*runSession) which names the run's tables.
	// Takes runner (queryRunner) which is the run's connection.
	//
	// Returns error when a table cannot be created.
	ensure(ctx context.Context, session *runSession, runner queryRunner) error

	// up returns the progress of an up migration that runs outside a transaction.
	//
	// Takes session (*runSession) which writes the history.
	// Takes run (*migrationRun) which is the migration.
	//
	// Returns runProgress which keeps its progress and writes its record.
	up(session *runSession, run *migrationRun) runProgress

	// markRollback records that a down migration is about to run outside a transaction.
	//
	// Takes session (*runSession) which writes the history.
	// Takes runner (execContextRunner) which is the run's connection.
	// Takes record (migrate.MigrationRecord) which is the migration.
	//
	// Returns error when the mark cannot be written.
	markRollback(ctx context.Context, session *runSession, runner execContextRunner, record migrate.MigrationRecord) error

	// reset forgets the statements an interrupted run of the migration completed.
	//
	// Takes session (*runSession) which writes the history.
	// Takes record (migrate.MigrationRecord) which is the migration.
	//
	// Returns error when the history cannot be written.
	reset(ctx context.Context, session *runSession, record migrate.MigrationRecord) error

	// recordProgress records, for a repair, that the first completed statements of the
	// migration ran. Completed is at least one and less than the statement count.
	//
	// Takes session (*runSession) which writes the history.
	// Takes record (migrate.MigrationRecord) which is the migration.
	// Takes statements ([]string) which contains the verified split, or is nil to split the
	// migration.
	// Takes completed (int) which is how many of them ran.
	//
	// Returns error which reports an invalid checkpoint or a history write failure.
	recordProgress(ctx context.Context, session *runSession, record migrate.MigrationRecord, statements []string, completed int) error

	// rewrite replaces the migration's existing history row.
	//
	// Takes session (*runSession) which writes the history.
	// Takes record (migrate.MigrationRecord) which is the migration.
	// Takes row (historyProgress) which holds the dirty flag and statement progress.
	//
	// Returns error when the row cannot be replaced.
	rewrite(ctx context.Context, session *runSession, record migrate.MigrationRecord, row historyProgress) error
}

// rowStore keeps a migration's progress in its own history row.
type rowStore struct{}

// appendOnlyStore keeps a migration's progress in a progress table, for an engine whose
// history rows cannot be updated in place.
type appendOnlyStore struct{}

// rowRun checkpoints an up migration in its own history row outside a transaction.
//
// The row starts dirty. Checkpoints record the last completed statement, splitter version
// and prefix digest at the configured batch interval. A retry verifies that prefix before
// skipping it. The final write marks the row clean.
type rowRun struct {
	// session writes the history row.
	session *runSession

	// run is the migration and the digest of its completed statements.
	run *migrationRun

	// flushed is the last statement whose progress the row records.
	flushed int

	// batch is how many statements may complete between progress writes.
	batch int
}

// rollbackRun is a down migration outside a transaction. Its store marks the rollback
// first, so a rollback that stops part-way is never taken for applied, and the history
// row is removed once every statement has run.
type rollbackRun struct {
	// start is when the rollback began.
	start time.Time

	// session writes the history.
	session *runSession

	// store marks the rollback.
	store progressStore

	// record is the migration.
	record migrate.MigrationRecord
}

// progressTable records migration or seed checkpoints in an append-only table.
//
// Each completed statement gets a row. Completion writes the history record before the
// final checkpoint so a later run of the same version starts from the beginning.
type progressTable struct {
	// changed is the origin's refusal for a file edited since it stopped, given the last
	// statement it completed and how many statements it has now.
	changed func(last, count int) error

	// record writes the run's record.
	record recordStep

	// insert appends a row given the version, checksum and last statement.
	insert string

	// read selects the latest row's checksum and last statement given the version.
	read string

	// checksum is the file's checksum as the run sees it.
	checksum string

	// origin names the file and gives its version.
	origin runOrigin
}

// validate needs nothing from the engine.
//
// Returns error which is always nil.
func (rowStore) validate(_ *engine) error {
	return nil
}

// ensure creates nothing beside the history table.
//
// Returns error which is always nil.
func (rowStore) ensure(_ context.Context, _ *runSession, _ queryRunner) error {
	return nil
}

// up returns the row progress of an up migration.
//
// Takes session (*runSession) which writes the history row.
// Takes run (*migrationRun) which is the migration.
//
// Returns runProgress which keeps the progress in the row.
func (rowStore) up(session *runSession, run *migrationRun) runProgress {
	return &rowRun{session: session, run: run, flushed: run.record.SkipUpTo, batch: session.progressBatchSize()}
}

// markRollback marks the migration's history row as rolling back, dirty and with no
// statement completed.
//
// Takes session (*runSession) which renders the history SQL.
// Takes runner (execContextRunner) which is the run's connection.
// Takes record (migrate.MigrationRecord) which is the migration.
//
// Returns error when the UPDATE fails.
func (rowStore) markRollback(ctx context.Context, session *runSession, runner execContextRunner, record migrate.MigrationRecord) error {
	updateSQL := fmt.Sprintf(
		"UPDATE %s SET dirty = TRUE, last_statement = -1, %s = NULL, %s = TRUE WHERE version = %s",
		session.tables.history, statementsHashColumn, rollingBackColumn, session.backend.placeholder(1),
	)
	if _, updateError := runner.ExecContext(ctx, updateSQL, record.Version); updateError != nil {
		return fmt.Errorf("marking the rollback of migration %d: %w", record.Version, updateError)
	}
	return nil
}

// reset does nothing, since the row's own progress is rewritten with it.
//
// Returns error which is always nil.
func (rowStore) reset(_ context.Context, _ *runSession, _ migrate.MigrationRecord) error {
	return nil
}

// recordProgress rewrites the migration's history row as dirty, with the digest of the
// completed statements, so the next Up resumes after them.
//
// Takes session (*runSession) which writes the history row.
// Takes record (migrate.MigrationRecord) which is the migration.
// Takes statements ([]string) which contains the verified split, or is nil to split the
// migration.
// Takes completed (int) which is how many of them ran.
//
// Returns error which reports an invalid checkpoint or a history write failure.
func (rowStore) recordProgress(ctx context.Context, session *runSession, record migrate.MigrationRecord, statements []string, completed int) error {
	digest := newStatementDigest()
	for _, statement := range statements[:completed] {
		digest.add(statement)
	}
	return session.rewriteHistory(ctx, record, historyProgress{
		lastStatement:   new(completed - 1),
		statementsHash:  new(digest.sum()),
		splitterVersion: new(splitterVersion),
		dirty:           true,
	})
}

// rewrite updates the existing history row in place.
//
// Takes session (*runSession) which writes the history row.
// Takes record (migrate.MigrationRecord) which is the migration.
// Takes row (historyProgress) which holds the dirty flag and statement progress.
//
// Returns error when the UPDATE fails.
func (rowStore) rewrite(ctx context.Context, session *runSession, record migrate.MigrationRecord, row historyProgress) error {
	return session.updateHistoryRow(ctx, record, row)
}

// validate needs the engine's progress table.
//
// Takes candidate (*engine) which is the engine.
//
// Returns error which wraps migrate.ErrInvalidConfig when the engine has no progress
// table.
func (appendOnlyStore) validate(candidate *engine) error {
	if candidate.createProgressTable != nil {
		return nil
	}
	return fmt.Errorf("%w: AppendOnlyHistory needs CreateProgressTable, so an interrupted migration resumes instead of running its statements again", errInvalidSpec)
}

// ensure creates the migration progress table.
//
// Takes session (*runSession) which names the table.
// Takes runner (queryRunner) which is the run's connection.
//
// Returns error when the table cannot be created.
func (appendOnlyStore) ensure(ctx context.Context, session *runSession, runner queryRunner) error {
	progress := session.tables.migrationProgress
	if createError := ensureTable(ctx, runner, progress, session.statements.createMigrationProgress); createError != nil {
		return fmt.Errorf("creating migration progress table: %w", createError)
	}
	return nil
}

// up returns the progress-table progress of an up migration, whose record is a single
// completed history row.
//
// Takes session (*runSession) which writes the history.
// Takes run (*migrationRun) which is the migration.
//
// Returns runProgress which keeps the progress in the progress table.
func (appendOnlyStore) up(session *runSession, run *migrationRun) runProgress {
	changed := func(last, count int) error {
		return &migrate.ResumeMismatchError{
			Name: run.record.Name, Version: run.record.Version, LastStatement: last,
			RecordedSplitterVersion: splitterVersion, SplitterVersion: splitterVersion, StatementCount: count,
		}
	}
	record := func(ctx context.Context, runner execContextRunner) error {
		durationMs := session.clock.Now().Sub(run.start).Milliseconds()
		return session.insertHistoryRow(ctx, runner, run.record, cleanHistoryRow(), run.start, durationMs)
	}
	return session.backend.engine.progressTable(session.tables.migrationProgress, run.origin, run.record.Checksum, changed, record)
}

// markRollback resets the migration's progress. An earlier Up whose final progress row
// failed leaves the progress of its last statement, and without the reset the next Up
// would take every statement as already run.
//
// Takes session (*runSession) which writes the progress table.
// Takes runner (execContextRunner) which is the run's connection.
// Takes record (migrate.MigrationRecord) which is the migration.
//
// Returns error when the progress row cannot be written.
func (appendOnlyStore) markRollback(ctx context.Context, session *runSession, runner execContextRunner, record migrate.MigrationRecord) error {
	return session.appendProgress(ctx, runner, record, progressFinished)
}

// reset appends a finished progress row, so the next run starts from the beginning.
//
// Takes session (*runSession) which writes the progress table.
// Takes record (migrate.MigrationRecord) which is the migration.
//
// Returns error when the progress row cannot be written.
func (appendOnlyStore) reset(ctx context.Context, session *runSession, record migrate.MigrationRecord) error {
	return session.appendProgress(ctx, session.runner, record, progressFinished)
}

// recordProgress removes the history row and records the progress in the progress table,
// where the next Up resumes from.
//
// Takes session (*runSession) which writes the history.
// Takes record (migrate.MigrationRecord) which is the migration.
// Takes completed (int) which is how many statements ran.
//
// Returns error which reports an invalid checkpoint or a history write failure.
func (appendOnlyStore) recordProgress(ctx context.Context, session *runSession, record migrate.MigrationRecord, _ []string, completed int) error {
	if err := session.deleteHistoryRow(ctx, record.Version); err != nil {
		return err
	}
	return session.appendProgress(ctx, session.runner, record, completed-1)
}

// rewrite inserts a row that replaces the existing one.
//
// Takes session (*runSession) which writes the history.
// Takes record (migrate.MigrationRecord) which is the migration.
// Takes row (historyProgress) which holds the dirty flag and statement progress.
//
// Returns error when the row cannot be read, removed or inserted.
func (appendOnlyStore) rewrite(ctx context.Context, session *runSession, record migrate.MigrationRecord, row historyProgress) error {
	return session.replaceHistoryRow(ctx, record, row)
}

// begin records the migration dirty before its first statement, unless it retries a dirty
// row, and resumes after the last statement that row completed.
//
// Takes runner (queryRunner) which is the run's connection.
//
// Returns int which is the last statement the row records as completed, or -1.
// Returns error when the dirty row cannot be written.
func (progress *rowRun) begin(ctx context.Context, runner queryRunner, _ statementRun) (int, error) {
	if progress.run.record.SkipUpTo >= 0 {
		return progress.run.record.SkipUpTo, nil
	}
	if err := progress.preRecord(ctx, runner); err != nil {
		return 0, err
	}
	return -1, nil
}

// checkpoint adds the statement to the digest and writes the progress when a batch is
// due. A failed write is logged but not returned, since a later checkpoint or the failure
// path writes the progress again.
//
// Takes runner (execContextRunner) which is the run's connection.
// Takes index (int) which is the statement that completed.
//
// Returns error which is always nil.
func (progress *rowRun) checkpoint(ctx context.Context, runner execContextRunner, index int) error {
	progress.run.digest.add(progress.run.statements[index])
	if index != len(progress.run.statements)-1 && index-progress.flushed < progress.batch {
		return nil
	}
	ctx, logger := logging.From(ctx)
	if flushError := progress.write(ctx, runner, index); flushError != nil {
		logger.WarnContext(ctx, "best-effort statement progress update failed",
			logging.ErrAttr(flushError),
			slog.Int64("version", progress.run.record.Version),
			slog.Int("last_statement", index),
		)
		return nil
	}
	progress.flushed = index
	return nil
}

// stopped writes the progress of the last completed statement when the row does not
// record it yet, so a retry resumes after it rather than running it again.
//
// Takes runner (execContextRunner) which is the run's connection.
// Takes last (int) which is the last completed statement, or -1.
//
// Returns error when the progress cannot be written.
func (progress *rowRun) stopped(ctx context.Context, runner execContextRunner, last int) error {
	if last <= progress.flushed {
		return nil
	}
	return progress.write(ctx, runner, last)
}

// complete marks the row clean and records the run's duration.
//
// Takes runner (queryRunner) which is the run's connection.
//
// Returns error when the UPDATE fails.
func (progress *rowRun) complete(ctx context.Context, runner queryRunner) error {
	session := progress.session
	placeholder := session.backend.placeholder
	durationMs := session.clock.Now().Sub(progress.run.start).Milliseconds()
	updateSQL := fmt.Sprintf("UPDATE %s SET dirty = %s, duration_ms = %s WHERE version = %s",
		session.tables.history, placeholder(clearDirtyPlaceholderDirty), placeholder(clearDirtyPlaceholderDurationMs),
		placeholder(clearDirtyPlaceholderVersion))
	if _, updateError := runner.ExecContext(ctx, updateSQL, false, durationMs, progress.run.record.Version); updateError != nil {
		return fmt.Errorf("clearing dirty flag for migration %d: %w", progress.run.record.Version, updateError)
	}
	return nil
}

// preRecord inserts the migration's history row as dirty with no statement completed, the
// splitter version and the digest of no statements, so a crash part-way leaves it
// recorded as in progress. A row that exists already is left alone.
//
// Takes runner (queryRunner) which is the run's connection.
//
// Returns error when the row cannot be read or inserted.
func (progress *rowRun) preRecord(ctx context.Context, runner queryRunner) error {
	session, record := progress.session, progress.run.record
	exists, existsError := session.historyRecordExists(ctx, record.Version)
	if existsError != nil {
		return fmt.Errorf("checking existing dirty record for migration %d: %w", record.Version, existsError)
	}
	if exists {
		return nil
	}
	row := historyProgress{lastStatement: new(-1), statementsHash: new(progress.run.digest.sum()), splitterVersion: new(splitterVersion), dirty: true}
	if insertError := session.insertHistoryRow(ctx, runner, record, row, progress.run.start, 0); insertError != nil {
		return fmt.Errorf("pre-recording dirty migration %d: %w", record.Version, insertError)
	}
	return nil
}

// write records the last completed statement with the splitter version and the digest of
// the statements completed so far.
//
// Takes runner (execContextRunner) which is the run's connection.
// Takes last (int) which is the 0-based index of the last completed statement.
//
// Returns error when the UPDATE fails.
func (progress *rowRun) write(ctx context.Context, runner execContextRunner, last int) error {
	placeholder := progress.session.backend.placeholder
	updateSQL := fmt.Sprintf("UPDATE %s SET last_statement = %s, %s = %s, %s = %s WHERE version = %s",
		progress.session.tables.history,
		placeholder(progressPlaceholderLastStatement),
		splitterVersionColumn, placeholder(progressPlaceholderSplitterVersion),
		statementsHashColumn, placeholder(progressPlaceholderStatementsHash),
		placeholder(progressPlaceholderVersion),
	)
	version := progress.run.record.Version
	if _, err := runner.ExecContext(ctx, updateSQL, last, splitterVersion, progress.run.digest.sum(), version); err != nil {
		return fmt.Errorf("updating statement progress for migration %d: %w", version, err)
	}
	return nil
}

// begin marks the rollback before the first statement runs.
//
// Takes runner (queryRunner) which is the run's connection.
//
// Returns int which is -1 after marking the rollback or zero on error.
// Returns error when the mark cannot be written.
func (progress rollbackRun) begin(ctx context.Context, runner queryRunner, _ statementRun) (int, error) {
	if err := progress.store.markRollback(ctx, progress.session, runner, progress.record); err != nil {
		return 0, err
	}
	return -1, nil
}

// checkpoint records nothing.
//
// Returns error which is always nil.
func (rollbackRun) checkpoint(_ context.Context, _ execContextRunner, _ int) error {
	return nil
}

// stopped records nothing, so the mark stays.
//
// Returns error which is always nil.
func (rollbackRun) stopped(_ context.Context, _ execContextRunner, _ int) error {
	return nil
}

// complete removes the migration's history row.
//
// Takes runner (queryRunner) which is the run's connection.
//
// Returns error when the DELETE fails.
func (progress rollbackRun) complete(ctx context.Context, runner queryRunner) error {
	durationMs := progress.session.clock.Now().Sub(progress.start).Milliseconds()
	return progress.session.updateHistory(ctx, runner, progress.record, migrate.MigrationDirectionDown, progress.start, durationMs)
}

// begin reads the last statement the file completed in an earlier run that stopped
// part-way.
//
// Takes runner (queryRunner) which is the connection to read on.
// Takes run (statementRun) which is the run and its statements as they split now.
//
// Returns int which is the zero-based index of the last completed statement, or -1 when
// no earlier run completed one or the last run finished.
// Returns error when the progress cannot be read or the file changed since it stopped.
func (progress progressTable) begin(ctx context.Context, runner queryRunner, run statementRun) (int, error) {
	var checksum string
	var last int
	switch err := runner.QueryRowContext(ctx, progress.read, progress.origin.version).Scan(&checksum, &last); {
	case errors.Is(err, sql.ErrNoRows):
		return progressFinished, nil
	case err != nil:
		return 0, fmt.Errorf("reading %s progress: %w", progress.origin, err)
	case last < 0:
		return progressFinished, nil
	case checksum != progress.checksum || last >= len(run.statements):
		return 0, progress.changed(last, len(run.statements))
	default:
		return last, nil
	}
}

// checkpoint appends a row recording the statement as completed.
//
// Takes runner (execContextRunner) which is the run's connection.
// Takes index (int) which is the statement that completed.
//
// Returns error when the row cannot be written.
func (progress progressTable) checkpoint(ctx context.Context, runner execContextRunner, index int) error {
	return progress.appendRow(ctx, runner, index)
}

// stopped records nothing, since every completed statement already has its row.
//
// Returns error which is always nil.
func (progressTable) stopped(_ context.Context, _ execContextRunner, _ int) error {
	return nil
}

// complete writes the record, then a finished row.
//
// Takes runner (queryRunner) which is the run's connection.
//
// Returns error when the record or the row cannot be written.
func (progress progressTable) complete(ctx context.Context, runner queryRunner) error {
	if recordError := progress.record(ctx, runner); recordError != nil {
		return recordError
	}
	return progress.appendRow(ctx, runner, progressFinished)
}

// appendRow appends a progress row.
//
// Takes runner (execContextRunner) which is the run's connection.
// Takes last (int) which is the last completed statement, or progressFinished.
//
// Returns error when the row cannot be written.
func (progress progressTable) appendRow(ctx context.Context, runner execContextRunner, last int) error {
	if _, err := runner.ExecContext(ctx, progress.insert, progress.origin.version, progress.checksum, last); err != nil {
		return fmt.Errorf("recording %s progress: %w", progress.origin, err)
	}
	return nil
}

// progressTable describes a progress table for one file.
//
// Takes table (string) which is the progress table as the run names it.
// Takes origin (runOrigin) which names the file.
// Takes checksum (string) which is the file's checksum.
// Takes changed (func(last, count int) error) which is the origin's refusal for a file
// edited since it stopped.
// Takes record (recordStep) which writes the run's record.
//
// Returns progressTable which reads and appends the file's rows.
func (e *engine) progressTable(table string, origin runOrigin, checksum string, changed func(last, count int) error, record recordStep) progressTable {
	return progressTable{
		changed:  changed,
		record:   record,
		insert:   e.progressInsertSQL(table),
		read:     e.progressReadSQL(table),
		checksum: checksum,
		origin:   origin,
	}
}

// appendProgress appends a row to the migration progress table.
//
// Takes runner (execContextRunner) which is the run's connection.
// Takes record (migrate.MigrationRecord) which holds the version and checksum.
// Takes last (int) which is the last completed statement, or progressFinished.
//
// Returns error when the row cannot be written.
func (session *runSession) appendProgress(ctx context.Context, runner execContextRunner, record migrate.MigrationRecord, last int) error {
	insert := session.backend.engine.progressInsertSQL(session.tables.migrationProgress)
	if _, err := runner.ExecContext(ctx, insert, record.Version, record.Checksum, last); err != nil {
		return fmt.Errorf("recording migration %d progress: %w", record.Version, err)
	}
	return nil
}

// cleanHistoryRow is the progress of a migration that ran to the end.
//
// Returns historyProgress which records no statement progress and a clean row.
func cleanHistoryRow() historyProgress {
	return historyProgress{lastStatement: nil, statementsHash: nil, splitterVersion: nil, dirty: false}
}
