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

//go:build integration

package clickhouse_test

import (
	"context"
	"database/sql"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/sdk/migrate"
	"seagull.sh/seagull/sdk/migrate/migrate_backend_clickhouse"
	"seagull.sh/seagull/tests/integration/internal/harness"
)

func TestClickHouseForceAndRepairReplaceTheHistoryRow(t *testing.T) {
	ctx := t.Context()
	database := openMigrationDatabase(t)
	files := fstest.MapFS{
		"migrations/0001_boats.up.sql":    {Data: []byte("CREATE TABLE boats (id Int64) ENGINE = MergeTree ORDER BY id;\n")},
		"migrations/0002_harbours.up.sql": {Data: []byte("CREATE TABLE harbours (id Int64) ENGINE = MergeTree ORDER BY id;\n")},
	}
	migrator, err := migrate.NewMigrator(database, migrate_backend_clickhouse.New(), files, "migrations")
	require.NoError(t, err)

	require.NoError(t, migrator.Force(ctx, 1))
	var boats int
	require.NoError(t, database.QueryRowContext(ctx, "SELECT count() FROM system.tables WHERE database = currentDatabase() AND name = 'boats'").Scan(&boats))
	require.Zero(t, boats, "force runs no SQL")
	applied, err := migrator.Up(ctx)
	require.NoError(t, err)
	require.Equal(t, 1, applied, "only the migration after the forced one runs")

	reviewed := []byte("CREATE TABLE boats (id Int64) ENGINE = MergeTree ORDER BY id; -- reviewed\n")
	files["migrations/0001_boats.up.sql"] = &fstest.MapFile{Data: reviewed}
	var changed *migrate.ChecksumMismatchError
	require.ErrorAs(t, migrator.Validate(ctx), &changed)
	plan, err := migrator.PlanRepair(ctx)
	require.NoError(t, err)
	require.Len(t, plan.Changed, 1)
	_, err = migrator.Repair(ctx, migrate.RepairOptions{Plan: plan, Completed: nil})
	require.NoError(t, err)
	require.NoError(t, migrator.Validate(ctx), "the replaced row is visible as soon as Repair returns")

	var rows int
	require.NoError(t, database.QueryRowContext(ctx, "SELECT count() FROM sgl_migrations FINAL WHERE version = 1").Scan(&rows))
	require.Equal(t, 1, rows, "readers see only the replacement row, which supersedes the old one until it merges away")
	var checksum string
	require.NoError(t, database.QueryRowContext(ctx, "SELECT checksum FROM sgl_migrations FINAL WHERE version = 1").Scan(&checksum))
	require.Equal(t, harness.ChecksumOf(reviewed), checksum, "the visible row carries the reviewed migration's checksum")
	require.Equal(t, "1,2", harness.AppliedVersions(t, migrator))
}

func TestClickHouseMigrationWhoseHistoryInsertFailedRunsNoStatementAgain(t *testing.T) {
	ctx := t.Context()
	database := openMigrationDatabase(t)
	files := fstest.MapFS{
		"migrations/0001_boats.up.sql":  {Data: []byte("CREATE TABLE boats (id Int64) ENGINE = MergeTree ORDER BY id;\n")},
		"migrations/0002_launch.up.sql": {Data: []byte("INSERT INTO boats VALUES (1);\nINSERT INTO boats VALUES (2);\n")},
	}
	migrator, err := migrate.NewMigrator(database, migrate_backend_clickhouse.New(), files, "migrations")
	require.NoError(t, err)
	_, err = migrator.UpTo(ctx, 1)
	require.NoError(t, err)

	execAll(ctx, t, database, "ALTER TABLE sgl_migrations ADD CONSTRAINT refuse_launch CHECK version != 2")
	_, err = migrator.Up(ctx)
	require.Error(t, err, "the history refuses the second migration's row")
	require.Equal(t, 2, harness.CountOf(t, database, "SELECT count() FROM boats"))

	execAll(ctx, t, database, "ALTER TABLE sgl_migrations DROP CONSTRAINT refuse_launch")
	applied, err := migrator.Up(ctx)
	require.NoError(t, err)
	require.Equal(t, 1, applied)
	require.Equal(t, 2, harness.CountOf(t, database, "SELECT count() FROM boats"), "the retry runs no statement the failed run completed")
	require.Equal(t, "1,2", harness.AppliedVersions(t, migrator))
}

func TestClickHouseRollbackResetsProgressAnUpCouldNotFinish(t *testing.T) {
	ctx := t.Context()
	database := openMigrationDatabase(t)
	files := fstest.MapFS{
		"migrations/0001_boats.up.sql":    {Data: []byte("CREATE TABLE boats (id Int64) ENGINE = MergeTree ORDER BY id;\n")},
		"migrations/0002_launch.up.sql":   {Data: []byte("INSERT INTO boats VALUES (1);\nINSERT INTO boats VALUES (2);\n")},
		"migrations/0002_launch.down.sql": {Data: []byte("TRUNCATE TABLE boats;\n")},
	}
	migrator, err := migrate.NewMigrator(database, migrate_backend_clickhouse.New(), files, "migrations")
	require.NoError(t, err)
	_, err = migrator.UpTo(ctx, 1)
	require.NoError(t, err)

	execAll(ctx, t, database, "ALTER TABLE sgl_migrations_progress ADD CONSTRAINT refuse_reset CHECK last_statement >= 0")
	_, err = migrator.Up(ctx)
	require.Error(t, err, "the progress table refuses the row that resets the second migration")
	require.Equal(t, "1,2", harness.AppliedVersions(t, migrator), "the history records the migration before its progress is reset")

	execAll(ctx, t, database, "ALTER TABLE sgl_migrations_progress DROP CONSTRAINT refuse_reset")
	rolledBack, err := migrator.Down(ctx, 1)
	require.NoError(t, err)
	require.Equal(t, 1, rolledBack)
	require.Zero(t, harness.CountOf(t, database, "SELECT count() FROM boats"))

	applied, err := migrator.Up(ctx)
	require.NoError(t, err)
	require.Equal(t, 1, applied)
	require.Equal(t, 2, harness.CountOf(t, database, "SELECT count() FROM boats"), "after a rollback every statement runs again")
}

func execAll(ctx context.Context, t *testing.T, database *sql.DB, statements ...string) {
	t.Helper()

	for _, statement := range statements {
		_, err := database.ExecContext(ctx, statement)
		require.NoError(t, err)
	}
}
