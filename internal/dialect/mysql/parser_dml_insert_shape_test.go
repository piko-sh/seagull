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

package mysql

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/dialect/dialectkit"
	"seagull.sh/seagull/internal/sqlmodel"
)

func insertShapeCatalogue() *sqlmodel.Catalogue {
	column := func(name string) sqlmodel.Column {
		return sqlmodel.Column{Name: name, SQLType: sqlmodel.NewIntegerType("int", 32, false)}
	}
	hidden := column("row_key")
	hidden.Hidden = true
	return &sqlmodel.Catalogue{DefaultSchema: "main", Schemas: map[string]*sqlmodel.Schema{"main": {Name: "main", Tables: map[string]*sqlmodel.Table{
		"a": {Name: "a", Schema: "main", Columns: []sqlmodel.Column{column("id"), column("v")}},
		"b": {Name: "b", Schema: "main", Columns: []sqlmodel.Column{column("a_id")}},
		"c": {Name: "c", Schema: "main", Columns: []sqlmodel.Column{column("id"), column("v"), hidden}},
	}}}}
}

func TestInsertShapesMySQLRefuses(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name  string
		sql   string
		token string
	}{
		{name: "doubled comma in a row", sql: "INSERT INTO c VALUES (1,, 'x')", token: ","},
		{name: "doubled comma in a later row", sql: "INSERT INTO c VALUES (1, 'x'), (2,, 'y')", token: ","},
		{name: "trailing comma in a row", sql: "INSERT INTO c (id, v) VALUES (1,)", token: ")"},
		{name: "number beside a string", sql: "INSERT INTO z VALUES (1 'x')", token: "'x'"},
		{name: "string beside a parameter", sql: "INSERT INTO c (id, v) VALUES ('x' ?, 1)", token: "?"},
		{name: "two numbers side by side", sql: "INSERT INTO c (id, v) VALUES (1 2, 3)", token: "2"},
		{name: "short row without a list", sql: "INSERT INTO c VALUES (1)", token: "("},
		{name: "row for an empty list", sql: "INSERT INTO c () VALUES (1)", token: "("},
		{name: "narrow query for an empty list", sql: "INSERT INTO c () SELECT a.id FROM a", token: "SELECT"},
		{name: "narrow parenthesised query for an empty list", sql: "INSERT INTO c () (SELECT a.id FROM a)", token: "("},
		{
			name:  "duplicate key update with a word before =",
			sql:   "INSERT INTO c (id, v) VALUES (?, ?) ON DUPLICATE KEY UPDATE v z = VALUES(v)",
			token: "z",
		},
		{
			name:  "duplicate key update with no = after a qualified column",
			sql:   "INSERT INTO c (id, v) VALUES (?, ?) ON DUPLICATE KEY UPDATE c.v VALUES(v)",
			token: "VALUES",
		},
		{name: "narrow query without a list", sql: "INSERT INTO c SELECT 1", token: "SELECT"},
		{name: "target alias", sql: "INSERT INTO c AS z VALUES (1, 'x')", token: "AS"},
		{name: "target alias before a list", sql: "INSERT INTO c AS z (id, v) SELECT a.id, a.v FROM a", token: "AS"},
		{name: "duplicate key update without assignments", sql: "INSERT INTO c VALUES (1, 'x') ON DUPLICATE KEY UPDATE", token: ""},
		{
			name:  "duplicate key update with a trailing word",
			sql:   "INSERT INTO c (id, v) VALUES (?, ?) ON DUPLICATE KEY UPDATE v = VALUES(v) garbage",
			token: "garbage",
		},
		{
			name:  "duplicate key update with a trailing keyword",
			sql:   "INSERT INTO c (id, v) VALUES (?, ?) AS new ON DUPLICATE KEY UPDATE v = new.v SELECT",
			token: "SELECT",
		},
		{name: "row alias after a parenthesised query", sql: "INSERT INTO c (id, v) (SELECT 1, 'x') AS new ON DUPLICATE KEY UPDATE v = new.v", token: "AS"},
		{name: "row alias after a table query", sql: "INSERT INTO c TABLE a AS new ON DUPLICATE KEY UPDATE v = new.v", token: "AS"},
		{name: "set without assignments", sql: "INSERT INTO c SET", token: ""},
		{name: "set after a column list", sql: "INSERT INTO c (id, v) SET", token: "SET"},
		{name: "as without an alias after a table", sql: "INSERT INTO c WITH x AS (SELECT a.id, a.v FROM a) SELECT x.id, x.v FROM x AS", token: ""},
		{name: "as without an alias after a derived table", sql: "SELECT d.id FROM (SELECT 1 AS id) AS", token: ""},
		{name: "doubled comma in a select list", sql: "INSERT INTO c (id, v) (SELECT 1,, 'x')", token: ","},
	}

	engine := New()
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			statements, err := engine.ParseStatements(t.Context(), testCase.sql)
			require.NoError(t, err)
			require.Len(t, statements, 1)

			analysis, err := engine.AnalyseQuery(t.Context(), insertShapeCatalogue(), statements[0])

			assert.Nil(t, analysis)
			parseError, ok := errors.AsType[*dialectkit.ParseError](err)
			require.True(t, ok, "got %v", err)
			assert.Equal(t, testCase.token, parseError.Token)
		})
	}
}

func TestInsertShapesMySQLTakes(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name string
		sql  string
	}{
		{name: "row of defaults without a list", sql: "INSERT INTO c VALUES ()"},
		{name: "row of defaults for an empty list", sql: "INSERT INTO c () VALUES ()"},
		{name: "full row without a list", sql: "INSERT INTO c VALUES (1, 'x'), (2, 'y')"},
		{name: "adjacent strings concatenate", sql: "INSERT INTO c (id, v) VALUES (1, 'a' 'b')"},
		{name: "unknown table takes any width", sql: "INSERT INTO z VALUES (1)"},
		{name: "query of the table's width", sql: "INSERT INTO c SELECT a.id, a.v FROM a"},
		{name: "star query", sql: "INSERT INTO c SELECT * FROM a"},
		{name: "full row for an empty list", sql: "INSERT INTO c () VALUES (1, 'x'), (2, 'y')"},
		{name: "full query for an empty list", sql: "INSERT INTO c () SELECT a.id, a.v FROM a"},
		{name: "table query for an empty list", sql: "INSERT INTO c () TABLE a"},
		{name: "duplicate key update assigning a qualified column", sql: "INSERT INTO c (id, v) VALUES (?, ?) ON DUPLICATE KEY UPDATE c.v = VALUES(v)"},
		{
			name: "values function inside a duplicate key update subquery",
			sql:  "INSERT INTO c (id, v) VALUES (1, 2) ON DUPLICATE KEY UPDATE v = VALUES(v) + (SELECT COUNT(*) FROM a WHERE a.id <= VALUES(id))",
		},
		{name: "row alias after values", sql: "INSERT INTO c (id, v) VALUES (?, ?) AS new ON DUPLICATE KEY UPDATE v = new.v"},
		{name: "row alias after set", sql: "INSERT INTO c SET id = 1, v = 'x' AS new ON DUPLICATE KEY UPDATE v = new.v"},
		{name: "duplicate key update assigning default", sql: "INSERT INTO c (id, v) VALUES (1, DEFAULT) ON DUPLICATE KEY UPDATE v = DEFAULT"},
		{name: "duplicate key update with two assignments", sql: "INSERT INTO c (id, v) VALUES (?, ?) ON DUPLICATE KEY UPDATE v = VALUES(v), id = id + 1"},
		{name: "query aliasing its table before duplicate key update", sql: "INSERT INTO c SELECT a.id, a.v FROM a AS n ON DUPLICATE KEY UPDATE v = n.v"},
	}

	engine := New()
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			statements, err := engine.ParseStatements(t.Context(), testCase.sql)
			require.NoError(t, err)
			require.Len(t, statements, 1)

			_, err = engine.AnalyseQuery(t.Context(), insertShapeCatalogue(), statements[0])

			assert.NoError(t, err)
		})
	}
}
