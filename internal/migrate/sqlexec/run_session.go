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
	"sync/atomic"

	"seagull.sh/seagull/internal/migrate"
	"seagull.sh/seagull/internal/observe"
	"seagull.sh/seagull/internal/panicguard"
)

// runSession holds the runner, names and lock acquired for a migration or seed.
type runSession struct {
	// backend owns this session's SQL and persistence policies.
	backend *Backend

	// clock measures statement durations on this run.
	clock observe.Clock

	// statements holds the SQL rendered for the session's table names.
	statements *runStatements

	// runner executes work through the pool or the session selected for this run.
	runner queryRunner

	// workConnection is pinned separately when work cannot share the lock connection.
	workConnection *sql.Conn

	// tables holds the bookkeeping names in the schema current at acquisition.
	tables runTables

	// schema is the current schema read when the run began.
	schema string

	// handle identifies this acquisition until release.
	handle lockHandle

	// progressUpdateBatchSize bounds the interval between progress writes.
	progressUpdateBatchSize int
}

// runTables names the four bookkeeping tables used by migration and seed statements.
type runTables struct {
	// history names the migration history table.
	history string

	// seeds names the seed history table.
	seeds string

	// migrationProgress names the migration checkpoint table.
	migrationProgress string

	// seedProgress names the seed checkpoint table.
	seedProgress string
}

// tablesForRun qualifies bookkeeping names as soon as the session schema is known.
//
// Takes backend (Backend) which owns the persisted names.
// Takes schema (string) which is the schema current at acquisition, or empty outside a
// run.
//
// Returns runTables holding the names that all statements in this run share.
func tablesForRun(backend Backend, schema string) runTables {
	names := backend.Names()
	qualify := func(table string) string {
		if schema == "" {
			return table
		}
		return backend.engine.qualifyTable(schema, table)
	}
	return runTables{
		history: qualify(names.History), seeds: qualify(names.Seeds),
		migrationProgress: qualify(names.MigrationProgress()), seedProgress: qualify(names.SeedProgress),
	}
}

// runSessions publishes a complete session when a lock is acquired and restores the pool
// session on release. Each executor operation reads the published session once.
type runSessions struct {
	// pool provides database connections for the run.
	pool *sql.DB

	// strategy acquires and releases the database lock.
	strategy lockStrategy

	// slot serialises lock acquisitions on this executor.
	slot holderSlot

	// view publishes the current session to executor operations.
	view atomic.Pointer[runSession]

	// idle holds the session used outside a locked run.
	idle *runSession

	// kind identifies a migration or seed run.
	kind runOriginKind
}

// newRunSessions creates the unqualified session used outside a locked run.
//
// Takes database (*sql.DB) which executes work through the pool.
// Takes backend (Backend) which supplies the persisted names.
// Takes kind (runOriginKind) which chooses the lock held by this executor.
// Takes settings (executorSettings) which supplies the clock and progress interval.
//
// Returns *runSessions ready for acquisition.
func newRunSessions(database *sql.DB, backend Backend, kind runOriginKind, settings executorSettings) *runSessions {
	idle := &runSession{
		backend:                 &backend,
		clock:                   settings.clock,
		progressUpdateBatchSize: settings.progressBatchSize,
		runner:                  database,
		workConnection:          nil,
		handle:                  lockHandle{},
		tables:                  tablesForRun(backend, ""),
		statements:              backend.statementsForIdle(),
		schema:                  "",
	}
	strategy := backend.migrationLock
	if kind == seedRunKind {
		strategy = backend.seedLock
	}
	runs := &runSessions{
		pool: database, slot: newHolderSlot(), kind: kind, strategy: strategy,
		view: atomic.Pointer[runSession]{}, idle: idle,
	}
	runs.view.Store(idle)
	return runs
}

// current reads the session and names published together at acquisition.
//
// Returns *runSession which remains immutable after publication.
func (runs *runSessions) current() *runSession {
	return runs.view.Load()
}

// acquire takes the process slot and database lock before publishing a prepared session.
//
// Takes wait (bool) which permits waiting for a lock another run holds.
//
// Returns error if either acquisition or preparation fails.
func (runs *runSessions) acquire(ctx context.Context, wait bool) error {
	if err := runs.slot.claim(ctx, wait); err != nil {
		return err
	}
	take := runs.strategy.TryAcquire
	if wait {
		take = runs.strategy.Acquire
	}
	handle, err := take(ctx, runs.pool)
	if err != nil {
		runs.slot.free()
		return err
	}
	held, err := runs.prepareRun(ctx, handle)
	if err != nil {
		unlockError := runs.strategy.Release(ctx, handle)
		runs.slot.free()
		return joinLockReleaseErrors("releasing lock after preparing the "+string(runs.kind)+" session failed", unlockError, err)
	}
	runs.view.Store(held)
	return nil
}

// release restores the idle session and frees the acquired database and process locks.
//
// Returns error if closing the work session or releasing its lock fails.
func (runs *runSessions) release(ctx context.Context) error {
	held := runs.view.Swap(runs.idle)
	if held == runs.idle {
		return nil
	}
	defer runs.slot.free()
	handle, workCloseError := held.finish()
	return joinWorkCloseError(string(runs.kind), runs.strategy.Release(ctx, handle), workCloseError)
}

// guard confirms the lock and watches for its loss while a mutation runs.
//
// Returns context.Context which ends if the lease is lost.
// Returns func(error) error which stops the watch and reports a lost lease.
// Returns error which wraps ErrLockLost when the lock is no longer held.
func (session *runSession) guard(ctx context.Context) (context.Context, func(error) error, error) {
	if confirm := session.handle.confirm; confirm != nil {
		if err := confirm(ctx); err != nil {
			return ctx, nil, err
		}
	}
	work, finish := whileLockHeld(ctx, session.handle)
	return work, finish, nil
}

// keepsSessionSchema reports whether the engine's sessions keep a current schema that a
// migration can change, so runs pin a session, qualify their tables and close the session
// afterwards.
//
// Returns bool which is true when the engine has a current-schema query.
func (e *engine) keepsSessionSchema() bool {
	return e.currentSchemaSQL != ""
}

// prepareRun prepares the work connection and bookkeeping statements after lock
// acquisition.
//
// A backend with a current schema pins one session so settings persist across migrations.
// Bookkeeping names use the schema read at acquisition, even if the migration later
// changes the current schema.
//
// Takes handle (lockHandle) which owns the acquired lock.
//
// Returns *runSession which records the lock, any work connection and the schema.
// Returns error when acquiring a work connection or reading the schema fails. Any newly
// pinned connection is discarded on failure. The caller releases the lock.
func (runs *runSessions) prepareRun(ctx context.Context, handle lockHandle) (*runSession, error) {
	held := *runs.idle
	held.handle = handle
	engine := held.backend.engine
	if runs.kind == seedRunKind && !engine.keepsSessionSchema() {
		return &held, nil
	}
	switch {
	case handle.work == sharedWork:
		held.runner = handle.connection
	case handle.work == dedicatedWork || engine.keepsSessionSchema():
		conn, err := runs.pool.Conn(ctx)
		if err != nil {
			return nil, fmt.Errorf("pinning %s connection: %w", runs.kind, err)
		}
		held.workConnection, held.runner = conn, conn
	}
	if !engine.keepsSessionSchema() {
		return &held, nil
	}
	if schemaError := held.renderSchema(ctx); schemaError != nil {
		if held.workConnection != nil {
			discardConnection(held.workConnection)
		}
		return nil, fmt.Errorf("preparing the %s session: %w", runs.kind, schemaError)
	}

	return &held, nil
}

// renderSchema reads the current schema and prepares the run's qualified statements.
//
// Returns error if the schema cannot be read or a renderer panics.
func (session *runSession) renderSchema(ctx context.Context) error {
	schema, err := readSessionSchema(ctx, session.runner, session.backend.engine.currentSchemaSQL)
	if err != nil || schema == "" {
		return err
	}
	return panicguard.Run(ctx, "rendering schema-qualified bookkeeping statements", func() error {
		session.schema = schema
		session.tables = tablesForRun(*session.backend, schema)
		session.statements = renderRunStatements(*session.backend, session.tables)
		return nil
	})
}

// readSessionSchema reads the schema a session creates unqualified tables in.
//
// Takes session (queryRunner) which is the run's pinned connection.
// Takes query (string) which is the engine's current-schema query.
//
// Returns string which is the schema, or empty when the session has none, as when no
// schema on its search path exists.
// Returns error when the query fails.
func readSessionSchema(ctx context.Context, session queryRunner, query string) (string, error) {
	var schema sql.NullString
	if err := session.QueryRowContext(ctx, query).Scan(&schema); err != nil {
		return "", fmt.Errorf("reading the current schema: %w", err)
	}
	return schema.String, nil
}

// finish ends what a run pinned besides its lock, and returns the lock's handle ready for
// Release.
//
// On an engine whose sessions keep a current schema the run's session is closed rather
// than returned to the pool, whether it is a work connection or the lock's own session,
// so that a setting a migration made, such as its search path, reaches neither the
// application's queries nor a later run.
//
// Returns lockHandle which is the lock's handle, marked for discarding when the run
// worked on the lock's session.
// Returns error when closing the work connection fails.
func (session *runSession) finish() (lockHandle, error) {
	handle := session.handle
	if session.workConnection == nil {
		handle.discard = session.backend.engine.keepsSessionSchema()
		return handle, nil
	}
	if session.backend.engine.keepsSessionSchema() {
		discardConnection(session.workConnection)
		return handle, nil
	}
	return handle, session.workConnection.Close()
}

// holderSlot admits one lock holder at a time within the process. A goroutine that wants
// the lock while another holds it waits here, rather than on the database, so it never
// shares the holder's pinned session.
type holderSlot chan struct{}

// newHolderSlot returns an empty slot.
//
// Returns holderSlot which admits one holder.
func newHolderSlot() holderSlot {
	return make(holderSlot, 1)
}

// claim takes the slot, waiting until it is free or ctx ends when wait is true. A ctx
// that has already ended never takes the slot, even a free one.
//
// Takes wait (bool) which reports whether to wait for the current holder.
//
// Returns error which wraps migrate.ErrLockNotAcquired when wait is false and the slot is
// taken, or the context's error and cause when ctx ends first.
func (slot holderSlot) claim(ctx context.Context, wait bool) error {
	if stopped := contextStopped(ctx); stopped != nil {
		return fmt.Errorf("claiming the lock in this process: %w", stopped)
	}
	if !wait {
		select {
		case slot <- struct{}{}:
			return nil
		default:
			return fmt.Errorf("another goroutine in this process holds the lock: %w", migrate.ErrLockNotAcquired)
		}
	}
	select {
	case slot <- struct{}{}:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("waiting for another goroutine in this process to release the lock: %w", context.Cause(ctx))
	}
}

// free empties the slot for the next holder.
func (slot holderSlot) free() {
	<-slot
}
