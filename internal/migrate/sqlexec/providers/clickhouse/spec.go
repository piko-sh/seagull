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

// Package clickhouse supplies the ClickHouse migration backend.
package clickhouse

import (
	"fmt"

	"seagull.sh/seagull/internal/dialect/clickhouse/lexical"
	"seagull.sh/seagull/internal/migrate/sqlexec/backendspec"
)

const (
	// clickHouseHistoryTableDDL creates the ClickHouse migration history table.
	clickHouseHistoryTableDDL = `CREATE TABLE IF NOT EXISTS %s (
    version          Int64       NOT NULL,
    name             String      NOT NULL,
    checksum         String      NOT NULL,
    applied_at       DateTime64(6) NOT NULL DEFAULT now64(),
    duration_ms      Int64       NOT NULL,
    down_checksum    Nullable(String),
    last_statement   Nullable(Int32),
    dirty            UInt8       NOT NULL DEFAULT 0,
    splitter_version Nullable(Int32),
    statements_hash  Nullable(String),
    rolling_back     Nullable(UInt8)
) ENGINE = ReplacingMergeTree(applied_at) ORDER BY version`

	// clickHouseSeedProgressTableDDL creates a ClickHouse progress table, for seeds and for
	// migrations, whose latest row for a version, by recorded_at, holds the last statement
	// it completed, or -1 once it has completed.
	clickHouseSeedProgressTableDDL = `CREATE TABLE IF NOT EXISTS %s (
    version        Int64         NOT NULL,
    checksum       String        NOT NULL,
    last_statement Int64         NOT NULL,
    recorded_at    DateTime64(6) NOT NULL DEFAULT now64(6)
) ENGINE = ReplacingMergeTree(recorded_at) ORDER BY version`

	// clickHouseSeedTableDDL creates the ClickHouse seed history table.
	clickHouseSeedTableDDL = `CREATE TABLE IF NOT EXISTS %s (
    version     Int64         NOT NULL,
    name        String        NOT NULL,
    checksum    String        NOT NULL,
    applied_at  DateTime64(6) NOT NULL DEFAULT now64(),
    duration_ms Int64         NOT NULL
) ENGINE = ReplacingMergeTree(applied_at) ORDER BY version`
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
		SchemaSession:       nil,
		LockProtocols:       nil,
		SessionSetting:      nil,
		Name:                "ClickHouse",
		Placeholder:         backendspec.QuestionPlaceholder,
		CreateHistoryTable:  backendspec.RenderTable(clickHouseHistoryTableDDL),
		CreateSeedTable:     backendspec.RenderTable(clickHouseSeedTableDDL),
		CreateProgressTable: backendspec.RenderTable(clickHouseSeedProgressTableDDL),
		InsertSeed:          clickHouseNotExistsSeedInsert,
		TableExists:         backendspec.RenderProbe("SELECT count() FROM system.tables WHERE database = currentDatabase() AND name = "),
		DeleteHistory:       clickHouseDeleteHistory,
		ClearSeedHistory:    clickHouseClearSeedHistory,
		Rules:               lexical.Rules(),
		ANSIQuotesRules:     nil,
		HistoryReadModifier: " FINAL",
		SchemaCheckpoint:    "",
		DefaultLock:         backendspec.LockNone,
		TransactionalDDL:    false,
		TransactionalSeeds:  false,
		AppendOnlyHistory:   true,
		MultiStatementSeeds: false,
	}
}

// clickHouseNotExistsSeedInsert builds an INSERT that skips a seed version already
// recorded in ClickHouse.
//
// Each positional marker appears once, in version, name, checksum and duration order.
// Concurrent runs can both pass the version check and insert rows. ReplacingMergeTree
// retains the latest row when parts merge.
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
func clickHouseNotExistsSeedInsert(
	seedTable, versionPlaceholder, namePlaceholder, checksumPlaceholder, durationPlaceholder string,
) string {
	return fmt.Sprintf(
		"INSERT INTO %s (version, name, checksum, duration_ms) "+
			"SELECT candidate.version, candidate.name, candidate.checksum, candidate.duration_ms "+
			"FROM (SELECT %s AS version, %s AS name, %s AS checksum, %s AS duration_ms) AS candidate "+
			"WHERE candidate.version NOT IN (SELECT version FROM %s)",
		seedTable, versionPlaceholder, namePlaceholder, checksumPlaceholder, durationPlaceholder, seedTable,
	)
}

// clickHouseDeleteHistory builds the ClickHouse rollback statement for removing a single
// migration history row.
//
// The removal is an ALTER TABLE ... DELETE mutation run with mutations_sync = 2, so the
// statement returns only once every replica has applied it and an up or status that
// follows a rollback no longer sees the version as applied. Without the setting the
// mutation would run in the background.
//
// Takes historyTable (string) which is the validated history table identifier.
// Takes versionPlaceholder (string) which is the parameter marker for the version column.
//
// Returns string which is the complete ALTER TABLE ... DELETE statement.
func clickHouseDeleteHistory(historyTable, versionPlaceholder string) string {
	return fmt.Sprintf(
		"ALTER TABLE %s DELETE WHERE version = %s SETTINGS mutations_sync = 2",
		historyTable, versionPlaceholder,
	)
}

// clickHouseClearSeedHistory renders the statement that empties the ClickHouse seed
// history table.
//
// TRUNCATE is synchronous, unlike an ALTER TABLE ... DELETE mutation.
//
// Takes seedTable (string) which is the validated seed table identifier.
//
// Returns string which is the TRUNCATE statement.
func clickHouseClearSeedHistory(seedTable string) string {
	return "TRUNCATE TABLE " + seedTable
}
