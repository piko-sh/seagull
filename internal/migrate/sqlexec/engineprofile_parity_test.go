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

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/migrate/sqlexec/backendspec"
	"seagull.sh/seagull/internal/migrate/sqlexec/providers/clickhouse"
	"seagull.sh/seagull/internal/migrate/sqlexec/providers/cockroachdb"
	"seagull.sh/seagull/internal/migrate/sqlexec/providers/duckdb"
	"seagull.sh/seagull/internal/migrate/sqlexec/providers/mysql"
	"seagull.sh/seagull/internal/migrate/sqlexec/providers/postgres"
	"seagull.sh/seagull/internal/migrate/sqlexec/providers/sqlite"
	"seagull.sh/seagull/internal/migrate/sqlexec/providers/timescaledb"
	"seagull.sh/seagull/internal/testkit/engineprofile"
)

func TestEngineProfilesAgreeWithTheBuiltInBackends(t *testing.T) {
	t.Parallel()

	providers := map[string]func() backendspec.BackendSpec{
		engineprofile.ClickHouse: clickhouse.Spec, engineprofile.CockroachDB: cockroachdb.Spec,
		engineprofile.DuckDB: duckdb.Spec, engineprofile.MariaDB: mysql.Spec, engineprofile.MySQL: mysql.Spec,
		engineprofile.Postgres: postgres.Spec, engineprofile.SQLite: sqlite.Spec, engineprofile.TimescaleDB: timescaledb.Spec,
	}
	for _, profile := range engineprofile.All() {
		t.Run(profile.Name, func(t *testing.T) {
			t.Parallel()

			provider, ok := providers[profile.Name]
			require.True(t, ok, "no built-in backend is listed for %s", profile.Name)
			spec := provider()
			backend, err := engineFromSpec(&spec)
			require.NoError(t, err)
			_, appendOnly := backend.progress.(appendOnlyStore)
			assert.Equal(t, string(profile.Migrations.DefaultLock), backend.defaultLock.String(), "DefaultLock")
			assert.Equal(t, profile.Migrations.TransactionalDDL, backend.transactionalDDL, "TransactionalDDL")
			assert.Equal(t, profile.Migrations.TransactionalSeeds, backend.transactionalSeeds, "TransactionalSeeds")
			assert.Equal(t, profile.Migrations.AppendOnlyHistory, appendOnly, "AppendOnlyHistory")
			assert.Equal(t, profile.Migrations.MultiStatementSeeds, backend.multiStatementSeeds, "MultiStatementSeeds")
		})
	}
}
