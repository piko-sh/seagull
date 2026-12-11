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

package dialecttest

import (
	"testing"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/diag"
	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/dialects"
	"seagull.sh/seagull/internal/dialect/postgres"
	"seagull.sh/seagull/internal/sqlmodel"
)

func TestBindingCountUsesPlaceholderIdentities(t *testing.T) {
	for _, name := range dialects.Names() {
		t.Run(name, func(t *testing.T) {
			engine, err := dialects.New(name, dialects.Options{})
			require.NoError(t, err)
			info := engine.Info()
			form := info.Placeholders.Execution
			first, repeated := form.Render(1, "a", "Int64"), form.Render(1, "a", "Int64")
			want := 1
			switch form.Kind {
			case dialect.PlaceholderAnonymous:
				want = 2
			case dialect.PlaceholderNumbered:
				first = form.Prefix + "01" + form.Suffix
			case dialect.PlaceholderNamed:
				first = form.Render(1, "a", " Int64")
			}
			tokens, err := significantTokens(info.Lexical, "SELECT "+first+", "+repeated)
			require.NoError(t, err)
			require.Equal(t, want, boundArguments(&info.Placeholders, tokens))
			tokens, err = significantTokens(info.Lexical, "SELECT "+first+", "+form.Render(2, "b", "Int64"))
			require.NoError(t, err)
			require.Equal(t, 2, boundArguments(&info.Placeholders, tokens))
		})
	}
}

func TestKeepsWrittenLetsOnlyABuilderQueryWriteMoreAroundItsSQL(t *testing.T) {
	written := []string{"SELECT", "a", "FROM", "x", "LIMIT", "3"}
	wrapped := []string{"SELECT", "*", "FROM", "(", "SELECT", "a", "FROM", "x", "LIMIT", "3", ")", "AS", "result_rows"}
	reordered := []string{"SELECT", "*", "FROM", "(", "SELECT", "a", "FROM", "x", "3", "LIMIT", ")"}
	cases := []struct {
		name     string
		query    *sqlmodel.AnalysedQuery
		rendered []string
		want     bool
	}{
		{name: "a static query rendered as written", query: &sqlmodel.AnalysedQuery{}, rendered: written, want: true},
		{name: "a static query rendered inside more SQL", query: &sqlmodel.AnalysedQuery{}, rendered: wrapped, want: false},
		{name: "a runtime builder query inside its derived table", query: &sqlmodel.AnalysedQuery{DynamicRuntime: true}, rendered: wrapped, want: true},
		{name: "a dynamic query inside its derived table", query: &sqlmodel.AnalysedQuery{IsDynamic: true}, rendered: wrapped, want: true},
		{name: "a builder query that loses a token", query: &sqlmodel.AnalysedQuery{DynamicRuntime: true}, rendered: wrapped[:9], want: false},
		{name: "a builder query that reorders its tokens", query: &sqlmodel.AnalysedQuery{DynamicRuntime: true}, rendered: reordered, want: false},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			require.Equal(t, testCase.want, keepsWritten(testCase.query, written, testCase.rendered))
		})
	}
}

func TestPlaceholderIdentityKeepsUnreadablePlaceholders(t *testing.T) {
	info := postgres.New().Info()
	require.Equal(t, "1", placeholderIdentity(&info.Placeholders, "$01"))
	require.Equal(t, "?", placeholderIdentity(&info.Placeholders, "?"))
}

func TestRefusedQueriesAreOnlyThoseASliceShapeRefuses(t *testing.T) {
	t.Parallel()

	sliceShape := &sqlmodel.AnalysedQuery{Name: "Shape", Filename: "jobs.sql", Line: 1, SQL: "-- header\nSELECT 1;"}
	missing := &sqlmodel.AnalysedQuery{Name: "Missing", Filename: "jobs.sql", Line: 4, SQL: "-- header\nSELECT 2;"}
	elsewhere := &sqlmodel.AnalysedQuery{Name: "Elsewhere", Filename: "other.sql", Line: 1, SQL: "SELECT 3;"}
	diagnostics := []diag.SourceError{
		{Filename: "jobs.sql", Line: 2, Code: diag.CodeSliceParameterShape, Severity: diag.SeverityError},
		{Filename: "jobs.sql", Line: 5, Code: diag.CodeUnknownColumn, Severity: diag.SeverityError},
		{Filename: "other.sql", Line: 1, Code: diag.CodeSliceParameterShape, Severity: diag.SeverityWarning},
	}

	refused := refusedQueries(diagnostics, []*sqlmodel.AnalysedQuery{sliceShape, missing, elsewhere})

	require.Equal(t, map[*sqlmodel.AnalysedQuery]bool{sliceShape: true}, refused)
}
