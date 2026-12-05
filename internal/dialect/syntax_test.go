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

package dialect_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/sqllex"
)

func TestIdentifierQuoteQuote(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name     string
		input    string
		expected string
		quote    dialect.IdentifierQuote
	}{
		{name: "double quotes", quote: dialect.IdentifierQuote{Open: `"`, Close: `"`}, input: "order", expected: `"order"`},
		{name: "an embedded closing quote is doubled", quote: dialect.IdentifierQuote{Open: "`", Close: "`"}, input: "a`b", expected: "`a``b`"},
		{name: "distinct opening and closing text", quote: dialect.IdentifierQuote{Open: "[", Close: "]"}, input: "a]b", expected: "[a]]b]"},
		{name: "no quote leaves the name", quote: dialect.IdentifierQuote{Open: "", Close: ""}, input: "plain", expected: "plain"},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			require.Equal(t, testCase.expected, testCase.quote.Quote(testCase.input))
		})
	}
}

func TestQuotingEscapesAsTheLexicalRulesSay(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name     string
		input    string
		expected string
		quote    dialect.IdentifierQuote
		quotes   sqllex.QuoteRules
	}{
		{name: "a doubled double quote", quote: dialect.IdentifierQuote{Open: `"`, Close: `"`},
			quotes: sqllex.QuoteRules{DoubleQuoteEscape: sqllex.EscapeDoubled}, input: `a"b\c`, expected: `"a""b\c"`},
		{name: "a doubled backtick", quote: dialect.IdentifierQuote{Open: "`", Close: "`"},
			quotes: sqllex.QuoteRules{Backticks: true, BacktickEscape: sqllex.EscapeDoubled}, input: "a`b\\c", expected: "`a``b\\c`"},
		{name: "a doubled backtick and an escaped backslash", quote: dialect.IdentifierQuote{Open: "`", Close: "`"},
			quotes: sqllex.QuoteRules{Backticks: true, BacktickEscape: sqllex.EscapeDoubledOrBackslash}, input: "a`b\\c", expected: "`a``b\\\\c`"},
		{name: "a backslash escape only", quote: dialect.IdentifierQuote{Open: "`", Close: "`"},
			quotes: sqllex.QuoteRules{Backticks: true, BacktickEscape: sqllex.EscapeBackslash}, input: "a`b\\c", expected: "`a\\`b\\\\c`"},
		{name: "a doubled closing bracket", quote: dialect.IdentifierQuote{Open: "[", Close: "]"},
			quotes: sqllex.QuoteRules{Brackets: true}, input: `a]b\c`, expected: `[a]]b\c]`},
		{name: "an opening text the rules do not read doubles", quote: dialect.IdentifierQuote{Open: "`", Close: "`"},
			quotes: sqllex.QuoteRules{BacktickEscape: sqllex.EscapeBackslash}, input: "a`b", expected: "`a``b`"},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			facts := dialect.Facts{IdentifierQuote: testCase.quote, Lexical: sqllex.Rules{Quotes: testCase.quotes}}

			quoted := facts.Quoting().Quote(testCase.input)
			require.Equal(t, testCase.expected, quoted)
			require.Equal(t, quoted, facts.Clone().IdentifierQuote.Quote(testCase.input))
		})
	}
}

func TestQuotingOfNilFactsIsTheZeroQuote(t *testing.T) {
	t.Parallel()

	var facts *dialect.Facts

	require.Equal(t, dialect.IdentifierQuote{}, facts.Quoting())
}

func TestJSONOperators(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		features map[string]ast.ExpressionFeature
		name     string
		expected []string
	}{
		{name: "no features", features: nil, expected: nil},
		{name: "no JSON operators", features: map[string]ast.ExpressionFeature{"||": ast.SQLFeatureStringConcat}, expected: nil},
		{
			name: "only the JSON operators, sorted",
			features: map[string]ast.ExpressionFeature{
				"->>": ast.SQLFeatureJSONOp,
				"#>":  ast.SQLFeatureJSONOp,
				"->":  ast.SQLFeatureJSONOp,
				"||":  ast.SQLFeatureStringConcat,
			},
			expected: []string{"#>", "->", "->>"},
		},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			require.Equal(t, testCase.expected, dialect.JSONOperators(testCase.features))
		})
	}
}
