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

package minibq_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/sdk/dialect"
	"seagull.sh/seagull/sdk/dialect/dialect_ast"
	"seagull.sh/seagull/sdk/dialect/dialect_kit"
	"seagull.sh/seagull/tests/externalengine/minibq"
)

type foreignStatement struct{}

func (foreignStatement) IsParsedStatement() {}

func port() *minibq.Dialect {
	return &minibq.Dialect{}
}

func parse(t *testing.T, sql string) dialect_ast.ParsedStatement {
	t.Helper()
	statements, err := port().ParseStatements(t.Context(), sql)
	require.NoError(t, err)
	require.Len(t, statements, 1)
	return statements[0]
}

func TestInfoIsComplete(t *testing.T) {
	info := port().Info()

	assert.Empty(t, dialect_kit.InfoProblems(&info))
	assert.Equal(t, minibq.Name, minibq.New().Info().Name)
}

func TestParseStatementsRefusesWhatTheGrammarLacks(t *testing.T) {
	testCases := []struct {
		name string
		sql  string
	}{
		{name: "an unterminated name", sql: "SELECT `id FROM users"},
		{name: "an unexpected character", sql: "SELECT id FROM users WHERE id > @id"},
		{name: "an unknown statement", sql: "DELETE FROM users"},
		{name: "a missing table keyword", sql: "CREATE users (id INT64)"},
		{name: "a column without a type", sql: "CREATE TABLE users (id)"},
		{name: "a NOT without NULL", sql: "CREATE TABLE users (id INT64 NOT)"},
		{name: "a select list without a name", sql: "SELECT 1 FROM users"},
		{name: "a select without FROM", sql: "SELECT id users"},
		{name: "a select without a table", sql: "SELECT id FROM @table"},
		{name: "a comparison without a parameter", sql: "SELECT id FROM users WHERE id = name"},
		{name: "a comparison without equals", sql: "SELECT id FROM users WHERE id @id"},
		{name: "a comparison without a column", sql: "SELECT id FROM users WHERE @id = id"},
		{name: "an insert without INTO", sql: "INSERT users (id) VALUES (@id)"},
		{name: "an insert without a table", sql: "INSERT INTO (id) VALUES (@id)"},
		{name: "an insert without a column list", sql: "INSERT INTO users VALUES (@id)"},
		{name: "an insert column list without a name", sql: "INSERT INTO users (@id) VALUES (@id)"},
		{name: "an insert without VALUES", sql: "INSERT INTO users (id) (@id)"},
		{name: "an insert value that is no parameter", sql: "INSERT INTO users (id) VALUES (1)"},
		{name: "an insert with too few values", sql: "INSERT INTO users (id, name) VALUES (@id)"},
		{name: "tokens after the statement", sql: "SELECT id FROM users users"},
		{name: "an unterminated string", sql: "SELECT id FROM users WHERE id = 'x"},
		{name: "a string where a parameter belongs", sql: "SELECT id FROM users WHERE id = 'it''s'"},
		{name: "a double-quoted string where a parameter belongs", sql: `SELECT id FROM users WHERE id = "x"`},
		{name: "a character outside the grammar", sql: "SELECT id FROM users WHERE id \u2260 @id"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := port().ParseStatements(t.Context(), testCase.sql)

			require.Error(t, err)
		})
	}
}

func TestParseStatementsStopsOnceTheContextIsDone(t *testing.T) {
	ctx, cancel := context.WithCancelCause(t.Context())
	cause := errors.New("stopped")
	cancel(cause)

	_, err := port().ParseStatements(ctx, "SELECT id FROM users;")

	require.ErrorIs(t, err, cause)
}

func TestApplyDDLCreatesTheTable(t *testing.T) {
	change, err := port().ApplyDDL(t.Context(), nil, parse(t, "create table `users` (id int64 not null, name STRING, -- a comment\n score NUMERIC)"))

	require.NoError(t, err)
	created := change.CreatedTable()
	require.NotNil(t, created)
	assert.Equal(t, "users", created.Table.Name)
	require.Len(t, created.Columns, 3)
	assert.False(t, created.Columns[0].Nullable)
	assert.Equal(t, dialect.TypeCategoryInteger, created.Columns[0].SQLType.Category)
	assert.True(t, created.Columns[1].Nullable)
	assert.Equal(t, dialect.TypeCategoryDecimal, created.Columns[2].SQLType.Category)
}

func TestParseStatementsReadsUnicodeAndEscapedNames(t *testing.T) {
	change, err := port().ApplyDDL(t.Context(), nil, parse(t, "CREATE TABLE caf\u00e9 (`na``me` STRING, \u00e9t\u00e9 INT64)"))

	require.NoError(t, err)
	created := change.CreatedTable()
	require.NotNil(t, created)
	assert.Equal(t, "caf\u00e9", created.Table.Name)
	require.Len(t, created.Columns, 2)
	assert.Equal(t, "na`me", created.Columns[0].Name)
	assert.Equal(t, "\u00e9t\u00e9", created.Columns[1].Name)
}

func TestApplyDDLIgnoresAQuery(t *testing.T) {
	change, err := port().ApplyDDL(t.Context(), nil, parse(t, "SELECT id FROM users"))

	require.NoError(t, err)
	assert.Nil(t, change)
}

func TestTheDialectRefusesAnotherDialectsStatement(t *testing.T) {
	foreign := dialect_ast.ParsedStatement{Raw: foreignStatement{}, Location: 0, Length: 0}

	_, applyErr := port().ApplyDDL(t.Context(), nil, foreign)
	_, analyseErr := port().AnalyseQuery(t.Context(), nil, foreign)

	require.ErrorIs(t, applyErr, dialect_kit.ErrForeignStatement)
	require.ErrorIs(t, analyseErr, dialect_kit.ErrForeignStatement)
}

func TestAnalyseQueryRefusesDDL(t *testing.T) {
	_, err := port().AnalyseQuery(t.Context(), nil, parse(t, "CREATE TABLE users (id INT64)"))

	require.Error(t, err)
}

func TestTheDialectStopsOnceTheContextIsDone(t *testing.T) {
	statement := parse(t, "SELECT id FROM users")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, applyErr := port().ApplyDDL(ctx, nil, statement)
	_, analyseErr := port().AnalyseQuery(ctx, nil, statement)

	require.ErrorIs(t, applyErr, context.Canceled)
	require.ErrorIs(t, analyseErr, context.Canceled)
}

func TestTheTypeSystem(t *testing.T) {
	engine := port()
	integer := engine.NormaliseTypeName("int64")
	float := engine.NormaliseTypeName("FLOAT64")
	text := engine.NormaliseTypeName("STRING")

	assert.Equal(t, dialect.TypeCategoryUnknown, engine.NormaliseTypeName("GEOGRAPHY").Category)
	assert.Equal(t, float, engine.PromoteType(integer, float))
	assert.True(t, engine.CanImplicitCast(integer, float))
	assert.False(t, engine.CanImplicitCast(text, integer))
	assert.Equal(t, dialect.TypeCategoryBoolean, engine.CoreTypes().Boolean.Category)
	assert.Contains(t, engine.BuiltinTypes().Types, "TIMESTAMP")
	assert.Contains(t, engine.BuiltinFunctions().Functions, "LENGTH")
	assert.Nil(t, engine.TableValuedFunctionColumns("unnest"))
	_, _, binary := engine.BinaryResult("+", integer, integer)
	_, _, unary := engine.UnaryResult("-", integer)
	assert.False(t, binary)
	assert.False(t, unary)
}

func TestAnalyseQueryDescribesASelect(t *testing.T) {
	analysis, err := port().AnalyseQuery(t.Context(), nil, parse(t, "SELECT id, name FROM users WHERE id = @id;"))

	require.NoError(t, err)
	assert.True(t, analysis.ReadOnly)
	require.Len(t, analysis.OutputColumns, 2)
	require.Len(t, analysis.ParameterReferences, 1)
	assert.Equal(t, "id", analysis.ParameterReferences[0].Name)
	assert.Equal(t, 1, analysis.ParameterReferences[0].Number)
	require.Len(t, analysis.Spans.Placeholders, 1)
	assert.Equal(t, dialect_ast.Span{Start: 38, End: 41}, analysis.Spans.Placeholders[0].Span)
	assert.Equal(t, dialect_ast.Span{Start: 41, End: 42}, analysis.Spans.Terminator)
	assert.Equal(t, dialect_ast.Span{Start: 6, End: 15}, analysis.Spans.Projection)
}

func TestAnalyseQueryDescribesAnInsert(t *testing.T) {
	analysis, err := port().AnalyseQuery(t.Context(), nil, parse(t, "INSERT INTO users (id, name) VALUES (@id, @name)"))

	require.NoError(t, err)
	assert.Equal(t, dialect.DataChangeInsert, analysis.DataChange)
	assert.Equal(t, []string{"id", "name"}, analysis.InsertColumns)
	require.Len(t, analysis.Spans.Values, 1)
	assert.Equal(t, dialect_ast.Span{Start: 36, End: 48}, analysis.Spans.Values[0].Span)
	assert.Len(t, analysis.Spans.Placeholders, 2)
}
