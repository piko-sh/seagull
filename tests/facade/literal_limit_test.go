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

package facade_test

import (
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull"
	"seagull.sh/seagull/sdk/dialect"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_clickhouse"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_cockroachdb"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_duckdb"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_mariadb"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_mysql"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_postgres"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_sqlite"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_timescaledb"
)

func TestLiteralRowLimitBelongsToTheResult(t *testing.T) {
	t.Parallel()
	for name, engine := range map[string]dialect.Dialect{
		"postgres":    dialect_engine_postgres.New(),
		"timescaledb": dialect_engine_timescaledb.New(),
		"cockroachdb": dialect_engine_cockroachdb.New(),
		"sqlite":      dialect_engine_sqlite.New(),
		"mysql":       dialect_engine_mysql.New(),
		"mariadb":     dialect_engine_mariadb.New(),
		"duckdb":      dialect_engine_duckdb.New(),
		"clickhouse":  dialect_engine_clickhouse.New(),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			analyser, err := seagull.NewAnalyser(engine)
			require.NoError(t, err)
			check := func(sql string, want *uint64) {
				t.Helper()
				source := fstest.MapFS{"migrations/0001_empty.up.sql": {Data: nil}, "queries/limit.sql": {Data: []byte("-- sgl.query(Rows, many)\n" + sql)}}
				report, err := analyser.Analyse(t.Context(), seagull.AnalysisInput{Migrations: source, MigrationDir: "migrations", QueryDir: "queries"})
				require.NoError(t, err)
				require.Len(t, report.Queries, 1, "%s: %v", sql, report.Diagnostics)
				require.Equal(t, want, report.Queries[0].RowShape.LiteralLimit, sql)
			}
			check("SELECT 1 AS n LIMIT 10", new(uint64(10)))
			check("SELECT 1 AS n LIMIT 0", new(uint64(0)))
			check("SELECT 1 AS n LIMIT 10 OFFSET 2", new(uint64(10)))
			check("SELECT n FROM (SELECT 1 AS n LIMIT 2) s", nil)
			switch name {
			case "clickhouse":
				check("SELECT 1 AS n LIMIT 3 BY n", nil)
				check("SELECT 1 AS n LIMIT 3 BY n LIMIT 9", new(uint64(9)))
				check("SELECT 1 AS n LIMIT 2 UNION ALL SELECT 3 AS n", nil)
				check("SELECT 1 AS n LIMIT {n:UInt64}", nil)
			case "postgres", "timescaledb", "cockroachdb":
				check("SELECT 1 AS n LIMIT $1", nil)
				check("SELECT 1 AS n OFFSET 1 ROWS FETCH FIRST 7 ROWS ONLY", new(uint64(7)))
				check("SELECT 1 AS n LIMIT ALL", nil)
				check("SELECT 1 AS n UNION ALL SELECT 2 AS n LIMIT 5", new(uint64(5)))
			case "mysql", "mariadb", "sqlite":
				check("SELECT 1 AS n LIMIT 3, 7", new(uint64(7)))
				check("SELECT 1 AS n LIMIT ?", nil)
			case "duckdb":
				check("SELECT 1 AS n LIMIT ?", nil)
			}
		})
	}
}
