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

package fuzzschema

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"seagull.sh/seagull/internal/testkit/engineprofile"
)

func TestMySQLGeneratedNameClashesEndTheHistory(t *testing.T) {
	t.Parallel()
	seeds := clashSeeds()
	testCases := []struct {
		name          string
		lookalike     string
		refused       string
		want          Refusal
		keptRelations []string
	}{
		{
			name:          "a created table's unnamed check",
			lookalike:     "ALTER TABLE fuzz_a ADD CONSTRAINT fuzz_b_chk_1 CHECK (id >= 0)",
			refused:       "CREATE TABLE fuzz_b (id BIGINT NOT NULL, c1 BIGINT NOT NULL, c2 DOUBLE NOT NULL, c3 DECIMAL(18,4) NOT NULL, PRIMARY KEY (id), CHECK (id >= 0))",
			want:          Refusal{Code: "3822", Name: "fuzz_b_chk_1", Migration: 3},
			keptRelations: []string{"fuzz_a"},
		},
		{
			name:          "a renamed table's generated check",
			lookalike:     "ALTER TABLE fuzz_a ADD CONSTRAINT fuzz_d_chk_1 CHECK (id >= 0)",
			refused:       "ALTER TABLE fuzz_b RENAME TO fuzz_d",
			want:          Refusal{Code: "3822", Name: "fuzz_d_chk_1", Migration: 4},
			keptRelations: []string{"fuzz_a", "fuzz_b"},
		},
		{
			name:      "a created table's unnamed foreign key",
			lookalike: "ALTER TABLE fuzz_a ADD CONSTRAINT fuzz_c_ibfk_1 FOREIGN KEY (c1) REFERENCES fuzz_b (id)",
			refused: "CREATE TABLE fuzz_c (id BIGINT NOT NULL, c1 BIGINT NOT NULL, c2 DOUBLE NOT NULL, c3 DECIMAL(18,4) NOT NULL, c4 BIGINT, " +
				"PRIMARY KEY (id), CHECK (id >= 0), FOREIGN KEY (c4) REFERENCES fuzz_a (id))",
			want:          Refusal{Code: "1826", Name: "fuzz_c_ibfk_1", Migration: 4},
			keptRelations: []string{"fuzz_a", "fuzz_b"},
		},
	}
	require.Len(t, seeds, len(testCases))
	for index, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			model, ok := Decode(engineprofile.MySQL, seeds[index])
			require.True(t, ok)
			require.NotNil(t, model.Refusal, model.Describe())
			assert.Equal(t, testCase.want, *model.Refusal)
			require.Len(t, model.Migrations, testCase.want.Migration, model.Describe())
			assert.Equal(t, []string{testCase.refused}, model.Migrations[len(model.Migrations)-1].Statements)
			assert.True(t, slices.ContainsFunc(model.Migrations, func(migration Migration) bool {
				return slices.Contains(migration.Statements, testCase.lookalike)
			}), model.Describe())
			var kept []string
			for _, relation := range model.Final.Relations {
				kept = append(kept, relation.Key())
			}
			assert.Equal(t, testCase.keptRelations, kept, "the schema is the one before the refused statement")
			assert.Contains(t, model.Features, featureNameClash)
		})
	}
}

func TestOnlyMySQLRefusesAGeneratedNameClash(t *testing.T) {
	t.Parallel()
	for _, engine := range testEngines {
		if engine == engineprofile.MySQL {
			continue
		}
		for _, seed := range clashSeeds() {
			model, ok := Decode(engine, seed)
			require.True(t, ok, "%s rejected %v", engine, seed)
			assert.Nil(t, model.Refusal, "%s refused\n%s", engine, model.Describe())
		}
	}
}
