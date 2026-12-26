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
	"testing"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/sqlmodel"
)

func TestArgumentReadingQueryPutsPlaceholdersWhereTheBodyReadsAnArgument(t *testing.T) {
	t.Parallel()

	untyped := func(names ...string) []sqlmodel.FunctionArgument {
		arguments := make([]sqlmodel.FunctionArgument, len(names))
		for index, name := range names {
			arguments[index] = sqlmodel.FunctionArgument{Name: name, Type: untypedArgumentType()}
		}
		return arguments
	}
	testCases := []struct {
		name      string
		body      string
		want      string
		arguments []sqlmodel.FunctionArgument
		scalar    bool
	}{
		{name: "each read", body: "SELECT a FROM t WHERE x = Who AND y < \"most\"", arguments: untyped("who", "most"), want: "SELECT a FROM t WHERE x = $1 AND y < $2"},
		{name: "a qualified column of the name", body: "SELECT t.who FROM t WHERE who = 1", arguments: untyped("who"), want: "SELECT t.who FROM t WHERE $1 = 1"},
		{name: "a table and a function of the name", body: "SELECT who.a, who(1) FROM t WHERE a = who", arguments: untyped("who"), want: "SELECT who.a, who(1) FROM t WHERE a = $1"},
		{name: "an alias of the name", body: "SELECT who AS who FROM t", arguments: untyped("who"), want: "SELECT $1 AS who FROM t"},
		{name: "an argument name of the name", body: "SELECT a FROM m(who := who)", arguments: untyped("who"), want: "SELECT a FROM m(who := $1)"},
		{name: "an argument name written with an arrow", body: "SELECT a FROM m(who => who)", arguments: untyped("who"), want: "SELECT a FROM m(who => $1)"},
		{name: "a field of the name", body: "SELECT {who: who} FROM t", arguments: untyped("who"), want: "SELECT {who: $1} FROM t"},
		{name: "a joined column of the name", body: "SELECT 1 FROM t JOIN u USING (who) WHERE a = who", arguments: untyped("who"),
			want: "SELECT 1 FROM t JOIN u USING (who) WHERE a = $1"},
		{name: "a relation of the name", body: "WITH who AS (SELECT 1 AS a) SELECT a FROM t, who WHERE a = who", arguments: untyped("who"),
			want: "WITH who AS (SELECT 1 AS a) SELECT a FROM t, who WHERE a = $1"},
		{name: "a part of the argument", body: "SELECT a FROM t WHERE extract(year FROM who) = a", arguments: untyped("who"),
			want: "SELECT a FROM t WHERE extract(year FROM $1) = a"},
		{name: "a comparison with DISTINCT FROM", body: "SELECT a FROM t WHERE a IS DISTINCT FROM who", arguments: untyped("who"),
			want: "SELECT a FROM t WHERE a IS DISTINCT FROM $1"},
		{name: "a literal of the name", body: "SELECT a FROM t WHERE x = 'who'", arguments: untyped("who"), want: ""},
		{name: "a typed argument", body: "SELECT a FROM t WHERE x = who", arguments: []sqlmodel.FunctionArgument{{Name: "who", Type: coreTypes.Boolean}}, want: ""},
		{name: "a scalar macro", body: "who + 1", arguments: untyped("who"), scalar: true, want: ""},
		{name: "a body of two statements", body: "SELECT who; SELECT who", arguments: untyped("who"), want: ""},
		{name: "no body", body: "", arguments: untyped("who"), want: ""},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			query, reads := New().ArgumentReadingQuery(t.Context(), &sqlmodel.Function{
				Name: "m", BodySQL: testCase.body, Arguments: testCase.arguments, ReturnsSet: !testCase.scalar,
			})
			require.Equal(t, testCase.want, query)
			require.Equal(t, testCase.want != "", reads)
		})
	}

	_, reads := New().ArgumentReadingQuery(t.Context(), nil)
	require.False(t, reads)
}
