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

package backendspec

import (
	"fmt"
	"strings"

	"seagull.sh/seagull/internal/fault"
)

const (
	// LockAdvisory uses a session-level advisory lock such as PostgreSQL's pg_advisory_lock
	// or MySQL's GET_LOCK. It is the default for Postgres and MySQL.
	LockAdvisory LockMode = iota + 1

	// LockTable holds a row lock on a single-row lock table with SELECT ...
	//
	// FOR UPDATE, for PostgreSQL behind a transaction-mode pooler such as PgBouncer, where
	// advisory locks do not survive. It is the default for PostgresPgBouncer.
	LockTable

	// LockNone takes no lock, so concurrent runs must be coordinated outside the migrator.
	// It is the only mode for ClickHouse.
	LockNone

	// LockLease holds a lease row in a lock table, which a run inserts to take the lock,
	// renews while it runs and deletes to release it. It is the default for SQLite and
	// DuckDB, which have no session locks.
	//
	// Another run takes the lease over once it expires. A run whose lease is taken over, or
	// has expired and cannot be renewed, stops with ErrLockLost.
	LockLease
)

// LockMode selects how a backend coordinates simultaneous runs.
type LockMode uint8

// lockModeNames maps the published numeric modes to their configuration spellings.
var lockModeNames = [...]string{LockAdvisory: "advisory", LockTable: "table", LockNone: "none", LockLease: "lease"}

// Values lists the lock modes in configuration reference order.
//
// Returns []LockMode which callers can modify.
func (LockMode) Values() []LockMode { return []LockMode{LockAdvisory, LockTable, LockLease, LockNone} }

// LockModeNames lists the accepted lock names in configuration reference order.
//
// Returns []string which can be modified by the caller.
func LockModeNames() []string {
	modes := LockNone.Values()
	names := make([]string, len(modes))
	for i, mode := range modes {
		names[i] = mode.String()
	}
	return names
}

// String returns the name of a lock mode.
//
// Returns string which includes the numeric value for an unknown mode.
func (mode LockMode) String() string {
	if mode > 0 && int(mode) < len(lockModeNames) {
		return lockModeNames[mode]
	}
	return fmt.Sprintf("LockMode(%d)", uint8(mode))
}

// UnmarshalText reads one of the published lock names.
//
// Takes text ([]byte) which holds the case-sensitive spelling.
//
// Returns error wrapping fault.ErrInvalidConfig for an unknown name.
func (mode *LockMode) UnmarshalText(text []byte) error {
	for _, candidate := range LockNone.Values() {
		if lockModeNames[candidate] == string(text) {
			*mode = candidate
			return nil
		}
	}
	return fmt.Errorf("%w: lock mode %q must be one of %s", fault.ErrInvalidConfig, text, strings.Join(LockModeNames(), ", "))
}
