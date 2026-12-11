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
	"go/parser"
	"go/token"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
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
	"seagull.sh/seagull/sdk/emit"
	"seagull.sh/seagull/sdk/emit/emit_driver_clickhouse"
	"seagull.sh/seagull/sdk/emit/emit_driver_databasesql"
	"seagull.sh/seagull/sdk/emit/emit_driver_pgx"
)

const (
	optionalSliceStandardSchema = `CREATE TABLE jobs (
	id BIGINT PRIMARY KEY,
	status TEXT NOT NULL,
	queue TEXT NOT NULL
);`

	optionalSliceMySQLSchema = `CREATE TABLE jobs (
	id BIGINT PRIMARY KEY,
	status VARCHAR(64) NOT NULL,
	queue VARCHAR(64) NOT NULL
);`

	optionalSliceClickHouseSchema = `CREATE TABLE jobs (
	id Int64,
	status String,
	queue String
) ENGINE = MergeTree ORDER BY id;`

	optionalSliceNamedQueries = `-- sgl.query(name: ListJobsByOptionalStatuses, command: many)
-- :statuses as sgl.param(kind: slice)
SELECT id, status FROM jobs
WHERE :statuses IS NULL OR status IN (:statuses)
ORDER BY id;

-- sgl.query(name: ListJobsWhenStatusesPresent, command: many)
-- :statuses as sgl.param(kind: slice)
SELECT id, status FROM jobs
WHERE :statuses IS NOT NULL AND status IN (:statuses)
ORDER BY id;

-- sgl.query(name: ListJobsByOptionalStatusesReversed, command: many)
-- :statuses as sgl.param(kind: slice)
SELECT id, status FROM jobs
WHERE status IN (:statuses) OR :statuses IS NULL
ORDER BY id;

-- sgl.query(name: ListJobsByOptionalStatusesSortable, command: many)
-- :statuses as sgl.param(kind: slice)
-- sgl.sortable(order_by, columns: [id, status])
SELECT id, status FROM jobs
WHERE :statuses IS NULL OR status IN (:statuses);

-- sgl.query(name: ListJobsExcludingOptionalStatuses, command: many)
-- :statuses as sgl.param(kind: slice)
SELECT id, status FROM jobs
WHERE queue = :queue AND (:statuses IS NULL OR status NOT IN (:statuses))
ORDER BY id;
`

	optionalSliceClickHouseQueries = `-- sgl.query(name: ListJobsByOptionalStatuses, command: many)
-- {statuses:String} as sgl.param(statuses, kind: slice)
SELECT id, status FROM jobs
WHERE {statuses:String} IS NULL OR status IN ({statuses:String})
ORDER BY id;

-- sgl.query(name: ListJobsWhenStatusesPresent, command: many)
-- {statuses:String} as sgl.param(statuses, kind: slice)
SELECT id, status FROM jobs
WHERE {statuses:String} IS NOT NULL AND status IN ({statuses:String})
ORDER BY id;

-- sgl.query(name: ListJobsByOptionalStatusesReversed, command: many)
-- {statuses:String} as sgl.param(statuses, kind: slice)
SELECT id, status FROM jobs
WHERE status IN ({statuses:String}) OR {statuses:String} IS NULL
ORDER BY id;
`
)

func TestOptionalSlicePredicatesGenerateCleanlyAcrossAllEngines(t *testing.T) {
	t.Parallel()

	targets := []struct {
		engine  func() dialect.Dialect
		emitter func() emit.EmitterPort
		name    string
		schema  string
		queries string
	}{
		{
			name:    "PostgreSQL pgx",
			engine:  func() dialect.Dialect { return dialect_engine_postgres.New() },
			emitter: func() emit.EmitterPort { return emit_driver_pgx.New() },
			schema:  optionalSliceStandardSchema,
			queries: optionalSliceNamedQueries,
		},
		{
			name:    "PostgreSQL database/sql",
			engine:  func() dialect.Dialect { return dialect_engine_postgres.New() },
			emitter: func() emit.EmitterPort { return emit_driver_databasesql.New() },
			schema:  optionalSliceStandardSchema,
			queries: optionalSliceNamedQueries,
		},
		{
			name:    "CockroachDB pgx",
			engine:  func() dialect.Dialect { return dialect_engine_cockroachdb.New() },
			emitter: func() emit.EmitterPort { return emit_driver_pgx.New() },
			schema:  optionalSliceStandardSchema,
			queries: optionalSliceNamedQueries,
		},
		{
			name:    "TimescaleDB pgx",
			engine:  func() dialect.Dialect { return dialect_engine_timescaledb.New() },
			emitter: func() emit.EmitterPort { return emit_driver_pgx.New() },
			schema:  optionalSliceStandardSchema,
			queries: optionalSliceNamedQueries,
		},
		{
			name:    "SQLite database/sql",
			engine:  func() dialect.Dialect { return dialect_engine_sqlite.New() },
			emitter: func() emit.EmitterPort { return emit_driver_databasesql.New() },
			schema:  optionalSliceStandardSchema,
			queries: optionalSliceNamedQueries,
		},
		{
			name:    "MySQL database/sql",
			engine:  func() dialect.Dialect { return dialect_engine_mysql.New() },
			emitter: func() emit.EmitterPort { return emit_driver_databasesql.New() },
			schema:  optionalSliceMySQLSchema,
			queries: optionalSliceNamedQueries,
		},
		{
			name:    "MariaDB database/sql",
			engine:  func() dialect.Dialect { return dialect_engine_mariadb.New() },
			emitter: func() emit.EmitterPort { return emit_driver_databasesql.New() },
			schema:  optionalSliceMySQLSchema,
			queries: optionalSliceNamedQueries,
		},
		{
			name:    "DuckDB database/sql",
			engine:  func() dialect.Dialect { return dialect_engine_duckdb.New() },
			emitter: func() emit.EmitterPort { return emit_driver_databasesql.New() },
			schema:  optionalSliceStandardSchema,
			queries: optionalSliceNamedQueries,
		},
		{
			name:    "ClickHouse native",
			engine:  func() dialect.Dialect { return dialect_engine_clickhouse.New() },
			emitter: func() emit.EmitterPort { return emit_driver_clickhouse.New() },
			schema:  optionalSliceClickHouseSchema,
			queries: optionalSliceClickHouseQueries,
		},
		{
			name:    "ClickHouse database/sql",
			engine:  func() dialect.Dialect { return dialect_engine_clickhouse.New() },
			emitter: func() emit.EmitterPort { return emit_driver_databasesql.New() },
			schema:  optionalSliceClickHouseSchema,
			queries: optionalSliceClickHouseQueries,
		},
	}

	for _, target := range targets {
		t.Run(target.name, func(t *testing.T) {
			t.Parallel()

			generator, err := seagull.New(target.engine(), seagull.WithEmitter(target.emitter()))
			require.NoError(t, err)

			result, err := generator.Generate(t.Context(), seagull.Input{
				AnalysisInput: seagull.AnalysisInput{
					Migrations: fstest.MapFS{"0001_init.up.sql": &fstest.MapFile{Data: []byte(target.schema)}},
					Queries:    fstest.MapFS{"jobs.sql": &fstest.MapFile{Data: []byte(target.queries)}},
				},
				Package: "store",
			})
			require.NoError(t, err)
			require.Empty(t, result.Diagnostics, "unexpected diagnostics: %v", result.Diagnostics)

			files := make(map[string]string, len(result.Files))
			fileSet := token.NewFileSet()
			for _, file := range result.Files {
				files[file.Name] = string(file.Content)
				_, parseErr := parser.ParseFile(fileSet, file.Name, file.Content, parser.AllErrors)
				require.NoError(t, parseErr, "generated file %s did not parse", file.Name)
			}

			querySource := files["jobs.sql.go"]
			if strings.Contains(querySource, "sglNullVariant") {
				assert.Contains(t, querySource, "if params.Statuses == nil {\n\t\tsglNullVariant |= 1\n\t}",
					"a query that expands no list chooses a written-out text by whether the slice is nil")
				return
			}
			assert.Contains(t, querySource, "sglListNull(")
			assert.Contains(t, querySource, "params.Statuses == nil)")
			assert.Contains(t, files, "slice_helpers.go")
			assert.Contains(t, files, "bind_limits.go")
		})
	}
}
