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

package engineprofile_test

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/dialect/dialects"
	"seagull.sh/seagull/internal/sqlmodel"
	"seagull.sh/seagull/internal/testkit/engineprofile"
)

func TestProfilesAreOrderedUniqueAndInAFamilyOfTheirOwn(t *testing.T) {
	t.Parallel()

	all := engineprofile.All()
	names := make([]string, 0, len(all))
	for _, profile := range all {
		names = append(names, profile.Name)
	}
	require.True(t, slices.IsSorted(names), "profiles must be ordered by name: %v", names)
	require.Equal(t, len(names), len(slices.Compact(slices.Clone(names))), "profile names must be unique: %v", names)
	for _, profile := range all {
		base, ok := engineprofile.Of(profile.Family)
		require.True(t, ok, "%s names the family %q, which has no profile", profile.Name, profile.Family)
		assert.Equal(t, base.Name, base.Family, "%s's family %s must be a base engine", profile.Name, base.Name)
	}
}

func TestAllReturnsACopy(t *testing.T) {
	t.Parallel()

	all := engineprofile.All()
	all[0].Name = "changed"
	assert.NotEqual(t, "changed", engineprofile.All()[0].Name)
}

func TestOfAndTheNamedFactsReadTheProfile(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name          string
		engine        string
		family        string
		known         bool
		transactional bool
	}{
		{name: "a base engine", engine: engineprofile.Postgres, family: engineprofile.Postgres, known: true, transactional: true},
		{name: "a derived engine", engine: engineprofile.CockroachDB, family: engineprofile.Postgres, known: true, transactional: false},
		{name: "an unknown engine", engine: "oracle", family: engineprofile.Postgres, known: false, transactional: false},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			profile, ok := engineprofile.Of(testCase.engine)
			assert.Equal(t, testCase.known, ok)
			assert.Equal(t, testCase.known, engineprofile.InFamily(testCase.engine, testCase.family))
			assert.Equal(t, testCase.known, profile.InFamily(testCase.family))
			assert.Equal(t, testCase.transactional, engineprofile.TransactionalDDL(testCase.engine))
		})
	}
}

func TestAProfileMayHaveNoLocalEngine(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name    string
		local   engineprofile.Local
		locally bool
	}{
		{name: "the zero value is no local engine", local: engineprofile.LocalNone, locally: false},
		{name: "an engine linked into the test", local: engineprofile.LocalInProcess, locally: true},
		{name: "an engine in a container", local: engineprofile.LocalContainer, locally: true},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			profile := engineprofile.Profile{Local: testCase.local}
			assert.Equal(t, testCase.locally, profile.RunsLocally())
		})
	}
	for _, profile := range engineprofile.All() {
		assert.True(t, profile.RunsLocally(), "%s: every engine profiled today runs here", profile.Name)
	}
}

func TestEveryBuiltInDialectHasAProfile(t *testing.T) {
	t.Parallel()

	all := engineprofile.All()
	names := make([]string, 0, len(all))
	for _, profile := range all {
		names = append(names, profile.Name)
	}
	assert.Equal(t, dialects.Names(), names)
}

func TestProfilesAgreeWithTheDialectInfo(t *testing.T) {
	t.Parallel()

	for _, profile := range engineprofile.All() {
		t.Run(profile.Name, func(t *testing.T) {
			t.Parallel()

			port, err := dialects.New(profile.Name, dialects.Options{})
			require.NoError(t, err)
			info := port.Info()
			assert.Equal(t, profile.Name, info.Name, "Name")
			assert.Equal(t, profile.Family, info.Family, "Family")
			assert.Equal(t, profile.Returning, returningOf(info.Returning), "Returning")
			assert.Equal(t, profile.UnquotedNamesIgnoreCase, unquotedNamesIgnoreCase(info.Identifiers), "UnquotedNamesIgnoreCase")
			assert.Equal(t, profile.ArrayParameters, info.Lists.ArrayMembership != (dialect.Affix{}), "ArrayParameters")
			assert.Equal(t, profile.AsyncMutations, info.AsyncMutations, "AsyncMutations")
		})
	}
}

func returningOf(changes ast.DataChange) engineprofile.Statements {
	var statements engineprofile.Statements
	for change, statement := range map[ast.DataChange]engineprofile.Statements{
		ast.DataChangeInsert: engineprofile.Insert,
		ast.DataChangeUpdate: engineprofile.Update,
		ast.DataChangeDelete: engineprofile.Delete,
	} {
		if changes&change != 0 {
			statements |= statement
		}
	}
	return statements
}

func unquotedNamesIgnoreCase(identifiers sqlmodel.IdentifierCase) bool {
	return identifiers.Insensitive || identifiers.Unquoted != sqlmodel.IdentifierFoldingNone
}
