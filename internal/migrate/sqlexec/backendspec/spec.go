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

// Package backendspec describes the SQL and locking a database/sql backend supports.
package backendspec

import "seagull.sh/seagull/internal/sqllex"

// BackendSpec describes the SQL, locking and session behaviour of a database/sql
// migration backend. Built-in providers and CustomBackend use the same contract.
//
// CustomBackend validates bookkeeping identifiers and renders their SQL when it builds
// the backend. If SchemaSession is set, each acquisition also renders the SQL for its
// qualified table names. A renderer using a table in a statement accepts the whole
// expression returned by Qualify. A panic during construction wraps ErrInvalidConfig. A
// panic in a per-run callback fails the operation that called it.
type BackendSpec struct {
	// SchemaSession reads and qualifies the bookkeeping schema when the lock is acquired.
	SchemaSession *SchemaSession

	// SessionSetting describes setting changes that must take effect outside a transaction.
	SessionSetting *SessionSetting

	// ANSIQuotesRules replaces the default lexical rules when WithANSIQuotes is enabled.
	ANSIQuotesRules *sqllex.Rules

	// LockProtocols selects native lock protocols in addition to any supplied lock SQL.
	LockProtocols []LockProtocol

	// Placeholder renders the bind-parameter marker for a 1-based index, such as "$1" or
	// "?". Required.
	Placeholder func(index int) string

	// CreateHistoryTable supplies the required idempotent migration history table DDL.
	//
	// The table holds version, name, checksum, applied_at, duration_ms, down_checksum,
	// last_statement and dirty, followed by the nullable splitter_version integer,
	// statements_hash text of at least 64 characters and rolling_back boolean columns.
	CreateHistoryTable func(table string) string

	// CreateSeedTable supplies the required idempotent DDL for a seed table with version,
	// name, checksum, applied_at and duration_ms columns.
	CreateSeedTable func(table string) string

	// InsertSeed renders the required statement recording an applied seed. Repeated
	// insertion of a version must succeed without adding another row.
	InsertSeed func(table, versionPlaceholder, namePlaceholder, checksumPlaceholder, durationPlaceholder string) string

	// TableExists renders the required query counting a named table in the current schema.
	// The name is its sole bind parameter.
	TableExists func(tablePlaceholder string) string

	// DeleteHistory renders a synchronous deletion of a history row by version. Nil uses a
	// standard DELETE statement.
	DeleteHistory func(table, versionPlaceholder string) string

	// ClearSeedHistory renders the statement that empties the seed history on reseed. Nil
	// uses DELETE FROM <table>.
	ClearSeedHistory func(table string) string

	// CreateProgressTable renders idempotent DDL for storing the last completed statement of
	// a migration or seed.
	//
	// The table holds version and last_statement as integers, checksum as text, and
	// recorded_at as a timestamp defaulting to now. A version lookup using
	// HistoryReadModifier must return only the latest row. AppendOnlyHistory requires this
	// table. Other histories can omit it to disable separate progress tracking.
	CreateProgressTable func(table string) string

	// Split divides migration or seed files into executable statements.
	//
	// Nil selects the dialect's lexical rules. A custom splitter must give stable statement
	// boundaries so interrupted migrations can resume. A panic in it is returned as an error
	// matching the generator's ErrPanic, with its stack logged once at warning level.
	Split func(content string) ([]string, error)

	// AdvisoryLock, when set, lets the backend take LockAdvisory.
	AdvisoryLock *AdvisoryLockSQL

	// TableLock, when set, lets the backend take LockTable.
	TableLock *TableLockSQL

	// Name identifies the engine in error messages. Empty means "custom".
	Name string

	// HistoryReadModifier follows the history table in the applied-versions SELECT, such as
	// " FINAL". Usually empty.
	HistoryReadModifier string

	// SchemaCheckpoint is a statement run after each migration is applied or rolled back,
	// such as DuckDB's CHECKPOINT, which moves the schema changes from the write-ahead log
	// into the database file.
	//
	// A failure is logged and the run continues. Empty runs nothing.
	SchemaCheckpoint string

	// Rules defines the engine's lexical rules for statement splitting and transaction
	// detection. Zero uses standard SQL.
	Rules sqllex.Rules

	// DefaultLock selects the lock mode when the caller omits WithLock.
	//
	// The zero value selects LockNone. LockAdvisory, LockTable and LockLease require
	// AdvisoryLock, TableLock and LeaseLock respectively.
	DefaultLock LockMode

	// LeaseLock lets the backend take LockLease, a lease row in a lock table, for an engine
	// with no session locks. A run whose lease is taken over, or has expired and cannot be
	// renewed, stops with ErrLockLost.
	//
	// The engine must accept CREATE TABLE IF NOT EXISTS, a primary key that admits one row,
	// and DELETE, INSERT and UPDATE with the spec's placeholders.
	LeaseLock bool

	// TransactionalDDL reports that DDL runs inside transactions, so each migration and its
	// history row commit together. When false every migration takes the non-transactional
	// path, which tracks progress statement by statement unless AppendOnlyHistory is set.
	TransactionalDDL bool

	// TransactionalSeeds reports that a seed's SQL and its history row can commit together
	// in one transaction. When false a seed runs on its own and is recorded after it
	// succeeds.
	TransactionalSeeds bool

	// AppendOnlyHistory reports that the engine cannot UPDATE history rows in place, so an
	// up migration records one completed row on success instead of tracking progress.
	AppendOnlyHistory bool

	// MultiStatementSeeds enables execution of an entire seed file in one call. Otherwise
	// the executor runs one statement at a time.
	MultiStatementSeeds bool
}

// AdvisoryLockSQL renders SQL for a session-scoped named lock with a bounded wait.
//
// The first column of each lock query reports 1 or true for a held lock, 0 or false
// otherwise, and NULL on error.
type AdvisoryLockSQL struct {
	// Name, when set, renders a query on the locking session whose one row and column is the
	// lock name to use for key, such as one scoped to the current schema. Nil uses key
	// itself.
	Name func(key string) string

	// Wait renders the required advisory-lock wait query with one lock-name bind.
	//
	// The query should wait for a bounded time on the server, as MySQL's GET_LOCK(name, 5)
	// does. A zero result is retried until cancellation, with at least half a second between
	// the start of each attempt to prevent tight polling.
	Wait func(namePlaceholder string) string

	// Try renders the query that takes the lock name as its one bind parameter and takes the
	// lock only when it is free. Required.
	Try func(namePlaceholder string) string

	// Release renders the statement that takes the lock name as its one bind parameter and
	// releases the lock. Required.
	Release func(namePlaceholder string) string
}

// TableLockSQL renders a lock held as a row lock on a single-row lock table inside an
// open transaction.
//
// Before each migration or seed the executor runs SELECT 1 in that transaction, to
// confirm it is still open, and returns ErrLockLost when it is not.
type TableLockSQL struct {
	// Create renders the idempotent DDL of the lock table, with an integer lock_id column
	// kept to the single value 1 by the CHECK constraint named constraint. Required.
	Create func(table, constraint string) string

	// InsertRow renders the statement that inserts the row lock_id = 1, doing nothing when
	// it exists. Required.
	InsertRow func(table string) string

	// Lock renders the required query that waits for the table's row lock.
	Lock func(table string) string

	// TryLock renders the required non-blocking row-lock query. A held lock must report
	// SQLSTATE 55P03, through a SQLState method or as "SQLSTATE 55P03" in the message, or a
	// message containing "could not obtain lock".
	TryLock func(table string) string
}

// LockProtocol names a native acquisition protocol that requires session or transaction
// semantics beyond the configurable lock SQL.
type LockProtocol uint8

const (
	// PostgreSQLAdvisory uses a session lock with a hashed text key.
	PostgreSQLAdvisory LockProtocol = iota + 1

	// PostgreSQLTable holds a row in a dedicated transaction with its timeout disabled.
	PostgreSQLTable

	// MySQLAdvisory polls a named lock, scoped to a schema unless configured otherwise.
	MySQLAdvisory

	// CockroachDBTable holds a durable row lock addressed by its table descriptor.
	CockroachDBTable
)

// SchemaSession pins the current schema at acquisition and qualifies bookkeeping tables.
type SchemaSession struct {
	// Qualify quotes the schema and appends an already validated table name.
	Qualify func(schema, table string) string

	// Query returns the current schema, or SQL NULL if the connection has none.
	Query string
}

// SessionSetting describes a setting the engine cannot change inside a transaction.
type SessionSetting struct {
	// Matches recognises a statement which changes the setting.
	Matches func([]sqllex.Token) bool

	// Read selects its current value.
	Read string

	// Restore contains one %s placeholder for the old value, which must be alphanumeric.
	Restore string
}
