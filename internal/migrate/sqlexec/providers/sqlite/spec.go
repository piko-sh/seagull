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

// Package sqlite supplies the SQLite migration backend.
package sqlite

import (
	"fmt"

	"seagull.sh/seagull/internal/dialect/sqlite/lexical"
	"seagull.sh/seagull/internal/migrate/sqlexec/backendspec"
	"seagull.sh/seagull/internal/sqllex"
)

const (
	// sqliteHistoryTableDDL creates the SQLite migration history table.
	sqliteHistoryTableDDL = `CREATE TABLE IF NOT EXISTS %s (
    version          INTEGER NOT NULL PRIMARY KEY,
    name             TEXT    NOT NULL,
    checksum         TEXT    NOT NULL,
    applied_at       TEXT    NOT NULL DEFAULT (datetime('now')),
    duration_ms      INTEGER NOT NULL,
    down_checksum    TEXT,
    last_statement   INTEGER,
    dirty            INTEGER NOT NULL DEFAULT 0,
    splitter_version INTEGER,
    statements_hash  VARCHAR(64),
    rolling_back     BOOLEAN
)`

	// sqliteSeedTableDDL creates the SQLite seed history table.
	sqliteSeedTableDDL = `CREATE TABLE IF NOT EXISTS %s (
    version     INTEGER NOT NULL PRIMARY KEY,
    name        TEXT    NOT NULL,
    checksum    TEXT    NOT NULL,
    applied_at  TEXT    NOT NULL DEFAULT (datetime('now')),
    duration_ms INTEGER NOT NULL
)`
)

// sqliteSessionSettings identifies changes to PRAGMA foreign_keys that SQLite must run
// outside a transaction.
//
// Returns *backendspec.SessionSetting which identifies session settings that must run
// outside a transaction.
func sqliteSessionSettings() *backendspec.SessionSetting {
	return &backendspec.SessionSetting{
		Matches: func(tokens []sqllex.Token) bool {
			return len(tokens) >= 2 && tokens[0].IsWord("PRAGMA") && tokens[1].IsWord("foreign_keys")
		},
		Read:    "PRAGMA foreign_keys",
		Restore: "PRAGMA foreign_keys = %s",
	}
}

// Spec describes this provider's migration SQL, session policy and locks.
//
// Returns backendspec.BackendSpec which can initialise a database/sql backend.
func Spec() backendspec.BackendSpec {
	return backendspec.BackendSpec{
		Split:               nil,
		AdvisoryLock:        nil,
		TableLock:           nil,
		LeaseLock:           true,
		SchemaSession:       nil,
		LockProtocols:       nil,
		SessionSetting:      sqliteSessionSettings(),
		Name:                "SQLite",
		Placeholder:         backendspec.QuestionPlaceholder,
		CreateHistoryTable:  backendspec.RenderTable(sqliteHistoryTableDDL),
		CreateSeedTable:     backendspec.RenderTable(sqliteSeedTableDDL),
		CreateProgressTable: nil,
		InsertSeed:          sqliteOnConflictSeedInsert,
		TableExists:         backendspec.RenderProbe("SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = "),
		DeleteHistory:       nil,
		ClearSeedHistory:    nil,
		Rules:               lexical.Rules(),
		ANSIQuotesRules:     nil,
		HistoryReadModifier: "",
		SchemaCheckpoint:    "",
		DefaultLock:         backendspec.LockLease,
		TransactionalDDL:    true,
		TransactionalSeeds:  true,
		AppendOnlyHistory:   false,
		MultiStatementSeeds: true,
	}
}

// sqliteOnConflictSeedInsert builds an idempotent INSERT statement using SQLite's "ON
// CONFLICT(version) DO NOTHING" clause.
//
// Takes seedTable (string) which is the seed history table name.
// Takes versionPlaceholder (string) which is the parameter marker for the version column.
// Takes namePlaceholder (string) which is the parameter marker for the name column.
// Takes checksumPlaceholder (string) which is the parameter marker for the checksum
// column.
// Takes durationPlaceholder (string) which is the parameter marker for the duration_ms
// column.
//
// Returns string which is the complete INSERT statement.
func sqliteOnConflictSeedInsert(
	seedTable, versionPlaceholder, namePlaceholder, checksumPlaceholder, durationPlaceholder string,
) string {
	return fmt.Sprintf(
		"INSERT INTO %s (version, name, checksum, duration_ms) VALUES (%s, %s, %s, %s) ON CONFLICT(version) DO NOTHING",
		seedTable, versionPlaceholder, namePlaceholder, checksumPlaceholder, durationPlaceholder,
	)
}
