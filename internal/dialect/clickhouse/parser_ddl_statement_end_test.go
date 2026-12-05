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

package clickhouse

import (
	"cmp"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/dialect/dialectkit"
)

func TestDDLStatementsEndWhereTheirGrammarDoes(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name        string
		sql         string
		wantNear    string
		wantMessage string
	}{
		{name: "a drop with a stray word", sql: "DROP TABLE w bogus", wantNear: "bogus"},
		{name: "an index whose expression runs on", sql: "CREATE INDEX wi ON w (id) bogus", wantNear: "bogus"},
		{name: "an ORDER BY that runs on", sql: "CREATE TABLE t (a UInt8) ENGINE = MergeTree ORDER BY a bogus", wantNear: "bogus"},
		{name: "an engine that runs on", sql: "CREATE TABLE t (a UInt8) ENGINE = Memory bogus", wantNear: "bogus"},
		{name: "a view whose query runs on", sql: "CREATE VIEW v AS SELECT id FROM w bogus bogus", wantNear: "bogus"},
		{name: "a view over a malformed query", sql: "CREATE VIEW v AS SELECT id FROM", wantNear: "", wantMessage: "expected an identifier"},
		{name: "a MergeTree and its clauses", sql: "CREATE TABLE t (a UInt8, d Date) ENGINE = MergeTree() PARTITION BY toYYYYMM(d) PRIMARY KEY a ORDER BY (a, d) SAMPLE BY a TTL d + INTERVAL 1 DAY SETTINGS index_granularity = 8192, min_bytes_for_wide_part = 0 COMMENT 'x'"},
		{name: "a skipping index", sql: "CREATE INDEX wi ON w (id) TYPE minmax GRANULARITY 4"},
		{name: "a table cloned from a table function", sql: "CREATE TABLE t AS remote('host', db, w) ENGINE = Memory"},
		{name: "a view with a comment", sql: "CREATE VIEW v AS SELECT id FROM w COMMENT 'recent'"},
		{name: "a drop without delay", sql: "DROP TABLE IF EXISTS w NO DELAY"},
		{name: "a database with a comment", sql: "CREATE DATABASE IF NOT EXISTS d ENGINE = Atomic COMMENT 'x'"},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			_, err := applyDDL(t, testCase.sql)

			if testCase.wantNear == "" && testCase.wantMessage == "" {
				require.NoError(t, err)
				return
			}
			var parseError *dialectkit.ParseError
			require.True(t, errors.As(err, &parseError), "want a parse error, got %v", err)
			assert.Equal(t, testCase.wantNear, parseError.Token)
			assert.Equal(t, cmp.Or(testCase.wantMessage, "expected the end of the statement"), parseError.Message)
		})
	}
}
