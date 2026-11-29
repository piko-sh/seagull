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
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNaturalAndStreamAreNoAliasWithoutAs(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name    string
		sql     string
		refused bool
	}{
		{name: "NATURAL after a select item", sql: "SELECT 1 NATURAL", refused: true},
		{name: "STREAM after a select item", sql: "SELECT 1 STREAM", refused: true},
		{name: "natural after a column before FROM", sql: "SELECT id natural FROM other", refused: true},
		{name: "natural after a table", sql: "SELECT * FROM other natural", refused: true},
		{name: "stream after a table", sql: "SELECT * FROM other stream", refused: true},
		{name: "natural after AS", sql: "SELECT 1 AS natural"},
		{name: "stream after AS", sql: "SELECT 1 AS stream"},
		{name: "a table aliased stream with AS", sql: "SELECT * FROM other AS stream"},
		{name: "a column named stream", sql: "SELECT stream FROM (SELECT 1 AS stream)"},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			err := analyseError(t, testCase.sql)
			if testCase.refused {
				assert.ErrorContains(t, err, "expected the end of the statement")
				return
			}
			assert.NoError(t, err)
		})
	}
}
