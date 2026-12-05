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

package mysql84_test

import (
	"testing"

	_ "github.com/go-sql-driver/mysql"

	"seagull.sh/seagull/sdk/migrate"
	"seagull.sh/seagull/sdk/migrate/migrate_backend_mysql"
	"seagull.sh/seagull/tests/integration/internal/harness"
)

func TestMySQLMigratorAndSeederLifecycle(t *testing.T) {
	database := openMigrationDatabase(t)
	files := harness.MigrationFiles(
		"CREATE TABLE "+harness.MigrationTable+" (id INT PRIMARY KEY, label VARCHAR(64) NOT NULL);\n",
		"ALTER TABLE "+harness.MigrationTable+" ADD COLUMN colour VARCHAR(32);\n",
		"ALTER TABLE "+harness.MigrationTable+" DROP COLUMN colour;\n",
		"DELETE FROM "+harness.MigrationTable+";",
	)
	harness.MigratorLifecycle(t, database, migrate_backend_mysql.New(), files, harness.SettleImmediately)
}

func TestMySQLMigrationsThatUseAnotherDatabase(t *testing.T) {
	for name, backend := range map[string]migrate.Backend{
		"advisory lock": migrate_backend_mysql.New(),
		"no lock":       migrate_backend_mysql.New(migrate.WithLock(migrate.LockNone)),
	} {
		t.Run(name, func(t *testing.T) {
			database := openMigrationDatabase(t)
			harness.DatabaseSwitchLifecycle(t, database, backend)
		})
	}
}

func TestMySQLConcurrentFirstBoot(t *testing.T) {
	database := openMigrationDatabase(t)
	harness.ConcurrentFirstBoot(t, database, migrate_backend_mysql.New(), harness.MigrationFiles(
		"CREATE TABLE "+harness.MigrationTable+" (id INT PRIMARY KEY, label VARCHAR(64) NOT NULL);\n",
		"ALTER TABLE "+harness.MigrationTable+" ADD COLUMN colour VARCHAR(32);\n",
		"ALTER TABLE "+harness.MigrationTable+" DROP COLUMN colour;\n",
		"DELETE FROM "+harness.MigrationTable+";",
	))
}
