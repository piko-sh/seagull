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

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull"
	"seagull.sh/seagull/sdk/dialect"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_cockroachdb"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_timescaledb"
)

func TestGroupedProjectionUsesTheNativeArray(t *testing.T) {
	t.Parallel()
	postgres := featureTargets[0]
	timescale, cockroach := postgres, postgres
	timescale.name, timescale.engine = "TimescaleDB", func() dialect.Dialect { return dialect_engine_timescaledb.New() }
	cockroach.name, cockroach.engine = "CockroachDB", func() dialect.Dialect { return dialect_engine_cockroachdb.New() }
	for _, target := range []featureTarget{postgres, timescale, cockroach, featureTargets[1]} {
		t.Run(target.name, func(t *testing.T) {
			target.migration = "CREATE TABLE items(tags timestamptz[] NOT NULL);"
			const query = "-- sgl.query(Groups, many)\nSELECT tags AS g, count(*) AS n FROM items GROUP BY g ORDER BY g DESC LIMIT 2;"
			files := generateFeatureProject(t, target, query, seagull.DefaultPreset())
			source := files["posts.sql.go"]
			if target.name == featureTargets[1].name {
				require.NotContains(t, source, "result_rows")
				require.Contains(t, source, "GROUP BY g ORDER BY g DESC LIMIT 2;")
				return
			}
			require.Contains(t, source, `to_json("result_rows"."g") AS "g"`)
			require.Contains(t, source, `GROUP BY g ORDER BY g DESC LIMIT 2) AS result_rows("g", "n") ORDER BY result_rows."g" DESC`)
		})
	}
}

func TestGroupedProjectionSortOperands(t *testing.T) {
	t.Parallel()
	target := featureTargets[0]
	target.migration = "CREATE TABLE items(id bigint, tags timestamptz[] NOT NULL);"
	for _, test := range []struct {
		name string
		sql  string
		want []string
	}{
		{name: "no order", sql: "SELECT tags AS g FROM items GROUP BY g;", want: []string{`GROUP BY g) AS result_rows("g");`}},
		{name: "parenthesized position ahead of a projected literal", sql: "SELECT tags AS g, 1 AS n FROM items GROUP BY g ORDER BY ((1));", want: []string{`ORDER BY result_rows."g";`}},
		{name: "qualified and positional keys", sql: "SELECT tags AS g, count(*) AS n FROM items GROUP BY g ORDER BY 2 DESC NULLS FIRST, items.tags;", want: []string{`ORDER BY result_rows."n" DESC NULLS FIRST, result_rows."g";`}},
		{name: "distinct on", sql: "SELECT DISTINCT ON (g) tags AS g, count(*) AS n FROM items GROUP BY g ORDER BY g, n DESC;", want: []string{`SELECT DISTINCT ON (g) tags AS g`, `ORDER BY result_rows."g", result_rows."n" DESC;`}},
		{name: "top-level CTE", sql: "WITH eligible AS (SELECT tags FROM items WHERE id > $1) SELECT tags AS g FROM eligible GROUP BY g;", want: []string{`WITH eligible AS (SELECT tags FROM items WHERE id > $1) SELECT to_json`}},
		{name: "a volatile expression retains its single evaluation", sql: "SELECT tags AS g, random() AS r FROM items GROUP BY g ORDER BY ((RANDOM( ))) DESC;", want: []string{`random() AS r FROM items`, `ORDER BY result_rows."r" DESC;`}},
		{name: "data modifying CTE", sql: "WITH changed AS (UPDATE items SET id = 1 RETURNING tags) SELECT tags AS g FROM changed GROUP BY g;", want: []string{`WITH changed AS (UPDATE items SET id = 1 RETURNING tags) SELECT to_json`}},
		{name: "computed key", sql: "SELECT tags AS g FROM items GROUP BY g ORDER BY min(id + $1::bigint) DESC;", want: []string{`tags AS g, min(id + $1::bigint) FROM`, `GROUP BY g ORDER BY 2 DESC`, `ORDER BY result_rows."__seagull_order_1" DESC;`}},
		{name: "directive selects native order before limit", sql: "-- sgl.sortable(order_by, columns: [g])\nSELECT DISTINCT tags AS g FROM items GROUP BY g ORDER BY g LIMIT 1;", want: []string{`GROUP BY g ) AS result_rows("g") LIMIT 1;`, ") AS result_rows(\"g\")`, ` LIMIT 1;`",
			"query = beforeOrder + ` ORDER BY result_rows.\"g\" DESC` + afterOrder"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := generateFeatureProject(t, target, "-- sgl.query(Groups, many)\n"+test.sql, seagull.DefaultPreset())["posts.sql.go"]
			for _, fragment := range test.want {
				require.Contains(t, source, fragment)
			}
		})
	}
}

func TestGroupedProjectionRefusals(t *testing.T) {
	t.Parallel()
	target := featureTargets[0]
	target.migration = "CREATE TABLE items(id bigint, tags timestamptz[] NOT NULL);"
	generator, err := seagull.New(target.engine(), seagull.WithEmitter(target.emitter()))
	require.NoError(t, err)
	for _, query := range []string{
		"SELECT DISTINCT tags AS g FROM items;",
		"SELECT tags AS g, random() AS r FROM items GROUP BY g ORDER BY pg_catalog.random();",
		"SELECT tags AS g FROM items ORDER BY g;",
		"SELECT tags AS g FROM items ORDER BY 1;",
		"SELECT tags AS g FROM items UNION SELECT tags FROM items;",
		"SELECT tags AS g, count(*) AS n, count(*) AS n FROM items GROUP BY g;",
		"SELECT DISTINCT tags AS g FROM items GROUP BY g ORDER BY min(id);",
		"-- sgl.sortable(order_by, columns: [g])\nSELECT DISTINCT ON (g) tags AS g FROM items GROUP BY g ORDER BY g;",
	} {
		t.Run(query, func(t *testing.T) {
			result, err := generator.Generate(t.Context(), featureProjectInput(target, "-- sgl.query(Groups, many)\n"+query))
			require.NoError(t, err)
			require.ErrorContains(t, result.Err(), "Q059")
		})
	}
}
