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

package memorymigrate

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync"
	"time"

	"seagull.sh/seagull/sdk/migrate"
)

var (
	_ migrate.ExecutorPort = (*Store)(nil)

	_ migrate.SeedExecutorPort = (*Store)(nil)

	_ migrate.SeedLockTrierPort = (*Store)(nil)

	// errLockNotHeld reports a release of a lock nobody holds.
	errLockNotHeld = errors.New("memorymigrate: the lock is not held")

	// errNoExecute reports a store built without a function to run SQL.
	errNoExecute = errors.New("memorymigrate: no function runs the SQL")

	// errNoClock reports a store built without a function to stamp its history.
	errNoClock = errors.New("memorymigrate: no function stamps the history")
)

// Execute runs the SQL for one migration or seed.
//
// Takes sql (string) which is the text to execute.
//
// Returns error when execution fails.
type Execute func(ctx context.Context, sql string) error

// Store records migration and seed history in memory. Construct a store with New.
//
// Concurrency: protects each history with a run lock. Calls to the SQL runner and clock
// can overlap between runs.
type Store struct {
	// execute runs the SQL of a migration or a seed.
	execute Execute

	// now stamps each history row.
	now func() time.Time

	// migrations holds the applied migrations by version.
	migrations map[int64]migrate.AppliedMigration

	// seeds holds the applied seeds by version.
	seeds map[int64]migrate.AppliedSeed

	// migrationLock holds a token while a migration run holds the lock.
	migrationLock chan struct{}

	// seedLock holds a token while a seed run holds the lock.
	seedLock chan struct{}

	// mu guards migrations and seeds, and is never held while SQL runs.
	mu sync.Mutex
}

// New returns an empty store whose migrations and seeds run through execute.
//
// Takes execute (Execute) which runs each migration's and seed's SQL.
// Takes now (func() time.Time) which stamps each history row.
//
// Returns *Store which is ready to use.
// Returns error when execute or now is nil.
func New(execute Execute, now func() time.Time) (*Store, error) {
	if execute == nil {
		return nil, errNoExecute
	}
	if now == nil {
		return nil, errNoClock
	}
	return &Store{
		execute:       execute,
		now:           now,
		migrations:    map[int64]migrate.AppliedMigration{},
		seeds:         map[int64]migrate.AppliedSeed{},
		migrationLock: make(chan struct{}, 1),
		seedLock:      make(chan struct{}, 1),
		mu:            sync.Mutex{},
	}, nil
}

// EnsureMigrationTable does nothing, since the history needs no table.
//
// Returns error which is the context's cause once it is done.
func (*Store) EnsureMigrationTable(ctx context.Context) error {
	return context.Cause(ctx)
}

// AcquireLock waits for and takes the migration lock.
//
// Returns error which is the context's cause if cancellation wins the wait.
func (s *Store) AcquireLock(ctx context.Context) error {
	return acquire(ctx, s.migrationLock)
}

// TryAcquireLock takes the migration lock only when it is free.
//
// Returns error which is the context's cause if already cancelled, or
// migrate.ErrLockNotAcquired if the lock is held.
func (s *Store) TryAcquireLock(ctx context.Context) error {
	return tryAcquire(ctx, s.migrationLock)
}

// ReleaseLock releases the migration lock.
//
// Returns error when the lock is not held.
func (s *Store) ReleaseLock(context.Context) error {
	return release(s.migrationLock)
}

// AppliedVersions copies the applied migration history.
//
// Returns []migrate.AppliedMigration which lists applied migrations in version order.
// Returns error which is the context's cause if already cancelled.
//
// Concurrency: serialises the snapshot with updates to the history.
func (s *Store) AppliedVersions(ctx context.Context) ([]migrate.AppliedMigration, error) {
	if cause := context.Cause(ctx); cause != nil {
		return nil, cause
	}
	s.mu.Lock()
	applied := slices.Collect(maps.Values(s.migrations))
	s.mu.Unlock()
	slices.SortFunc(applied, func(left, right migrate.AppliedMigration) int { return cmp.Compare(left.Version, right.Version) })
	return applied, nil
}

// ExecuteMigration runs the SQL for an up or down migration. On success, the up migration
// adds a history entry and the down migration removes its entry.
//
// Takes migration (migrate.MigrationRecord) which supplies the SQL and history metadata.
// Takes direction (migrate.MigrationDirection) which selects how to update the history.
//
// Returns error which wraps a SQL failure and leaves the history unchanged.
//
// Concurrency: holds the history mutex only while updating the history. The caller
// coordinates migration runs with the migration lock.
func (s *Store) ExecuteMigration(ctx context.Context, migration migrate.MigrationRecord, direction migrate.MigrationDirection, _ bool) error {
	started := s.now()
	if err := s.execute(ctx, string(migration.Content)); err != nil {
		return fmt.Errorf("running migration %d: %w", migration.Version, err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if direction == migrate.MigrationDirectionDown {
		delete(s.migrations, migration.Version)
		return nil
	}
	applied := migrate.AppliedMigration{}
	applied.Version = migration.Version
	applied.Name = migration.Name
	applied.Checksum = migration.Checksum
	applied.DownChecksum = migration.DownChecksum
	applied.StatementsHash = migration.StatementsHash
	applied.SplitterVersion = migration.SplitterVersion
	applied.AppliedAt = started
	applied.DurationMs = s.now().Sub(started).Milliseconds()
	s.migrations[migration.Version] = applied
	return nil
}

// EnsureSeedTable does nothing, since the history needs no table.
//
// Returns error which is the context's cause once it is done.
func (*Store) EnsureSeedTable(ctx context.Context) error {
	return context.Cause(ctx)
}

// AcquireSeedLock waits for and takes the seed lock.
//
// Returns error which is the context's cause if cancellation wins the wait.
func (s *Store) AcquireSeedLock(ctx context.Context) error {
	return acquire(ctx, s.seedLock)
}

// TryAcquireSeedLock takes the seed lock only when it is free.
//
// Returns error which is the context's cause if already cancelled, or
// migrate.ErrLockNotAcquired if the lock is held.
func (s *Store) TryAcquireSeedLock(ctx context.Context) error {
	return tryAcquire(ctx, s.seedLock)
}

// ReleaseSeedLock releases the seed lock if held.
//
// Returns error which is nil even if the lock was already free.
func (s *Store) ReleaseSeedLock(context.Context) error {
	err := release(s.seedLock)
	if errors.Is(err, errLockNotHeld) {
		return nil
	}
	return err
}

// AppliedSeeds copies the applied seed history.
//
// Returns []migrate.AppliedSeed which lists applied seeds in version order.
// Returns error which is the context's cause if already cancelled.
//
// Concurrency: serialises the snapshot with updates to the history.
func (s *Store) AppliedSeeds(ctx context.Context) ([]migrate.AppliedSeed, error) {
	if cause := context.Cause(ctx); cause != nil {
		return nil, cause
	}
	s.mu.Lock()
	applied := slices.Collect(maps.Values(s.seeds))
	s.mu.Unlock()
	slices.SortFunc(applied, func(left, right migrate.AppliedSeed) int { return cmp.Compare(left.Version, right.Version) })
	return applied, nil
}

// ExecuteSeed runs a seed's SQL and records it as applied.
//
// Takes seed (migrate.SeedRecord) which holds the version, name, SQL and checksum.
//
// Returns error which wraps a SQL failure and leaves the history unchanged.
//
// Concurrency: holds the history mutex only while updating the history. The caller
// coordinates seed runs with the seed lock.
func (s *Store) ExecuteSeed(ctx context.Context, seed migrate.SeedRecord) error {
	started := s.now()
	if err := s.execute(ctx, string(seed.Content)); err != nil {
		return fmt.Errorf("running seed %d: %w", seed.Version, err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seeds[seed.Version] = migrate.AppliedSeed{
		AppliedAt:  started,
		Name:       seed.Name,
		Checksum:   seed.Checksum,
		Version:    seed.Version,
		DurationMs: s.now().Sub(started).Milliseconds(),
	}
	return nil
}

// ClearSeedHistory forgets every applied seed.
//
// Returns error which is the context's cause if already cancelled.
//
// Concurrency: serialises clearing with other accesses to the history.
func (s *Store) ClearSeedHistory(ctx context.Context) error {
	if cause := context.Cause(ctx); cause != nil {
		return cause
	}
	s.mu.Lock()
	clear(s.seeds)
	s.mu.Unlock()
	return nil
}

// acquire waits until a lock is free and takes it.
//
// Takes lock (chan struct{}) which holds a token while the lock is held.
//
// Returns error which is the context's cause if cancellation wins the wait.
func acquire(ctx context.Context, lock chan struct{}) error {
	select {
	case lock <- struct{}{}:
		return nil
	case <-ctx.Done():
		return context.Cause(ctx)
	}
}

// tryAcquire takes a lock only when it is free.
//
// Takes lock (chan struct{}) which holds a token while the lock is held.
//
// Returns error which is the context's cause if already cancelled, or
// migrate.ErrLockNotAcquired if the lock is held.
func tryAcquire(ctx context.Context, lock chan struct{}) error {
	if cause := context.Cause(ctx); cause != nil {
		return cause
	}
	select {
	case lock <- struct{}{}:
		return nil
	default:
		return migrate.ErrLockNotAcquired
	}
}

// release frees a lock.
//
// Takes lock (chan struct{}) which holds a token while the lock is held.
//
// Returns error when the lock is not held.
func release(lock chan struct{}) error {
	select {
	case <-lock:
		return nil
	default:
		return errLockNotHeld
	}
}
