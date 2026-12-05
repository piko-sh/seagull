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

func TestACollationCannotNameAComparedParameter(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, collation, placeholder, otherColumn string }{
		{"postgres", `"C"`, "$1", `"C"`},
		{"timescaledb", `"C"`, "$1", `"C"`},
		{"cockroachdb", `"C"`, "$1", `"C"`},
		{"mysql", "utf8mb4_bin", "?", "utf8mb4_bin"},
		{"mariadb", "utf8mb4_bin", "?", "utf8mb4_bin"},
		{"sqlite", "NOCASE", "?", "nocase"},
		{"duckdb", "NOCASE", "?", `"nocase"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			engine, err := dialects.New(tc.name, dialects.Options{})
			require.NoError(t, err)
			analyser, err := app.NewAnalyser(engine)
			require.NoError(t, err)
			collation := "w.customer COLLATE " + tc.collation
			for _, predicate := range []string{collation + " = " + tc.placeholder, tc.placeholder + " = " + collation} {
				files := fstest.MapFS{"m/001_clients.up.sql": {Data: []byte("CREATE TABLE clients (customer TEXT NOT NULL, " + tc.otherColumn + " INTEGER NOT NULL);")}, "q/data.sql": {Data: []byte("-- sgl.query(Clients, many)\nSELECT customer FROM clients w WHERE " + predicate + ";")}}
				product, err := analyser.Analyse(t.Context(), app.AnalysisInput{Migrations: files, MigrationDir: "m", QueryDir: "q"})
				require.NoError(t, err)
				require.Empty(t, product.Diagnostics, predicate)
				require.Len(t, product.Queries, 1)
				require.Len(t, product.Queries[0].Parameters, 1)
				param := product.Queries[0].Parameters[0]
				require.Equal(t, "customer", param.Name, predicate)
				require.Equal(t, sqlmodel.TypeCategoryText, param.SQLType.Category, predicate)
				require.True(t, strings.EqualFold("customer", param.Origin.Column), "%s: %+v", predicate, param.Origin)
			}
		})
	}
}

func TestClickHouseRejectsCollatedComparisonOperands(t *testing.T) {
	t.Parallel()
	engine, err := dialects.New("clickhouse", dialects.Options{})
	require.NoError(t, err)
	analyser, err := app.NewAnalyser(engine)
	require.NoError(t, err)
	for _, predicate := range []string{"customer COLLATE 'en' = {needle:String}", "{needle:String} = customer COLLATE 'en'"} {
		files := fstest.MapFS{"m/001_clients.up.sql": {Data: []byte("CREATE TABLE clients (customer String) ENGINE=Memory;")}, "q/data.sql": {Data: []byte("-- sgl.query(Clients, many)\nSELECT customer FROM clients WHERE " + predicate + ";")}}
		out, err := analyser.Analyse(t.Context(), app.AnalysisInput{Migrations: files, MigrationDir: "m", QueryDir: "q"})
		require.NoError(t, err)
		require.Len(t, out.Diagnostics, 1)
		d := out.Diagnostics[0]
		require.Equal(t, "data.sql", d.Filename)
		require.Equal(t, diag.CodeParseError, d.Code)
		require.Nil(t, d.Subject)
		require.Equal(t, 2, d.Line)
		require.Equal(t, len("SELECT customer FROM clients WHERE ")+strings.Index(predicate, "COLLATE")+1, d.Column)
	}
}

func TestDuckDBACollatedSortKeepsItsTieBreaker(t *testing.T) {
	t.Parallel()
	engine, err := dialects.New("duckdb", dialects.Options{})
	require.NoError(t, err)
	analyser, err := app.NewAnalyser(engine)
	require.NoError(t, err)
	const sql = "-- sgl.query(Sorted, many)\nSELECT id, description FROM quotes ORDER BY description COLLATE NOCASE ASC, id;"
	files := fstest.MapFS{
		"m/001_quotes.up.sql": {Data: []byte("CREATE TABLE quotes (id INTEGER PRIMARY KEY, description TEXT);")},
		"q/data.sql":          {Data: []byte(sql)},
	}
	result, err := analyser.Analyse(t.Context(), app.AnalysisInput{Migrations: files, MigrationDir: "m", QueryDir: "q"})
	require.NoError(t, err)
	require.Empty(t, result.Diagnostics)
	require.Len(t, result.Queries, 1)
	require.Equal(t, []int{1, 0}, result.Queries[0].ResultShape.Named)
	require.Equal(t, sql, result.Queries[0].SQL)
}
