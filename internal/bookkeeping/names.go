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

// Package bookkeeping names the persisted tables, constraints and advisory lock keys
// shared by migration execution and schema-source filtering.
package bookkeeping

import "iter"

const (
	// DefaultNamespace is the prefix used when a deployment supplies no namespace.
	DefaultNamespace = "sgl"

	// historyTableSuffix follows the namespace in the migration history table name.
	historyTableSuffix = "_migrations"

	// seedTableSuffix follows the namespace in the seed history table name.
	seedTableSuffix = "_seeds"

	// progressTableSuffix follows the seed table's name in the name of the table that
	// records how far a seed got on an engine whose seeds cannot run in a transaction.
	progressTableSuffix = "_progress"

	// migrationLockTableSuffix follows the namespace in the table-based migration lock table
	// name.
	migrationLockTableSuffix = "_migration_lock"

	// seedLockTableSuffix follows the namespace in the table-based seed lock table name.
	seedLockTableSuffix = "_seed_lock"

	// singleRowConstraintSuffix follows a lock table name in the name of the CHECK
	// constraint that keeps the lock table to a single row.
	singleRowConstraintSuffix = "_single_row"

	// leaseTableSuffix follows a lock table name in the name of its lease table, so a lease
	// table never collides with a row-lock table of the same namespace.
	leaseTableSuffix = "_lease"
)

// Names holds the tables, constraints and advisory lock keys used by a deployment.
type Names struct {
	// History is the migration history table.
	History string

	// Seeds is the seed history table.
	Seeds string

	// MigrationLock is the table the table-based migration lock uses.
	MigrationLock string

	// SeedLock is the table the table-based seed lock uses.
	SeedLock string

	// MigrationLockConstraint is the single-row CHECK constraint on MigrationLock.
	MigrationLockConstraint string

	// SeedLockConstraint is the single-row CHECK constraint on SeedLock.
	SeedLockConstraint string

	// LockKey identifies the migration advisory lock. MySQL scopes it to the current schema.
	LockKey string

	// SeedLockKey is the advisory lock key the seed lock uses, set to the seed table name
	// and scoped on MySQL in the same way as LockKey.
	SeedLockKey string

	// MigrationLease is the table the lease-based migration lock uses.
	MigrationLease string

	// SeedLease is the table the lease-based seed lock uses.
	SeedLease string

	// SeedProgress is the table that records the last statement a seed completed on an
	// engine whose seeds cannot run in a transaction, so a failed seed resumes after it
	// rather than running its earlier statements again.
	SeedProgress string
}

// RuntimeTables lists every table the migration runtime keeps, by role and name. It is
// the one list that name checks, schema tools and the generator's runtime-table filter
// read.
//
// Returns iter.Seq2[string, string] which yields each table's role and name.
func (names Names) RuntimeTables() iter.Seq2[string, string] {
	return func(yield func(string, string) bool) {
		for _, table := range [...]struct{ role, name string }{
			{role: "history table", name: names.History},
			{role: "seed table", name: names.Seeds},
			{role: "migration lock table", name: names.MigrationLock},
			{role: "seed lock table", name: names.SeedLock},
			{role: "migration lease table", name: names.MigrationLease},
			{role: "seed lease table", name: names.SeedLease},
			{role: "migration progress table", name: names.MigrationProgress()},
			{role: "seed progress table", name: names.SeedProgress},
		} {
			if !yield(table.role, table.name) {
				return
			}
		}
	}
}

// MigrationProgress names the table that records the last statement a migration completed
// on an engine with an append-only history, so a migration that stops partway resumes
// after it rather than running its earlier statements again. It follows the history
// table's name.
//
// Returns string which is the table name.
func (names Names) MigrationProgress() string {
	return names.History + progressTableSuffix
}

// ForNamespace derives the stored names for a namespace. The migration runtime validates
// user-supplied identifiers before using them in SQL.
//
// Takes namespace (string) which is the namespace prefix.
//
// Returns Names which holds the derived table, constraint and lock-key names.
func ForNamespace(namespace string) Names {
	migrationLock := namespace + migrationLockTableSuffix
	seedLock := namespace + seedLockTableSuffix
	history := namespace + historyTableSuffix
	seeds := namespace + seedTableSuffix
	return Names{
		History:                 history,
		Seeds:                   seeds,
		MigrationLock:           migrationLock,
		SeedLock:                seedLock,
		MigrationLockConstraint: migrationLock + singleRowConstraintSuffix,
		SeedLockConstraint:      seedLock + singleRowConstraintSuffix,
		LockKey:                 history,
		SeedLockKey:             seeds,
		MigrationLease:          migrationLock + leaseTableSuffix,
		SeedLease:               seedLock + leaseTableSuffix,
		SeedProgress:            seeds + progressTableSuffix,
	}
}
