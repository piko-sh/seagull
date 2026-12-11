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

package dialect_kit_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/sdk/dialect/dialect_engine_postgres"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_sqlite"
	"seagull.sh/seagull/sdk/dialect/dialect_kit"
)

type expectedToken struct {
	raw  string
	kind dialect_kit.TokenKind
}

func assertTokensCoverInput(t *testing.T, input string, tokens []dialect_kit.LexicalToken) {
	t.Helper()

	position := 0
	for index, token := range tokens {
		require.Equal(t, position, token.Start, "token %d (%q) start offset", index, token.Raw)
		require.Greater(t, token.End, token.Start, "token %d (%q) must be non-empty", index, token.Raw)
		require.LessOrEqual(t, token.End, len(input), "token %d (%q) end offset out of bounds", index, token.Raw)
		require.Equal(t, input[token.Start:token.End], token.Raw, "token %d raw text mismatch", index)
		position = token.End
	}
	require.Equal(t, len(input), position, "tokens must cover input completely")
}

func assertTokenSequence(t *testing.T, tokens []dialect_kit.LexicalToken, want []expectedToken) {
	t.Helper()

	got := make([]expectedToken, len(tokens))
	for index, token := range tokens {
		got[index] = expectedToken{raw: token.Raw, kind: token.Kind}
	}
	require.Equal(t, want, got)
}

func TestScanTokensPostgres(t *testing.T) {
	t.Parallel()

	rules := dialect_engine_postgres.New().Info().Lexical

	tests := []struct {
		name  string
		input string
		want  []expectedToken
	}{
		{
			name:  "dollar-quoted anonymous and tagged strings",
			input: `SELECT $$it's; -- not a comment$$, $tag$body with $$ inside$tag$, $a_1$ok$a_1$;`,
			want: []expectedToken{
				{raw: "SELECT", kind: dialect_kit.KindWord},
				{raw: " ", kind: dialect_kit.KindWhitespace},
				{raw: `$$it's; -- not a comment$$`, kind: dialect_kit.KindString},
				{raw: ",", kind: dialect_kit.KindPunctuation},
				{raw: " ", kind: dialect_kit.KindWhitespace},
				{raw: `$tag$body with $$ inside$tag$`, kind: dialect_kit.KindString},
				{raw: ",", kind: dialect_kit.KindPunctuation},
				{raw: " ", kind: dialect_kit.KindWhitespace},
				{raw: `$a_1$ok$a_1$`, kind: dialect_kit.KindString},
				{raw: ";", kind: dialect_kit.KindPunctuation},
			},
		},
		{
			name:  "nested block comments and line comments",
			input: "/* outer /* inner */ still outer */ -- trailing\nSELECT 1",
			want: []expectedToken{
				{raw: "/* outer /* inner */ still outer */", kind: dialect_kit.KindComment},
				{raw: " ", kind: dialect_kit.KindWhitespace},
				{raw: "-- trailing", kind: dialect_kit.KindComment},
				{raw: "\n", kind: dialect_kit.KindWhitespace},
				{raw: "SELECT", kind: dialect_kit.KindWord},
				{raw: " ", kind: dialect_kit.KindWhitespace},
				{raw: "1", kind: dialect_kit.KindNumber},
			},
		},
		{
			name:  "single-quoted escapes, prefixed strings and double-quoted identifiers",
			input: `SELECT 'it''s', E'a\'b\\c', B'1010', X'deadbeef', N'text', "col", "a""b", "select"`,
			want: []expectedToken{
				{raw: "SELECT", kind: dialect_kit.KindWord},
				{raw: " ", kind: dialect_kit.KindWhitespace},
				{raw: `'it''s'`, kind: dialect_kit.KindString},
				{raw: ",", kind: dialect_kit.KindPunctuation},
				{raw: " ", kind: dialect_kit.KindWhitespace},
				{raw: `E'a\'b\\c'`, kind: dialect_kit.KindString},
				{raw: ",", kind: dialect_kit.KindPunctuation},
				{raw: " ", kind: dialect_kit.KindWhitespace},
				{raw: `B'1010'`, kind: dialect_kit.KindString},
				{raw: ",", kind: dialect_kit.KindPunctuation},
				{raw: " ", kind: dialect_kit.KindWhitespace},
				{raw: `X'deadbeef'`, kind: dialect_kit.KindString},
				{raw: ",", kind: dialect_kit.KindPunctuation},
				{raw: " ", kind: dialect_kit.KindWhitespace},
				{raw: `N'text'`, kind: dialect_kit.KindString},
				{raw: ",", kind: dialect_kit.KindPunctuation},
				{raw: " ", kind: dialect_kit.KindWhitespace},
				{raw: `"col"`, kind: dialect_kit.KindQuotedIdentifier},
				{raw: ",", kind: dialect_kit.KindPunctuation},
				{raw: " ", kind: dialect_kit.KindWhitespace},
				{raw: `"a""b"`, kind: dialect_kit.KindQuotedIdentifier},
				{raw: ",", kind: dialect_kit.KindPunctuation},
				{raw: " ", kind: dialect_kit.KindWhitespace},
				{raw: `"select"`, kind: dialect_kit.KindQuotedIdentifier},
			},
		},
		{
			name:  "parameters, casts, array slices and dollar in identifiers",
			input: `SELECT val::text, arr[1:2], foo$bar FROM t WHERE id = $1 AND tag = :name`,
			want: []expectedToken{
				{raw: "SELECT", kind: dialect_kit.KindWord},
				{raw: " ", kind: dialect_kit.KindWhitespace},
				{raw: "val", kind: dialect_kit.KindWord},
				{raw: "::", kind: dialect_kit.KindPunctuation},
				{raw: "text", kind: dialect_kit.KindWord},
				{raw: ",", kind: dialect_kit.KindPunctuation},
				{raw: " ", kind: dialect_kit.KindWhitespace},
				{raw: "arr", kind: dialect_kit.KindWord},
				{raw: "[", kind: dialect_kit.KindPunctuation},
				{raw: "1", kind: dialect_kit.KindNumber},
				{raw: ":", kind: dialect_kit.KindPunctuation},
				{raw: "2", kind: dialect_kit.KindNumber},
				{raw: "]", kind: dialect_kit.KindPunctuation},
				{raw: ",", kind: dialect_kit.KindPunctuation},
				{raw: " ", kind: dialect_kit.KindWhitespace},
				{raw: "foo$bar", kind: dialect_kit.KindWord},
				{raw: " ", kind: dialect_kit.KindWhitespace},
				{raw: "FROM", kind: dialect_kit.KindWord},
				{raw: " ", kind: dialect_kit.KindWhitespace},
				{raw: "t", kind: dialect_kit.KindWord},
				{raw: " ", kind: dialect_kit.KindWhitespace},
				{raw: "WHERE", kind: dialect_kit.KindWord},
				{raw: " ", kind: dialect_kit.KindWhitespace},
				{raw: "id", kind: dialect_kit.KindWord},
				{raw: " ", kind: dialect_kit.KindWhitespace},
				{raw: "=", kind: dialect_kit.KindPunctuation},
				{raw: " ", kind: dialect_kit.KindWhitespace},
				{raw: "$1", kind: dialect_kit.KindParameter},
				{raw: " ", kind: dialect_kit.KindWhitespace},
				{raw: "AND", kind: dialect_kit.KindWord},
				{raw: " ", kind: dialect_kit.KindWhitespace},
				{raw: "tag", kind: dialect_kit.KindWord},
				{raw: " ", kind: dialect_kit.KindWhitespace},
				{raw: "=", kind: dialect_kit.KindPunctuation},
				{raw: " ", kind: dialect_kit.KindWhitespace},
				{raw: ":name", kind: dialect_kit.KindParameter},
			},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			tokens, err := dialect_kit.ScanTokens(rules, testCase.input)
			require.NoError(t, err)
			assertTokensCoverInput(t, testCase.input, tokens)
			assertTokenSequence(t, tokens, testCase.want)
		})
	}

	tokens, err := dialect_kit.ScanTokens(rules, `select "select"`)
	require.NoError(t, err)
	require.Len(t, tokens, 3)
	assert.True(t, tokens[0].IsWord("SELECT"))
	assert.False(t, tokens[2].IsWord("SELECT"))
}

func TestScanTokensSQLite(t *testing.T) {
	t.Parallel()

	rules := dialect_engine_sqlite.New().Info().Lexical

	tests := []struct {
		name  string
		input string
		want  []expectedToken
	}{
		{
			name:  "backticks, brackets, double quotes and blob literals",
			input: "SELECT `my``col`, [my]]col], \"col\", X'01AB', x'ff', 'it''s'",
			want: []expectedToken{
				{raw: "SELECT", kind: dialect_kit.KindWord},
				{raw: " ", kind: dialect_kit.KindWhitespace},
				{raw: "`my``col`", kind: dialect_kit.KindQuotedIdentifier},
				{raw: ",", kind: dialect_kit.KindPunctuation},
				{raw: " ", kind: dialect_kit.KindWhitespace},
				{raw: "[my]]col]", kind: dialect_kit.KindQuotedIdentifier},
				{raw: ",", kind: dialect_kit.KindPunctuation},
				{raw: " ", kind: dialect_kit.KindWhitespace},
				{raw: `"col"`, kind: dialect_kit.KindQuotedIdentifier},
				{raw: ",", kind: dialect_kit.KindPunctuation},
				{raw: " ", kind: dialect_kit.KindWhitespace},
				{raw: "X'01AB'", kind: dialect_kit.KindString},
				{raw: ",", kind: dialect_kit.KindPunctuation},
				{raw: " ", kind: dialect_kit.KindWhitespace},
				{raw: "x'ff'", kind: dialect_kit.KindString},
				{raw: ",", kind: dialect_kit.KindPunctuation},
				{raw: " ", kind: dialect_kit.KindWhitespace},
				{raw: "'it''s'", kind: dialect_kit.KindString},
			},
		},
		{
			name:  "positional, numbered and named parameters plus dollar identifier",
			input: "SELECT price$usd FROM items WHERE a = ? AND b = ?1 AND c = :name AND d = @tag AND e = $key",
			want: []expectedToken{
				{raw: "SELECT", kind: dialect_kit.KindWord},
				{raw: " ", kind: dialect_kit.KindWhitespace},
				{raw: "price$usd", kind: dialect_kit.KindWord},
				{raw: " ", kind: dialect_kit.KindWhitespace},
				{raw: "FROM", kind: dialect_kit.KindWord},
				{raw: " ", kind: dialect_kit.KindWhitespace},
				{raw: "items", kind: dialect_kit.KindWord},
				{raw: " ", kind: dialect_kit.KindWhitespace},
				{raw: "WHERE", kind: dialect_kit.KindWord},
				{raw: " ", kind: dialect_kit.KindWhitespace},
				{raw: "a", kind: dialect_kit.KindWord},
				{raw: " ", kind: dialect_kit.KindWhitespace},
				{raw: "=", kind: dialect_kit.KindPunctuation},
				{raw: " ", kind: dialect_kit.KindWhitespace},
				{raw: "?", kind: dialect_kit.KindParameter},
				{raw: " ", kind: dialect_kit.KindWhitespace},
				{raw: "AND", kind: dialect_kit.KindWord},
				{raw: " ", kind: dialect_kit.KindWhitespace},
				{raw: "b", kind: dialect_kit.KindWord},
				{raw: " ", kind: dialect_kit.KindWhitespace},
				{raw: "=", kind: dialect_kit.KindPunctuation},
				{raw: " ", kind: dialect_kit.KindWhitespace},
				{raw: "?1", kind: dialect_kit.KindParameter},
				{raw: " ", kind: dialect_kit.KindWhitespace},
				{raw: "AND", kind: dialect_kit.KindWord},
				{raw: " ", kind: dialect_kit.KindWhitespace},
				{raw: "c", kind: dialect_kit.KindWord},
				{raw: " ", kind: dialect_kit.KindWhitespace},
				{raw: "=", kind: dialect_kit.KindPunctuation},
				{raw: " ", kind: dialect_kit.KindWhitespace},
				{raw: ":name", kind: dialect_kit.KindParameter},
				{raw: " ", kind: dialect_kit.KindWhitespace},
				{raw: "AND", kind: dialect_kit.KindWord},
				{raw: " ", kind: dialect_kit.KindWhitespace},
				{raw: "d", kind: dialect_kit.KindWord},
				{raw: " ", kind: dialect_kit.KindWhitespace},
				{raw: "=", kind: dialect_kit.KindPunctuation},
				{raw: " ", kind: dialect_kit.KindWhitespace},
				{raw: "@tag", kind: dialect_kit.KindParameter},
				{raw: " ", kind: dialect_kit.KindWhitespace},
				{raw: "AND", kind: dialect_kit.KindWord},
				{raw: " ", kind: dialect_kit.KindWhitespace},
				{raw: "e", kind: dialect_kit.KindWord},
				{raw: " ", kind: dialect_kit.KindWhitespace},
				{raw: "=", kind: dialect_kit.KindPunctuation},
				{raw: " ", kind: dialect_kit.KindWhitespace},
				{raw: "$key", kind: dialect_kit.KindParameter},
			},
		},
		{
			name:  "non-nesting block comments close on first closer",
			input: "/* outer /* inner */ SELECT 1 -- end",
			want: []expectedToken{
				{raw: "/* outer /* inner */", kind: dialect_kit.KindComment},
				{raw: " ", kind: dialect_kit.KindWhitespace},
				{raw: "SELECT", kind: dialect_kit.KindWord},
				{raw: " ", kind: dialect_kit.KindWhitespace},
				{raw: "1", kind: dialect_kit.KindNumber},
				{raw: " ", kind: dialect_kit.KindWhitespace},
				{raw: "-- end", kind: dialect_kit.KindComment},
			},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			tokens, err := dialect_kit.ScanTokens(rules, testCase.input)
			require.NoError(t, err)
			assertTokensCoverInput(t, testCase.input, tokens)
			assertTokenSequence(t, tokens, testCase.want)
		})
	}
}

func TestScanTokensErrors(t *testing.T) {
	t.Parallel()

	pgRules := dialect_engine_postgres.New().Info().Lexical
	sqliteRules := dialect_engine_sqlite.New().Info().Lexical

	tests := []struct {
		sentinel error
		name     string
		input    string
		rules    dialect_kit.Rules
		line     int
		column   int
	}{
		{
			name:     "unterminated single-quoted string",
			rules:    pgRules,
			input:    "SELECT\n  'unclosed",
			sentinel: dialect_kit.ErrUnterminatedString,
			line:     2,
			column:   3,
		},
		{
			name:     "unterminated double-quoted identifier",
			rules:    pgRules,
			input:    `SELECT "unclosed`,
			sentinel: dialect_kit.ErrUnterminatedQuotedIdentifier,
			line:     1,
			column:   8,
		},
		{
			name:     "unterminated nested block comment in postgres",
			rules:    pgRules,
			input:    "SELECT /* outer /* inner */",
			sentinel: dialect_kit.ErrUnterminatedComment,
			line:     1,
			column:   8,
		},
		{
			name:     "unterminated dollar-quoted string",
			rules:    pgRules,
			input:    "SELECT $body$missing closer",
			sentinel: dialect_kit.ErrUnterminatedDollarQuote,
			line:     1,
			column:   8,
		},
		{
			name:     "unterminated bracket identifier in sqlite",
			rules:    sqliteRules,
			input:    "SELECT [unclosed",
			sentinel: dialect_kit.ErrUnterminatedQuotedIdentifier,
			line:     1,
			column:   8,
		},
		{
			name:     "unterminated backtick identifier in sqlite",
			rules:    sqliteRules,
			input:    "SELECT `unclosed",
			sentinel: dialect_kit.ErrUnterminatedQuotedIdentifier,
			line:     1,
			column:   8,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			tokens, err := dialect_kit.ScanTokens(testCase.rules, testCase.input)
			require.Nil(t, tokens)
			require.ErrorIs(t, err, dialect_kit.ErrMalformed)
			require.ErrorIs(t, err, testCase.sentinel)

			var lexicalErr *dialect_kit.LexicalError
			require.True(t, errors.As(err, &lexicalErr))
			assert.Equal(t, testCase.line, lexicalErr.Line)
			assert.Equal(t, testCase.column, lexicalErr.Column)
			assert.NotEmpty(t, lexicalErr.Excerpt)

			scanner := dialect_kit.NewScanner(testCase.rules, testCase.input)
			for {
				_, ok := scanner.Next()
				if !ok {
					break
				}
			}
			require.ErrorIs(t, scanner.Err(), testCase.sentinel)
		})
	}
}

func TestScanTokensEmptyBOMAndHugeInput(t *testing.T) {
	t.Parallel()

	pgRules := dialect_engine_postgres.New().Info().Lexical

	t.Run("empty input", func(t *testing.T) {
		t.Parallel()

		tokens, err := dialect_kit.ScanTokens(pgRules, "")
		require.NoError(t, err)
		require.Empty(t, tokens)
	})

	t.Run("utf8 bom prefix", func(t *testing.T) {
		t.Parallel()

		input := "\uFEFFSELECT 1"
		tokens, err := dialect_kit.ScanTokens(pgRules, input)
		require.NoError(t, err)
		assertTokensCoverInput(t, input, tokens)
		assertTokenSequence(t, tokens, []expectedToken{
			{raw: "\uFEFF", kind: dialect_kit.KindWhitespace},
			{raw: "SELECT", kind: dialect_kit.KindWord},
			{raw: " ", kind: dialect_kit.KindWhitespace},
			{raw: "1", kind: dialect_kit.KindNumber},
		})
	})

	t.Run("huge input full scan and bounded streaming scan", func(t *testing.T) {
		t.Parallel()

		const pairCount = 5000
		var builder strings.Builder
		builder.Grow(pairCount * 24)
		builder.WriteString("SELECT ")
		for index := range pairCount {
			if index > 0 {
				builder.WriteString(", ")
			}
			builder.WriteString("$1::text /* c */")
		}
		input := builder.String()

		tokens, err := dialect_kit.ScanTokens(pgRules, input)
		require.NoError(t, err)
		assertTokensCoverInput(t, input, tokens)

		expectedCount := 2 + pairCount*5 + (pairCount-1)*2
		require.Len(t, tokens, expectedCount)

		const sampleLimit = 10
		scanner := dialect_kit.NewScanner(pgRules, input)
		significant := make([]dialect_kit.LexicalToken, 0, sampleLimit)
		for len(significant) < sampleLimit {
			token, ok := scanner.NextSignificant()
			require.True(t, ok)
			require.False(t, token.Kind.IsNoise())
			significant = append(significant, token)
		}
		require.NoError(t, scanner.Err())
		assert.Greater(t, scanner.Offset(), 0)
		assert.Less(t, scanner.Offset(), len(input))
		assert.True(t, significant[0].IsWord("SELECT"))
		assert.Equal(t, dialect_kit.KindParameter, significant[1].Kind)
		assert.Equal(t, "$1", significant[1].Raw)
	})
}

func TestNewScannerLookaheadAndExecutableComments(t *testing.T) {
	t.Parallel()

	rules := dialect_kit.Rules{
		Comments: dialect_kit.CommentRules{
			ExecutableComments: true,
		},
	}

	input := "  -- ignore\n/*!40101 SET NAMES utf8 */ SELECT 1"
	scanner := dialect_kit.NewScanner(rules, input)

	offset := scanner.SkipNoise()
	require.NoError(t, scanner.Err())
	assert.Equal(t, strings.Index(input, "/*!"), offset)

	lookahead := *scanner
	peeked, ok := lookahead.NextSignificant()
	require.True(t, ok)
	assert.Equal(t, dialect_kit.KindExecutableComment, peeked.Kind)
	assert.False(t, peeked.Kind.IsNoise())

	first, ok := scanner.NextSignificant()
	require.True(t, ok)
	assert.Equal(t, peeked, first)

	second, ok := scanner.NextSignificant()
	require.True(t, ok)
	assert.True(t, second.IsWord("SELECT"))
	require.NoError(t, scanner.Err())
}
