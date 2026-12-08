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
	"testing"

	"github.com/stretchr/testify/assert"

	"seagull.sh/seagull/internal/testkit/engineprofile"
)

func TestPlaceholderSpellsEachEnginesParameter(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		engine  string
		want    string
		number  int
		textual bool
	}{
		{name: "a ClickHouse integer", engine: engineprofile.ClickHouse, want: "{p2:Int64}", number: 2, textual: false},
		{name: "a ClickHouse string", engine: engineprofile.ClickHouse, want: "{p1:String}", number: 1, textual: true},
		{name: "a PostgreSQL parameter", engine: engineprofile.Postgres, want: "$3", number: 3, textual: false},
		{name: "a MySQL parameter", engine: engineprofile.MySQL, want: "?", number: 1, textual: true},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, testCase.want, placeholder(testCase.engine, testCase.number, testCase.textual))
		})
	}
}

func TestTokeniseRoundTripsTheStatement(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		source string
	}{
		{name: "a multibyte character", source: "SELECT a.v FROM a WHERE a.v = é"},
		{name: "a doubled quote", source: "SELECT 'it''s' FROM a"},
		{name: "an unterminated string", source: "SELECT 'open"},
		{name: "a quoted identifier", source: `SELECT "a b" FROM a`},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, testCase.source, render(engineprofile.SQLite, tokenise(testCase.source)))
		})
	}
}
