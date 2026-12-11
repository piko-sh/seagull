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

package harness

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull"
	"seagull.sh/seagull/internal/testkit/fuzzcase"
	"seagull.sh/seagull/sdk/analysis"
	"seagull.sh/seagull/sdk/dialect"
)

const (
	// explicitView is the final stored relation with an explicit projection.
	explicitView = "fuzz_explicit_columns"

	// explicitColumn names the sole column of that projection.
	explicitColumn = "fixed_value"

	// copiedTable is the table copied from the stored view.
	copiedTable = "fuzz_copied_columns"
)

// checkStoredColumns compares the public analysis with the native columns and rows.
//
// Takes t (*testing.T) which reports a mismatch.
// Takes suite (FuzzSuite) which supplies the dialect and a database.
// Takes history (*fuzzcase.StoredColumnsHistory) which describes the source.
func checkStoredColumns(ctx context.Context, t *testing.T, suite FuzzSuite, history *fuzzcase.StoredColumnsHistory) {
	t.Helper()
	const markerValue, fixedValue = 7, 11
	var path string
	if history.File {
		path = filepath.Join(t.TempDir(), "data.csv")
		content := fmt.Sprintf("%s,marker\n%d,7\n", history.Column, history.Value)
		require.NoError(t, os.WriteFile(path, []byte(content), fileMode))
	}
	statements := history.Statements(path)
	checkStoredColumnsCatalogue(ctx, t, suite.Dialect(), history, statements)
	database := suite.Open(t)
	database.SetMaxOpenConns(1)
	fuzzApply(ctx, t, database, statements)
	for _, query := range []string{"SELECT * FROM fuzz_runtime_input", "SELECT * FROM fuzz_stored_columns", "SELECT * FROM " + copiedTable} {
		checkStoredRow(ctx, t, database, query, []string{history.Column, "marker"}, []int64{history.Value, markerValue})
	}
	checkStoredRow(ctx, t, database, "SELECT * FROM "+explicitView, []string{explicitColumn}, []int64{fixedValue})
}

// checkStoredColumnsCatalogue checks the catalogue against the history's expectations.
//
// Takes t (*testing.T) which reports a mismatch.
// Takes engine (dialect.Dialect) which analyses the history.
// Takes history (*fuzzcase.StoredColumnsHistory) which describes expected columns.
// Takes statements ([]string) which define the schema under test.
func checkStoredColumnsCatalogue(ctx context.Context, t *testing.T, engine dialect.Dialect, history *fuzzcase.StoredColumnsHistory, statements []string) {
	t.Helper()
	if history.Modelled {
		checkModelledStoredColumns(ctx, t, engine, history, statements)
		return
	}
	checkStaticStoredColumns(ctx, t, engine, history, statements)
}

// checkStaticStoredColumns verifies exactly which source-level names can be promised.
//
// Takes t (*testing.T) which reports a mismatch.
// Takes engine (dialect.Dialect) which analyses the history.
// Takes history (*fuzzcase.StoredColumnsHistory) which describes the source.
// Takes statements ([]string) which are the migrations.
func checkStaticStoredColumns(ctx context.Context, t *testing.T, engine dialect.Dialect, history *fuzzcase.StoredColumnsHistory, statements []string) {
	t.Helper()
	files := fstest.MapFS{"m/001_history.up.sql": {Data: []byte(strings.Join(statements, ";\n") + ";")}}
	for _, q := range []struct{ file, relation, column string }{
		{"Star", copiedTable, "*"}, {"Source", "fuzz_runtime_input", history.Column}, {"View", "fuzz_stored_columns", history.Column},
		{"Copy", copiedTable, history.Column}, {"Closed", explicitView, history.Column}, {"Known", explicitView, explicitColumn},
	} {
		text := fmt.Sprintf("-- sgl.query(From%s, many)\nSELECT %s FROM %s;", q.file, q.column, q.relation)
		files["q/"+q.file+".sql"] = &fstest.MapFile{Data: []byte(text)}
	}
	analyser, err := seagull.NewAnalyser(engine)
	require.NoError(t, err)
	result, err := analyser.Analyse(ctx, seagull.AnalysisInput{Migrations: files, Queries: files, MigrationDir: "m", QueryDir: "q", ExternalSchemas: nil, ExternalSchemaDir: ""})
	require.NoError(t, err)
	reason := "not_modelled"
	if history.File {
		reason = "opaque"
	}
	stored := result.Catalogue.LookupView("", "fuzz_stored_columns")
	copied := result.Catalogue.LookupTable("", copiedTable)
	closed := result.Catalogue.LookupView("", explicitView)
	require.NotNil(t, stored)
	require.NotNil(t, copied)
	require.NotNil(t, closed)
	require.Equal(t, reason, string(stored.ColumnsReason))
	require.Equal(t, reason, string(copied.ColumnsReason))
	require.Empty(t, closed.ColumnsReason)
	require.Len(t, closed.Columns, 1)
	require.Equal(t, explicitColumn, closed.Columns[0].Name)
	var known, star bool
	for _, query := range result.Queries {
		if query.Name == "FromStar" {
			require.Empty(t, query.OutputColumns, "the wildcard must not invent a runtime schema")
			star = true
		}
		if query.Name == "FromKnown" {
			require.Len(t, query.OutputColumns, 1)
			require.Equal(t, explicitColumn, query.OutputColumns[0].Name)
			require.False(t, query.OutputColumns[0].Nullable)
			known = true
		}
	}
	require.True(t, star, "the wildcard must produce an analysed query")
	require.True(t, known, "the closed projection must produce an analysed query")
	checkStoredColumnDiagnostics(t, result.Diagnostics, history, reason)
}

// checkModelledStoredColumns verifies that source columns Seagull reads flow by name
// through the view and the copy, and that only the closed projection hides them.
//
// Takes t (*testing.T) which reports a mismatch.
// Takes engine (dialect.Dialect) which analyses the history.
// Takes history (*fuzzcase.StoredColumnsHistory) which names the source column.
// Takes statements ([]string) which are the migrations.
func checkModelledStoredColumns(ctx context.Context, t *testing.T, engine dialect.Dialect, history *fuzzcase.StoredColumnsHistory, statements []string) {
	t.Helper()
	files := fstest.MapFS{
		"m/001_history.up.sql": {Data: []byte(strings.Join(statements, ";\n") + ";")},
		"q/Copy.sql":           {Data: fmt.Appendf(nil, "-- sgl.query(FromCopy, many)\nSELECT %s FROM %s;", history.Column, copiedTable)},
		"q/Closed.sql":         {Data: fmt.Appendf(nil, "-- sgl.query(FromClosed, many)\nSELECT %s FROM %s;", history.Column, explicitView)},
	}
	analyser, err := seagull.NewAnalyser(engine)
	require.NoError(t, err)
	result, err := analyser.Analyse(ctx, seagull.AnalysisInput{Migrations: files, Queries: files, MigrationDir: "m", QueryDir: "q", ExternalSchemas: nil, ExternalSchemaDir: ""})
	require.NoError(t, err)
	stored := result.Catalogue.LookupView("", "fuzz_stored_columns")
	copied := result.Catalogue.LookupTable("", copiedTable)
	require.NotNil(t, stored)
	require.NotNil(t, copied)
	for _, columns := range [][]dialect.Column{stored.Columns, copied.Columns} {
		names := make([]string, 0, len(columns))
		for index := range columns {
			names = append(names, columns[index].Name)
		}
		require.Equal(t, []string{history.Column, "marker"}, names)
	}
	var closed bool
	for _, diagnostic := range result.Diagnostics {
		require.Equal(t, "Closed.sql", diagnostic.Filename, "unexpected diagnostic: %v", diagnostic)
		require.Equal(t, "Q001", diagnostic.Code)
		closed = true
	}
	require.True(t, closed, "the closed projection must hide the source column")
}

// checkStoredColumnDiagnostics checks the migration, wildcard and name diagnostics.
//
// Each source-located name lookup is checked against the independent input model.
//
// Takes t (*testing.T) which reports a mismatch.
// Takes diagnostics ([]analysis.SourceError) which are the analysis diagnostics.
// Takes history (*fuzzcase.StoredColumnsHistory) which describes the source.
// Takes reason (string) which is the reason each unresolved name must give.
func checkStoredColumnDiagnostics(t *testing.T, diagnostics []analysis.SourceError, history *fuzzcase.StoredColumnsHistory, reason string) {
	t.Helper()
	const tableConstructorLine = 3
	const firstColumn = len("SELECT ") + 1
	wanted := map[string]string{"Source.sql": reason, "View.sql": reason, "Copy.sql": reason, "Closed.sql": "unknown"}
	var warned, emptyStar bool
	for _, diag := range diagnostics {
		if diag.Filename == "Star.sql" {
			require.False(t, emptyStar, "unexpected second wildcard diagnostic: %v", diag)
			require.Equal(t, "Q009", diag.Code)
			require.Equal(t, 1, diag.Line)
			emptyStar = true
			continue
		}
		if diag.Filename == "001_history.up.sql" {
			require.False(t, history.File || warned, "unexpected migration diagnostic: %v", diag)
			require.Equal(t, "Q069", diag.Code)
			require.Equal(t, tableConstructorLine, diag.Line)
			warned = true
			continue
		}

		why, ok := wanted[diag.Filename]
		require.True(t, ok, "unexpected query diagnostic: %v", diag)
		require.Equal(t, "Q001", diag.Code)
		require.NotNil(t, diag.Subject)
		require.Equal(t, history.Column, diag.Subject.Name)
		require.Equal(t, why, string(diag.Subject.Reason))
		require.Equal(t, 2, diag.Line)
		require.Equal(t, firstColumn, diag.Column)
		require.Equal(t, firstColumn+len(history.Column), diag.EndColumn)
		delete(wanted, diag.Filename)
	}
	require.Empty(t, wanted, "missing query diagnostics")
	require.True(t, emptyStar, "a runtime wildcard has no statically known outputs")
	require.Equal(t, !history.File, warned, "only the engine-resolved TABLE constructor warns about its unmodelled schema")
}

// checkStoredRow compares native column names, order and values with the source row.
//
// Takes t (*testing.T) which reports a mismatch.
// Takes database (*sql.DB) which holds the rows.
// Takes query (string) which reads one row.
// Takes names ([]string) which are the expected column names.
// Takes want ([]int64) which are the expected values.
func checkStoredRow(ctx context.Context, t *testing.T, database *sql.DB, query string, names []string, want []int64) {
	t.Helper()
	rows, err := database.QueryContext(ctx, query)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	gotNames, err := rows.Columns()
	require.NoError(t, err)
	require.Equal(t, names, gotNames)
	values := make([]int64, len(names))
	args := make([]any, len(values))
	for i := range values {
		args[i] = &values[i]
	}
	require.True(t, rows.Next())
	require.NoError(t, rows.Scan(args...))
	require.Equal(t, want, values)
	require.False(t, rows.Next())
	require.NoError(t, rows.Err())
}
