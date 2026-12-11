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

package check

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/diag"
	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/sqlmodel"
)

func TestUntypedBranchPassReportsTheSitesWhoseParameterIsNotText(t *testing.T) {
	t.Parallel()

	timestamptz := sqlmodel.NewSQLType(sqlmodel.TypeCategoryTemporal, "timestamptz")
	textType := sqlmodel.NewSQLType(sqlmodel.TypeCategoryText, "text")
	unknownType := sqlmodel.NewSQLType(sqlmodel.TypeCategoryUnknown, "")
	integerType := sqlmodel.NewSQLType(sqlmodel.TypeCategoryInteger, "")
	const sql = "UPDATE jobs SET run_at = COALESCE($1, $2) WHERE id = $3"

	testCases := []struct {
		name         string
		parameters   []sqlmodel.QueryParameter
		sites        []ast.UntypedBranchSite
		wantSnippets []string
		wantColumn   int
	}{
		{
			name:       "an assigned conditional of a timestamptz parameter",
			parameters: []sqlmodel.QueryParameter{{Number: 1, Name: "run_at", SQLType: timestamptz}},
			sites:      []ast.UntypedBranchSite{{Construct: "COALESCE", Span: ast.Span{Start: 34, End: 36}, Parameter: 1, Compared: false}},
			wantSnippets: []string{
				"COALESCE with only untyped parameters to text, not timestamptz", "refuses to assign it", "$1::timestamptz",
			},
			wantColumn: 35,
		},
		{
			name:         "a compared conditional names the missing operator",
			parameters:   []sqlmodel.QueryParameter{{Number: 1, Name: "run_at", SQLType: timestamptz}},
			sites:        []ast.UntypedBranchSite{{Construct: "COALESCE", Span: ast.Span{Start: 34, End: 36}, Parameter: 1, Compared: true}},
			wantSnippets: []string{"finds no operator to compare it with"},
			wantColumn:   35,
		},
		{
			name:         "a named parameter suggests its named placeholder",
			parameters:   []sqlmodel.QueryParameter{{Number: 1, Name: "run_at", Placeholder: "run_at", SQLType: timestamptz}},
			sites:        []ast.UntypedBranchSite{{Construct: "CASE", Span: ast.Span{}, Parameter: 1, Compared: false}},
			wantSnippets: []string{"CASE with only untyped parameters", ":run_at::timestamptz"},
			wantColumn:   1,
		},
		{
			name:         "a type without an engine name falls back to its category",
			parameters:   []sqlmodel.QueryParameter{{Number: 1, Name: "count", SQLType: integerType}},
			sites:        []ast.UntypedBranchSite{{Construct: "GREATEST", Span: ast.Span{}, Parameter: 1, Compared: true}},
			wantSnippets: []string{"not " + integerType.Category.String()},
			wantColumn:   1,
		},
		{
			name:       "a text parameter is fine",
			parameters: []sqlmodel.QueryParameter{{Number: 1, Name: "note", SQLType: textType}},
			sites:      []ast.UntypedBranchSite{{Construct: "COALESCE", Span: ast.Span{}, Parameter: 1, Compared: false}},
		},
		{
			name:       "a parameter of unknown type is left alone",
			parameters: []sqlmodel.QueryParameter{{Number: 1, Name: "value", SQLType: unknownType}},
			sites:      []ast.UntypedBranchSite{{Construct: "COALESCE", Span: ast.Span{}, Parameter: 1, Compared: false}},
		},
		{
			name:       "a site naming no parameter of the query is left alone",
			parameters: []sqlmodel.QueryParameter{{Number: 1, Name: "run_at", SQLType: timestamptz}},
			sites:      []ast.UntypedBranchSite{{Construct: "COALESCE", Span: ast.Span{}, Parameter: 9, Compared: false}},
		},
		{
			name:       "no sites",
			parameters: []sqlmodel.QueryParameter{{Number: 1, Name: "run_at", SQLType: timestamptz}},
		},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			subject := &DiagnosticContext{
				Filename:    "jobs.sql",
				Query:       &sqlmodel.AnalysedQuery{Name: "Reschedule", Command: sqlmodel.QueryCommandExec, Parameters: testCase.parameters, SQL: sql, Line: 4},
				RawAnalysis: &ast.RawQueryAnalysis{UntypedBranches: testCase.sites},
			}

			diagnostics := untypedBranchFixture().Analyse(t.Context(), subject)
			if len(testCase.wantSnippets) == 0 {
				require.Empty(t, diagnostics)
				return
			}
			require.Len(t, diagnostics, 1)
			assert.Equal(t, diag.CodeEngineReading, diagnostics[0].Code)
			assert.Equal(t, diag.SeverityWarning, diagnostics[0].Severity)
			assert.Equal(t, "jobs.sql", diagnostics[0].Filename)
			assert.Equal(t, 4, diagnostics[0].Line)
			assert.Equal(t, testCase.wantColumn, diagnostics[0].Column)
			for _, snippet := range testCase.wantSnippets {
				assert.Contains(t, diagnostics[0].Message, snippet)
			}
		})
	}
}

func TestUntypedBranchPassNeedsADialectAndAnAnalysis(t *testing.T) {
	t.Parallel()

	subject := &DiagnosticContext{
		Query: &sqlmodel.AnalysedQuery{Parameters: []sqlmodel.QueryParameter{
			{Number: 1, SQLType: sqlmodel.NewSQLType(sqlmodel.TypeCategoryTemporal, "timestamptz")},
		}},
		RawAnalysis: &ast.RawQueryAnalysis{UntypedBranches: []ast.UntypedBranchSite{{Construct: "COALESCE", Parameter: 1}}},
	}
	assert.Empty(t, (&untypedBranchPass{dialect: nil}).Analyse(t.Context(), subject))
	subject.RawAnalysis = nil
	assert.Empty(t, untypedBranchFixture().Analyse(t.Context(), subject))
}

func untypedBranchFixture() *untypedBranchPass {
	return &untypedBranchPass{dialect: &dialectFacts{
		info: dialect.Info{
			Placeholders: dialect.Placeholders{
				Execution: dialect.PlaceholderSigil{Prefix: "$", Kind: dialect.PlaceholderNumbered},
				Sigils: []dialect.PlaceholderSigil{
					{Prefix: "$", Kind: dialect.PlaceholderNumbered},
					{Prefix: ":", Kind: dialect.PlaceholderNamed},
				},
			},
		},
	}}
}
