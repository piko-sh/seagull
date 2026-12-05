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
	"fmt"
	"time"

	"seagull.sh/seagull/internal/migrate"
)

const (
	// seedPlaceholderVersion holds the 1-based index for the version column.
	seedPlaceholderVersion = 1

	// seedPlaceholderName holds the 1-based index for the name column.
	seedPlaceholderName = 2

	// seedPlaceholderChecksum holds the 1-based index for the checksum column.
	seedPlaceholderChecksum = 3

	// seedPlaceholderDurationMs holds the 1-based index for the duration_ms column.
	seedPlaceholderDurationMs = 4
)

// SeedExecutor implements migrate.SeedExecutorPort over database/sql for every Backend.
// It records applied seeds and runs each in a transaction where the engine has them.
//
// A SeedExecutor is safe for concurrent use because its state is guarded by a mutex, and
// a second AcquireSeedLock in the same process waits until ReleaseSeedLock.
type SeedExecutor struct {
	// runs owns the process slot and publishes the current session.
	runs *runSessions
}

var (
	_ migrate.SeedExecutorPort = (*SeedExecutor)(nil)

	_ migrate.SeedLockTrierPort = (*SeedExecutor)(nil)
)

// NewSeedExecutor creates the migrate.SeedExecutorPort for a database/sql database, for
// use with migrate.NewSeeder.
//
// Takes database (*sql.DB) which is the database connection.
// Takes backend (Backend) which provides the database's SQL and locking.
// Takes options (...ExecutorOption) which set the clock.
//
// Returns *SeedExecutor which is ready to execute seeds.
// Returns error which is the backend's recorded option error, or wraps
// migrate.ErrInvalidConfig for a backend no constructor built, a nil database or an
// option given a value it cannot use.
func NewSeedExecutor(database *sql.DB, backend Backend, options ...ExecutorOption) (*SeedExecutor, error) {
	if err := backend.usable(database); err != nil {
		return nil, err
	}
	if err := newExecutorSettings(options).invalid(); err != nil {
		return nil, err
	}
	return newSeedExecutor(database, backend, options...), nil
}

// newSeedExecutor assembles a SeedExecutor without validating the backend.
//
// Takes database (*sql.DB) which is the database connection.
// Takes backend (Backend) which provides the database's SQL and locking.
// Takes options (...ExecutorOption) which set the clock.
//
// Returns *SeedExecutor which is ready to execute seeds.
func newSeedExecutor(database *sql.DB, backend Backend, options ...ExecutorOption) *SeedExecutor {
	return &SeedExecutor{
		runs: newRunSessions(database, backend, seedRunKind, newExecutorSettings(options)),
	}
}

// EnsureSeedTable creates the seed history table ("<ns>_seeds", default "sgl_seeds") if
// it does not exist. As for the migration history, a table is created only when a read of
// it fails, so a user who may write the tables but not create one can seed.
//
// Returns error when the table cannot be created.
func (e *SeedExecutor) EnsureSeedTable(ctx context.Context) (err error) {
	session := e.runs.current()
	ctx, finish, lockError := session.guard(ctx)
	if lockError != nil {
		return fmt.Errorf("before ensuring seed tables: %w", lockError)
	}
	defer func() { err = finish(err) }()
	table := session.tables.seeds
	if err := ensureTable(ctx, session.runner, table, session.statements.createSeeds); err != nil {
		return fmt.Errorf("creating %s table: %w", table, err)
	}
	if session.backend.engine.createProgressTable == nil {
		return nil
	}
	progress := session.tables.seedProgress
	if err := ensureTable(ctx, session.runner, progress, session.statements.createSeedProgress); err != nil {
		return fmt.Errorf("creating %s table: %w", progress, err)
	}
	return nil
}

// AppliedSeeds returns all seeds that have been applied, ordered by version ascending. A
// database without a seed history table has applied none.
//
// Returns []migrate.AppliedSeed which lists all applied seeds.
// Returns error when the history cannot be read.
func (e *SeedExecutor) AppliedSeeds(ctx context.Context) ([]migrate.AppliedSeed, error) {
	session := e.runs.current()
	runner := session.runner
	table := session.tables.seeds
	return readUnlessMissing(ctx, runner, *session.backend, table, func() ([]migrate.AppliedSeed, error) {
		return readAppliedSeeds(ctx, runner, table)
	})
}

// ExecuteSeed executes a seed and records its version in seed history.
//
// The executor checks the lock before running SQL. Lease loss cancels the run with
// ErrLockLost and rolls back an active transaction. A duplicate history insert can be
// ignored even if the seed SQL ran twice, so concurrent runs need the seed lock or
// external coordination.
//
// Explicit transaction control fails with migrate.ErrTransactionControl before execution.
// A session setting that must run outside a transaction can precede or follow the
// transactional statements on the same connection. A setting between those statements
// fails with migrate.ErrSettingInsideTransaction. The executor restores the setting after
// the run.
//
// On nontransactional backends, a failure can leave completed statements without a
// history record. A backend with progress tracking resumes after the last checkpoint and
// rejects a changed seed with migrate.ErrSeedChangedSinceInterrupted.
//
// Takes seed (migrate.SeedRecord) which holds the seed SQL and metadata.
//
// Returns error when the lock was lost or the seed is refused or fails to execute, joined
// with the failure to roll the seed transaction back when that fails too.
func (e *SeedExecutor) ExecuteSeed(ctx context.Context, seed migrate.SeedRecord) (err error) {
	session := e.runs.current()
	ctx, finish, lockError := session.guard(ctx)
	if lockError != nil {
		return fmt.Errorf("before seed %d (%s): %w", seed.Version, seed.Name, lockError)
	}
	defer func() { err = finish(err) }()

	engine := session.backend.engine
	run, prepareError := engine.newStatementRun(ctx, seedOrigin(seed), seed.Content, session.clock.Now())
	if prepareError != nil {
		return prepareError
	}
	session, release, pinError := run.pinSession(ctx, session)
	if pinError != nil {
		return pinError
	}
	defer release()

	record := func(ctx context.Context, runner execContextRunner) error {
		return session.recordSeed(ctx, runner, seed, run.start)
	}
	var outside runProgress = noProgress{record: record}
	switch {
	case engine.createProgressTable != nil:
		outside = session.progressTable(run, seed, record)
	case engine.multiStatementSeeds && len(run.session) == 0:
		run.whole = string(seed.Content)
	}
	return run.execute(ctx, session.runner, engine.transactionalSeeds, record, outside)
}

// AcquireSeedLock takes the backend's seed lock, keyed apart from the migration lock so
// seed and migration runs serialise independently, waiting while another goroutine in the
// process or another process holds it.
//
// Returns error when the lock cannot be acquired or ctx ends first.
func (e *SeedExecutor) AcquireSeedLock(ctx context.Context) error {
	return e.runs.acquire(ctx, true)
}

// TryAcquireSeedLock takes the seed lock only when it is free, for a Seeder built with
// migrate.WithNonBlockingLock. The executor serialises concurrent acquisition attempts.
//
// Returns error which wraps migrate.ErrLockNotAcquired when another goroutine or process
// holds the lock, or the failure otherwise.
func (e *SeedExecutor) TryAcquireSeedLock(ctx context.Context) error {
	return e.runs.acquire(ctx, false)
}

// ReleaseSeedLock releases the seed lock and its pinned connections.
//
// Release atomically detaches the held session. A release with no held session does
// nothing.
//
// Returns error when releasing the lock or closing the work connection fails.
func (e *SeedExecutor) ReleaseSeedLock(ctx context.Context) error {
	return e.runs.release(ctx)
}

// ClearSeedHistory removes all records from the seed history table.
//
// The seed lock is first confirmed to be still held, as before a seed runs, so a run that
// lost its lock does not wipe the history another run may be writing.
//
// Returns error which wraps ErrLockLost when the lock may no longer be held, or when the
// history cannot be cleared.
func (e *SeedExecutor) ClearSeedHistory(ctx context.Context) (err error) {
	session := e.runs.current()
	ctx, finish, lockError := session.guard(ctx)
	if lockError != nil {
		return fmt.Errorf("before clearing seed history: %w", lockError)
	}
	defer func() { err = finish(err) }()
	_, err = session.runner.ExecContext(ctx, session.statements.clearSeeds)
	if err != nil {
		return fmt.Errorf("clearing seed history: %w", err)
	}
	if session.backend.engine.createProgressTable == nil {
		return nil
	}
	if _, err := session.runner.ExecContext(ctx, session.statements.clearSeedProgress); err != nil {
		return fmt.Errorf("clearing seed progress: %w", err)
	}
	return nil
}

// readAppliedSeeds reads the seed history table.
//
// Takes runner (queryRunner) which is the connection to read on.
// Takes table (string) which is the seed table as the run names it.
//
// Returns []migrate.AppliedSeed which lists all applied seeds.
// Returns error when the history cannot be read, joined with the failure to close the
// rows when that fails too.
func readAppliedSeeds(ctx context.Context, runner queryRunner, table string) (seeds []migrate.AppliedSeed, err error) {
	query := fmt.Sprintf(
		"SELECT version, name, checksum, applied_at, duration_ms FROM %s ORDER BY version",
		table,
	)
	rows, queryError := runner.QueryContext(ctx, query)
	if queryError != nil {
		return nil, fmt.Errorf("querying applied seeds: %w", queryError)
	}
	defer closeRows(rows, &err)

	var fallbacks appliedAtFallbacks
	for rows.Next() {
		var seed migrate.AppliedSeed
		var appliedAt any
		if scanError := rows.Scan(&seed.Version, &seed.Name, &seed.Checksum, &appliedAt, &seed.DurationMs); scanError != nil {
			return nil, fmt.Errorf("scanning applied seed: %w", scanError)
		}
		seed.AppliedAt = fallbacks.parse(appliedAt, seed.Version)
		seeds = append(seeds, seed)
	}

	if rowsError := rows.Err(); rowsError != nil {
		return nil, fmt.Errorf("iterating applied seeds: %w", rowsError)
	}
	fallbacks.report(ctx, table)
	return seeds, nil
}

// progressTable describes the seed progress table for a seed.
//
// Takes run (statementRun) which is the seed's run.
// Takes seed (migrate.SeedRecord) which is the seed.
// Takes record (recordStep) which writes the seed's record.
//
// Returns progressTable which reads and appends the seed's rows.
func (session *runSession) progressTable(run statementRun, seed migrate.SeedRecord, record recordStep) progressTable {
	changed := func(last, _ int) error {
		return fmt.Errorf("seed %d (%s) completed statement %d before it stopped: %w", seed.Version, seed.Name, last+1,
			migrate.ErrSeedChangedSinceInterrupted)
	}
	return session.backend.engine.progressTable(session.tables.seedProgress, run.origin, seed.Checksum, changed, record)
}

// recordSeed inserts a seed's history row.
//
// Takes runner (execContextRunner) which executes the SQL.
// Takes seed (migrate.SeedRecord) which holds the seed's metadata.
// Takes start (time.Time) which marks when execution began, for the recorded duration.
//
// Returns error when the insert fails.
func (session *runSession) recordSeed(ctx context.Context, runner execContextRunner, seed migrate.SeedRecord, start time.Time) error {
	durationMs := session.clock.Now().Sub(start).Milliseconds()
	if _, insertError := runner.ExecContext(ctx, session.statements.insertSeed,
		seed.Version, seed.Name, seed.Checksum, durationMs,
	); insertError != nil {
		return fmt.Errorf("recording seed %d (%s): %w", seed.Version, seed.Name, insertError)
	}
	return nil
}
