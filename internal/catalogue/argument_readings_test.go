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

package catalogue

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/namespace"
	"seagull.sh/seagull/internal/sqlmodel"
	"seagull.sh/seagull/internal/testkit/fakedialect"
)

type argumentReadingEngine struct {
	*fakedialect.Engine
	query string
}

func (engine argumentReadingEngine) ArgumentReadingQuery(context.Context, *sqlmodel.Function) (string, bool) {
	return engine.query, engine.query != ""
}

func TestArgumentReadingsTypesTheArgumentsTheBodyReads(t *testing.T) {
	t.Parallel()

	text := sqlmodel.NewSQLType(sqlmodel.TypeCategoryText, "text")
	unknown := sqlmodel.NewSQLType(sqlmodel.TypeCategoryUnknown, "")
	casts := func(numbers ...int) func(context.Context, *sqlmodel.Catalogue, ast.ParsedStatement) (*ast.RawQueryAnalysis, error) {
		references := make([]ast.RawParameterReference, len(numbers))
		for index, number := range numbers {
			references[index] = ast.RawParameterReference{Number: number, CastType: &text}
		}
		return func(context.Context, *sqlmodel.Catalogue, ast.ParsedStatement) (*ast.RawQueryAnalysis, error) {
			return &ast.RawQueryAnalysis{ParameterReferences: references, ReadOnly: true}, nil
		}
	}
	oneStatement := func(context.Context, string) ([]ast.ParsedStatement, error) {
		return make([]ast.ParsedStatement, 1), nil
	}
	testCases := []struct {
		engine *fakedialect.Engine
		name   string
		query  string
		want   []sqlmodel.ArgumentReading
	}{
		{name: "an argument the body casts", query: "q", engine: &fakedialect.Engine{ParseStatementsFunc: oneStatement, AnalyseQueryFunc: casts(2)}, want: []sqlmodel.ArgumentReading{{Type: unknown}, {Type: text}}},
		{name: "a placeholder past the arguments", query: "q", engine: &fakedialect.Engine{ParseStatementsFunc: oneStatement, AnalyseQueryFunc: casts(3)}, want: nil},
		{name: "a body the dialect shows no query for", query: "", engine: &fakedialect.Engine{ParseStatementsFunc: oneStatement, AnalyseQueryFunc: casts(1)}, want: nil},
		{name: "a body of no statement", query: "q", engine: &fakedialect.Engine{AnalyseQueryFunc: casts(1)}, want: nil},
		{name: "a body that does not analyse", query: "q", engine: &fakedialect.Engine{
			ParseStatementsFunc: oneStatement,
			AnalyseQueryFunc: func(context.Context, *sqlmodel.Catalogue, ast.ParsedStatement) (*ast.RawQueryAnalysis, error) {
				return nil, errors.New("no analysis")
			},
		}, want: nil},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			builder := newCatalogueBuilder(argumentReadingEngine{Engine: testCase.engine, query: testCase.query}, namespace.Set{})
			function := &sqlmodel.Function{Name: "m", Arguments: []sqlmodel.FunctionArgument{{Name: "a"}, {Name: "b"}}}
			require.Equal(t, testCase.want, builder.argumentReadings(t.Context(), function))
			require.Empty(t, builder.statementDiagnostics)
		})
	}
}

func TestRecordArgumentReadingsReadsThroughAFunctionDeclaredLater(t *testing.T) {
	t.Parallel()

	text := sqlmodel.NewSQLType(sqlmodel.TypeCategoryText, "text")
	untyped := []sqlmodel.FunctionArgument{{Name: "a", Type: sqlmodel.NewSQLType(sqlmodel.TypeCategoryUnknown, "")}}
	outer := &sqlmodel.Function{Name: "outer", Arguments: untyped, Origin: sqlmodel.MigrationOrigin{Index: 0}}
	inner := &sqlmodel.Function{Name: "inner", Arguments: untyped, Origin: sqlmodel.MigrationOrigin{Index: 1}}
	analyses := 0
	engine := &fakedialect.Engine{
		ParseStatementsFunc: func(context.Context, string) ([]ast.ParsedStatement, error) {
			return make([]ast.ParsedStatement, 1), nil
		},
		AnalyseQueryFunc: func(context.Context, *sqlmodel.Catalogue, ast.ParsedStatement) (*ast.RawQueryAnalysis, error) {
			analyses++
			reference := ast.RawParameterReference{Number: 1}
			if readsOuter := analyses%2 == 1; !readsOuter || inner.ArgumentReadings != nil {
				reference.CastType = &text
			}
			return &ast.RawQueryAnalysis{ParameterReferences: []ast.RawParameterReference{reference}, ReadOnly: true}, nil
		},
	}
	builder := newCatalogueBuilder(argumentReadingEngine{Engine: engine, query: "q"}, namespace.Set{})
	builder.catalogue.Schemas = map[string]*sqlmodel.Schema{"main": {
		Name: "main", Functions: map[string][]*sqlmodel.Function{"outer": {outer}, "inner": {inner}},
	}}

	require.Empty(t, builder.recordArgumentReadings(t.Context()))

	want := []sqlmodel.ArgumentReading{{Type: text}}
	require.Equal(t, want, inner.ArgumentReadings)
	require.Equal(t, want, outer.ArgumentReadings)
	require.Equal(t, 6, analyses, "three rounds, the last of which changes nothing")
}
