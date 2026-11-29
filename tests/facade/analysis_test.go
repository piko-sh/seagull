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
	"bytes"
	"context"
	"encoding/json"
	"reflect"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull"
	"seagull.sh/seagull/internal/testkit/fakedialect"
	"seagull.sh/seagull/sdk/analysis"
	"seagull.sh/seagull/sdk/dialect"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_postgres"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_sqlite"
)

func TestStandaloneAnalysisReadsSQLSources(t *testing.T) {
	t.Parallel()
	files := fstest.MapFS{
		"migrations/001_items.up.sql": {Data: []byte("CREATE TABLE items (id integer PRIMARY KEY);")},
		"queries/items.sql":           {Data: []byte("-- sgl.query(Find, many)\nSELECT 'é' AS label, id\nFROM items WHERE id = $1 OR id = $1;\n")},
	}
	input := seagull.AnalysisInput{Migrations: files, QueryDir: "queries", MigrationDir: "migrations"}
	a, err := seagull.NewAnalyser(dialect_engine_postgres.New())
	require.NoError(t, err)
	report, err := a.Analyse(t.Context(), input)
	require.NoError(t, err)
	require.NoError(t, report.Err())
	q := report.Queries[0]
	require.Equal(t, "SELECT", q.Statement)
	require.Equal(t, 1, q.DirectiveLine)
	require.Equal(t, 2, q.Span.Line)
	require.Equal(t, 3, q.Span.EndLine)
	require.Len(t, q.Projections, 2)
	require.Equal(t, analysis.Span{Line: 2, Column: 8, EndLine: 2, EndColumn: 21}, q.Projections[0])
	require.Equal(t, []analysis.Placeholder{{Number: 1, Span: analysis.Span{Line: 3, Column: 23, EndLine: 3, EndColumn: 25}}, {Number: 1, Span: analysis.Span{Line: 3, Column: 34, EndLine: 3, EndColumn: 36}}}, q.Placeholders)

	fromSource, err := seagull.NewAnalyser(dialect_engine_postgres.New(), seagull.WithSchemaSource(&sharedSchema{catalogue: report.Catalogue}))
	require.NoError(t, err)
	sourced, err := fromSource.Analyse(t.Context(), seagull.AnalysisInput{Queries: files, QueryDir: "queries"})
	require.NoError(t, err)
	require.Equal(t, report.Queries, sourced.Queries)
	catalogue, diagnostics, err := fromSource.Catalogue(t.Context(), seagull.AnalysisInput{})
	require.NoError(t, err)
	require.Empty(t, diagnostics)
	require.Equal(t, report.Catalogue, catalogue)

	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = fromSource.Analyse(cancelled, input)
	require.ErrorIs(t, err, context.Canceled)
	_, _, err = fromSource.Catalogue(cancelled, input)
	require.ErrorIs(t, err, context.Canceled)
	_, err = seagull.NewAnalyser(dialect.Dialect{})
	require.ErrorIs(t, err, seagull.ErrNoSource)
	_, err = seagull.NewAnalyser(dialect_engine_sqlite.New(), nil)
	require.ErrorIs(t, err, seagull.ErrInvalidConfig)
	var zero seagull.Analyser
	_, err = zero.Analyse(t.Context(), input)
	require.ErrorIs(t, err, seagull.ErrInvalidConfig)
	require.False(t, reflect.TypeOf(seagull.WithEmitter).Out(0).AssignableTo(reflect.TypeFor[seagull.AnalysisOption]()))
}

type failingBinder struct{ detailedChecker }

func (*failingBinder) BindsNullElements(*dialect.Facts) bool { panic("binding policy") }

func TestEmitterCapabilitiesAreConsultedOnlyByGeneration(t *testing.T) {
	t.Parallel()
	generator, err := seagull.New(dialect_engine_sqlite.New(), seagull.WithEmitter(new(failingBinder)))
	require.NoError(t, err)
	product, err := generator.Analyser().Analyse(t.Context(), tasksInput.AnalysisInput)
	require.NoError(t, err)
	require.NoError(t, product.Err())
	_, err = generator.Generate(t.Context(), tasksInput)
	require.ErrorIs(t, err, seagull.ErrPanic)
}

func TestAnalysisWireIgnoresConfiguredGoDestinations(t *testing.T) {
	t.Parallel()
	engine := dialect_engine_sqlite.New()
	analyser, err := seagull.NewAnalyser(engine)
	require.NoError(t, err)
	generator, err := seagull.New(engine, seagull.WithTypeOverrides(seagull.TypeOverride{Column: "tasks.title", GoName: "CustomTitle", GoPackage: "example.com/types"}))
	require.NoError(t, err)
	plain, err := analyser.Analyse(t.Context(), tasksInput.AnalysisInput)
	require.NoError(t, err)
	generated, err := generator.GenerateDetailed(t.Context(), tasksInput)
	require.NoError(t, err)
	require.NoError(t, generated.Result.Err())
	var plainDocument, generatedDocument bytes.Buffer
	require.NoError(t, analysis.WriteJSON(&plainDocument, []analysis.Database{{Name: "test", Dialect: "sqlite", Analysis: plain}}))
	require.NoError(t, analysis.WriteJSON(&generatedDocument, []analysis.Database{{Name: "test", Dialect: "sqlite", Analysis: generated.Analysis}}))
	require.NotContains(t, generatedDocument.String(), "CustomTitle")
	require.Equal(t, plainDocument.String(), generatedDocument.String())
}

func TestAnalysisReadsDialectMetadataOnceAcrossStoredQueries(t *testing.T) {
	t.Parallel()
	reads := 0
	engine := fakedialect.ObserveInfo(dialect_engine_postgres.New(), func() { reads++ })
	analyser, err := seagull.NewAnalyser(engine)
	require.NoError(t, err)
	files := fstest.MapFS{
		"migrations/001_schema.up.sql": {Data: []byte(`CREATE TABLE items (id integer NOT NULL);
CREATE VIEW item_ids AS SELECT id FROM items;
CREATE VIEW nested_ids AS SELECT id FROM item_ids;
CREATE FUNCTION label() RETURNS text LANGUAGE sql AS $$ SELECT 'ready'::text $$;
CREATE TABLE labels AS SELECT label() AS value;
`)},
		"queries/read.sql": {Data: []byte("-- sgl.query(ReadItems, many)\nWITH ids AS (SELECT id FROM nested_ids) SELECT id, value FROM ids CROSS JOIN labels;")},
	}
	input := seagull.AnalysisInput{Migrations: files, MigrationDir: "migrations", QueryDir: "queries"}
	for range 2 {
		report, err := analyser.Analyse(t.Context(), input)
		require.NoError(t, err)
		require.NoError(t, report.Err())
		require.Len(t, report.Queries, 1)
		columns := report.Queries[0].OutputColumns
		require.Len(t, columns, 2)
		require.Equal(t, dialect.TypeCategoryInteger, columns[0].SQLType.Category)
		require.Equal(t, dialect.TypeCategoryText, columns[1].SQLType.Category)
	}
	require.Equal(t, 1, reads)
}

func TestDiagnosticOriginsSurviveEveryAnalysisEntryPoint(t *testing.T) {
	t.Parallel()

	const file = "0001_init.up.sql"
	input := seagull.Input{AnalysisInput: seagull.AnalysisInput{
		Migrations: fstest.MapFS{file: {Data: []byte("CREATE TABLE authors (id INTEGER);\nCREATE TABLE broken (id INTEGER,, name);")}},
		Queries:    fstest.MapFS{file: {Data: []byte("-- sgl.query(ListAuthors, many)\nSELECT typo FROM authors;")}},
	}, Package: "authors"}
	engine := dialect_engine_sqlite.New()
	standalone, err := seagull.NewAnalyser(engine)
	require.NoError(t, err)
	generator, err := seagull.New(engine)
	require.NoError(t, err)
	product, err := standalone.Analyse(t.Context(), input.AnalysisInput)
	require.NoError(t, err)
	require.Len(t, product.Diagnostics, 2)
	for _, finding := range product.Diagnostics {
		require.Equal(t, file, finding.Filename)
	}
	require.Equal(t, seagull.OriginMigration, product.Diagnostics[0].Origin)
	require.Equal(t, seagull.OriginQuery, product.Diagnostics[1].Origin)
	fromGenerator, err := generator.Analyser().Analyse(t.Context(), input.AnalysisInput)
	require.NoError(t, err)
	require.Equal(t, product.Diagnostics, fromGenerator.Diagnostics)
	details, err := generator.GenerateDetailed(t.Context(), input)
	require.NoError(t, err)
	require.Equal(t, product.Diagnostics, details.Analysis.Diagnostics)
	require.Equal(t, product.Diagnostics, details.Result.Diagnostics)
	require.Equal(t, product.Diagnostics[:1], details.CatalogueDiagnostics)

	var output bytes.Buffer
	require.NoError(t, analysis.WriteJSON(&output, []analysis.Database{{Analysis: product}}))
	var document struct {
		Databases []struct {
			Analysis struct {
				Diagnostics []struct{ Filename, Origin string }
			}
		}
	}
	require.NoError(t, json.Unmarshal(output.Bytes(), &document))
	findings := document.Databases[0].Analysis.Diagnostics
	require.Len(t, findings, 2)
	require.Equal(t, file, findings[0].Filename)
	require.Equal(t, file, findings[1].Filename)
	require.Equal(t, "migration", findings[0].Origin)
	require.Equal(t, "query", findings[1].Origin)
}

type diagnosticSchema struct {
	catalogue *dialect.Catalogue
	findings  []seagull.SourceError
}

func (source *diagnosticSchema) BuildCatalogue(context.Context) (*dialect.Catalogue, []seagull.SourceError, error) {
	return source.catalogue, source.findings, nil
}

func TestEqualDiagnosticsFromDifferentInputsRemainDistinct(t *testing.T) {
	t.Parallel()

	const file = "0001_init.up.sql"
	input := seagull.AnalysisInput{
		Migrations: fstest.MapFS{file: {Data: []byte("CREATE TABLE authors (id INTEGER);")}},
		Queries:    fstest.MapFS{file: {Data: []byte("-- sgl.query(ListAuthors, many)\nSELECT typo FROM authors;")}},
	}
	engine := dialect_engine_sqlite.New()
	first, err := seagull.NewAnalyser(engine)
	require.NoError(t, err)
	project, err := first.Analyse(t.Context(), input)
	require.NoError(t, err)
	require.Len(t, project.Diagnostics, 1)
	same := project.Diagnostics[0]
	same.Origin = seagull.OriginUnspecified
	same.Suggestion = ""
	source := &diagnosticSchema{catalogue: project.Catalogue, findings: []seagull.SourceError{same, same}}
	second, err := seagull.NewAnalyser(engine, seagull.WithSchemaSource(source))
	require.NoError(t, err)
	merged, err := second.Analyse(t.Context(), input)
	require.NoError(t, err)
	require.Len(t, merged.Diagnostics, 2)
	require.Equal(t, seagull.OriginSchema, merged.Diagnostics[0].Origin)
	require.Equal(t, seagull.OriginQuery, merged.Diagnostics[1].Origin)
	schemaFinding := merged.Diagnostics[0]
	schemaFinding.Origin = seagull.OriginQuery
	require.Equal(t, schemaFinding, merged.Diagnostics[1])
	require.Equal(t, []seagull.SourceError{same, same}, source.findings)
}

func TestRelationFieldsUseTheBoundDialectWithAnExternalCatalogue(t *testing.T) {
	t.Parallel()
	row := dialect.SQLType{Category: dialect.TypeCategoryComposite, Schema: "early", EngineName: "item"}
	model := &dialect.Catalogue{Schemas: map[string]*dialect.Schema{
		"early": {Name: "early", Tables: map[string]*dialect.Table{
			"item": {Schema: "early", Name: "item", Columns: []dialect.Column{{Name: "v", SQLType: dialect.SQLType{Category: dialect.TypeCategoryInteger, EngineName: "int4"}}}},
		}},
		"public": {Name: "public", Tables: map[string]*dialect.Table{
			"holder": {Schema: "public", Name: "holder", Columns: []dialect.Column{{Name: "stored", SQLType: row}}},
		}},
	}}
	data, err := json.Marshal(model)
	require.NoError(t, err)
	var restored dialect.Catalogue
	require.NoError(t, json.Unmarshal(data, &restored))
	for _, catalogue := range []*dialect.Catalogue{model, &restored} {
		reader, err := seagull.NewAnalyser(dialect_engine_postgres.New(), seagull.WithSchemaSource(&sharedSchema{catalogue: catalogue}))
		require.NoError(t, err)
		project, err := reader.Analyse(t.Context(), seagull.AnalysisInput{Queries: fstest.MapFS{
			"q.sql": {Data: []byte("-- sgl.query(Fields, many)\nSELECT stored, (stored).v, (NULL::early.item).v FROM public.holder;")},
		}})
		require.NoError(t, err)
		require.NoError(t, project.Err())
		output := project.Queries[0].OutputColumns
		require.Len(t, output, 3)
		require.Equal(t, row, output[0].SQLType)
		for _, member := range output[1:] {
			require.Equal(t, dialect.TypeCategoryInteger, member.SQLType.Category)
			require.Equal(t, "int4", member.SQLType.EngineName)
			require.True(t, member.Nullable)
		}
	}
}

func TestSchemaSourceCanSupplyADeclaredRange(t *testing.T) {
	t.Parallel()
	price := dialect.TableName{Schema: "sales", Name: "price"}
	prices := dialect.TableName{Schema: "public", Name: "prices"}
	subtype := dialect.NewSQLType(dialect.TypeCategoryDecimal, "numeric")
	model := &dialect.Catalogue{Schemas: map[string]*dialect.Schema{
		"sales": {Name: "sales", RangeTypes: map[string]*dialect.RangeType{
			"price": {Schema: price.Schema, Name: price.Name, Subtype: &subtype, Peer: prices, Array: dialect.TypeArray{Name: "_price"}},
		}},
		"public": {Name: "public", RangeTypes: map[string]*dialect.RangeType{
			"prices": {Schema: prices.Schema, Name: prices.Name, Multirange: true, Peer: price, Array: dialect.TypeArray{Name: "_prices"}},
		}},
	}}
	analyser, err := seagull.NewAnalyser(dialect_engine_postgres.New(), seagull.WithSchemaSource(&sharedSchema{catalogue: model}))
	require.NoError(t, err)
	queries := fstest.MapFS{"range.sql": {Data: []byte(`-- sgl.query(Bounds, one)
SELECT lower(NULL::sales.price) AS lo, upper(NULL::public.prices) AS hi;
-- sgl.query(Collect, one)
SELECT range_agg(NULL::sales.price) AS collected;`)}}
	project, err := analyser.Analyse(t.Context(), seagull.AnalysisInput{Queries: queries})
	require.NoError(t, err)
	require.NoError(t, project.Err())
	require.Len(t, project.Queries, 2)
	require.Len(t, project.Queries[0].OutputColumns, 2)
	for _, bound := range project.Queries[0].OutputColumns {
		require.Equal(t, subtype, bound.SQLType)
	}
	require.Len(t, project.Queries[1].OutputColumns, 1)
	collected := project.Queries[1].OutputColumns[0].SQLType
	require.Equal(t, dialect.TypeCategoryRange, collected.Category)
	require.Equal(t, prices.Schema, collected.Schema)
	require.Equal(t, prices.Name, collected.EngineName)
}
