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

package fuzzaccept

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/testkit/engineprofile"
)

func seedIndex(t *testing.T, engine, statement string) byte {
	t.Helper()
	for _, seed := range Seeds(engine) {
		model, ok := Decode(engine, seed)
		require.True(t, ok)
		if model.Candidate(nil).SQL == statement {
			return model.SeedIndex
		}
	}
	require.Failf(t, "no seed", "%s has no seed %q", engine, statement)
	return 0
}

func TestMutationsWriteTheGrammarChanges(t *testing.T) {
	t.Parallel()

	const insert = "INSERT INTO c (id, v) VALUES (?, ?)"
	cases := []struct {
		name     string
		engine   string
		seed     string
		want     string
		mutation Mutation
	}{
		{name: "drop a comma", engine: engineprofile.SQLite, seed: insert, want: "INSERT INTO c (id v) VALUES (?, ?)", mutation: Mutation{Operator: 0, Position: 0, Choice: 0}},
		{name: "double a comma", engine: engineprofile.SQLite, seed: insert, want: "INSERT INTO c (id, v) VALUES (?,, ?)", mutation: Mutation{Operator: 1, Position: 1, Choice: 0}},
		{name: "drop a parenthesis", engine: engineprofile.SQLite, seed: insert, want: "INSERT INTO c (id, v VALUES (?, ?)", mutation: Mutation{Operator: 2, Position: 0, Choice: 1}},
		{name: "add a parenthesis", engine: engineprofile.SQLite, seed: insert, want: "INSERT INTO c (id, v) VALUES (?, ?))", mutation: Mutation{Operator: 3, Position: 5, Choice: 1}},
		{name: "drop INTO", engine: engineprofile.SQLite, seed: insert, want: "INSERT c (id, v) VALUES (?, ?)", mutation: Mutation{Operator: 4, Position: 0, Choice: 0}},
		{name: "DEFAULT VALUES", engine: engineprofile.SQLite, seed: insert, want: "INSERT INTO c (id, v) DEFAULT VALUES", mutation: Mutation{Operator: 5, Position: 0, Choice: 4}},
		{name: "no source", engine: engineprofile.SQLite, seed: insert, want: "INSERT INTO c (id, v)", mutation: Mutation{Operator: 5, Position: 0, Choice: 5}},
		{name: "a TABLE source", engine: engineprofile.SQLite, seed: insert, want: "INSERT INTO c (id, v) TABLE a", mutation: Mutation{Operator: 5, Position: 0, Choice: 2}},
		{name: "an empty column list", engine: engineprofile.SQLite, seed: insert, want: "INSERT INTO c () VALUES (?, ?)", mutation: Mutation{Operator: 6, Position: 0, Choice: 0}},
		{name: "a trailing comma after the rows", engine: engineprofile.SQLite, seed: insert, want: "INSERT INTO c (id, v) VALUES (?, ?),", mutation: Mutation{Operator: 7, Position: 0, Choice: 2}},
		{name: "a stray word", engine: engineprofile.SQLite, seed: insert, want: "INSERT INTO c (id, v) VALUES (?, ?) garbage", mutation: Mutation{Operator: 8, Position: 1, Choice: 0}},
		{name: "an alias", engine: engineprofile.SQLite, seed: insert, want: "INSERT INTO c AS z (id, v) VALUES (?, ?)", mutation: Mutation{Operator: 9, Position: 0, Choice: 0}},
		{name: "no placeholder", engine: engineprofile.Postgres, seed: "INSERT INTO c (id, v) VALUES ($1, $2)", want: "INSERT INTO c (id, v) VALUES (1, $1)", mutation: Mutation{Operator: 12, Position: 0, Choice: 0}},
		{name: "a placeholder", engine: engineprofile.ClickHouse, seed: "INSERT INTO c VALUES (1, 'x'), (2, 'y')", want: "INSERT INTO c VALUES (1, {p1:String}), (2, 'y')", mutation: Mutation{Operator: 11, Position: 0, Choice: 1}},
		{name: "a conflict clause", engine: engineprofile.SQLite, seed: insert, want: insert + " ON CONFLICT (id) DO UPDATE SET v = excluded.v", mutation: Mutation{Operator: 13, Position: 0, Choice: 2}},
		{name: "the TABLE shorthand", engine: engineprofile.Postgres, seed: "SELECT * FROM a WHERE a.id = $1", want: "TABLE a WHERE a.id = $1", mutation: Mutation{Operator: 15, Position: 0, Choice: 0}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			index := seedIndex(t, testCase.engine, testCase.seed)
			model, ok := Decode(testCase.engine, encode(index, []Mutation{testCase.mutation}))
			require.True(t, ok)
			assert.Equal(t, testCase.want, model.Candidates()[0].SQL)
			assert.True(t, strings.HasPrefix(Describe(model.mutations), model.mutations[0].String()))
		})
	}
}
