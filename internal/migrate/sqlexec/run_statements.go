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

import "fmt"

// backendSQL holds the positional markers and bookkeeping SQL shared by unqualified runs.
type backendSQL struct {
	// statements holds SQL for the unqualified bookkeeping tables.
	statements *runStatements

	// tableExists checks whether a named table exists.
	tableExists string

	// markers holds the dialect's parameter placeholders in ordinal order.
	markers [maxPlaceholderIndex]string
}

// runStatements is the SQL rendered for one set of qualified bookkeeping tables.
type runStatements struct {
	// createHistory creates the migration history table.
	createHistory string

	// createSeeds creates the seed history table.
	createSeeds string

	// createMigrationProgress creates the migration checkpoint table when supported.
	createMigrationProgress string

	// createSeedProgress creates the seed checkpoint table when supported.
	createSeedProgress string

	// clearSeeds deletes all seed history.
	clearSeeds string

	// clearSeedProgress deletes all seed checkpoints when supported.
	clearSeedProgress string

	// insertHistory records an applied migration.
	insertHistory string

	// insertSeed records an applied seed.
	insertSeed string

	// deleteHistory deletes one version from migration history.
	deleteHistory string
}

// renderSQL builds the immutable default statements before the first executor uses them.
func (backend *Backend) renderSQL() {
	sql := &backendSQL{}
	for index := range sql.markers {
		sql.markers[index] = backend.engine.placeholder(index + 1)
	}
	backend.sql = sql
	sql.tableExists = backend.engine.tableExists(backend.placeholder(1))
	sql.statements = renderRunStatements(*backend, tablesForRun(*backend, ""))
}

// statementsForIdle returns the unqualified bookkeeping SQL for work outside a locked
// run.
//
// Returns *runStatements containing the backend's unqualified SQL when it is usable.
func (backend Backend) statementsForIdle() *runStatements {
	if backend.sql == nil {
		return nil
	}
	return backend.sql.statements
}

// renderRunStatements renders SQL once for the schema current at acquisition.
//
// Takes backend (Backend) which supplies the dialect renderers and markers.
// Takes tables (runTables) which names the bookkeeping tables in this schema.
//
// Returns *runStatements containing the rendered statements.
func renderRunStatements(backend Backend, tables runTables) *runStatements {
	e := backend.engine
	statements := &runStatements{
		createHistory: e.createHistoryTable(tables.history),
		createSeeds:   e.createSeedTable(tables.seeds),
		insertHistory: historyInsertStatement(backend, tables.history),
		insertSeed: e.insertSeed(tables.seeds,
			backend.placeholder(seedPlaceholderVersion), backend.placeholder(seedPlaceholderName),
			backend.placeholder(seedPlaceholderChecksum), backend.placeholder(seedPlaceholderDurationMs)),
		deleteHistory:           fmt.Sprintf("DELETE FROM %s WHERE version = %s", tables.history, backend.placeholder(1)),
		clearSeeds:              clearStatement(e, tables.seeds),
		clearSeedProgress:       "",
		createSeedProgress:      "",
		createMigrationProgress: "",
	}
	if e.deleteHistory != nil {
		statements.deleteHistory = e.deleteHistory(tables.history, backend.placeholder(1))
	}
	if e.createProgressTable != nil {
		statements.createMigrationProgress = e.createProgressTable(tables.migrationProgress)
		statements.createSeedProgress = e.createProgressTable(tables.seedProgress)
		statements.clearSeedProgress = clearStatement(e, tables.seedProgress)
	}
	return statements
}

// clearStatement renders the statement that empties a bookkeeping table.
//
// Takes engine (*engine) which may supply its own clear statement.
// Takes table (string) which is the session-qualified table name.
//
// Returns string which clears the table.
func clearStatement(engine *engine, table string) string {
	if engine.clearSeedHistory != nil {
		return engine.clearSeedHistory(table)
	}
	return "DELETE FROM " + table
}

// historyInsertStatement builds the ten-column insert shared by every history writer.
//
// Takes backend (Backend) which supplies the placeholder spelling.
// Takes table (string) which names the migration history.
//
// Returns string which inserts a migration record.
func historyInsertStatement(backend Backend, table string) string {
	placeholder := backend.placeholder
	return fmt.Sprintf(
		"INSERT INTO %s (version, name, checksum, applied_at, duration_ms, down_checksum, last_statement, dirty, %s, %s) "+
			"VALUES (%s, %s, %s, %s, %s, %s, %s, %s, %s, %s)",
		table,
		splitterVersionColumn,
		statementsHashColumn,
		placeholder(insertPlaceholderVersion),
		placeholder(insertPlaceholderName),
		placeholder(insertPlaceholderChecksum),
		placeholder(insertPlaceholderAppliedAt),
		placeholder(insertPlaceholderDurationMs),
		placeholder(insertPlaceholderDownChecksum),
		placeholder(insertPlaceholderLastStatement),
		placeholder(insertPlaceholderDirty),
		placeholder(insertPlaceholderSplitterVersion),
		placeholder(insertPlaceholderStatementsHash),
	)
}
