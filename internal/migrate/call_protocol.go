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

package migrate

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"seagull.sh/seagull/internal/observe"
	"seagull.sh/seagull/internal/sqlfile"
)

// callSpan names the observer span of one public call.
type callSpan struct {
	// stage names the span.
	stage observe.Stage

	// attributes annotate the span.
	attributes []slog.Attr
}

// callLock is the lock one public call may take, and the history table it guards. The
// call takes the lock only when its body asks, and the protocol releases it when the call
// ends.
type callLock struct {
	// acquire takes the lock, within the configured timeout.
	acquire func(ctx context.Context) error

	// release gives the lock back.
	release func(ctx context.Context) error

	// ensure creates the history table when it does not exist.
	ensure func(ctx context.Context) error

	// name names the lock in errors, as in "migration".
	name string

	// held reports that the call holds the lock.
	held bool

	// ensured reports that the call has made sure of the history table.
	ensured bool
}

// hold takes the lock unless the call holds it already.
//
// Returns error which is a *LockAcquisitionError when the lock cannot be taken.
func (lock *callLock) hold(ctx context.Context) error {
	if lock.held {
		return nil
	}
	if err := lock.acquire(ctx); err != nil {
		return &LockAcquisitionError{Cause: err, Lock: lock.name}
	}
	lock.held = true
	return nil
}

// ensureTable takes the lock unless the call holds it already, then makes sure of the
// history table once, so nothing writes the table without the lock or before it exists.
//
// Returns error when the lock cannot be taken or the table cannot be made ready.
func (lock *callLock) ensureTable(ctx context.Context) error {
	if err := lock.hold(ctx); err != nil {
		return err
	}
	if lock.ensured {
		return nil
	}
	if err := lock.ensure(ctx); err != nil {
		return fmt.Errorf("ensuring %s table: %w", lock.name, err)
	}
	lock.ensured = true
	return nil
}

// finish releases the lock when the call took it, on a context detached from
// cancellation, and joins any release failure into the call's result.
//
// Takes runError (error) which is the call's result so far.
//
// Returns error which is runError, joined with the failure to release the lock.
func (lock *callLock) finish(ctx context.Context, runError error) error {
	if !lock.held {
		return runError
	}
	lock.held = false
	releaseError := lock.release(context.WithoutCancel(ctx))
	if releaseError == nil {
		return runError
	}
	return errors.Join(runError, fmt.Errorf("releasing %s lock: %w", lock.name, releaseError))
}

// runCall serialises a migration or seed call and runs the body only after its files are
// readable.
//
// The call attaches its logger and observer. A lock acquired by the body is released
// before the gate opens and the span ends.
//
// Takes configured (*settings) which holds the logger, observer and file limits.
// Takes gate (callGate) which runs the instance's calls one at a time.
// Takes span (callSpan) which names the span.
// Takes lock (*callLock) which is the lock the body may take.
// Takes read (func(context.Context) ([]F, error)) which reads the files.
// Takes body (func(context.Context, *callLock, []F) error) which is the call's work.
//
// Returns error when the gate, the files, the lock or the body fail, joined with the
// failure to release the lock.
func runCall[F any](
	ctx context.Context,
	configured *settings,
	gate callGate,
	span callSpan,
	lock *callLock,
	read func(context.Context) ([]F, error),
	body func(context.Context, *callLock, []F) error,
) (err error) {
	ctx = configured.contextFor(ctx)
	ctx, end := observe.From(ctx).Start(ctx, span.stage, span.attributes...)
	defer func() { end(err) }()

	leave, gateError := gate.enter(ctx)
	if gateError != nil {
		return gateError
	}
	defer leave()

	files, readError := read(ctx)
	if readError != nil {
		return readError
	}
	defer func() { err = lock.finish(ctx, err) }()
	return body(ctx, lock, files)
}

// call runs a public Migrator method under the protocol, with the migration lock.
//
// Takes stage (observe.Stage) which names the span.
// Takes body (func(context.Context, *callLock, []sqlfile.MigrationFile) error) which is
// the method's work over every migration file.
// Takes attributes (...slog.Attr) which annotate the span.
//
// Returns error which is the protocol's or the body's failure.
func (service *Migrator) call(
	ctx context.Context,
	stage observe.Stage,
	body func(context.Context, *callLock, []sqlfile.MigrationFile) error,
	attributes ...slog.Attr,
) error {
	lock := &callLock{
		acquire: func(ctx context.Context) error {
			return service.acquireWithin(ctx, lockMigration, func(lockContext context.Context) error {
				if service.nonBlockingLock {
					return service.executor.TryAcquireLock(lockContext)
				}
				return service.executor.AcquireLock(lockContext)
			})
		},
		release: service.executor.ReleaseLock,
		ensure:  service.executor.EnsureMigrationTable,
		name:    lockMigration,
		held:    false,
		ensured: false,
	}
	read := func(ctx context.Context) ([]sqlfile.MigrationFile, error) {
		return readMigrationFiles(ctx, service.callReader(service.fileReader), service.directory)
	}
	return runCall(ctx, &service.settings, service.gate, callSpan{stage: stage, attributes: attributes}, lock, read, body)
}

// call runs a public Seeder method under the protocol, with the seed lock.
//
// Takes stage (observe.Stage) which names the span.
// Takes body (func(context.Context, *callLock, []sqlfile.SeedFile) error) which is the
// method's work over every seed file.
//
// Returns error which is the protocol's or the body's failure.
func (s *Seeder) call(ctx context.Context, stage observe.Stage, body func(context.Context, *callLock, []sqlfile.SeedFile) error) error {
	lock := &callLock{
		acquire: func(ctx context.Context) error {
			return s.acquireWithin(ctx, lockSeed, func(lockContext context.Context) error {
				if trier, tries := s.executor.(SeedLockTrierPort); tries && s.nonBlockingLock {
					return trier.TryAcquireSeedLock(lockContext)
				}
				return s.executor.AcquireSeedLock(lockContext)
			})
		},
		release: s.executor.ReleaseSeedLock,
		ensure:  s.executor.EnsureSeedTable,
		name:    lockSeed,
		held:    false,
		ensured: false,
	}
	read := func(ctx context.Context) ([]sqlfile.SeedFile, error) {
		return readSeedFiles(ctx, s.callReader(s.fileReader), s.directory)
	}
	return runCall(ctx, &s.settings, s.gate, callSpan{stage: stage, attributes: nil}, lock, read, body)
}
