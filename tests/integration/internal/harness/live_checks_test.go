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

package harness

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/testkit/engineprofile"
)

func TestLiveChecksHaveOneOracleAndExplainEveryExclusion(t *testing.T) {
	t.Parallel()
	names, campaigns := map[string]bool{}, map[string]bool{}
	for _, check := range LiveChecks() {
		require.NotEmpty(t, check.Name)
		assert.False(t, names[check.Name], "duplicate check %s", check.Name)
		names[check.Name] = true
		assert.NotEqual(t, check.Test == nil, check.Fuzz == nil, "oracle for %s", check.Name)
		if check.Campaign != "" {
			assert.False(t, campaigns[check.Campaign], "duplicate campaign %s", check.Campaign)
			campaigns[check.Campaign] = true
			assert.Positive(t, check.Workers, "%s worker count", check.Name)
			assert.NotEmpty(t, check.Lane, "%s campaign lane", check.Name)
		}
		for _, profile := range engineprofile.All() {
			applies, reason := check.Applies(profile)
			assert.Equal(t, applies, reason == "", "applicability of %s on %s", check.Name, profile.Name)
		}
	}
}

func TestCheckApplicabilityDescribesTheActualNativeHarness(t *testing.T) {
	t.Parallel()
	checks := LiveChecks()
	var cli Check
	for _, check := range checks {
		if check.Name == "FuzzCLIMigrate" {
			cli = check
		}
		profile, found := engineprofile.Of(engineprofile.DuckDB)
		require.True(t, found)
		profile.Local = engineprofile.LocalNone
		applies, reason := check.Applies(profile)
		assert.False(t, applies)
		assert.Contains(t, reason, "no local engine")
	}
	require.NotEmpty(t, cli.Name)
	for name, want := range map[string]string{
		engineprofile.SQLite:   "the command's FuzzCLIMigrate runs this model on SQLite",
		engineprofile.DuckDB:   "the stock sgl binary does not link a DuckDB driver",
		engineprofile.Postgres: "",
	} {
		profile, found := engineprofile.Of(name)
		require.True(t, found)
		applies, reason := cli.Applies(profile)
		assert.Equal(t, want == "", applies, name)
		assert.Equal(t, want, reason, name)
	}
}
