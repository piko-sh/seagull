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

package engineprofile

import "slices"

const (
	// SQLite names the SQLite engine, under either driver.
	SQLite = "sqlite"

	// Postgres names the PostgreSQL engine.
	Postgres = "postgres"

	// TimescaleDB names the TimescaleDB engine.
	TimescaleDB = "timescaledb"

	// CockroachDB names the CockroachDB engine.
	CockroachDB = "cockroachdb"

	// MySQL names the MySQL engine, in every release the suites run.
	MySQL = "mysql"

	// MariaDB names the MariaDB engine.
	MariaDB = "mariadb"

	// DuckDB names the DuckDB engine.
	DuckDB = "duckdb"

	// ClickHouse names the ClickHouse engine.
	ClickHouse = "clickhouse"
)

// Local is how a test reaches an engine on this machine.
type Local uint8

const (
	// LocalNone identifies an engine that tests cannot start locally.
	LocalNone Local = iota

	// LocalInProcess is an engine linked into the test binary.
	LocalInProcess

	// LocalContainer is an engine the integration suite starts in a container.
	LocalContainer
)

// Statements is a set of data-changing statement kinds.
type Statements uint8

const (
	// Insert is an INSERT.
	Insert Statements = 1 << iota

	// Update is an UPDATE.
	Update

	// Delete is a DELETE.
	Delete
)

// Lock names the lock a migration run takes when none is chosen.
type Lock string

const (
	// LockAdvisory is a session-scoped named lock.
	LockAdvisory Lock = "advisory"

	// LockTable is a row lock on a single-row lock table.
	LockTable Lock = "table"

	// LockLease is a lease row in a lock table.
	LockLease Lock = "lease"

	// LockNone disables migration locking.
	LockNone Lock = "none"
)

// Profile states what one engine does, as tests rely on it.
type Profile struct {
	// Name is the engine's name, as the dialect and the fuzz models spell it.
	Name string

	// Family names the base engine whose SQL this one shares, which is Name for a base.
	Family string

	// Migrations states how the engine runs migrations and seeds.
	Migrations Migrations

	// Local is how a test reaches the engine here.
	Local Local

	// Returning lists the statements that take a RETURNING clause.
	Returning Statements

	// UnquotedNamesIgnoreCase reports whether unquoted column names match regardless of
	// case.
	UnquotedNamesIgnoreCase bool

	// ArrayParameters reports whether the engine supports membership tests against an array
	// parameter.
	ArrayParameters bool

	// AsyncMutations reports whether an UPDATE or DELETE can complete after the statement
	// returns.
	AsyncMutations bool

	// PlainDDL reports whether the engine accepts plain CREATE TABLE and CREATE INDEX
	// statements.
	PlainDDL bool

	// IndexedColumnsFixed reports whether an index prevents dropping or renaming a column of
	// the table.
	IndexedColumnsFixed bool
}

// Migrations states how an engine runs migrations and seeds.
type Migrations struct {
	// DefaultLock is the lock a run takes when none is chosen.
	DefaultLock Lock

	// TransactionalDDL reports whether schema changes roll back with their transaction.
	TransactionalDDL bool

	// TransactionalSeeds reports whether the seed and its history row commit together.
	TransactionalSeeds bool

	// AppendOnlyHistory reports whether updating migration history requires appending a row.
	AppendOnlyHistory bool

	// MultiStatementSeeds reports whether the driver can run a whole seed file in one call.
	MultiStatementSeeds bool
}

// RunsLocally reports whether a test can start the engine here.
//
// Returns bool which is false for LocalNone.
func (profile *Profile) RunsLocally() bool {
	return profile.Local != LocalNone
}

// InFamily reports whether the engine shares the SQL of a base engine.
//
// Takes family (string) which names the base engine.
//
// Returns bool which is true when the profile's Family is family.
func (profile *Profile) InFamily(family string) bool {
	return profile.Family == family
}

// All returns every profile, ordered by name. The slice is the caller's.
//
// Returns []Profile which holds the profiles.
func All() []Profile {
	return slices.Clone(profiles)
}

// Of returns the profile of a named engine.
//
// Takes name (string) which names the engine.
//
// Returns Profile which is the engine's profile, or the zero Profile.
// Returns bool which is false when no profile has the name.
func Of(name string) (Profile, bool) {
	index := slices.IndexFunc(profiles, func(profile Profile) bool { return profile.Name == name })
	if index < 0 {
		return Profile{}, false
	}
	return profiles[index], true
}

// InFamily reports whether a named engine shares the SQL of a base engine.
//
// Takes name (string) which names the engine.
// Takes family (string) which names the base engine.
//
// Returns bool which is false for an unknown engine.
func InFamily(name, family string) bool {
	profile, ok := Of(name)
	return ok && profile.InFamily(family)
}

// TransactionalDDL reports whether a named engine rolls back DDL with its transaction.
//
// Takes name (string) which names the engine.
//
// Returns bool which is false for an unknown engine.
func TransactionalDDL(name string) bool {
	profile, ok := Of(name)
	return ok && profile.Migrations.TransactionalDDL
}

// Members lists the engines sharing a base engine's SQL, the base included, ordered by
// name.
//
// Takes family (string) which names the base engine.
//
// Returns []string which holds the engine names, empty for an unknown family.
func Members(family string) []string {
	var names []string
	for index := range profiles {
		if profiles[index].InFamily(family) {
			names = append(names, profiles[index].Name)
		}
	}
	return names
}
