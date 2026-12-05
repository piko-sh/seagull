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
)

func TestCatalogueQualifiedRelationsDoNotBindToLocalTables(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"duckdb", "cockroachdb", "postgres", "timescaledb"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			engine, err := dialects.New(name, dialects.Options{})
			require.NoError(t, err)
			analyser, err := app.NewAnalyser(engine)
			require.NoError(t, err)
			const ddl = "CREATE SCHEMA s; CREATE TABLE s.items (n INTEGER PRIMARY KEY);"
			for _, ref := range []string{`"a" . s . "items"`, `b.s.items`} {
				for _, statement := range []string{"SELECT n FROM " + ref + ";", "WITH nested AS (SELECT n FROM " + ref + ") SELECT n FROM nested;"} {
					files := fstest.MapFS{"m/001_local.up.sql": {Data: []byte(ddl)}, "q/data.sql": {Data: []byte("-- sgl.query(Items, many)\n" + statement)}}
					out, err := analyser.Analyse(t.Context(), app.AnalysisInput{Migrations: files, MigrationDir: "m", QueryDir: "q"})
					require.NoError(t, err)
					if name == "postgres" || name == "timescaledb" {
						require.Empty(t, out.Diagnostics, statement)
						require.Len(t, out.Queries, 1)
						require.Equal(t, sqlmodel.TypeCategoryInteger, out.Queries[0].OutputColumns[0].SQLType.Category)
						continue
					}
					require.Len(t, out.Diagnostics, 1, statement)
					checkUnmodelledRelation(t, out.Diagnostics[0], "data.sql", 2, statement, ref)
				}
			}
		})
	}
}

func TestCatalogueQualifiedMutationsLeaveLocalTablesIntact(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"duckdb", "cockroachdb"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			engine, err := dialects.New(name, dialects.Options{})
			require.NoError(t, err)
			analyser, err := app.NewAnalyser(engine)
			require.NoError(t, err)
			const ddl = "CREATE SCHEMA s; CREATE TABLE s.items (n INTEGER PRIMARY KEY);"
			const ref = `"b"."s"."items"`
			for _, operation := range []string{
				"DROP TABLE " + ref + ";",
				"CREATE TABLE " + ref + " (other TEXT);",
				"ALTER TABLE " + ref + " ADD COLUMN other TEXT;",
				"COMMENT ON COLUMN " + ref + ".n IS 'other catalogue';",
			} {
				files := fstest.MapFS{"m/001_local.up.sql": {Data: []byte(ddl)}, "m/002_other.up.sql": {Data: []byte("\n" + operation)}}
				catalogue, diagnostics, err := analyser.Catalogue(t.Context(), app.AnalysisInput{Migrations: files, MigrationDir: "m"})
				require.NoError(t, err)
				require.Len(t, diagnostics, 1, operation)
				checkUnmodelledRelation(t, diagnostics[0], "002_other.up.sql", 2, operation, ref)
				table := catalogue.LookupTable("s", "items")
				require.NotNil(t, table, operation)
				require.Len(t, table.Columns, 1, operation)
				require.Equal(t, "n", table.Columns[0].Name)
				require.Empty(t, table.Columns[0].Comment)
			}
		})
	}
}

func checkUnmodelledRelation(t *testing.T, problem diag.SourceError, file string, line int, sql, spelling string) {
	t.Helper()
	require.Equal(t, diag.CodeUnknownTable, problem.Code)
	require.Equal(t, &diag.Subject{Kind: diag.SubjectRelation, Reason: diag.ReasonUnmodelled, Name: spelling}, problem.Subject)
	require.Equal(t, file, problem.Filename)
	require.Equal(t, line, problem.Line)
	require.Equal(t, line, problem.EndLine)
	start := strings.Index(sql, spelling) + 1
	require.Positive(t, start)
	require.Equal(t, start, problem.Column)
	require.Equal(t, start+len(spelling), problem.EndColumn)
}

func TestTwoPartGrammarsRefuseAThirdRelationPart(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"mysql", "mariadb", "sqlite", "clickhouse"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			engine, err := dialects.New(name, dialects.Options{})
			require.NoError(t, err)
			analyser, err := app.NewAnalyser(engine)
			require.NoError(t, err)
			ddl := "CREATE TABLE items (n INTEGER NOT NULL);"
			if name == "clickhouse" {
				ddl = "CREATE TABLE items (n Int32) ENGINE=Memory;"
			}
			const statement = "SELECT n FROM absent.s.items;"
			files := fstest.MapFS{"m/001_items.up.sql": {Data: []byte(ddl)}, "q/data.sql": {Data: []byte("-- sgl.query(Items, many)\n" + statement)}}
			product, err := analyser.Analyse(t.Context(), app.AnalysisInput{Migrations: files, MigrationDir: "m", QueryDir: "q"})
			require.NoError(t, err)
			require.Len(t, product.Diagnostics, 1)
			problem := product.Diagnostics[0]
			require.Equal(t, diag.CodeParseError, problem.Code)
			require.Nil(t, problem.Subject)
			require.Equal(t, "data.sql", problem.Filename)
			require.Equal(t, 2, problem.Line)
			require.Equal(t, strings.LastIndex(statement, ".")+1, problem.Column)
		})
	}
}

func TestDuckDBAQuotedSchemaCanContainADot(t *testing.T) {
	t.Parallel()
	engine, err := dialects.New("duckdb", dialects.Options{})
	require.NoError(t, err)
	analyser, err := app.NewAnalyser(engine)
	require.NoError(t, err)
	files := fstest.MapFS{"m/001_items.up.sql": {Data: []byte(`CREATE SCHEMA "a.s"; CREATE TABLE "a.s".items (n INTEGER NOT NULL);`)}, "q/data.sql": {Data: []byte("-- sgl.query(Items, many)\n" + `SELECT n FROM "a.s".items;`)}}
	product, err := analyser.Analyse(t.Context(), app.AnalysisInput{Migrations: files, MigrationDir: "m", QueryDir: "q"})
	require.NoError(t, err)
	require.Empty(t, product.Diagnostics)
	require.Equal(t, "a.s", product.Queries[0].OutputColumns[0].Origin.Table.Schema)
}

func TestDuckDBAThreePartColumnReadsAStructField(t *testing.T) {
	t.Parallel()
	engine, err := dialects.New("duckdb", dialects.Options{})
	require.NoError(t, err)
	analyser, err := app.NewAnalyser(engine)
	require.NoError(t, err)
	files := fstest.MapFS{
		"m/001_items.up.sql": {Data: []byte("CREATE TABLE items (payload STRUCT(n INTEGER) NOT NULL);")},
		"q/data.sql":         {Data: []byte("-- sgl.query(Items, many)\nSELECT t.payload.n AS value FROM items AS t;")},
	}
	product, err := analyser.Analyse(t.Context(), app.AnalysisInput{Migrations: files, MigrationDir: "m", QueryDir: "q"})
	require.NoError(t, err)
	require.Empty(t, product.Diagnostics)
	require.Len(t, product.Queries, 1)
	require.Len(t, product.Queries[0].OutputColumns, 1)
	col := product.Queries[0].OutputColumns[0]
	require.Equal(t, "value", col.Name)
	require.Equal(t, sqlmodel.TypeCategoryInteger, col.SQLType.Category)
}
