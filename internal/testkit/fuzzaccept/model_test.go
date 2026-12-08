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
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/testkit/engineprofile"
)

func TestEverySeedDecodesIntoDistinctStatements(t *testing.T) {
	t.Parallel()

	for _, profile := range engineprofile.All() {
		t.Run(profile.Name, func(t *testing.T) {
			t.Parallel()

			seeds := Seeds(profile.Name)
			require.NotEmpty(t, seeds)
			for _, seed := range seeds {
				model, ok := Decode(profile.Name, seed)
				require.True(t, ok, "seed %v", seed)
				candidates := model.Candidates()
				require.NotEmpty(t, candidates)
				assert.Empty(t, candidates[0].Mutations, "the first statement is the unchanged seed")
				seen := map[string]bool{}
				for _, candidate := range candidates {
					assert.False(t, seen[candidate.SQL], "repeated statement %q", candidate.SQL)
					seen[candidate.SQL] = true
					assert.NotContains(t, candidate.SQL, "?i")
					assert.NotContains(t, candidate.SQL, "?s")
					again, decoded := Decode(profile.Name, candidate.Input)
					require.True(t, decoded)
					assert.Equal(t, candidate.SQL, again.Candidates()[0].SQL, "the input reproduces the statement alone")
				}
			}
		})
	}
}

func TestDecodeRefusesOtherInputs(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		engine string
		data   []byte
	}{
		{name: "another format", engine: engineprofile.SQLite, data: []byte{version + 1, 0, 0}},
		{name: "a short header", engine: engineprofile.SQLite, data: []byte{version, 0}},
		{name: "too many mutations", engine: engineprofile.SQLite, data: append([]byte{version, 0, 0}, make([]byte, 21)...)},
		{name: "an unknown engine", engine: "oracle", data: []byte{version, 0, 0}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			_, ok := Decode(testCase.engine, testCase.data)
			assert.False(t, ok)
		})
	}
}
