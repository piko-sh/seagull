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

// Package fuzzcase supplies deterministic inputs independent of the SQL compiler.
package fuzzversions_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/testkit/engineprofile"
	"seagull.sh/seagull/internal/testkit/fuzzmodels"
)

func TestEveryFuzzModelClaimsItsOwnFirstByte(t *testing.T) {
	t.Parallel()
	owners := map[byte]string{}
	for _, model := range fuzzmodels.All() {
		formats := model.Formats()
		witnessed := map[byte]bool{}
		for _, format := range formats {
			old, taken := owners[format.Version]
			require.False(t, taken, "version %d claimed by both %s and %s", format.Version, old, format.Name)
			owners[format.Version] = format.Name
		}
		for _, profile := range engineprofile.All() {
			for _, seed := range model.Seeds(profile.Name) {
				require.NotEmpty(t, seed)
				if !witnessed[seed[0]] && model.Accepts(profile.Name, seed) {
					witnessed[seed[0]] = true
				}
			}
		}
		for _, format := range formats {
			assert.True(t, witnessed[format.Version], "no seed decodes as %s", format.Name)
		}
	}
}
