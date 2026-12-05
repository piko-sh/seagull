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
	"time"

	"seagull.sh/seagull/internal/logging"
	"seagull.sh/seagull/internal/migrate"
	"seagull.sh/seagull/internal/observe"
	"seagull.sh/seagull/internal/sqllex"
)

const (
	// executingSQLFormat wraps the failure of a migration's SQL.
	executingSQLFormat = "executing SQL: %w"

	// insertPlaceholderVersion is the 1-based bind-parameter index for the version column.
	insertPlaceholderVersion = 1

	// insertPlaceholderName is the 1-based bind-parameter index for the name column.
	insertPlaceholderName = 2

	// insertPlaceholderChecksum is the 1-based bind-parameter index for the checksum column.
	insertPlaceholderChecksum = 3

	// insertPlaceholderAppliedAt is the 1-based bind-parameter index for the applied_at
	// column.
	insertPlaceholderAppliedAt = 4

	// insertPlaceholderDurationMs is the 1-based bind-parameter index for the duration_ms
	// column.
	insertPlaceholderDurationMs = 5

	// insertPlaceholderDownChecksum is the 1-based bind-parameter index for the
	// down_checksum column.
	insertPlaceholderDownChecksum = 6

	// insertPlaceholderLastStatement is the 1-based bind-parameter index for the
	// last_statement column.
	insertPlaceholderLastStatement = 7

	// insertPlaceholderDirty is the 1-based bind-parameter index for the dirty column.
	insertPlaceholderDirty = 8

	// insertPlaceholderSplitterVersion is the 1-based bind-parameter index for the
	// splitter_version column.
	insertPlaceholderSplitterVersion = 9

	// insertPlaceholderStatementsHash is the 1-based bind-parameter index for the
	// statements_hash column.
	insertPlaceholderStatementsHash = 10

	// progressPlaceholderLastStatement is the 1-based bind-parameter index for the
	// last_statement column in the progress UPDATE statement.
	progressPlaceholderLastStatement = 1

	// progressPlaceholderSplitterVersion is the 1-based bind-parameter index for the
	// splitter_version column in the progress UPDATE statement.
	progressPlaceholderSplitterVersion = 2

	// progressPlaceholderStatementsHash is the 1-based bind-parameter index for the
	// statements_hash column in the progress UPDATE statement.
	progressPlaceholderStatementsHash = 3

	// progressPlaceholderVersion is the 1-based bind-parameter index for the version column
	// in the progress UPDATE statement.
	progressPlaceholderVersion = 4

	// clearDirtyPlaceholderDirty is the 1-based bind-parameter index for the dirty column in
	// the UPDATE that marks a row clean.
	clearDirtyPlaceholderDirty = 1

	// clearDirtyPlaceholderDurationMs is the 1-based bind-parameter index for the
	// duration_ms column in the UPDATE that marks a row clean.
	clearDirtyPlaceholderDurationMs = 2

	// clearDirtyPlaceholderVersion is the 1-based bind-parameter index for the version
	// column in the UPDATE that marks a row clean.
	clearDirtyPlaceholderVersion = 3

	// defaultProgressUpdateBatchSize is the number of successful statements an executor
	// applies between writes to the last_statement column. It is one, to minimise the
	// completed work a crash or failed checkpoint can leave unrecorded.
	defaultProgressUpdateBatchSize = 1

	// checkpointFlushTimeout bounds the write of a resume checkpoint after a statement
	// failed or the run was cancelled, so a database that stopped answering cannot hold the
	// run up until the connection times out.
	checkpointFlushTimeout = 5 * time.Second
)

// Executor implements migrate.ExecutorPort over database/sql for every Backend.
//
// An Executor is safe for concurrent use. Its state is guarded by a mutex, and a second
// AcquireLock in the same process waits until ReleaseLock (TryAcquireLock fails with
// migrate.ErrLockNotAcquired instead), serialising runs on that executor. Coordination
// across processes depends on the backend's lock mode. When a run pins a session, other
// calls share it and may observe the run's uncommitted work. Drive one Executor from one
// Migrator, which runs its calls one at a time.
type Executor struct {
	// runs owns the process slot and publishes the current session.
	runs *runSessions
}

var (
	_ migrate.ExecutorPort = (*Executor)(nil)

	_ migrate.HistoryEditorPort = (*Executor)(nil)
)

// NewExecutor creates the migrate.ExecutorPort for a database/sql database, for use with
// migrate.New when executor settings such as the clock or progress batch size are needed.
//
// The history table is validated as a safe identifier first, which is what makes
// interpolating it into the executor's SQL safe.
//
// Takes database (*sql.DB) which is the database connection.
// Takes backend (Backend) which provides the database's SQL and locking.
// Takes options (...ExecutorOption) which set the clock and progress batch size.
//
// Returns *Executor which is ready to execute migrations.
// Returns error which is the backend's recorded option error, or wraps
// migrate.ErrInvalidConfig for a backend no constructor built, a nil database or an
// option given a value it cannot use.
func NewExecutor(database *sql.DB, backend Backend, options ...ExecutorOption) (*Executor, error) {
	if err := backend.usable(database); err != nil {
		return nil, err
	}
	if err := newExecutorSettings(options).invalid(); err != nil {
		return nil, err
	}
	return newExecutor(database, backend, options...), nil
}

// newExecutor assembles an Executor without validating the backend.
//
// Takes database (*sql.DB) which is the database connection.
// Takes backend (Backend) which provides the database's SQL and locking.
// Takes options (...ExecutorOption) which set the clock and progress batch size.
//
// Returns *Executor which is ready to execute migrations.
func newExecutor(database *sql.DB, backend Backend, options ...ExecutorOption) *Executor {
	return &Executor{
		runs: newRunSessions(database, backend, migrationRunKind, newExecutorSettings(options)),
	}
}

// LexicalRules returns the lexical rules of the executor's engine, so a Migrator reads a
// migration's directive comments as the engine writes SQL.
//
// Returns sqllex.Rules which are the engine's rules.
func (executor *Executor) LexicalRules() sqllex.Rules {
	return sqllex.CloneRules(executor.runs.idle.backend.engine.rules)
}

// EnsureMigrationTable creates the migration history and progress tables when they do not
// exist.
//
// Existing tables are probed before creation so a caller with write access can use them
// without CREATE privileges. An existing table is taken to have the current columns.
//
// Returns error when a table cannot be created.
func (executor *Executor) EnsureMigrationTable(ctx context.Context) (err error) {
	session := executor.runs.current()
	ctx, finish, lockError := session.guard(ctx)
	if lockError != nil {
		return fmt.Errorf("before ensuring migration tables: %w", lockError)
	}
	defer func() { err = finish(err) }()
	runner := session.runner
	history := session.tables.history
	if createError := ensureTable(ctx, runner, history, session.statements.createHistory); createError != nil {
		return fmt.Errorf("creating migration table: %w", createError)
	}
	return session.backend.engine.progress.ensure(ctx, session, runner)
}

// AcquireLock takes the backend's migration lock, waiting while another goroutine in the
// process or another process holds it.
//
// Locks that are session-scoped pin a dedicated connection, which every call runs on
// until ReleaseLock. A table lock also pins a second connection for the work, since its
// own session holds the lock's transaction. On PostgreSQL, TimescaleDB and CockroachDB a
// run always works on one pinned session, a connection of its own under LockNone, and it
// reads that session's current schema before anything runs. The history table is
// qualified by it for the rest of the run, so a migration's SET search_path cannot move
// it.
//
// Returns error when the lock cannot be acquired or ctx ends first.
func (executor *Executor) AcquireLock(ctx context.Context) error {
	return executor.runs.acquire(ctx, true)
}

// TryAcquireLock takes the migration lock only when it is free.
//
// Returns error which wraps migrate.ErrLockNotAcquired when another goroutine or process
// holds the lock, or the failure otherwise.
func (executor *Executor) TryAcquireLock(ctx context.Context) error {
	return executor.runs.acquire(ctx, false)
}

// ReleaseLock releases the migration lock and its pinned connections.
//
// Release atomically detaches the held session. A release with no held session does
// nothing. On backends with a current schema, the run's session is discarded.
//
// Returns error when the lock cannot be released or the connection the run worked on
// apart from the lock's session cannot be closed.
func (executor *Executor) ReleaseLock(ctx context.Context) error {
	return executor.runs.release(ctx)
}

// ExecuteMigration runs one migration and updates its history for the requested
// direction.
//
// The executor checks the lock before running SQL. Lease loss cancels the run with
// ErrLockLost. A transaction rolls back. A nontransactional run records completed
// statements where the backend supports checkpoints.
//
// A clean migration and its history change commit together when the backend and all
// statements support a transaction and useTransaction is true. Otherwise, an up migration
// starts with a dirty row and checkpoints according to WithProgressBatchSize. Append-only
// backends checkpoint each statement separately and write the history record at
// completion. A nontransactional rollback marks its row or clears append-only progress
// before running, then removes the history row at completion.
//
// When SkipUpTo identifies a completed statement, its index, splitter version and digest
// through that statement must match before execution can resume. A mismatch returns
// *migrate.ResumeMismatchError without running any statements.
//
// Takes migration (migrate.MigrationRecord) which holds the migration SQL and metadata.
// Takes direction (migrate.MigrationDirection) which specifies whether this is an up or
// down migration.
// Takes useTransaction (bool) which is false when the migration asks to run without a
// transaction.
//
// Returns error when the lock was lost, the migration cannot be split or resumed, or its
// SQL or history update fails.
func (executor *Executor) ExecuteMigration(
	ctx context.Context,
	migration migrate.MigrationRecord,
	direction migrate.MigrationDirection,
	useTransaction bool,
) (err error) {
	session := executor.runs.current()
	ctx, finish, lockError := session.guard(ctx)
	if lockError != nil {
		return fmt.Errorf("before migration %d: %w", migration.Version, lockError)
	}
	defer func() { err = finish(err) }()
	engine := session.backend.engine
	prepared, prepareError := engine.newStatementRun(ctx, migrationOrigin(migration), migration.Content, session.clock.Now())
	if prepareError != nil {
		return prepareError
	}
	digest, resumeError := resumeDigest(migration, prepared.statements)
	if resumeError != nil {
		return resumeError
	}
	run := &migrationRun{statementRun: prepared, digest: digest, record: migration}
	session, release, pinError := run.pinSession(ctx, session)
	if pinError != nil {
		return pinError
	}
	defer release()

	runner := session.runner
	allowed := useTransaction && engine.transactionalDDL && !migration.Dirty
	record := func(ctx context.Context, transaction execContextRunner) error {
		durationMs := session.clock.Now().Sub(run.start).Milliseconds()
		return session.updateHistory(ctx, transaction, migration, direction, run.start, durationMs)
	}
	outside := engine.progress.up(session, run)
	if direction == migrate.MigrationDirectionDown {
		outside = rollbackRun{start: run.start, session: session, store: engine.progress, record: migration}
	}
	if executionError := run.execute(ctx, runner, allowed, record, outside); executionError != nil {
		return executionError
	}
	checkpointSchema(ctx, runner, engine.schemaCheckpoint)
	return nil
}

// checkpointSchema runs the engine's schema checkpoint after a schema change, when it has
// one. A failure is logged, since the change has already committed.
//
// Takes runner (queryRunner) which is the run's connection.
// Takes statement (string) which is the checkpoint, or empty for none.
func checkpointSchema(ctx context.Context, runner queryRunner, statement string) {
	if statement == "" {
		return
	}
	ctx, logger := logging.From(ctx)
	if _, err := runner.ExecContext(ctx, statement); err != nil {
		logger.WarnContext(ctx, "best-effort schema checkpoint failed", logging.ErrAttr(err))
	}
}

// progressBatchSize returns the effective progress-update batch size, falling back to
// defaultProgressUpdateBatchSize when the executor was constructed without an explicit
// override.
//
// Returns int which is the number of successful statements between progress writes.
func (session *runSession) progressBatchSize() int {
	if session.progressUpdateBatchSize <= 0 {
		return defaultProgressUpdateBatchSize
	}
	return session.progressUpdateBatchSize
}

// historyRecordExists reports whether a history row already exists for the given
// migration version.
//
// Used before pre-recording a dirty migration or rewriting history so an existing row can
// be updated instead of inserted again. The caller's configured lock or external
// coordination protects the read and subsequent write from concurrent runs.
//
// Takes version (int64) which identifies the migration record.
//
// Returns bool which is true when a row for version already exists.
// Returns error when the existence query fails.
func (session *runSession) historyRecordExists(ctx context.Context, version int64) (bool, error) {
	placeholder := session.backend.placeholder
	selectSQL := fmt.Sprintf(
		"SELECT count(*) FROM %s WHERE version = %s",
		session.tables.history,
		placeholder(1),
	)

	var count int64
	if scanError := session.runner.QueryRowContext(ctx, selectSQL, version).Scan(&count); scanError != nil {
		return false, fmt.Errorf("querying history record for migration %d: %w", version, scanError)
	}
	return count > 0, nil
}

// ExecutorOption customises an Executor or SeedExecutor at construction time.
type ExecutorOption func(*executorSettings)

// queryRunner is the common interface satisfied by both *sql.DB and *sql.Conn, allowing
// the executor to route operations through a pinned connection when an advisory lock is
// held.
type queryRunner interface {
	// ExecContext executes a query without returning rows.
	//
	// Takes query (string) which is the SQL statement to run.
	// Takes arguments (...any) which are the bind parameters for the statement.
	//
	// Returns sql.Result which reports the rows affected and any generated identifier.
	// Returns error when the statement cannot be run.
	ExecContext(ctx context.Context, query string, arguments ...any) (sql.Result, error)

	// QueryContext executes a query that returns rows.
	//
	// Takes query (string) which is the SQL statement to run.
	// Takes arguments (...any) which are the bind parameters for the statement.
	//
	// Returns *sql.Rows which holds the result set, and which the caller must close.
	// Returns error when the query cannot be run.
	QueryContext(ctx context.Context, query string, arguments ...any) (*sql.Rows, error)

	// QueryRowContext executes a query expected to return at most one row.
	//
	// Takes query (string) which is the SQL statement to run.
	// Takes arguments (...any) which are the bind parameters for the statement.
	//
	// Returns *sql.Row which carries the single row, or the deferred error raised by Scan.
	QueryRowContext(ctx context.Context, query string, arguments ...any) *sql.Row

	// BeginTx starts a new transaction with the given options.
	//
	// Takes options (*sql.TxOptions) which sets the isolation level and read-only flag. May
	// be nil to accept the driver defaults.
	//
	// Returns *sql.Tx which is the started transaction.
	// Returns error when the transaction cannot be started.
	BeginTx(ctx context.Context, options *sql.TxOptions) (*sql.Tx, error)
}

// execContextRunner is the minimal interface needed to execute a history-table write. It
// is satisfied by *sql.DB, *sql.Conn, and *sql.Tx, so the history helpers can run either
// inside a transaction (the SQL-standard engines) or directly on the pinned
// connection/pool (the non-transactional engines such as ClickHouse).
type execContextRunner interface {
	// ExecContext executes a query without returning rows.
	//
	// Takes query (string) which is the SQL statement to run.
	// Takes arguments (...any) which are the bind parameters for the statement.
	//
	// Returns sql.Result which reports the rows affected and any generated identifier.
	// Returns error when the statement cannot be run.
	ExecContext(ctx context.Context, query string, arguments ...any) (sql.Result, error)
}

// executorSettings holds the configuration ExecutorOptions set.
type executorSettings struct {
	// clock supplies durations and timestamps for history rows created without execution.
	clock observe.Clock

	// problems records each option given a value it cannot use, and the value is not
	// applied.
	problems []error

	// progressBatchSize is the number of statements applied between progress writes.
	progressBatchSize int
}

// newExecutorSettings applies options over the defaults.
//
// Takes options ([]ExecutorOption) which configure the executor.
//
// Returns executorSettings which holds the configuration.
func newExecutorSettings(options []ExecutorOption) executorSettings {
	settings := executorSettings{clock: observe.SystemClock(), problems: nil, progressBatchSize: defaultProgressUpdateBatchSize}
	for _, option := range options {
		option(&settings)
	}
	return settings
}

// invalid reports the options that were given a value they cannot use.
//
// Returns error which wraps migrate.ErrInvalidConfig naming each such option, or nil.
func (settings executorSettings) invalid() error {
	return errors.Join(settings.problems...)
}

// WithClock overrides the time source used to record migration and seed durations and
// timestamps for migration history rows created without execution.
//
// The default is the wall clock. Tests inject a fixed clock to assert recorded durations
// deterministically.
//
// Takes source (observe.Clock) which is the time source.
//
// Returns ExecutorOption which sets the clock. A nil clock makes NewExecutor and
// NewSeedExecutor return an error wrapping migrate.ErrInvalidConfig.
func WithClock(source observe.Clock) ExecutorOption {
	return func(settings *executorSettings) {
		if source == nil {
			settings.problems = append(settings.problems, fmt.Errorf("%w: WithClock needs a clock, not nil", errInvalidExecutorOption))
			return
		}
		settings.clock = source
	}
}

// WithProgressBatchSize sets how often non-transactional migrations save statement
// progress.
//
// The default saves after every statement. Larger batches reduce history writes but can
// replay more completed statements after a crash. Seed executors do not use this option.
//
// Takes size (int) which is the number of statements between progress writes.
//
// Returns ExecutorOption which sets the batch size. A size below one makes NewExecutor
// and NewSeedExecutor return an error wrapping migrate.ErrInvalidConfig.
func WithProgressBatchSize(size int) ExecutorOption {
	return func(settings *executorSettings) {
		if size < 1 {
			settings.problems = append(settings.problems,
				fmt.Errorf("%w: WithProgressBatchSize needs at least one statement per batch, got %d", errInvalidExecutorOption, size))
			return
		}
		settings.progressBatchSize = size
	}
}

// nullableDownChecksum returns the down-migration checksum as a bind value, or nil when
// the migration has no down checksum so the column is stored as NULL.
//
// Takes downChecksum (string) which is the down-migration checksum (may be empty).
//
// Returns any which is the checksum string or nil.
func nullableDownChecksum(downChecksum string) any {
	if downChecksum == "" {
		return nil
	}
	return downChecksum
}

// rollbackUnlessDone rolls a transaction back as a deferred clean-up, joining a failed
// rollback into the function's result. A transaction already committed or rolled back
// reports sql.ErrTxDone, which is not a failure.
//
// Takes transaction (*sql.Tx) which is the transaction being released.
// Takes label (string) which names the transaction in the error.
// Takes err (*error) which is the function's result, joined with the rollback failure.
func rollbackUnlessDone(transaction *sql.Tx, label string, err *error) {
	rollbackError := transaction.Rollback()
	if rollbackError == nil || errors.Is(rollbackError, sql.ErrTxDone) {
		return
	}
	*err = errors.Join(*err, fmt.Errorf("rolling back %s: %w", label, rollbackError))
}

// checkpointContext returns the context a resume checkpoint is written on after a
// statement failed or the run was cancelled. The context is detached from parent's
// cancellation, which has usually happened, and bounded by checkpointFlushTimeout with
// errCheckpointFlushTimeout as its cause.
//
// Returns context.Context which is the checkpoint context.
// Returns context.CancelFunc which the caller must invoke to release the timer.
func checkpointContext(parent context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeoutCause(context.WithoutCancel(parent), checkpointFlushTimeout, errCheckpointFlushTimeout)
}

// contextStopped reports why ctx has ended. The result is its error joined with the cause
// given to context.WithCancelCause or context.WithTimeoutCause when that differs, so it
// matches both context.Canceled or context.DeadlineExceeded and the caller's cause.
//
// Returns error which is nil while ctx is live.
func contextStopped(ctx context.Context) error {
	err := ctx.Err()
	if err == nil {
		return nil
	}
	if cause := context.Cause(ctx); cause != nil && !errors.Is(cause, err) {
		return fmt.Errorf("%w: %w", err, cause)
	}
	return err
}

// ensureTable creates a table unless a read of it succeeds.
//
// Takes runner (queryRunner) which is the connection the migrations run on.
// Takes table (string) which is the table's name as the run writes it.
// Takes createSQL (string) which creates the table if it does not exist.
//
// Returns error when the table can be neither read nor created, naming both failures.
func ensureTable(ctx context.Context, runner queryRunner, table, createSQL string) error {
	readError := readTable(ctx, runner, table)
	if readError == nil {
		return nil
	}
	if _, createError := runner.ExecContext(ctx, createSQL); createError != nil {
		return errors.Join(createError, fmt.Errorf("reading %s first: %w", table, readError))
	}
	return nil
}

// readTable checks whether a table can be read without fetching rows.
//
// PostgreSQL, CockroachDB, MySQL, MariaDB and ClickHouse refuse CREATE TABLE IF NOT
// EXISTS to a user without the right to create a table even when it exists, so a table
// the runtime needs is created only when this read fails.
//
// Takes runner (queryRunner) which is the connection to read on.
// Takes table (string) which is the table's name as the run writes it.
//
// Returns error when the table cannot be read.
func readTable(ctx context.Context, runner queryRunner, table string) error {
	rows, queryError := runner.QueryContext(ctx, "SELECT 1 FROM "+table+" WHERE 1 = 0")
	if queryError != nil {
		return queryError
	}
	return errors.Join(rows.Close(), rows.Err())
}
