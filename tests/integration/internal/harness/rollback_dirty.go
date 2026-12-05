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

package harness

import (
	"database/sql"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/testkit/engineprofile"
	"seagull.sh/seagull/sdk/migrate"
)

const (
	// rollbackUp creates the two tables the rollback checks drop.
	rollbackUp = "CREATE TABLE sgl_it_boats (id INTEGER PRIMARY KEY);\nCREATE TABLE sgl_it_harbours (id INTEGER PRIMARY KEY);\n"

	// rollbackDown drops one table, fails on a missing one and never reaches the other.
	rollbackDown = "DROP TABLE sgl_it_harbours;\nDROP TABLE sgl_it_no_such_table;\nDROP TABLE sgl_it_boats;\n"

	// noTransactionHeader declares a migration that runs outside a transaction.
	noTransactionHeader = "-- sgl.migration(no_transaction: true)\n"
)

// RollbackThatStopsPartWay checks that a down migration whose second statement fails
// leaves its history row dirty when its first statement stays done. The half-dropped
// migration must then block Validate, Up and Down until it is repaired.
//
// A down migration declared no_transaction runs outside a transaction on every engine.
// The same file without the declaration does too on an engine without transactional DDL,
// while one with transactional DDL rolls it back whole and keeps the row applied.
//
// Takes t (*testing.T) which reports a failed check.
// Takes open (func(t *testing.T) *sql.DB) which opens an empty database for each case.
// Takes backend (migrate.Backend) which is the engine's backend.
// Takes engine (string) which names the engine, whose profile says whether it rolls back
// DDL.
func RollbackThatStopsPartWay(t *testing.T, open func(t *testing.T) *sql.DB, backend migrate.Backend, engine string) {
	t.Helper()

	profile, known := engineprofile.Of(engine)
	require.True(t, known, "no engine profile names %q", engine)
	transactionalDDL := profile.Migrations.TransactionalDDL

	testCases := []struct {
		name   string
		header string
		dirty  bool
	}{
		{name: "declared no_transaction", header: noTransactionHeader, dirty: true},
		{name: "undeclared", header: "", dirty: !transactionalDDL},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			checkRollbackThatStopsPartWay(t, open(t), backend, testCase.header, testCase.dirty)
		})
	}
}

// checkRollbackThatStopsPartWay runs one failing down migration and checks its history.
//
// Takes t (*testing.T) which reports a failed check.
// Takes database (*sql.DB) which is an empty database.
// Takes backend (migrate.Backend) which is the engine's backend.
// Takes header (string) which opens the down file.
// Takes dirty (bool) which says whether the rollback stops part-way.
func checkRollbackThatStopsPartWay(t *testing.T, database *sql.DB, backend migrate.Backend, header string, dirty bool) {
	t.Helper()

	ctx := t.Context()
	files := fstest.MapFS{
		"migrations/0001_boats.up.sql":   {Data: []byte(rollbackUp)},
		"migrations/0001_boats.down.sql": {Data: []byte(header + rollbackDown)},
	}
	migrator, err := migrate.NewMigrator(database, backend, files, migrationsDirectory)
	require.NoError(t, err)
	_, err = migrator.Up(ctx)
	require.NoError(t, err)

	_, err = migrator.Down(ctx, 1)

	require.Error(t, err, "the second statement of the down migration fails")
	require.True(t, tableReadable(t, database, "sgl_it_boats"), "the statement after the failure never ran")
	require.Equal(t, !dirty, tableReadable(t, database, "sgl_it_harbours"), "the first statement stays done only outside a transaction")
	history := ReadHistory(t, database)
	require.Len(t, history, 1, "the migration is still recorded")
	require.Equal(t, dirty, history[0].Dirty, "a rollback that stopped part-way is recorded dirty rather than applied")
	if !dirty {
		require.NoError(t, migrator.Validate(ctx), "a rollback undone whole leaves the migration applied")
		return
	}
	require.Equal(t, int64(-1), history[0].LastStatement, "the row records the rollback in progress")
	var dirtyError *migrate.DirtyMigrationError
	require.ErrorAs(t, migrator.Validate(ctx), &dirtyError, "validate reports the half-rolled-back migration")
	_, err = migrator.Up(ctx)
	require.ErrorAs(t, err, &dirtyError, "up never resumes the up migration over a half-dropped schema")
	_, err = migrator.Down(ctx, 1)
	require.Error(t, err, "a second rollback refuses the dirty migration")
	require.True(t, tableReadable(t, database, "sgl_it_boats"), "the refused rollback ran nothing")
}

// tableReadable reports whether a table can be read, so whether it exists.
//
// Takes t (*testing.T) which reports a failed check.
// Takes database (*sql.DB) which holds the table.
// Takes table (string) which names it.
//
// Returns bool which is true when a query of the table succeeds.
func tableReadable(t *testing.T, database *sql.DB, table string) bool {
	t.Helper()

	// #nosec G202 -- The table name is one of the check's fixed names.
	rows, err := database.QueryContext(t.Context(), "SELECT 1 FROM "+table+" WHERE 1 = 0")
	if err != nil {
		return false
	}
	require.NoError(t, rows.Close())
	return true
}
