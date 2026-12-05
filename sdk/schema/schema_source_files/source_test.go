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

package schema_source_files_test

import (
	"context"
	"io/fs"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_sqlite"
	"seagull.sh/seagull/sdk/schema/schema_source_files"
)

func TestBuildCatalogueReadsDeclaredFiles(t *testing.T) {
	t.Parallel()

	files := fstest.MapFS{
		"tables.sql":          {Data: []byte("CREATE TABLE items (id INTEGER PRIMARY KEY);")},
		"views.sql":           {Data: []byte("CREATE VIEW item_ids AS SELECT id FROM items;")},
		"docs/conventions.md": {},
	}
	engine := dialect_engine_sqlite.New()
	for _, testCase := range []struct {
		path        string
		table, view bool
	}{
		{path: ".", table: true, view: true},
		{path: "tables.sql", table: true, view: false},
		{path: "docs", table: false, view: false},
	} {
		source := schema_source_files.New(files, testCase.path, engine)
		catalogue, diagnostics, err := source.BuildCatalogue(t.Context())
		require.NoError(t, err)
		require.Empty(t, diagnostics)
		require.Equal(t, testCase.table, catalogue.LookupTable("", "items") != nil)
		require.Equal(t, testCase.view, catalogue.LookupView("", "item_ids") != nil)
	}

	for _, testCase := range []struct {
		path string
		want error
	}{
		{path: "missing.sql", want: fs.ErrNotExist},
		{path: "docs/conventions.md", want: seagull.ErrInvalidConfig},
		{path: "../tables.sql", want: seagull.ErrInvalidConfig},
	} {
		_, _, err := schema_source_files.New(files, testCase.path, engine).BuildCatalogue(t.Context())
		require.ErrorIs(t, err, testCase.want)
		require.ErrorContains(t, err, testCase.path)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, _, err := schema_source_files.New(files, ".", engine).BuildCatalogue(ctx)
	require.ErrorIs(t, err, context.Canceled)
}

func TestAnalyserSharesFileLimitsWithDeclaredSchema(t *testing.T) {
	t.Parallel()

	const ddl = "CREATE TABLE items (id INTEGER PRIMARY KEY);"
	const query = "-- sgl.query(ListIds, many)\nSELECT id FROM items;\n"
	files := fstest.MapFS{"tables.sql": {Data: []byte(ddl)}, "other.txt": {}}
	queries := fstest.MapFS{"read.sql": {Data: []byte(query)}}
	engine := dialect_engine_sqlite.New()
	source := schema_source_files.New(files, ".", engine)
	input := seagull.AnalysisInput{Queries: queries}

	for _, testCase := range []struct {
		name   string
		option seagull.AnalysisOption
		want   error
	}{
		{name: "schema file size", option: seagull.WithMaxFileBytes(int64(len(ddl) - 1)), want: seagull.ErrFileTooLarge},
		{name: "schema directory entries", option: seagull.WithMaxFiles(1), want: seagull.ErrLimit},
		{name: "shared byte budget exhausted by query", option: seagull.WithMaxTotalBytes(int64(len(ddl) + len(query) - 1)), want: seagull.ErrLimit},
		{name: "shared byte budget exactly covers both", option: seagull.WithMaxTotalBytes(int64(len(ddl) + len(query))), want: nil},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			analyser, err := seagull.NewAnalyser(engine, seagull.WithSchemaSource(source), testCase.option)
			require.NoError(t, err)
			report, err := analyser.Analyse(t.Context(), input)
			require.ErrorIs(t, err, testCase.want)
			if err == nil {
				require.Empty(t, report.Diagnostics)
				require.Len(t, report.Queries, 1)
			}
		})
	}
}

func TestDeclaredSchemaNamesTheSourceOfMissingObjects(t *testing.T) {
	t.Parallel()

	engine := dialect_engine_sqlite.New()
	source := schema_source_files.New(fstest.MapFS{"empty.sql": {}}, "empty.sql", engine)
	analyser, err := seagull.NewAnalyser(engine, seagull.WithSchemaSource(source))
	require.NoError(t, err)
	query := "-- sgl.query(ListItems, many)\nSELECT * FROM items;\n"
	report, err := analyser.Analyse(t.Context(), seagull.AnalysisInput{Queries: fstest.MapFS{"read.sql": {Data: []byte(query)}}})
	require.NoError(t, err)
	for _, diagnostic := range report.Diagnostics {
		if diagnostic.Code == "Q003" {
			require.Equal(t, "read.sql", diagnostic.Filename)
			require.Contains(t, diagnostic.Suggestion, "the declared SQL schema")
			return
		}
	}
	t.Fatal("missing table produced no Q003")
}
