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

package databasesql_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/clickhouse"
	"seagull.sh/seagull/internal/dialect/duckdb"
	"seagull.sh/seagull/internal/dialect/mysql"
	"seagull.sh/seagull/internal/dialect/postgres"
	"seagull.sh/seagull/internal/dialect/sqlite"
)

func TestGeneratedManySizesRowsFromTheParsedCountParameter(t *testing.T) {
	const sqliteSchema = "CREATE TABLE items (id INTEGER NOT NULL);"
	for _, tc := range []struct {
		name                string
		engine              dialect.DialectPort
		schema, query, want string
	}{
		{"postgres named count and offset", postgres.New(), sqliteSchema,
			"-- :count as sgl.param(page_size)\nSELECT id FROM items LIMIT :count OFFSET :skip", "params.PageSize"},
		{"postgres fetch after offset", postgres.New(), sqliteSchema,
			"-- $2 as sgl.param(page_size)\nSELECT id FROM items OFFSET $1 ROWS FETCH NEXT $2 ROWS ONLY", "params.PageSize"},
		{"sqlite reversed positions", sqlite.New(), sqliteSchema,
			"-- ?1 as sgl.param(page_size)\nSELECT id FROM items LIMIT ?2, ?1", "params.PageSize"},
		{"mysql anonymous count second", mysql.New(), sqliteSchema,
			"-- ?2 as sgl.param(page_size)\nSELECT id FROM items LIMIT ?, ?", "params.PageSize"},
		{"duckdb numbered", duckdb.New(), sqliteSchema,
			"-- $1 as sgl.param(page_size)\nSELECT id FROM items LIMIT $1", "pageSize"},
		{"clickhouse braced", clickhouse.New(), "CREATE TABLE items (id UInt64) ENGINE=MergeTree ORDER BY id;",
			"-- {n:UInt64} as sgl.param(page_size)\nSELECT id FROM items LIMIT {n:UInt64}", "pageSize"},
		{"postgres expression", postgres.New(), sqliteSchema, "SELECT id FROM items LIMIT ($1 + 1)", ""},
		{"postgres with ties", postgres.New(), sqliteSchema, "SELECT id FROM items ORDER BY id FETCH FIRST $1 ROWS WITH TIES", ""},
		{"postgres offset alone", postgres.New(), sqliteSchema, "SELECT id FROM items OFFSET $1", ""},
		{"sqlite subquery count", sqlite.New(), sqliteSchema, "SELECT id FROM items WHERE id IN (SELECT id FROM items LIMIT ?1)", ""},
		{"clickhouse per-group count", clickhouse.New(), "CREATE TABLE items (id UInt64) ENGINE=MergeTree ORDER BY id;",
			"SELECT id FROM items LIMIT {n:UInt64} BY id", ""},
		{"clickhouse per-arm count", clickhouse.New(), "CREATE TABLE items (id UInt64) ENGINE=MergeTree ORDER BY id;",
			"SELECT id FROM items UNION ALL SELECT id FROM items LIMIT {n:UInt64}", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files, diagnostics := generateDatabaseSQLFiles(t, tc.engine, tc.schema, "-- sgl.query(Page, many)\n"+tc.query+";\n")
			require.Empty(t, diagnostics)
			query := files["queries.sql.go"]
			if tc.want == "" {
				require.NotContains(t, query, "min(")
				return
			}
			require.Contains(t, query, "if "+tc.want+" > 0 {")
			require.Contains(t, query, "results = make([]PageRow, 0, min("+tc.want+", 256))")
		})
	}
}
