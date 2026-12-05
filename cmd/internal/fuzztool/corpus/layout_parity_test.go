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
package corpus

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/testkit/fuzzmodels"
	"seagull.sh/seagull/internal/testkit/fuzzversions"
)

func decodedModels() map[byte]string {
	models := map[byte]string{}
	for _, model := range fuzzmodels.All() {
		for _, format := range model.Formats() {
			models[format.Version] = format.Name
		}
	}
	return models
}

func TestEveryReductionLayoutBelongsToAModelADecoderReads(t *testing.T) {
	t.Parallel()

	models := decodedModels()
	for version := range fuzzversions.Layouts() {
		_, decoded := models[version]
		assert.True(t, decoded, "model %d has a reduction layout but no decoder reads it", version)
	}
}

func TestTheModelsReducedByTheirOwnRulesAreTheDecodersModels(t *testing.T) {
	t.Parallel()

	models := decodedModels()
	testCases := []struct {
		name    string
		model   string
		version byte
	}{
		{name: "command sequences", model: "fuzzcase.command", version: commandModel},
		{name: "migration executions, whose operation bytes come in groups", model: "fuzzcase.execution", version: executionModel},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			name, found := models[testCase.version]
			require.True(t, found, "no decoder names %s", testCase.model)
			assert.Equal(t, testCase.model, name)
		})
	}
}
