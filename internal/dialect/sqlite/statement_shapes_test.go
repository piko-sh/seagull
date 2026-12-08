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

package sqlite

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/dialect/dialectkit"
	"seagull.sh/seagull/internal/fault"
)

func TestAnalyseQueryRefusesStatementShapesSQLiteRefuses(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		sql       string
		wantToken string
	}{
		{name: "a doubled comma in a row", sql: "INSERT INTO users VALUES (1,, 'x', 'y')", wantToken: ","},
		{name: "a trailing comma in a row", sql: "INSERT INTO users (id, name) VALUES (?, ?,)", wantToken: ")"},
		{name: "an empty row", sql: "INSERT INTO users VALUES ()", wantToken: ")"},
		{name: "two literals side by side", sql: "INSERT INTO users (id, name) VALUES (1 'x')", wantToken: "'x'"},
		{name: "two parameters side by side", sql: "INSERT INTO users (id, name) VALUES (?, ? ?)", wantToken: "?"},
		{name: "a short row without a column list", sql: "INSERT INTO users VALUES (1, 'x')", wantToken: "("},
		{name: "a long row without a column list", sql: "INSERT INTO users VALUES (1, 'x', 'y', 'z')", wantToken: "("},
		{name: "a narrow SELECT without a column list", sql: "INSERT INTO users SELECT 1", wantToken: "SELECT"},
		{name: "DEFAULT without VALUES", sql: "INSERT INTO users DEFAULT", wantToken: ""},
		{name: "DEFAULT VALUES after a column list", sql: "INSERT INTO users (id) DEFAULT VALUES", wantToken: "DEFAULT"},
		{name: "an upsert after DEFAULT VALUES", sql: "INSERT INTO users DEFAULT VALUES ON CONFLICT DO NOTHING", wantToken: "ON"},
		{name: "an upsert after the last source of a FROM", sql: "INSERT INTO users SELECT id, name, email FROM users ON CONFLICT DO NOTHING", wantToken: "ON"},
		{name: "an upsert after a comma join", sql: "INSERT INTO posts SELECT p.id, u.id, p.title, p.body FROM posts AS p, users AS u ON CONFLICT DO NOTHING", wantToken: "ON"},
		{name: "a word after an upsert assignment", sql: "INSERT INTO users (id, name) VALUES (?, ?) ON CONFLICT (id) DO UPDATE SET name = excluded.name garbage", wantToken: "garbage"},
		{name: "a parenthesis after an upsert assignment", sql: "INSERT INTO users (id, name) VALUES (?, ?) ON CONFLICT (id) DO UPDATE SET name = excluded.name (", wantToken: "("},
		{name: "two values without an operator", sql: "INSERT INTO users (id, name) VALUES (?, ?) ON CONFLICT (id) DO UPDATE SET name = excluded.name excluded.id", wantToken: "excluded"},
		{name: "an assignment with no column", sql: "INSERT INTO users (id, name) VALUES (?, ?) ON CONFLICT (id) DO UPDATE SET = excluded.name", wantToken: "="},
		{name: "a word before the assigned column", sql: "INSERT INTO users (id, name) VALUES (?, ?) ON CONFLICT (id) DO UPDATE SET z name = excluded.name", wantToken: "name"},
		{name: "an assignment with no value", sql: "UPDATE users SET name = WHERE id = 1", wantToken: "WHERE"},
		{name: "a bare UPDATE alias", sql: "UPDATE users u SET name = ? WHERE u.id = 1", wantToken: "u"},
		{name: "a bare DELETE alias", sql: "DELETE FROM users u WHERE u.id = 1", wantToken: "u"},
		{name: "AS with no alias after a FROM table", sql: "SELECT users.id FROM users AS", wantToken: ""},
		{name: "AS with no alias after a derived table", sql: "SELECT x.id FROM (SELECT id FROM users) AS", wantToken: ""},
		{name: "a stray word before a CREATE TABLE query", sql: "garbage CREATE TABLE t AS SELECT id FROM users", wantToken: "garbage"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			err := analyseQueryError(t, testCase.sql)

			require.ErrorIs(t, err, fault.ErrParse)
			var parseError *dialectkit.ParseError
			require.ErrorAs(t, err, &parseError)
			assert.Equal(t, testCase.wantToken, parseError.Token)
		})
	}
}

func TestAnalyseQueryAcceptsStatementShapesSQLiteAccepts(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name string
		sql  string
	}{
		{name: "full rows without a column list", sql: "INSERT INTO users VALUES (1, 'x', 'y'), (?, lower(?), (SELECT 'z'))"},
		{name: "rows against a column list", sql: "INSERT INTO users (id, name) VALUES (-1, 'x' || ?)"},
		{name: "a SELECT of the table's width", sql: "INSERT INTO users SELECT id, name, email FROM users WHERE true"},
		{name: "a SELECT with a star", sql: "INSERT INTO users SELECT * FROM users"},
		{name: "DEFAULT VALUES", sql: "INSERT INTO users DEFAULT VALUES RETURNING id"},
		{name: "an upsert after a join constraint", sql: "INSERT INTO posts SELECT p.id, u.id, p.title, p.body FROM posts AS p JOIN users AS u ON u.id = p.user_id ON CONFLICT DO NOTHING"},
		{name: "an upsert after a WHERE", sql: "INSERT INTO users SELECT id, name, email FROM users WHERE true ON CONFLICT (id) DO NOTHING"},
		{name: "an upsert assignment and its WHERE", sql: "INSERT INTO users AS u (id, name) VALUES (?, ?) ON CONFLICT (id) DO UPDATE SET name = u.name || excluded.name, email = CASE WHEN ? THEN NULL ELSE u.email END WHERE u.id > 0"},
		{name: "a row assignment", sql: "UPDATE users SET (name, email) = (?, ?) WHERE id = ?"},
		{name: "an UPDATE alias after AS", sql: "UPDATE users AS u SET name = ? WHERE u.id = 1"},
		{name: "a DELETE alias after AS", sql: "DELETE FROM users AS u WHERE u.id = 1"},
		{name: "an index hint after the UPDATE target", sql: "UPDATE users NOT INDEXED SET name = ?"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			analysis := analyseQuery(t, newSQLiteCatalogue(), testCase.sql)

			assert.NotNil(t, analysis)
		})
	}
}

func TestAnalyseQueryWarnsOfAnUnknownConflictTarget(t *testing.T) {
	t.Parallel()

	analysis := analyseQuery(t, newSQLiteCatalogue(), "INSERT INTO users (id, name) VALUES (?, ?) ON CONFLICT (nope, id COLLATE NOCASE) DO NOTHING")

	require.Len(t, analysis.Warnings, 1)
	assert.Equal(t, `unknown column "nope" in table "users"`, analysis.Warnings[0].Message)
}
