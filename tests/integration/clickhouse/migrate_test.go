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
	"database/sql"
	"testing"
	"testing/fstest"
	"time"

	_ "github.com/ClickHouse/clickhouse-go/v2"
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/sdk/migrate"
	"seagull.sh/seagull/sdk/migrate/migrate_backend_clickhouse"
	"seagull.sh/seagull/tests/integration/internal/harness"
)

func TestClickHouseMigratorAndSeederLifecycle(t *testing.T) {
	database := openMigrationDatabase(t)
	files := harness.MigrationFiles(
		"CREATE TABLE "+harness.MigrationTable+" (id Int64, label String) ENGINE = MergeTree() ORDER BY id;\n",
		"ALTER TABLE "+harness.MigrationTable+" ADD COLUMN colour Nullable(String);\n",
		"ALTER TABLE "+harness.MigrationTable+" DROP COLUMN colour;\n",
		"TRUNCATE TABLE "+harness.MigrationTable+";",
	)
	harness.MigratorLifecycle(t, database, migrate_backend_clickhouse.New(), files, settleEventually)
}

func TestClickHouseRollbackIsVisibleImmediately(t *testing.T) {
	ctx := t.Context()
	database := openMigrationDatabase(t)
	files := harness.MigrationFiles(
		"CREATE TABLE "+harness.MigrationTable+" (id Int64, label String) ENGINE = MergeTree() ORDER BY id;\n",
		"ALTER TABLE "+harness.MigrationTable+" ADD COLUMN colour Nullable(String);\n",
		"ALTER TABLE "+harness.MigrationTable+" DROP COLUMN colour;\n",
		"TRUNCATE TABLE "+harness.MigrationTable+";",
	)
	migrator, err := migrate.NewMigrator(database, migrate_backend_clickhouse.New(), files, "migrations")
	require.NoError(t, err)

	applied, err := migrator.Up(ctx)
	require.NoError(t, err)
	require.Equal(t, 2, applied)

	rolledBack, err := migrator.Down(ctx, 1)
	require.NoError(t, err)
	require.Equal(t, 1, rolledBack)
	require.Equal(t, "1", harness.AppliedVersions(t, migrator), "a rollback must be visible as soon as Down returns")

	reapplied, err := migrator.Up(ctx)
	require.NoError(t, err)
	require.Equal(t, 1, reapplied)
	require.Equal(t, "1,2", harness.AppliedVersions(t, migrator))
}

func openMigrationDatabase(t *testing.T) *sql.DB {
	t.Helper()

	database, _ := harness.IsolatedDatabase(t, "clickhouse", testConnectionString)
	return database
}

func settleEventually(t *testing.T, check func() bool) {
	t.Helper()

	require.Eventually(t, check, 30*time.Second, 250*time.Millisecond)
}

func TestClickHouseSeedThatFailsPartwayResumesWithoutRepeatingRows(t *testing.T) {
	ctx := t.Context()
	database := openMigrationDatabase(t)
	_, err := database.ExecContext(ctx, "CREATE TABLE seed_rows (id Int64) ENGINE = MergeTree() ORDER BY id")
	require.NoError(t, err)
	files := fstest.MapFS{"seeds/0001_rows.sql": {Data: []byte(
		"INSERT INTO seed_rows VALUES (1);\nINSERT INTO seed_later VALUES (2);\nINSERT INTO seed_rows VALUES (3);\n")}}
	seeder, err := migrate.NewSeeder(database, migrate_backend_clickhouse.New(), files, "seeds")
	require.NoError(t, err)

	_, err = seeder.Apply(ctx)
	require.Error(t, err, "the second statement's table does not exist yet")
	require.Equal(t, 1, harness.CountOf(t, database, "SELECT count() FROM seed_rows"))

	_, err = database.ExecContext(ctx, "CREATE TABLE seed_later (id Int64) ENGINE = MergeTree() ORDER BY id")
	require.NoError(t, err)
	applied, err := seeder.Apply(ctx)
	require.NoError(t, err)
	require.Equal(t, 1, applied)
	require.Equal(t, 1, harness.CountOf(t, database, "SELECT count() FROM seed_rows WHERE id = 1"), "the completed first statement did not run again")
	require.Equal(t, 2, harness.CountOf(t, database, "SELECT count() FROM seed_rows"))
	require.Equal(t, 1, harness.CountOf(t, database, "SELECT count() FROM seed_later"))
}
