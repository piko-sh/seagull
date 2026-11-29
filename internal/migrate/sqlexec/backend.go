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
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"

	"seagull.sh/seagull/internal/migrate"
	"seagull.sh/seagull/internal/migrate/sqlexec/backendspec"
)

const (
	// LockAdvisory holds a session advisory lock.
	LockAdvisory = backendspec.LockAdvisory

	// LockTable holds a row in a lock table.
	LockTable = backendspec.LockTable

	// LockNone leaves concurrency control to the caller.
	LockNone = backendspec.LockNone

	// LockLease renews a lease for the duration of the run.
	LockLease = backendspec.LockLease
)

var (
	// ErrUnsupportedLock is returned when WithLock selects a lock mode the backend's
	// database cannot provide, such as LockAdvisory on SQLite.
	ErrUnsupportedLock = fmt.Errorf("lock mode not supported by this backend: %w", migrate.ErrInvalidConfig)

	// errBackendNotBuilt is returned for a Backend that no constructor produced.
	errBackendNotBuilt = fmt.Errorf("the Backend was not built by a constructor such as migrate_backend_postgres.New: %w", migrate.ErrInvalidConfig)

	// errNilDatabase is returned when an executor is created without a database.
	errNilDatabase = fmt.Errorf("a *sql.DB is required: %w", migrate.ErrInvalidConfig)
)

// LockMode selects how a Backend stops two processes migrating at once.
type LockMode = backendspec.LockMode

// BackendOption configures a Backend.
type BackendOption func(*backendOptions)

// Backend is the run-time migration SQL for one database (the history and seed table DDL,
// the locks, placeholder syntax and statement splitting), with the persisted names they
// use. Take one from a migrate_backend_* provider, such as migrate_backend_postgres.New,
// or build one with CustomBackend.
//
// The zero value is not usable.
//
// A Backend is an immutable value and its locks keep no per-acquisition state, so one
// Backend can be shared by any number of executors, concurrently.
type Backend struct {
	// err records why the backend's spec or options could not be applied. NewExecutor,
	// NewSeedExecutor, NewMigrator and NewSeeder return it.
	err error

	// sql holds the unqualified bookkeeping statements and bind markers.
	sql *backendSQL

	// engine holds the database's SQL, and is nil for a Backend no constructor built.
	engine *engine

	// migrationLock serialises migration runs.
	migrationLock lockStrategy

	// seedLock serialises seed runs, keyed apart from migrationLock.
	seedLock lockStrategy

	// names holds the persisted names, with the lock keys as Names reports them.
	names Names

	// lockMode is the lock mode the backend uses.
	lockMode LockMode
}

// Names reports every persisted object name the backend uses.
//
// Returns Names which holds the history and seed tables, the lock tables and their
// constraints, and the advisory lock keys.
func (d Backend) Names() Names {
	if d.engine == nil && d.names == (Names{}) {
		return namesFor(DefaultNamespace)
	}
	return d.names
}

// Split divides a migration or seed file into the statements the executors run, in order,
// under the backend's lexical rules (or the Split of its BackendSpec). A dirty
// migration's last completed statement indexes this list.
//
// Takes content (string) which is the file's SQL.
//
// Returns []string which holds each statement's text, without its terminator.
// Returns error which wraps ErrMalformedStatement when the text cannot be split,
// sqllex.ErrRulesCallback when a lexical rules callback panicked, or
// migrate.ErrInvalidConfig for a Backend no constructor built. A panic in a BackendSpec's
// Split or in a lexical rules callback is returned as an error, with its stack logged
// once through the default logger.
func (d Backend) Split(content string) ([]string, error) {
	if d.engine == nil {
		return nil, errBackendNotBuilt
	}
	return d.engine.split(context.Background(), content, nil)
}

// historyTable returns the migration history table.
//
// Returns string which is the history table name.
func (d Backend) historyTable() string {
	return d.Names().History
}

// seedTable returns the seed history table.
//
// Returns string which is the seed table name.
func (d Backend) seedTable() string {
	return d.Names().Seeds
}

// placeholder renders the bind-parameter marker for a 1-based index.
//
// Takes index (int) which is the parameter index.
//
// Returns string which is the marker.
func (d Backend) placeholder(index int) string {
	if d.sql != nil && index >= 1 && index <= len(d.sql.markers) {
		return d.sql.markers[index-1]
	}
	return d.engine.placeholder(index)
}

// usable reports why the backend cannot drive an executor over database.
//
// Takes database (*sql.DB) which is the executor's database.
//
// Returns error which is the backend's recorded error, or wraps migrate.ErrInvalidConfig
// for a backend no constructor built or a nil database.
func (d Backend) usable(database *sql.DB) error {
	if d.err != nil {
		return d.err
	}
	if d.engine == nil {
		return errBackendNotBuilt
	}
	if database == nil {
		return errNilDatabase
	}
	return nil
}

// backendOptions collects the options passed to a Backend constructor.
type backendOptions struct {
	// namespace, when set, replaces DefaultNamespace.
	namespace *string

	// historyTable, when set, names the migration history table.
	historyTable *string

	// multiStatements, when set, replaces the engine's view of whether the driver runs
	// several statements in one call.
	multiStatements *bool

	// lock, when non-zero, replaces the backend's default lock mode.
	lock LockMode

	// ansiQuotes reads "..." as a quoted identifier when splitting MySQL files.
	ansiQuotes bool
}

// WithNamespace sets the prefix every persisted name derives from. Those names are the
// <ns>_migrations and <ns>_seeds history tables, the <ns>_migration_lock and
// <ns>_seed_lock lock tables and their constraints, and the advisory lock keys, which
// equal the history table names.
//
// The default is sgl.
//
// Takes namespace (string) which is the prefix, and must be a SQL identifier of letters,
// digits and underscores, short enough that every derived name is one too.
//
// Returns BackendOption which sets the namespace. An invalid one makes the executor
// constructors return an error wrapping ErrInvalidIdentifier.
func WithNamespace(namespace string) BackendOption {
	return func(options *backendOptions) {
		options.namespace = &namespace
	}
}

// WithHistoryTable names the migration history table, so several migration timelines can
// share a database.
//
// The migration lock key follows the history table, but the seed table and the seed lock
// stay namespace-derived. It applies after WithNamespace whatever the order of the
// options.
//
// Takes name (string) which is the table name, and must be a SQL identifier of letters,
// digits and underscores, and differ from the seed and lock tables. Empty keeps the
// namespace-derived name.
//
// Returns BackendOption which sets the history table. An invalid or clashing name makes
// the executor constructors return an error wrapping ErrInvalidIdentifier.
func WithHistoryTable(name string) BackendOption {
	return func(options *backendOptions) {
		options.historyTable = &name
	}
}

// WithLock selects the lock mode used to serialise runs.
//
// Takes mode (LockMode) which is the lock mode.
//
// Returns BackendOption which sets the lock mode. Executor construction fails with
// ErrUnsupportedLock if the backend cannot provide that mode.
func WithLock(mode LockMode) BackendOption {
	return func(options *backendOptions) {
		options.lock = mode
	}
}

// WithANSIQuotes makes MySQL and MariaDB migration splitting treat double quotes as
// identifier delimiters, matching servers with ANSI_QUOTES enabled. Other engines ignore
// it.
//
// Takes enabled (bool) which is true when the server's sql_mode holds ANSI_QUOTES.
//
// Returns BackendOption which sets how "..." is read.
func WithANSIQuotes(enabled bool) BackendOption {
	return func(options *backendOptions) {
		options.ansiQuotes = enabled
	}
}

// WithDriverMultiStatements configures whether seed files can run in one driver call.
//
// Otherwise seeds are split into statements. Set it for MySQL when the DSN enables
// multiStatements. Migrations are always split to track progress.
//
// Takes enabled (bool) which reports whether the driver runs several statements per call.
//
// Returns BackendOption which sets how seed files are run.
func WithDriverMultiStatements(enabled bool) BackendOption {
	return func(options *backendOptions) {
		options.multiStatements = &enabled
	}
}

// NewMigrator creates a migrate.Migrator over a database/sql database, the usual way to
// run migrations from a binary.
//
// Takes database (*sql.DB) which is the database to migrate.
// Takes backend (Backend) which is the database's backend, such as
// migrate_backend_postgres.New().
// Takes files (fs.FS) which holds the migration files, such as an embed.FS.
// Takes directory (string) which is the slash-separated directory of the migration files
// within files.
// Takes options (...migrate.Option) which configure locking, hooks, prefixes, logging and
// limits.
//
// Returns *migrate.Migrator which is ready to run.
// Returns error when the backend's options were invalid, the database is nil, or the
// migrator cannot be created.
func NewMigrator(database *sql.DB, backend Backend, files fs.FS, directory string, options ...migrate.Option) (*migrate.Migrator, error) {
	executor, err := NewExecutor(database, backend)
	if err != nil {
		return nil, err
	}
	return NewMigratorFor(executor, files, directory, options...)
}

// NewMigratorFor attaches verified splitting only to a concrete, built-in SQL executor.
// Caller-supplied executor methods and custom splitters remain independent.
//
// Takes executor (migrate.ExecutorPort) which executes migrations and maintains their
// history.
// Takes files (fs.FS) which provides the migration files.
// Takes directory (string) which names the migration directory.
// Takes options (...migrate.Option) which configures the migrator.
//
// Returns *migrate.Migrator which runs migrations with the supplied executor.
// Returns error which reports invalid migrator configuration.
func NewMigratorFor(executor migrate.ExecutorPort, files fs.FS, directory string, options ...migrate.Option) (*migrate.Migrator, error) {
	if stock, ok := executor.(*Executor); ok && stock != nil && stock.runs != nil && stock.runs.idle.backend.engine.builtinSplit {
		executor = verifiedProgress{stock}
	}
	return migrate.New(executor, files, directory, options...)
}

// NewSeeder creates a migrate.Seeder over a database/sql database.
//
// Takes database (*sql.DB) which is the database to seed.
// Takes backend (Backend) which is the database's backend, such as
// migrate_backend_postgres.New().
// Takes files (fs.FS) which holds the seed files.
// Takes directory (string) which is the slash-separated directory of the seed files
// within files.
// Takes options (...migrate.Option) which configure logging and limits.
//
// Returns *migrate.Seeder which is ready to run.
// Returns error when the backend's options were invalid, the database is nil, or the
// seeder cannot be created.
func NewSeeder(database *sql.DB, backend Backend, files fs.FS, directory string, options ...migrate.Option) (*migrate.Seeder, error) {
	executor, err := NewSeedExecutor(database, backend)
	if err != nil {
		return nil, err
	}
	return migrate.NewSeeder(executor, files, directory, options...)
}

// buildBackend applies options to an engine, the names first and then the lock mode, so
// the result does not depend on the order of the options. Every problem is recorded in
// the backend for the executor constructors to return.
//
// Takes base (*engine) which is the database's SQL.
// Takes options ([]BackendOption) which configure the backend.
//
// Returns Backend which is the configured backend.
func buildBackend(base *engine, options []BackendOption) Backend {
	var chosen backendOptions
	for _, option := range options {
		option(&chosen)
	}

	if chosen.multiStatements != nil && *chosen.multiStatements != base.multiStatementSeeds {
		adjusted := *base
		adjusted.multiStatementSeeds = *chosen.multiStatements
		base = &adjusted
	}
	if chosen.ansiQuotes && base.ansiQuotesRules != nil {
		adjusted := *base
		adjusted.rules = *base.ansiQuotesRules
		adjusted.split = lexicalSplitter(adjusted.rules)
		base = &adjusted
	}

	names, namesError := resolveNames(chosen)
	backend := Backend{
		err:           nil,
		engine:        base,
		sql:           nil,
		migrationLock: nil,
		seedLock:      nil,
		names:         names,
		lockMode:      cmp.Or(chosen.lock, base.defaultLock),
	}

	factory, supported := base.locks[backend.lockMode]
	if !supported {
		backend.err = errors.Join(namesError, fmt.Errorf("%w: %s on %s", ErrUnsupportedLock, backend.lockMode, base.name))
		return backend
	}
	locks := factory(names)
	backend.migrationLock, backend.seedLock = locks.migration, locks.seed
	backend.names.LockKey = describeLockKey(locks.migration, names.LockKey)
	backend.names.SeedLockKey = describeLockKey(locks.seed, names.SeedLockKey)
	backend.err = namesError
	if namesError == nil {
		backend.renderSQL()
	}
	return backend
}

// describeLockKey returns how Names reports a lock's key.
//
// Takes lock (lockStrategy) which is the lock.
// Takes key (string) which is the key it was built with.
//
// Returns string which is the lock's own description of a scoped key, or key.
func describeLockKey(lock lockStrategy, key string) string {
	if polling, ok := lock.(*pollingAdvisoryLock); ok {
		return polling.description
	}
	return key
}
