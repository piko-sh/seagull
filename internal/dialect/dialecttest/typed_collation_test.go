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

package dialecttest_test

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/app"
	"seagull.sh/seagull/internal/diag"
	"seagull.sh/seagull/internal/dialect/dialects"
	"seagull.sh/seagull/internal/sqlmodel"
	"seagull.sh/seagull/internal/testkit/fuzztyped"
)

func TestGeneratedCollationMethods(t *testing.T) {
	t.Parallel()
	for _, engineName := range []string{"postgres", "cockroachdb", "timescaledb", "duckdb", "mysql", "mariadb", "sqlite", "clickhouse"} {
		t.Run(engineName, func(t *testing.T) {
			t.Parallel()
			engine, err := dialects.New(engineName, dialects.Options{})
			require.NoError(t, err)
			analyser, err := app.NewAnalyser(engine)
			require.NoError(t, err)
			var statements []string
			for block := range strings.SplitSeq(fuzztyped.Queries(engineName), "\n\n") {
				if strings.HasPrefix(block, "-- sgl.query(ExprSort") || strings.HasPrefix(block, "-- sgl.query(ExprCollated") {
					statements = append(statements, block)
				}
			}
			postgresFamily := engineName == "postgres" || engineName == "cockroachdb" || engineName == "timescaledb"
			wantQueries := 5
			if postgresFamily {
				wantQueries--
			}
			if engineName == "clickhouse" {
				wantQueries -= 2
			}
			require.Len(t, statements, wantQueries)
			schema := fuzztyped.Schema(engineName)
			files := fstest.MapFS{
				"m/001_expr.up.sql": {Data: []byte(schema[len(schema)-1])},
				"q/data.sql":        {Data: []byte(strings.Join(statements, "\n\n"))},
			}
			input := app.AnalysisInput{Migrations: files, MigrationDir: "m", QueryDir: "q"}
			product, err := analyser.Analyse(t.Context(), input)
			require.NoError(t, err)
			require.Empty(t, product.Diagnostics)
			require.Len(t, product.Queries, wantQueries)
			for _, query := range product.Queries {
				if strings.HasPrefix(query.Name, "ExprCollatedColumn") {
					require.Len(t, query.Parameters, 1)
					parameter := query.Parameters[0]
					require.Equal(t, "s", parameter.Name)
					require.Equal(t, sqlmodel.TypeCategoryText, parameter.SQLType.Category)
					require.NotNil(t, parameter.Origin)
					require.Equal(t, "typed_expr", parameter.Origin.Table.Name)
					require.Equal(t, "s", parameter.Origin.Column)
				}
			}
			if postgresFamily {
				const refused = `SELECT s AS sort_label FROM typed_expr ORDER BY sort_label COLLATE "C";`
				files["q/data.sql"] = &fstest.MapFile{Data: []byte("-- sgl.query(SortAlias, many)\n" + refused)}
				product, err = analyser.Analyse(t.Context(), input)
				require.NoError(t, err)
				require.Len(t, product.Diagnostics, 1)
				problem := product.Diagnostics[0]
				require.Equal(t, diag.CodeUnknownColumn, problem.Code)
				require.Equal(t, "data.sql", problem.Filename)
				require.Equal(t, 2, problem.Line)
				require.Equal(t, strings.LastIndex(refused, "sort_label")+1, problem.Column)
			}
		})
	}
}
