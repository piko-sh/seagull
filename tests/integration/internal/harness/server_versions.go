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
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/testkit/fakedialect"
	"seagull.sh/seagull/sdk/dialect"
)

// serverReleaseParts is the most numbers a release holds, its major, minor and patch
// versions.
const serverReleaseParts = 3

// ServerVersionSpec is how a case differs on a server of one release. The case's golden
// and the rest of its spec describe it on every release, and the entry gives only what
// differs, so one case serves every suite that runs it.
type ServerVersionSpec struct {
	// ExpectedDiagnostics, when present, replaces the spec's own list on the release.
	ExpectedDiagnostics *[]string `json:"expectedDiagnostics,omitempty"`

	// Reason says why the release differs. Every entry gives one.
	Reason string `json:"reason"`

	// Golden, when present, is an object holding the members of the case's golden output
	// that differ on the release. Each replaces the golden's member of the same name before
	// the comparison, so the golden records one release and the entry only the difference.
	Golden json.RawMessage `json:"golden,omitempty"`

	// Skip leaves the case out on the release, Reason saying why.
	Skip bool `json:"skip,omitempty"`
}

// goldenReleaseSpec is the part of a dialect golden case's testspec.json that names the
// release its dialect assumes.
type goldenReleaseSpec struct {
	// ServerVersion is the release, or empty when the case names none.
	ServerVersion string `json:"serverVersion"`
}

// serverRelease is a database server release as numbers, such as [9 7 4], or the part of
// one a spec writes, such as [8 4].
type serverRelease []int

// String writes the release as its numbers joined by dots.
//
// Returns string which is the release, such as 8.4.0.
func (release serverRelease) String() string {
	parts := make([]string, 0, len(release))
	for _, number := range release {
		parts = append(parts, strconv.Itoa(number))
	}
	return strings.Join(parts, ".")
}

// names reports whether a release a spec writes names a server's release, every number
// written matching the server's number in the same place.
//
// Takes server (serverRelease) which is the server's whole release.
//
// Returns bool which is true when the written release names it.
func (release serverRelease) names(server serverRelease) bool {
	return len(release) <= len(server) && slices.Equal(release, server[:len(release)])
}

// parseServerRelease reads a release written major[.minor[.patch]], such as 8, 8.4 or
// 9.7.4.
//
// Takes text (string) which is the release.
//
// Returns serverRelease which holds the numbers written.
// Returns error when the text is not a release.
func parseServerRelease(text string) (serverRelease, error) {
	parts := strings.Split(text, ".")
	if len(parts) > serverReleaseParts {
		return nil, fmt.Errorf("%w: %q is not written major[.minor[.patch]]", errServerVersionSpec, text)
	}
	release := make(serverRelease, 0, len(parts))
	for _, part := range parts {
		number, err := strconv.Atoi(part)
		if err != nil || strings.TrimLeft(part, "0123456789") != "" {
			return nil, fmt.Errorf("%w: %q is not written major[.minor[.patch]]", errServerVersionSpec, text)
		}
		release = append(release, number)
	}
	return release, nil
}

// dialectRelease returns the release of the database server a suite's dialect assumes,
// which its server_version option sets. A suite runs the server its dialect assumes, so
// the release says which entry of a case's serverVersions applies.
//
// Takes newDialect (func() dialect.Dialect) which creates the suite's dialect.
//
// Returns serverRelease which holds the major, minor and patch versions.
func dialectRelease(newDialect func() dialect.Dialect) serverRelease {
	version := fakedialect.Port(newDialect()).Info().ServerVersion
	return serverRelease{version.Major, version.Minor, version.Patch}
}

// validateServerVersions checks that each key of a spec's serverVersions is a release,
// that each entry gives a reason, that a skipped entry changes nothing else and that no
// release is named by two keys.
//
// Takes entries (map[string]ServerVersionSpec) which are the entries by release.
//
// Returns error which wraps errServerVersionSpec and names the first problem.
func validateServerVersions(entries map[string]ServerVersionSpec) error {
	keys := slices.Sorted(maps.Keys(entries))
	releases := make([]serverRelease, 0, len(keys))
	for _, key := range keys {
		release, err := parseServerRelease(key)
		if err != nil {
			return err
		}
		entry := entries[key]
		switch {
		case strings.TrimSpace(entry.Reason) == "":
			return fmt.Errorf("%w: %s gives no reason", errServerVersionSpec, key)
		case entry.Skip && (len(entry.Golden) > 0 || entry.ExpectedDiagnostics != nil):
			return fmt.Errorf("%w: %s skips the case and changes its expectations", errServerVersionSpec, key)
		}
		for index, earlier := range releases {
			if earlier.names(release) || release.names(earlier) {
				return fmt.Errorf("%w: %s and %s name the same release", errServerVersionSpec, keys[index], key)
			}
		}
		releases = append(releases, release)
	}
	return nil
}

// serverVersionEntry returns the entry of a spec's serverVersions that names a server's
// release. The spec was validated, so at most one does.
//
// Takes release (serverRelease) which is the server's whole release.
//
// Returns string which is the entry's key, or empty when no entry names the release.
// Returns ServerVersionSpec which is the entry, or the zero entry.
func (spec *Spec) serverVersionEntry(release serverRelease) (string, ServerVersionSpec) {
	for _, key := range slices.Sorted(maps.Keys(spec.ServerVersions)) {
		written, err := parseServerRelease(key)
		if err == nil && written.names(release) {
			return key, spec.ServerVersions[key]
		}
	}
	return "", ServerVersionSpec{}
}

// applyServerVersion applies to a case's spec the entry of its serverVersions that names
// the release the suite's dialect assumes, and skips the case when the entry says so.
//
// Takes t (*testing.T) which reports a failed check.
// Takes suite (*Suite) which supplies the dialect.
// Takes spec (*Spec) which is the case's spec, changed in place.
//
// Returns json.RawMessage which is the entry's golden patch, or nil.
func applyServerVersion(t *testing.T, suite *Suite, spec *Spec) json.RawMessage {
	t.Helper()

	if len(spec.ServerVersions) == 0 {
		return nil
	}
	key, entry := spec.serverVersionEntry(dialectRelease(suite.Dialect))
	if key == "" {
		return nil
	}
	if entry.Skip {
		t.Skipf("server version %s: %s", key, entry.Reason)
	}
	t.Logf("server version %s: %s", key, entry.Reason)
	if entry.ExpectedDiagnostics != nil {
		spec.ExpectedDiagnostics = entry.ExpectedDiagnostics
	}
	return entry.Golden
}

// patchGolden replaces members of a golden document with those of a serverVersions
// entry's golden.
//
// Takes golden ([]byte) which is the golden document, an object.
// Takes patch (json.RawMessage) which is the entry's golden, an object, or empty to
// change nothing.
//
// Returns []byte which is the patched document in the golden form.
// Returns error when either document is not a JSON object, or the patch names a member
// the golden does not hold.
func patchGolden(golden []byte, patch json.RawMessage) ([]byte, error) {
	if len(patch) == 0 {
		return golden, nil
	}
	document, err := decodeKeepingNumbers(golden)
	if err != nil {
		return nil, err
	}
	changes, err := decodeKeepingNumbers(patch)
	if err != nil {
		return nil, err
	}
	members, isObject := document.(map[string]any)
	replacements, isPatchObject := changes.(map[string]any)
	if !isObject || !isPatchObject {
		return nil, fmt.Errorf("%w: a golden and the golden of a serverVersions entry must both be JSON objects", errServerVersionSpec)
	}
	for _, name := range slices.Sorted(maps.Keys(replacements)) {
		if _, held := members[name]; !held {
			return nil, fmt.Errorf("%w: its golden replaces %q, which the case's golden does not hold", errServerVersionSpec, name)
		}
		members[name] = replacements[name]
	}
	return encodePretty(members)
}

// goldenServerVersion reads the release a dialect golden case names as its serverVersion,
// the release its dialect assumes.
//
// Takes t (*testing.T) which reports a failed check.
// Takes directory (string) which is the case.
//
// Returns string which is the release, or empty when the case names none.
func goldenServerVersion(t *testing.T, directory string) string {
	t.Helper()

	content, err := os.ReadFile(filepath.Join(directory, specFile)) //nolint:gosec // the path names a golden case in the repository
	require.NoError(t, err)
	var spec goldenReleaseSpec
	require.NoError(t, json.Unmarshal(content, &spec), "parsing %s in %s", specFile, directory)
	return spec.ServerVersion
}

// otherServerRelease reports a dialect golden case written for a release other than the
// one the suite's dialect assumes, whose SQL that release may refuse or read otherwise.
//
// Takes t (*testing.T) which reports a failed check.
// Takes directory (string) which is the case.
// Takes newDialect (func() dialect.Dialect) which creates the suite's dialect.
//
// Returns string which says why the case is left out, or empty when the suite's release
// is the one the case names or the case names none.
func otherServerRelease(t *testing.T, directory string, newDialect func() dialect.Dialect) string {
	t.Helper()

	pinned := goldenServerVersion(t, directory)
	if pinned == "" {
		return ""
	}
	written, err := parseServerRelease(pinned)
	require.NoError(t, err, "reading the serverVersion of %s", directory)
	if release := dialectRelease(newDialect); !written.names(release) {
		return fmt.Sprintf("%s: the case names server version %s, and the suite's dialect assumes %s", filepath.Base(directory), pinned, release)
	}
	return ""
}
