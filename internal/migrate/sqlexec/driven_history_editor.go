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
	"fmt"
	"time"

	"seagull.sh/seagull/internal/migrate"
)

const (
	// rewritePlaceholderName is the 1-based bind-parameter index for the name column in the
	// history rewrite UPDATE statement.
	rewritePlaceholderName = 1

	// rewritePlaceholderChecksum is the 1-based bind-parameter index for the checksum column
	// in the history rewrite UPDATE statement.
	rewritePlaceholderChecksum = 2

	// rewritePlaceholderDownChecksum is the 1-based bind-parameter index for the
	// down_checksum column in the history rewrite UPDATE statement.
	rewritePlaceholderDownChecksum = 3

	// rewritePlaceholderDirty is the 1-based bind-parameter index for the dirty column in
	// the history rewrite UPDATE statement.
	rewritePlaceholderDirty = 4

	// rewritePlaceholderLastStatement is the 1-based bind-parameter index for the
	// last_statement column in the history rewrite UPDATE statement.
	rewritePlaceholderLastStatement = 5

	// rewritePlaceholderSplitterVersion is the 1-based bind-parameter index for the
	// splitter_version column in the history rewrite UPDATE statement.
	rewritePlaceholderSplitterVersion = 6

	// rewritePlaceholderStatementsHash is the 1-based bind-parameter index for the
	// statements_hash column in the history rewrite UPDATE statement.
	rewritePlaceholderStatementsHash = 7

	// rewritePlaceholderVersion is the 1-based bind-parameter index for the version column
	// in the history rewrite UPDATE statement.
	rewritePlaceholderVersion = 8
)

// historyProgress is what a rewritten history row records about a migration's run.
type historyProgress struct {
	// lastStatement is the 0-based index of the last completed statement, or nil when the
	// row records no statement progress.
	lastStatement *int

	// statementsHash is the digest of the completed statements, or nil with lastStatement.
	statementsHash *string

	// splitterVersion is the splitter version of the progress, or nil with lastStatement.
	splitterVersion *int

	// dirty reports whether the migration is recorded as partly applied.
	dirty bool
}

// SplitStatements divides a migration's content into the statements ExecuteMigration
// runs, under the backend's lexical rules (or its BackendSpec's Split).
//
// Takes content ([]byte) which is the migration's SQL.
//
// Returns []string which holds each statement's text.
// Returns error which wraps ErrMalformedStatement when the content cannot be split. A
// panic in a BackendSpec's Split is returned as an error, with its stack logged once
// through the default logger.
func (executor *Executor) SplitStatements(content []byte) ([]string, error) {
	return executor.runs.idle.backend.engine.split(context.Background(), string(content), nil)
}

// verifiedProgress records repair checkpoints using a previously verified split.
type verifiedProgress struct{ *Executor }

// RecordVerifiedProgress records the completed prefix of a verified migration.
//
// Takes migration (migrate.MigrationRecord) which identifies the dirty migration.
// Takes completed (int) which counts the statements already executed.
// Takes statements (migrate.VerifiedStatements) which contains the split verified under
// the migration lock.
//
// Returns error when the lock is lost, the checkpoint is invalid or history cannot be
// updated.
func (editor verifiedProgress) RecordVerifiedProgress(ctx context.Context, migration migrate.MigrationRecord, completed int, statements migrate.VerifiedStatements) error {
	return editor.recordProgress(ctx, migration, completed, statements)
}

// RecordApplied marks a migration as clean and applied without executing it.
//
// It stores the current name and checksums, clears progress, and preserves an existing
// row's applied time and duration.
//
// Takes migration (migrate.MigrationRecord) which holds the version, name and checksums.
//
// Returns error which wraps ErrLockLost when the run's lock may no longer be held, or
// when the history cannot be read or written.
func (executor *Executor) RecordApplied(ctx context.Context, migration migrate.MigrationRecord) (err error) {
	session := executor.runs.current()
	ctx, finish, lockError := session.guard(ctx)
	if lockError != nil {
		return fmt.Errorf("before recording migration %d: %w", migration.Version, lockError)
	}
	defer func() { err = finish(err) }()
	if err := session.rewriteHistory(ctx, migration, cleanHistoryRow()); err != nil {
		return err
	}
	return session.backend.engine.progress.reset(ctx, session, migration)
}

// RecordProgress sets a migration's completed statement count for repair.
//
// Zero removes its history row. Otherwise the next Up resumes from a dirty history row
// with the completed prefix's digest. An append-only backend removes the history row and
// records the checkpoint separately.
//
// Takes migration (migrate.MigrationRecord) which holds the version, name, checksums and
// content.
// Takes completed (int) which is how many leading statements ran.
//
// Returns error which wraps migrate.ErrInvalidConfig when completed is not at least zero
// and less than the number of statements, wraps ErrLockLost when the run's lock may no
// longer be held, or is the failure to split the content or write the history.
func (executor *Executor) RecordProgress(ctx context.Context, migration migrate.MigrationRecord, completed int) error {
	return executor.recordProgress(ctx, migration, completed, nil)
}

// recordProgress updates the dirty migration's stored statement progress.
//
// Takes migration (migrate.MigrationRecord) which identifies the dirty migration.
// Takes completed (int) which counts the statements already executed.
// Takes statements ([]string) which contains the verified split, or is nil to split the
// migration.
//
// Returns error which reports an invalid checkpoint or a history write failure.
func (executor *Executor) recordProgress(ctx context.Context, migration migrate.MigrationRecord, completed int, statements []string) (err error) {
	session := executor.runs.current()
	ctx, finish, lockError := session.guard(ctx)
	if lockError != nil {
		return fmt.Errorf("before recording migration %d progress: %w", migration.Version, lockError)
	}
	defer func() { err = finish(err) }()
	if statements == nil {
		var splitError error
		statements, splitError = session.backend.engine.split(ctx, string(migration.Content), nil)
		if splitError != nil {
			return fmt.Errorf("splitting migration %d statements: %w", migration.Version, splitError)
		}
	}
	if completed < 0 || completed >= len(statements) {
		return fmt.Errorf("migration %d has %d statements, so a partial run completed between 0 and %d of them, not %d: %w",
			migration.Version, len(statements), max(len(statements)-1, 0), completed, migrate.ErrInvalidConfig)
	}
	if completed == 0 {
		if err := session.deleteHistoryRow(ctx, migration.Version); err != nil {
			return err
		}
		return session.backend.engine.progress.reset(ctx, session, migration)
	}
	return session.backend.engine.progress.recordProgress(ctx, session, migration, statements, completed)
}

// rewriteHistory inserts a missing history row or replaces an existing row using the
// progress store.
//
// Takes migration (migrate.MigrationRecord) which holds the version, name and checksums.
// Takes row (historyProgress) which holds the dirty flag and statement progress to
// record.
//
// Returns error when the history cannot be read or written.
func (session *runSession) rewriteHistory(ctx context.Context, migration migrate.MigrationRecord, row historyProgress) error {
	exists, existsError := session.historyRecordExists(ctx, migration.Version)
	if existsError != nil {
		return existsError
	}
	if !exists {
		return session.insertHistoryRow(ctx, session.runner, migration, row, session.clock.Now(), 0)
	}
	return session.backend.engine.progress.rewrite(ctx, session, migration, row)
}

// updateHistoryRow replaces the name, checksums, dirty flag and statement progress of an
// existing history row, keeping its applied time and duration, and clears any rollback
// mark.
//
// Takes migration (migrate.MigrationRecord) which holds the version, name and checksums.
// Takes row (historyProgress) which holds the dirty flag and statement progress.
//
// Returns error when the UPDATE fails.
func (session *runSession) updateHistoryRow(ctx context.Context, migration migrate.MigrationRecord, row historyProgress) error {
	placeholder := session.backend.placeholder
	updateSQL := fmt.Sprintf(
		"UPDATE %s SET name = %s, checksum = %s, down_checksum = %s, dirty = %s, last_statement = %s, %s = %s, %s = %s, %s = FALSE WHERE version = %s",
		session.tables.history,
		placeholder(rewritePlaceholderName),
		placeholder(rewritePlaceholderChecksum),
		placeholder(rewritePlaceholderDownChecksum),
		placeholder(rewritePlaceholderDirty),
		placeholder(rewritePlaceholderLastStatement),
		splitterVersionColumn, placeholder(rewritePlaceholderSplitterVersion),
		statementsHashColumn, placeholder(rewritePlaceholderStatementsHash),
		rollingBackColumn,
		placeholder(rewritePlaceholderVersion),
	)
	_, updateError := session.runner.ExecContext(ctx, updateSQL,
		migration.Name, migration.Checksum, nullableDownChecksum(migration.DownChecksum), row.dirty,
		nullableValue(row.lastStatement), nullableValue(row.splitterVersion), nullableValue(row.statementsHash), migration.Version,
	)
	if updateError != nil {
		return fmt.Errorf("rewriting the history of migration %d: %w", migration.Version, updateError)
	}
	return nil
}

// replaceHistoryRow replaces the history row of an append-only history. It reads the
// row's applied time and duration and inserts the new row with them.
//
// The history is a ReplacingMergeTree versioned by applied_at, which keeps, of the rows
// for one version, the one with the latest applied_at and, among equals, the one inserted
// last. The new row carries the old row's applied_at, so it replaces the old without a
// delete, and a failed insert leaves the old row in place. Only when the old row's
// applied time cannot be read, so the new row could not be sure to outrank it, is the old
// row removed first with the backend's synchronous delete.
//
// Takes migration (migrate.MigrationRecord) which holds the version, name and checksums.
// Takes row (historyProgress) which holds the dirty flag and statement progress.
//
// Returns error when the row cannot be read, removed or inserted.
func (session *runSession) replaceHistoryRow(ctx context.Context, migration migrate.MigrationRecord, row historyProgress) error {
	table := session.tables.history
	selectSQL := fmt.Sprintf("SELECT applied_at, duration_ms FROM %s%s WHERE version = %s",
		table, session.backend.engine.historyReadModifier, session.backend.placeholder(1))
	var rawAppliedAt any
	var durationMs int64
	if scanError := session.runner.QueryRowContext(ctx, selectSQL, migration.Version).Scan(&rawAppliedAt, &durationMs); scanError != nil {
		return fmt.Errorf("reading the history of migration %d: %w", migration.Version, scanError)
	}
	var fallbacks appliedAtFallbacks
	appliedAt := fallbacks.parse(rawAppliedAt, migration.Version)
	fallbacks.report(ctx, table)
	if fallbacks.count > 0 {
		if deleteError := session.deleteHistoryRow(ctx, migration.Version); deleteError != nil {
			return deleteError
		}
	}
	return session.insertHistoryRow(ctx, session.runner, migration, row, appliedAt, durationMs)
}

// insertHistoryRow inserts a history row.
//
// Takes runner (execContextRunner) which executes the INSERT.
// Takes migration (migrate.MigrationRecord) which holds the version, name and checksums.
// Takes row (historyProgress) which holds the dirty flag and statement progress.
// Takes appliedAt (time.Time) which is the applied time to record.
// Takes durationMs (int64) which is the duration to record.
//
// Returns error when the INSERT fails.
func (session *runSession) insertHistoryRow(
	ctx context.Context,
	runner execContextRunner,
	migration migrate.MigrationRecord,
	row historyProgress,
	appliedAt time.Time,
	durationMs int64,
) error {
	_, insertError := runner.ExecContext(ctx, session.statements.insertHistory,
		migration.Version, migration.Name, migration.Checksum, appliedAt.UTC(), durationMs,
		nullableDownChecksum(migration.DownChecksum), nullableValue(row.lastStatement), row.dirty,
		nullableValue(row.splitterVersion), nullableValue(row.statementsHash),
	)
	if insertError != nil {
		return fmt.Errorf("recording the history of migration %d: %w", migration.Version, insertError)
	}
	return nil
}

// deleteHistoryRow removes a migration's history row, with the engine's synchronous
// delete where it has one. A missing row is not an error.
//
// Takes version (int64) which identifies the row.
//
// Returns error when the DELETE fails.
func (session *runSession) deleteHistoryRow(ctx context.Context, version int64) error {
	if _, deleteError := session.runner.ExecContext(ctx, session.statements.deleteHistory, version); deleteError != nil {
		return fmt.Errorf("removing the history of migration %d: %w", version, deleteError)
	}
	return nil
}

// nullableValue returns the value a pointer points to as a bind value, or nil for NULL.
//
// Takes value (*T) which is the optional value.
//
// Returns any which is the value or nil.
func nullableValue[T any](value *T) any {
	if value == nil {
		return nil
	}
	return *value
}
