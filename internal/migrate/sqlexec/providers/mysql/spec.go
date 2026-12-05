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

// Package mysql supplies the MySQL and MariaDB migration backend.
package mysql

import (
	"fmt"
	"strings"

	"seagull.sh/seagull/internal/dialect/mysql/lexical"
	"seagull.sh/seagull/internal/migrate/sqlexec/backendspec"
)

const (
	// mysqlHistoryTableDDL creates the MySQL migration history table.
	mysqlHistoryTableDDL = `CREATE TABLE IF NOT EXISTS %s (
    version          BIGINT       NOT NULL PRIMARY KEY,
    name             VARCHAR(255) NOT NULL,
    checksum         VARCHAR(64)  NOT NULL,
    applied_at       DATETIME(6)  NOT NULL DEFAULT (UTC_TIMESTAMP(6)),
    duration_ms      BIGINT       NOT NULL,
    down_checksum    VARCHAR(64),
    last_statement   INTEGER,
    dirty            BOOLEAN      NOT NULL DEFAULT FALSE,
    splitter_version INTEGER,
    statements_hash  VARCHAR(64),
    rolling_back     BOOLEAN
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`

	// mysqlSeedTableDDL creates the MySQL seed history table.
	mysqlSeedTableDDL = `CREATE TABLE IF NOT EXISTS %s (
    version     BIGINT       NOT NULL PRIMARY KEY,
    name        VARCHAR(255) NOT NULL,
    checksum    VARCHAR(64)  NOT NULL,
    applied_at  DATETIME(6)  NOT NULL DEFAULT (UTC_TIMESTAMP(6)),
    duration_ms BIGINT       NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`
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
		SchemaSession:       &backendspec.SchemaSession{Query: "SELECT DATABASE()", Qualify: mysqlQualifiedTable},
		LockProtocols:       []backendspec.LockProtocol{backendspec.MySQLAdvisory},
		SessionSetting:      nil,
		Name:                "MySQL",
		Placeholder:         backendspec.QuestionPlaceholder,
		CreateHistoryTable:  backendspec.RenderTable(mysqlHistoryTableDDL),
		CreateSeedTable:     backendspec.RenderTable(mysqlSeedTableDDL),
		CreateProgressTable: nil,
		InsertSeed:          mysqlIgnoreSeedInsert,
		TableExists:         mysqlTableExists,
		DeleteHistory:       nil,
		ClearSeedHistory:    nil,
		Rules:               lexical.Rules(),
		ANSIQuotesRules:     new(lexical.ANSIQuotesRules()),
		HistoryReadModifier: "",
		SchemaCheckpoint:    "",
		DefaultLock:         backendspec.LockAdvisory,
		TransactionalDDL:    false,
		TransactionalSeeds:  true,
		AppendOnlyHistory:   false,
		MultiStatementSeeds: false,
	}
}

// mysqlQualifiedTable renders a table qualified by a database for MySQL and MariaDB,
// quoting the database in backticks so that a name holding a backtick, a space or a dot
// names the database it came from. The table is left as written.
//
// Takes schema (string) which is the database, as DATABASE() returns it.
// Takes table (string) which is the validated table name.
//
// Returns string which is the qualified name.
func mysqlQualifiedTable(schema, table string) string {
	return "`" + strings.ReplaceAll(schema, "`", "``") + "`." + table
}

// mysqlTableExists checks for a table in the current MySQL database or in the database
// qualifying its name.
//
// The query binds the table name once.
//
// Takes tablePlaceholder (string) which is the bind-parameter marker for the table name.
//
// Returns string which is the query counting the matching tables.
func mysqlTableExists(tablePlaceholder string) string {
	return "SELECT count(*) FROM information_schema.tables AS candidate, (SELECT " + tablePlaceholder + " AS name) AS probe " +
		"WHERE (candidate.table_schema = DATABASE() AND candidate.table_name = probe.name) " +
		"OR CONCAT('`', REPLACE(candidate.table_schema, '`', '``'), '`.', candidate.table_name) = probe.name"
}

// mysqlIgnoreSeedInsert builds an idempotent INSERT using MySQL's INSERT IGNORE.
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
func mysqlIgnoreSeedInsert(
	seedTable, versionPlaceholder, namePlaceholder, checksumPlaceholder, durationPlaceholder string,
) string {
	return fmt.Sprintf(
		"INSERT IGNORE INTO %s (version, name, checksum, duration_ms) VALUES (%s, %s, %s, %s)",
		seedTable, versionPlaceholder, namePlaceholder, checksumPlaceholder, durationPlaceholder,
	)
}
