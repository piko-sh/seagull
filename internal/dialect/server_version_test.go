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

package dialect_test

import (
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/dialect"
)

func TestParseServerVersionReadsMajorMinorAndPatch(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		text string
		want dialect.ServerVersion
	}{
		{text: "8.4", want: dialect.ServerVersion{Major: 8, Minor: 4, Patch: 0}},
		{text: "9.7.4", want: dialect.ServerVersion{Major: 9, Minor: 7, Patch: 4}},
		{text: "26.4", want: dialect.ServerVersion{Major: 26, Minor: 4, Patch: 0}},
		{text: "12.3", want: dialect.ServerVersion{Major: 12, Minor: 3, Patch: 0}},
		{text: "18", want: dialect.ServerVersion{Major: 18, Minor: 0, Patch: 0}},
		{text: "9.10", want: dialect.ServerVersion{Major: 9, Minor: 10, Patch: 0}},
		{text: "08.04", want: dialect.ServerVersion{Major: 8, Minor: 4, Patch: 0}},
	}
	for _, testCase := range testCases {
		t.Run(testCase.text, func(t *testing.T) {
			t.Parallel()

			version, err := dialect.ParseServerVersion(testCase.text)
			require.NoError(t, err)
			assert.Equal(t, testCase.want, version)
		})
	}
}

func TestParseServerVersionRefusesWhatIsNoVersion(t *testing.T) {
	t.Parallel()

	for _, text := range []string{
		"", " 8.4", "8.4 ", "v8.4", "8.4-log", "12.3.3-MariaDB", "8..4", "8.", ".4", "8.4.1.2", "26.8.39.19",
		"+8.4", "-1", "8,4", "eight", "1234567890", "8.4.x",
	} {
		t.Run(text, func(t *testing.T) {
			t.Parallel()

			version, err := dialect.ParseServerVersion(text)
			require.ErrorIs(t, err, dialect.ErrUnsupportedServerVersion)
			assert.ErrorContains(t, err, "expected a release written major[.minor[.patch]]")
			assert.True(t, version.IsZero())
		})
	}
}

func TestServerVersionStringLeavesOutAZeroPatch(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "8.4", dialect.ServerVersion{Major: 8, Minor: 4, Patch: 0}.String())
	assert.Equal(t, "9.7.4", dialect.ServerVersion{Major: 9, Minor: 7, Patch: 4}.String())
	assert.Equal(t, "18.0", dialect.ServerVersion{Major: 18, Minor: 0, Patch: 0}.String())
	assert.Equal(t, "0.0", dialect.ServerVersion{}.String())
}

func TestServerVersionComparesMajorThenMinorThenPatch(t *testing.T) {
	t.Parallel()

	version := dialect.ServerVersion{Major: 8, Minor: 4, Patch: 2}
	testCases := []struct {
		name  string
		other dialect.ServerVersion
		want  int
	}{
		{name: "the same version", other: dialect.ServerVersion{Major: 8, Minor: 4, Patch: 2}, want: 0},
		{name: "an older patch", other: dialect.ServerVersion{Major: 8, Minor: 4, Patch: 1}, want: 1},
		{name: "a newer minor with an older patch", other: dialect.ServerVersion{Major: 8, Minor: 5, Patch: 0}, want: -1},
		{name: "an older major with a newer minor", other: dialect.ServerVersion{Major: 7, Minor: 9, Patch: 9}, want: 1},
		{name: "a newer major", other: dialect.ServerVersion{Major: 9, Minor: 0, Patch: 0}, want: -1},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, testCase.want, version.Compare(testCase.other))
			assert.Equal(t, -testCase.want, testCase.other.Compare(version))
		})
	}
}

func TestServerVersionAtLeastComparesWithARelease(t *testing.T) {
	t.Parallel()

	assert.True(t, dialect.ServerVersion{Major: 9, Minor: 0, Patch: 0}.AtLeast(9, 0))
	assert.True(t, dialect.ServerVersion{Major: 9, Minor: 7, Patch: 4}.AtLeast(9, 0))
	assert.True(t, dialect.ServerVersion{Major: 10, Minor: 0, Patch: 0}.AtLeast(9, 7))
	assert.False(t, dialect.ServerVersion{Major: 8, Minor: 4, Patch: 13}.AtLeast(9, 0))
	assert.False(t, dialect.ServerVersion{Major: 9, Minor: 6, Patch: 9}.AtLeast(9, 7))
}

func TestServerVersionIsZeroOnlyWhenUnset(t *testing.T) {
	t.Parallel()

	assert.True(t, dialect.ServerVersion{}.IsZero())
	assert.False(t, dialect.ServerVersion{Major: 0, Minor: 0, Patch: 1}.IsZero())
	assert.False(t, dialect.ServerVersion{Major: 8, Minor: 4, Patch: 0}.IsZero())
}

func TestServerVersionRangeContainsItsReleases(t *testing.T) {
	t.Parallel()

	bounded := dialect.ServerVersionRange{
		Oldest:      dialect.ServerVersion{Major: 8, Minor: 4, Patch: 0},
		Default:     dialect.ServerVersion{Major: 9, Minor: 7, Patch: 4},
		NewestMajor: 9,
	}
	open := dialect.ServerVersionRange{
		Oldest:      dialect.ServerVersion{Major: 2, Minor: 0, Patch: 0},
		Default:     dialect.ServerVersion{Major: 2, Minor: 0, Patch: 0},
		NewestMajor: 0,
	}
	testCases := []struct {
		name     string
		versions dialect.ServerVersionRange
		version  dialect.ServerVersion
		want     bool
	}{
		{name: "the oldest release", versions: bounded, version: dialect.ServerVersion{Major: 8, Minor: 4, Patch: 0}, want: true},
		{name: "a patch of the oldest release", versions: bounded, version: dialect.ServerVersion{Major: 8, Minor: 4, Patch: 13}, want: true},
		{name: "a release before the oldest", versions: bounded, version: dialect.ServerVersion{Major: 8, Minor: 0, Patch: 40}, want: false},
		{name: "any release of the newest major", versions: bounded, version: dialect.ServerVersion{Major: 9, Minor: 99, Patch: 0}, want: true},
		{name: "a release after the newest major", versions: bounded, version: dialect.ServerVersion{Major: 10, Minor: 0, Patch: 0}, want: false},
		{name: "a far later release without a newest major", versions: open, version: dialect.ServerVersion{Major: 7, Minor: 1, Patch: 0}, want: true},
		{name: "a release before the oldest without a newest major", versions: open, version: dialect.ServerVersion{Major: 1, Minor: 5, Patch: 0}, want: false},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, testCase.want, testCase.versions.Contains(testCase.version))
		})
	}
	assert.Equal(t, "8.4 to 9.x", bounded.String())
	assert.Equal(t, "2.0 or later", open.String())
}

func TestServerVersionRangeResolvesTheDefaultAndRefusesOtherReleases(t *testing.T) {
	t.Parallel()

	versions := dialect.ServerVersionRange{
		Oldest:      dialect.ServerVersion{Major: 8, Minor: 4, Patch: 0},
		Default:     dialect.ServerVersion{Major: 9, Minor: 7, Patch: 4},
		NewestMajor: 9,
	}
	testCases := []struct {
		name    string
		text    string
		want    dialect.ServerVersion
		problem string
	}{
		{name: "no release assumes the default", text: "", want: versions.Default, problem: ""},
		{name: "a supported release", text: "8.4", want: dialect.ServerVersion{Major: 8, Minor: 4, Patch: 0}, problem: ""},
		{name: "a release before the oldest", text: "8.0", want: versions.Default, problem: `unsupported server version "8.0": supported versions are 8.4 to 9.x`},
		{name: "a release after the newest major", text: "10.1", want: versions.Default, problem: `"10.1": supported versions are 8.4 to 9.x`},
		{name: "a zero release", text: "0", want: versions.Default, problem: `"0": supported versions are 8.4 to 9.x`},
		{name: "text that is no release", text: "latest", want: versions.Default, problem: `"latest": expected a release written major[.minor[.patch]]; supported versions are 8.4 to 9.x`},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			version, err := versions.Resolve(testCase.text)
			assert.Equal(t, testCase.want, version)
			if testCase.problem == "" {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, dialect.ErrUnsupportedServerVersion)
			assert.ErrorContains(t, err, testCase.problem)
		})
	}
}

func TestServerVersionSchemaMatchesOptionalVersionParser(t *testing.T) {
	t.Parallel()
	format := regexp.MustCompile(dialect.ServerVersionPattern())
	for _, release := range []string{"", "1", "01", "1.2", "1.2.3", "123456789", "0.123456789", "1234567890", "1.1234567890", "1.", ".1", "1.2.3.4", "+1", " 1", "１"} {
		_, err := dialect.ParseServerVersion(release)
		valid := release == "" || err == nil
		if format.MatchString(release) != valid {
			t.Errorf("schema and parser disagree on %q", release)
		}
	}
}
