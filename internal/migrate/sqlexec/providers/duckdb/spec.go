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

// Package duckdb describes DuckDB migration SQL and locking.
package duckdb

import (
	"seagull.sh/seagull/internal/dialect/duckdb/lexical"
	"seagull.sh/seagull/internal/migrate/sqlexec/backendspec"
)

const (
	// duckDBHistoryTableDDL creates the DuckDB migration history table.
	duckDBHistoryTableDDL = `CREATE TABLE IF NOT EXISTS %s (
    version          BIGINT      NOT NULL PRIMARY KEY,
    name             VARCHAR     NOT NULL,
    checksum         VARCHAR     NOT NULL,
    applied_at       TIMESTAMPTZ NOT NULL DEFAULT current_timestamp,
    duration_ms      BIGINT      NOT NULL,
    down_checksum    VARCHAR,
    last_statement   INTEGER,
    dirty            BOOLEAN     NOT NULL DEFAULT FALSE,
    splitter_version INTEGER,
    statements_hash  VARCHAR(64),
    rolling_back     BOOLEAN
)`

	// duckDBCheckpoint moves DuckDB's schema changes from the write-ahead log into the
	// database file.
	//
	// DuckDB 1.5 cannot replay an ALTER TABLE ... ADD COLUMN on a table whose column default
	// calls a function, so a process killed before the next checkpoint leaves a file that
	// will not open. DuckDB 2.0 replays it, and the checkpoint stays for applications that
	// link a driver bundling DuckDB 1.x.
	duckDBCheckpoint = "CHECKPOINT"

	// duckDBSeedTableDDL creates the DuckDB seed history table.
	duckDBSeedTableDDL = `CREATE TABLE IF NOT EXISTS %s (
    version     BIGINT      NOT NULL PRIMARY KEY,
    name        VARCHAR     NOT NULL,
    checksum    VARCHAR     NOT NULL,
    applied_at  TIMESTAMPTZ NOT NULL DEFAULT current_timestamp,
    duration_ms BIGINT      NOT NULL
)`

	// duckDBEngineName names DuckDB in error messages.
	duckDBEngineName = "DuckDB"
)

// Spec describes DuckDB's transactional DDL, whole-file seeds, lease and checkpoint.
//
// Returns backendspec.BackendSpec containing the settings for a DuckDB backend.
func Spec() backendspec.BackendSpec {
	return backendspec.BackendSpec{
		SchemaSession:       nil,
		SessionSetting:      nil,
		ANSIQuotesRules:     nil,
		LockProtocols:       nil,
		Placeholder:         backendspec.NumberedPlaceholder,
		CreateHistoryTable:  backendspec.RenderTable(duckDBHistoryTableDDL),
		CreateSeedTable:     backendspec.RenderTable(duckDBSeedTableDDL),
		CreateProgressTable: nil,
		InsertSeed:          backendspec.OnConflictSeedInsert,
		TableExists:         duckDBTableExists,
		DeleteHistory:       nil,
		ClearSeedHistory:    nil,
		Split:               nil,
		Rules:               lexical.Rules(),
		AdvisoryLock:        nil,
		TableLock:           nil,
		LeaseLock:           true,
		Name:                duckDBEngineName,
		HistoryReadModifier: "",
		SchemaCheckpoint:    duckDBCheckpoint,
		DefaultLock:         backendspec.LockLease,
		TransactionalDDL:    true,
		TransactionalSeeds:  true,
		AppendOnlyHistory:   false,
		MultiStatementSeeds: true,
	}
}

// duckDBTableExists checks for a table in the session's current DuckDB database and
// schema using case-insensitive names.
//
// Takes tablePlaceholder (string) which is the bind-parameter marker for the table name.
//
// Returns string which is the query counting the matching tables.
func duckDBTableExists(tablePlaceholder string) string {
	return "SELECT count(*) FROM information_schema.tables WHERE table_catalog = current_database() " +
		"AND table_schema = current_schema() AND lower(table_name) = lower(" + tablePlaceholder + ")"
}
