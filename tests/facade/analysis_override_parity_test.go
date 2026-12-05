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
	"reflect"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_postgres"
)

func TestSQLAnalysisParityWithMixedColumnOverrides(t *testing.T) {
	t.Parallel()
	files := fstest.MapFS{
		"migrations/001_tasks.up.sql": {Data: []byte("CREATE TABLE tasks (id bigint PRIMARY KEY, tags text[] NOT NULL);")},
		"queries/tasks.sql":           {Data: []byte("-- sgl.query(Tags, many)\nSELECT tags FROM tasks WHERE id = $1;")},
	}
	input := seagull.AnalysisInput{Migrations: files, MigrationDir: "migrations", QueryDir: "queries"}
	engine := dialect_engine_postgres.New()
	pure, err := seagull.NewAnalyser(engine, seagull.WithNullabilityOverrides(seagull.NullabilityOverride{Column: "tasks.tags", NonNullElements: true}))
	require.NoError(t, err)
	generator, err := seagull.New(engine, seagull.WithTypeOverrides(
		seagull.TypeOverride{Column: "tasks.id", GoName: "TaskID", GoPackage: "example.com/types"},
		seagull.TypeOverride{Column: "tasks.tags", NonNullElements: new(true), GoName: "TaskTags", GoPackage: "example.com/types"},
	))
	require.NoError(t, err)
	standalone, err := pure.Analyse(t.Context(), input)
	require.NoError(t, err)
	require.NoError(t, standalone.Err())
	shared, err := generator.Analyser().Analyse(t.Context(), input)
	require.NoError(t, err)
	detailed, err := generator.GenerateDetailed(t.Context(), seagull.Input{AnalysisInput: input, Package: "store"})
	require.NoError(t, err)
	require.NoError(t, detailed.Result.Err())
	require.Len(t, standalone.Queries, 1)
	require.Len(t, standalone.Queries[0].OutputColumns, 1)
	element := standalone.Queries[0].OutputColumns[0].SQLType.ElementType
	require.NotNil(t, element)
	require.False(t, element.Nullable)
	for _, got := range []struct {
		name    string
		product *seagull.Analysis
	}{{"Generator.Analyser", shared}, {"GenerateDetailed", detailed.Analysis}} {
		t.Run(got.name, func(t *testing.T) {
			require.True(t, reflect.DeepEqual(standalone, got.product), "the full in-memory SQL analysis must be independent of configured Go destinations")
		})
	}
}

func TestMissingGenerationTargetsDoNotProduceSQLFindings(t *testing.T) {
	t.Parallel()
	engine := dialect_engine_postgres.New()
	generator, err := seagull.New(engine, seagull.WithTypeOverrides(
		seagull.TypeOverride{Column: "labels.missing", GoName: "string"},
		seagull.TypeOverride{SQLTypeName: "misspelled", GoName: "string"},
		seagull.TypeOverride{Column: "labels.value", GoName: "Bad Name"},
	))
	require.NoError(t, err)
	files := fstest.MapFS{"migrations/001_labels.up.sql": {Data: []byte("CREATE TABLE labels(value text NOT NULL);")}, "queries/labels.sql": {Data: []byte("-- sgl.query(Labels, many)\nSELECT value FROM labels;")}}
	input := seagull.AnalysisInput{Migrations: files, MigrationDir: "migrations", QueryDir: "queries"}
	product, err := generator.Analyser().Analyse(t.Context(), input)
	require.NoError(t, err)
	require.NoError(t, product.Err())
	require.Empty(t, product.Diagnostics)
	generated, err := generator.GenerateDetailed(t.Context(), seagull.Input{AnalysisInput: input, Package: "store"})
	require.NoError(t, err)
	require.True(t, reflect.DeepEqual(product, generated.Analysis))
	require.Error(t, generated.Result.Err())
	for _, code := range []string{seagull.CodeUnknownOverrideMigrationColumn, seagull.CodeUnmatchedTypeOverride, seagull.CodeUnusableGoTypeOverride} {
		require.True(t, slices.ContainsFunc(generated.Result.Diagnostics, func(d seagull.SourceError) bool { return d.Code == code }), "missing %s", code)
	}
}

func TestRenamedColumnOriginsKeepConfiguredDestinations(t *testing.T) {
	t.Parallel()
	files := fstest.MapFS{
		"m/001_tables.up.sql": {Data: []byte("CREATE TABLE original(value text NOT NULL); CREATE TABLE copy (LIKE original); CREATE VIEW projected AS SELECT value FROM original; ALTER TABLE original RENAME COLUMN value TO label; ALTER TABLE original RENAME TO labels; CREATE TABLE original(value text NOT NULL);")},
		"q/labels.sql":        {Data: []byte("-- sgl.query(ReadCopies, many)\nSELECT copy.value AS copied, projected.value AS projected, original.value AS unrelated FROM copy, projected, original;")},
	}
	engine := dialect_engine_postgres.New()
	generator, err := seagull.New(engine, seagull.WithTypeOverrides(seagull.TypeOverride{Column: "labels.label", GoName: "Label", GoPackage: "example.com/labels"}))
	require.NoError(t, err)
	result, err := generator.GenerateDetailed(t.Context(), seagull.Input{AnalysisInput: seagull.AnalysisInput{Migrations: files, MigrationDir: "m", QueryDir: "q"}, Package: "store"})
	require.NoError(t, err)
	require.NoError(t, result.Result.Err())
	for _, name := range []string{"copy", "projected"} {
		col := result.Analysis.Catalogue.FindColumn("public", name, "value")
		require.NotNil(t, col)
		require.NotNil(t, col.Source)
		require.Equal(t, "labels", col.Source.Table.Name)
		require.Equal(t, "label", col.Source.Column)
	}
	text := fileContent(t, result.Result.Files, "labels.sql.go")
	require.Regexp(t, `Copied\s+labels\.Label`, text)
	require.Regexp(t, `Projected\s+labels\.Label`, text)
	require.Regexp(t, `Unrelated\s+string`, text)
}
