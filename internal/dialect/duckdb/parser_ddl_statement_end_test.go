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

package duckdb

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/dialect/dialectkit"
)

func TestDDLStatementsEndWhereTheirGrammarDoes(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name     string
		sql      string
		wantNear string
	}{
		{name: "a drop with a stray word", sql: "DROP TABLE w bogus", wantNear: "bogus"},
		{name: "an index with a stray word", sql: "CREATE INDEX wi ON w (id) bogus", wantNear: "bogus"},
		{name: "a sequence with a stray word", sql: "CREATE SEQUENCE s START 1 bogus", wantNear: "bogus"},
		{name: "an extension loaded with a stray word", sql: "LOAD httpfs bogus", wantNear: "bogus"},
		{name: "several tables dropped at once", sql: "DROP TABLE a, b", wantNear: ","},
		{name: "a partial index", sql: "CREATE INDEX wi ON w (id) WHERE id > 0", wantNear: "WHERE"},
		{name: "an extension installed", sql: "INSTALL h3 FROM community VERSION 'v1'"},
		{name: "a sequence's options", sql: "CREATE SEQUENCE s START WITH -1 INCREMENT BY -1 MINVALUE -10 NO MAXVALUE CYCLE"},
		{name: "a type named by a STRUCT", sql: "CREATE TYPE meta AS STRUCT(priority INTEGER, tags VARCHAR[])"},
		{name: "a view dropped with CASCADE", sql: "DROP VIEW IF EXISTS v CASCADE"},
		{name: "an index dropped with CASCADE", sql: "DROP INDEX IF EXISTS wi CASCADE"},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			engine := New()
			statements, err := engine.ParseStatements(t.Context(), testCase.sql)
			require.NoError(t, err)
			require.Len(t, statements, 1)

			_, err = engine.ApplyDDL(t.Context(), nil, statements[0])

			if testCase.wantNear == "" {
				require.NoError(t, err)
				return
			}
			var parseError *dialectkit.ParseError
			require.True(t, errors.As(err, &parseError), "want a parse error, got %v", err)
			assert.Equal(t, testCase.wantNear, parseError.Token)
			assert.Equal(t, "expected the end of the statement", parseError.Message)
		})
	}
}
