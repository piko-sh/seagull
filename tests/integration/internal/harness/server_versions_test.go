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
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/sdk/dialect"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_mysql"
)

func TestDecodeSpecChecksTheServerVersionEntries(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		content   string
		wantError string
	}{
		{name: "an entry with a reason decodes",
			content: `{"serverVersions": {"8.4": {"reason": "r", "golden": {"rows": []}, "expectedDiagnostics": ["Q063"]}}}`},
		{name: "entries for two releases decode", content: `{"serverVersions": {"8.4": {"reason": "r", "skip": true}, "9.7": {"reason": "r"}}}`},
		{name: "a key that is no release is refused", content: `{"serverVersions": {"eight": {"reason": "r"}}}`, wantError: `"eight" is not written`},
		{name: "a key of four numbers is refused", content: `{"serverVersions": {"8.4.1.2": {"reason": "r"}}}`, wantError: `"8.4.1.2" is not written`},
		{name: "a signed number is refused", content: `{"serverVersions": {"+8.4": {"reason": "r"}}}`, wantError: `"+8.4" is not written`},
		{name: "an entry without a reason is refused", content: `{"serverVersions": {"8.4": {"skip": true}}}`, wantError: "8.4 gives no reason"},
		{name: "a skipped entry that patches the golden is refused", content: `{"serverVersions": {"8.4": {"reason": "r", "skip": true, "golden": {}}}}`,
			wantError: "8.4 skips the case and changes its expectations"},
		{name: "two keys naming one release are refused", content: `{"serverVersions": {"8": {"reason": "r"}, "8.4": {"reason": "r"}}}`,
			wantError: "8 and 8.4 name the same release"},
		{name: "an unknown key inside an entry is refused", content: `{"serverVersions": {"8.4": {"reason": "r", "skipReason": "s"}}}`,
			wantError: `unknown field "skipReason"`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			_, err := decodeSpec([]byte(test.content))
			if test.wantError == "" {
				require.NoError(t, err)
				return
			}
			require.ErrorContains(t, err, test.wantError)
		})
	}
}

func TestServerVersionEntryAppliesToTheReleasesItNames(t *testing.T) {
	t.Parallel()

	spec := Spec{ServerVersions: map[string]ServerVersionSpec{
		"8":     {Reason: "MySQL 8"},
		"9.7.4": {Reason: "MySQL 9.7.4"},
	}}
	tests := []struct {
		name    string
		release serverRelease
		wantKey string
	}{
		{name: "a major version names every release of it", release: serverRelease{8, 4, 13}, wantKey: "8"},
		{name: "a whole release names itself", release: serverRelease{9, 7, 4}, wantKey: "9.7.4"},
		{name: "another patch release is not named", release: serverRelease{9, 7, 5}, wantKey: ""},
		{name: "another major version is not named", release: serverRelease{18, 0, 0}, wantKey: ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			key, entry := spec.serverVersionEntry(test.release)

			require.Equal(t, test.wantKey, key)
			assert.Equal(t, spec.ServerVersions[test.wantKey], entry)
		})
	}
}

func TestDialectReleaseIsTheReleaseTheDialectAssumes(t *testing.T) {
	t.Parallel()

	assert.Equal(t, serverRelease{9, 7, 4}, dialectRelease(func() dialect.Dialect { return dialect_engine_mysql.New() }))
	assert.Equal(t, serverRelease{8, 4, 0}, dialectRelease(func() dialect.Dialect {
		return dialect_engine_mysql.New(dialect_engine_mysql.WithServerVersion("8.4"))
	}))
	assert.Equal(t, "8.4.0", serverRelease{8, 4, 0}.String())
}

func TestApplyServerVersionAppliesTheEntryForTheSuitesRelease(t *testing.T) {
	t.Parallel()

	newSpec := func() Spec {
		return Spec{ExpectedDiagnostics: &[]string{}, ServerVersions: map[string]ServerVersionSpec{
			"8.4": {Reason: "MySQL 8.4 ignores the clause", ExpectedDiagnostics: &[]string{"Q063"}, Golden: json.RawMessage(`{"rows": []}`)},
		}}
	}
	mysql84 := &Suite{Dialect: func() dialect.Dialect { return dialect_engine_mysql.New(dialect_engine_mysql.WithServerVersion("8.4")) }}
	mysql97 := &Suite{Dialect: func() dialect.Dialect { return dialect_engine_mysql.New() }}

	spec := newSpec()
	patch := applyServerVersion(t, mysql84, &spec)
	assert.JSONEq(t, `{"rows": []}`, string(patch))
	assert.Equal(t, []string{"Q063"}, *spec.ExpectedDiagnostics)

	spec = newSpec()
	patch = applyServerVersion(t, mysql97, &spec)
	assert.Nil(t, patch)
	assert.Empty(t, *spec.ExpectedDiagnostics)
}

func TestPatchGoldenReplacesTheMembersTheEntryGives(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		golden    string
		patch     string
		want      string
		wantError string
	}{
		{name: "no patch leaves the golden", golden: `{"a": 1}`, patch: "", want: `{"a": 1}`},
		{name: "a member is replaced", golden: `{"rows": [{"id": 1}], "count": 1}`, patch: `{"rows": []}`, want: `{"rows": [], "count": 1}`},
		{name: "null stands for null", golden: `{"rows": [{"total": 0}], "count": 1}`, patch: `{"rows": null}`, want: `{"rows": null, "count": 1}`},
		{name: "an object is replaced whole", golden: `{"totals": {"rows": 1, "sum": 2}}`, patch: `{"totals": {"rows": 0}}`, want: `{"totals": {"rows": 0}}`},
		{name: "an integer keeps its digits", golden: `{"id": 1}`, patch: `{"id": 9223372036854775807}`, want: `{"id": 9223372036854775807}`},
		{name: "a member the golden does not hold is refused", golden: `{"a": 1}`, patch: `{"b": 2}`, wantError: `replaces "b", which the case's golden does not hold`},
		{name: "a patch that is no object is refused", golden: `{"a": 1}`, patch: `[1]`, wantError: "must both be JSON objects"},
		{name: "a golden that is no object is refused", golden: `[1]`, patch: `{"a": 1}`, wantError: "must both be JSON objects"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			patched, err := patchGolden([]byte(test.golden), json.RawMessage(test.patch))

			if test.wantError != "" {
				require.ErrorContains(t, err, test.wantError)
				return
			}
			require.NoError(t, err)
			want, err := PrettyJSON([]byte(test.want))
			require.NoError(t, err)
			got, err := PrettyJSON(patched)
			require.NoError(t, err)
			assert.Equal(t, string(want), string(got))
		})
	}
}

func TestAssertGoldenComparesWithThePatchedGolden(t *testing.T) {
	t.Parallel()

	goldenPath := filepath.Join(t.TempDir(), "golden", "output.json")
	assertGolden(t, goldenPath, []byte(`{"rows": [{"total": 0}], "count": 1}`), &Suite{Update: true}, nil)

	assertGolden(t, goldenPath, []byte(`{"rows": null, "count": 1}`), &Suite{Update: false}, json.RawMessage(`{"rows": null}`))
}

func TestOtherServerReleaseLeavesOutGoldensOfAnotherRelease(t *testing.T) {
	t.Parallel()

	directory := t.TempDir()
	write := func(name, content string) string {
		caseDirectory := filepath.Join(directory, name)
		require.NoError(t, os.MkdirAll(caseDirectory, 0o750))
		require.NoError(t, os.WriteFile(filepath.Join(caseDirectory, specFile), []byte(content), 0o600))
		return caseDirectory
	}
	unpinned := write("001_any", `{"description": "d"}`)
	pinned := write("002_mysql_8_4", `{"description": "d", "serverVersion": "8.4"}`)
	mysql84 := func() dialect.Dialect { return dialect_engine_mysql.New(dialect_engine_mysql.WithServerVersion("8.4")) }
	mysql97 := func() dialect.Dialect { return dialect_engine_mysql.New() }

	assert.Empty(t, otherServerRelease(t, unpinned, mysql97))
	assert.Empty(t, otherServerRelease(t, pinned, mysql84))
	assert.Equal(t, "002_mysql_8_4: the case names server version 8.4, and the suite's dialect assumes 9.7.4", otherServerRelease(t, pinned, mysql97))
}
