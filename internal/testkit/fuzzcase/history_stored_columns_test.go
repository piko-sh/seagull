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

package fuzzcase

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/testkit/engineprofile"
)

func TestStoredColumnHistoryReadsEachEnginesSource(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name     string
		engine   string
		reader   string
		file     bool
		modelled bool
	}{
		{name: "a DuckDB CSV file", engine: engineprofile.DuckDB, reader: "read_csv('input.csv')", file: true, modelled: false},
		{name: "a MySQL TABLE copy", engine: engineprofile.MySQL, reader: "AS TABLE fuzz_declared_input", file: false, modelled: true},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			seeds := storedColumnSeeds(testCase.engine)
			require.NotEmpty(t, seeds)
			for _, seed := range seeds {
				history := storedColumnHistory(testCase.engine, seed)
				require.NotNil(t, history)
				assert.Equal(t, testCase.file, history.File)
				assert.Equal(t, testCase.modelled, history.Modelled)
				statements := history.Statements("input.csv")
				assert.Contains(t, statements[len(statements)-4], testCase.reader)
				scenario := history.schemaHistory(testCase.engine, seed)
				assert.Same(t, history, scenario.StoredColumns)
				assert.Equal(t, statements[1:], scenario.Steps[len(scenario.Steps)-len(statements)+1:])
			}
		})
	}
}

func TestStoredColumnHistoryRefusesOtherInputs(t *testing.T) {
	t.Parallel()

	seed := storedColumnSeeds(engineprofile.MySQL)[0]
	assert.Nil(t, storedColumnHistory(engineprofile.SQLite, seed))
	assert.Nil(t, storedColumnHistory(engineprofile.MySQL, seed[:storedColumnsByte]))
	assert.Empty(t, storedColumnSeeds(engineprofile.Postgres))
}
