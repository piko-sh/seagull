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
	"seagull.sh/seagull/sdk/dialect/dialect_engine_cockroachdb"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_duckdb"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_mariadb"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_mysql"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_postgres"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_sqlite"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_timescaledb"
)

func TestPreparedArithmeticSeparatesInputAndResultDomains(t *testing.T) {
	t.Parallel()
	mysql := dialect_engine_mysql.New()
	postgres := dialect_engine_postgres.New()
	for _, test := range []struct {
		name       string
		engine     dialect.Dialect
		expression string
		input      string
		output     string
		diagnostic string
	}{
		{name: "left integer in MySQL", engine: mysql, expression: "size + ?", input: "bigint", output: "bigint"},
		{name: "right integer in MySQL", engine: mysql, expression: "? + size", input: "bigint", output: "bigint"},
		{name: "decimal product", engine: mysql, expression: "amount * ?", input: "decimal", output: "decimal"},
		{name: "string in numeric context", engine: mysql, expression: "label + ?", input: "varchar", output: "double"},
		{name: "unsigned cast", engine: mysql, expression: "CAST(? AS UNSIGNED)", input: "bigint", output: "bigint unsigned"},
		{name: "time conversion", engine: mysql, expression: "CAST(? AS TIME)", input: "datetime", output: "time"},
		{name: "typed inner cast", engine: mysql, expression: "CAST(CAST(? AS DATE) AS UNSIGNED)", input: "date", output: "bigint unsigned"},
		{name: "NULL peer", engine: mysql, expression: "? + NULL", input: "varbinary", output: "double"},
		{name: "MariaDB nested date cast", engine: dialect_engine_mariadb.New(), expression: "CAST(CAST(? AS DATE) AS UNSIGNED)", input: "date", output: "bigint unsigned"},
		{name: "unresolved column", engine: mysql, expression: "? + missing", diagnostic: "Q001"},
		{name: "left integer in PostgreSQL", engine: postgres, expression: "size + $1", input: "int4", output: "int4"},
		{name: "right integer in PostgreSQL", engine: postgres, expression: "$1 + size", input: "int4", output: "int4"},
		{name: "right decimal in PostgreSQL", engine: postgres, expression: "$1 * CAST(amount AS NUMERIC)", input: "numeric", output: "numeric"},
		{name: "nested PostgreSQL operator", engine: postgres, expression: "(size + $1) * CAST(2 AS DOUBLE PRECISION)", input: "int4", output: "float8"},
		{name: "outer cast of PostgreSQL addition", engine: postgres, expression: "CAST($1 + size AS DECIMAL(12,3))", input: "int4", output: "numeric"},
		{name: "outer PostgreSQL shorthand cast", engine: postgres, expression: "($1 + size)::NUMERIC", input: "int4", output: "numeric"},
		{name: "outer cast of a PostgreSQL function", engine: postgres, expression: "CAST(MOD($1,size) AS DECIMAL(12,3))", input: "int4", output: "numeric"},
		{name: "TimescaleDB integer", engine: dialect_engine_timescaledb.New(), expression: "$1 / size", input: "int4", output: "int4"},
		{name: "PostgreSQL bigint shift count", engine: postgres, expression: "CAST(size AS BIGINT) << $1", input: "int4", output: "int8"},
		{name: "CockroachDB shift count", engine: dialect_engine_cockroachdb.New(), expression: "size << $1", input: "int8", output: "int8"},
		{name: "CockroachDB decimal rounding scale", engine: dialect_engine_cockroachdb.New(), expression: "ROUND(amount,$1)", input: "int8", output: "numeric"},
		{name: "CockroachDB integer division", engine: dialect_engine_cockroachdb.New(), expression: "$1 / size", input: "int8", output: "numeric"},
	} {
		t.Run(test.name, func(t *testing.T) {
			analyser, err := seagull.NewAnalyser(test.engine)
			require.NoError(t, err)
			files := fstest.MapFS{
				"m/001_data.up.sql": {Data: []byte("CREATE TABLE entries (size INTEGER, amount DECIMAL(12,3), label VARCHAR(23));")},
				"q/read.sql":        {Data: []byte("-- sgl.query(name: Read, command: one)\nSELECT " + test.expression + " AS value FROM entries;")},
			}
			report, err := analyser.Analyse(t.Context(), seagull.AnalysisInput{Migrations: files, MigrationDir: "m", QueryDir: "q"})
			require.NoError(t, err)
			if test.diagnostic != "" {
				require.Len(t, report.Diagnostics, 1)
				require.Equal(t, test.diagnostic, report.Diagnostics[0].Code)
			} else {
				require.NoError(t, report.Err())
			}
			require.Len(t, report.Queries, 1)
			q := report.Queries[0]
			require.Len(t, q.Parameters, 1)
			require.Len(t, q.OutputColumns, 1)
			require.Equal(t, test.input, q.Parameters[0].SQLType.EngineName)
			require.Equal(t, test.output, q.OutputColumns[0].SQLType.EngineName)
		})
	}
}

func TestBoundArithmeticResultDomains(t *testing.T) {
	t.Parallel()
	duck, sqlite, maria := dialect_engine_duckdb.New(), dialect_engine_sqlite.New(), dialect_engine_mariadb.New()
	for _, test := range []struct {
		engine     dialect.Dialect
		expression string
		result     string
	}{
		{engine: duck, expression: "CAST(4 AS INTEGER) + ?"},
		{engine: duck, expression: "CAST(4 AS FLOAT) / ?"},
		{engine: duck, expression: "CAST(4 AS DOUBLE) / ?", result: "float8"},
		{engine: duck, expression: "? + CAST(4 AS DOUBLE)", result: "float8"},
		{engine: duck, expression: "CAST(4 AS DOUBLE) * ?"},
		{engine: duck, expression: "? * CAST(4 AS DOUBLE)"},
		{engine: duck, expression: "? / CAST(4 AS DOUBLE)"},
		{engine: duck, expression: "CAST(4 AS DOUBLE) * (? + ?)"},
		{engine: duck, expression: "-(? + CAST(4 AS INTEGER)) * 2"},
		{engine: duck, expression: "CAST(4 + ? AS DOUBLE)", result: "float8"},
		{engine: duck, expression: "(? + CAST(4 AS INTEGER)) * 2"},
		{engine: duck, expression: "INTERVAL 4 DAYS / ?", result: "interval"},
		{engine: duck, expression: "? * INTERVAL 4 DAYS", result: "interval"},
		{engine: duck, expression: "DATE '2024-01-01' + ?"},
		{engine: duck, expression: "? - TIMESTAMP '2024-01-01'", result: "interval"},
		{engine: duck, expression: "INTERVAL 4 DAYS - ?", result: "interval"},
		{engine: duck, expression: "CAST(4 AS INTEGER) << ?"},
		{engine: duck, expression: "? ^ CAST(4 AS INTEGER)", result: "float8"},
		{engine: sqlite, expression: "CAST(4 AS INTEGER) + ?"},
		{engine: sqlite, expression: "-(4 + ?) * 2"},
		{engine: sqlite, expression: "CAST(4 AS REAL) + ?", result: "real"},
		{engine: sqlite, expression: "CAST(4 + ? AS INTEGER)", result: "integer"},
		{engine: maria, expression: "? + INTERVAL 1 DAY", result: "varchar"},
		{engine: maria, expression: "NULL + INTERVAL 1 DAY", result: "varchar"},
		{engine: dialect_engine_mysql.New(), expression: "NULL + INTERVAL 1 DAY", result: "varchar"},
		{engine: maria, expression: "CAST('2024-01-02' AS DATE) + ?"},
		{engine: maria, expression: "CAST('2024-01-02' AS DATE) + (? * 2)"},
		{engine: maria, expression: "'value' + ?", result: "double"},
	} {
		t.Run(test.expression, func(t *testing.T) {
			analyser, err := seagull.NewAnalyser(test.engine)
			require.NoError(t, err)
			files := fstest.MapFS{"m/001_data.up.sql": {Data: []byte("CREATE TABLE entries (id INTEGER);")}, "q/read.sql": {Data: []byte("-- sgl.query(name: Read, command: one)\nSELECT " + test.expression + " AS value;")}}
			report, err := analyser.Analyse(t.Context(), seagull.AnalysisInput{Migrations: files, MigrationDir: "m", QueryDir: "q"})
			require.NoError(t, err)
			require.NoError(t, report.Err())
			require.Len(t, report.Queries, 1)
			require.Len(t, report.Queries[0].OutputColumns, 1)
			if test.result == "" {
				require.Equal(t, dialect.TypeCategoryUnknown, report.Queries[0].OutputColumns[0].SQLType.Category)
			}
			require.Equal(t, test.result, report.Queries[0].OutputColumns[0].SQLType.EngineName)
		})
	}
}
