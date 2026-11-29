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

// Package postgres supplies the PostgreSQL migration backend.
package postgres

import (
	"strings"

	"seagull.sh/seagull/internal/dialect/postgres/lexical"
	"seagull.sh/seagull/internal/migrate/sqlexec/backendspec"
)

const (
	// postgresHistoryTableDDL creates the PostgreSQL migration history table.
	postgresHistoryTableDDL = `CREATE TABLE IF NOT EXISTS %s (
    version          BIGINT      NOT NULL PRIMARY KEY,
    name             TEXT        NOT NULL,
    checksum         TEXT        NOT NULL,
    applied_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    duration_ms      BIGINT      NOT NULL,
    down_checksum    TEXT,
    last_statement   INTEGER,
    dirty            BOOLEAN     NOT NULL DEFAULT FALSE,
    splitter_version INTEGER,
    statements_hash  VARCHAR(64),
    rolling_back     BOOLEAN
)`

	// postgresSeedTableDDL creates the PostgreSQL seed history table.
	postgresSeedTableDDL = `CREATE TABLE IF NOT EXISTS %s (
    version     BIGINT      NOT NULL PRIMARY KEY,
    name        TEXT        NOT NULL,
    checksum    TEXT        NOT NULL,
    applied_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    duration_ms BIGINT      NOT NULL
)`
)

// Spec describes this provider's migration SQL, session policy and locks.
//
// Returns backendspec.BackendSpec which can initialise a database/sql backend.
func Spec() backendspec.BackendSpec {
	return backendspec.BackendSpec{
		Split:               nil,
		AdvisoryLock:        nil,
		TableLock:           nil,
		LeaseLock:           false,
		SchemaSession:       &backendspec.SchemaSession{Query: "SELECT current_schema()", Qualify: postgresQualifiedTable},
		LockProtocols:       []backendspec.LockProtocol{backendspec.PostgreSQLAdvisory, backendspec.PostgreSQLTable},
		SessionSetting:      nil,
		Name:                "PostgreSQL",
		Placeholder:         backendspec.NumberedPlaceholder,
		CreateHistoryTable:  backendspec.RenderTable(postgresHistoryTableDDL),
		CreateSeedTable:     backendspec.RenderTable(postgresSeedTableDDL),
		CreateProgressTable: nil,
		InsertSeed:          backendspec.OnConflictSeedInsert,
		TableExists:         backendspec.RenderTable("SELECT CASE WHEN to_regclass(%s) IS NULL THEN 0 ELSE 1 END"),
		DeleteHistory:       nil,
		ClearSeedHistory:    nil,
		Rules:               lexical.Rules(),
		ANSIQuotesRules:     nil,
		HistoryReadModifier: "",
		SchemaCheckpoint:    "",
		DefaultLock:         backendspec.LockAdvisory,
		TransactionalDDL:    true,
		TransactionalSeeds:  true,
		AppendOnlyHistory:   false,
		MultiStatementSeeds: true,
	}
}

// postgresQualifiedTable quotes the schema and leaves the validated table name unquoted
// for PostgreSQL identifier folding.
//
// Takes schema (string) which is the schema, as current_schema() returns it.
// Takes table (string) which is the validated table name.
//
// Returns string which is the qualified name.
func postgresQualifiedTable(schema, table string) string {
	return `"` + strings.ReplaceAll(schema, `"`, `""`) + `".` + table
}

// PgBouncerSpec configures the default row lock for a transaction-mode pooler.
//
// Returns backendspec.BackendSpec using a transaction-scoped lock by default.
func PgBouncerSpec() backendspec.BackendSpec {
	spec := Spec()
	spec.DefaultLock = backendspec.LockTable
	return spec
}
