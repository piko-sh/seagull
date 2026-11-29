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

package dialect

import (
	"cmp"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

const (
	// serverVersionParts is the most dot-separated numbers a server version holds, the
	// major, minor and patch versions.
	serverVersionParts = 3

	// serverVersionDigits is the most digits one number of a server version holds, which
	// keeps the number far inside an int.
	serverVersionDigits = 9
)

// ServerVersionPattern describes the optional release string accepted by configuration
// schemas.
//
// An empty string leaves the release unset. Numeric components have the same bounds as
// ParseServerVersion.
//
// Returns string containing a JSON Schema regular expression.
func ServerVersionPattern() string {
	return fmt.Sprintf(`^([0-9]{1,%d}(\.[0-9]{1,%d}){0,%d})?$`, serverVersionDigits, serverVersionDigits, serverVersionParts-1)
}

// ErrUnsupportedServerVersion is returned for a server version that is not a version such
// as 8.4 or 9.7.4, or one the dialect does not support.
var ErrUnsupportedServerVersion = errors.New("unsupported server version")

// ServerVersion identifies the database release used for SQL analysis. The zero value
// selects the dialect's default release.
type ServerVersion struct {
	// Major is the major version, such as 8 in 8.4.2.
	Major int

	// Minor is the minor version, such as 4 in 8.4.2.
	Minor int

	// Patch is the patch version, such as 2 in 8.4.2.
	Patch int
}

// ServerVersionRange is the releases of a database server a dialect supports, and the
// release it assumes when none is set.
type ServerVersionRange struct {
	// Oldest is the oldest release supported.
	Oldest ServerVersion

	// Default selects the release used when no version is specified.
	Default ServerVersion

	// NewestMajor is the newest major version supported, every release of it included. Zero
	// supports every release from Oldest on.
	NewestMajor int
}

// ServerInfo describes the family and release policy of a built-in engine.
type ServerInfo struct {
	// Family names the grammar and driver family.
	Family string

	// Versions holds the supported release range and its default.
	Versions ServerVersionRange
}

// postgresServer applies to both PostgreSQL and its TimescaleDB extension.
var postgresServer = ServerInfo{Family: "postgres", Versions: ServerVersionRange{
	Oldest:      ServerVersion{Major: 15, Minor: 0, Patch: 0},
	Default:     ServerVersion{Major: 18, Minor: 0, Patch: 0},
	NewestMajor: 18,
}}

// builtinServers is keyed by built-in identity, independent of the configured name.
var builtinServers = map[string]ServerInfo{
	"postgres":    postgresServer,
	"timescaledb": postgresServer,
	"cockroachdb": {Family: "postgres", Versions: ServerVersionRange{
		Oldest:      ServerVersion{Major: 26, Minor: 0, Patch: 0},
		Default:     ServerVersion{Major: 26, Minor: 4, Patch: 0},
		NewestMajor: 0,
	}},
	"mysql": {Family: "mysql", Versions: ServerVersionRange{
		Oldest:      ServerVersion{Major: 8, Minor: 4, Patch: 0},
		Default:     ServerVersion{Major: 9, Minor: 7, Patch: 4},
		NewestMajor: 9,
	}},
	"mariadb": {Family: "mysql", Versions: ServerVersionRange{
		Oldest:      ServerVersion{Major: 11, Minor: 4, Patch: 0},
		Default:     ServerVersion{Major: 12, Minor: 3, Patch: 3},
		NewestMajor: 12,
	}},
	"sqlite": {Family: "sqlite", Versions: ServerVersionRange{
		Oldest:      ServerVersion{Major: 3, Minor: 0, Patch: 0},
		Default:     ServerVersion{Major: 3, Minor: 54, Patch: 1},
		NewestMajor: 0,
	}},
	"duckdb": {Family: "duckdb", Versions: ServerVersionRange{
		Oldest:      ServerVersion{Major: 2, Minor: 0, Patch: 0},
		Default:     ServerVersion{Major: 2, Minor: 0, Patch: 0},
		NewestMajor: 0,
	}},
	"clickhouse": {Family: "clickhouse", Versions: ServerVersionRange{
		Oldest:      ServerVersion{Major: 26, Minor: 0, Patch: 0},
		Default:     ServerVersion{Major: 26, Minor: 8, Patch: 0},
		NewestMajor: 0,
	}},
}

// BuiltinServerInfo returns the server metadata used for construction and validation.
//
// Takes name (string) which identifies the built-in before any display name override.
//
// Returns ServerInfo which is a value copy, or zero for an unknown engine.
func BuiltinServerInfo(name string) ServerInfo { return builtinServers[name] }

// ParseServerVersion reads a server version written as major[.minor[.patch]], such as 18,
// 8.4 or 9.7.4.
//
// Takes text (string) which is the version. Each part is a decimal number of at most nine
// digits, without a sign or surrounding space.
//
// Returns ServerVersion which is the version, missing parts zero.
// Returns error which wraps ErrUnsupportedServerVersion when the text is not a version.
func ParseServerVersion(text string) (ServerVersion, error) {
	parts := strings.Split(text, ".")
	if len(parts) > serverVersionParts {
		return ServerVersion{}, fmt.Errorf("%w %q: expected a release written major[.minor[.patch]]", ErrUnsupportedServerVersion, text)
	}
	numbers := make([]int, serverVersionParts)
	for index, part := range parts {
		number, err := strconv.Atoi(part)
		if err != nil || len(part) > serverVersionDigits || strings.TrimLeft(part, "0123456789") != "" {
			return ServerVersion{}, fmt.Errorf("%w %q: expected a release written major[.minor[.patch]]", ErrUnsupportedServerVersion, text)
		}
		numbers[index] = number
	}
	return ServerVersion{Major: numbers[0], Minor: numbers[1], Patch: numbers[2]}, nil
}

// IsZero reports whether no version is set.
//
// Returns bool which is true for the zero ServerVersion.
func (version ServerVersion) IsZero() bool {
	return version == ServerVersion{}
}

// String writes the version as major.minor, or major.minor.patch when it has a patch
// version.
//
// Returns string which is the version, such as 8.4 or 9.7.4.
func (version ServerVersion) String() string {
	if version.Patch == 0 {
		return fmt.Sprintf("%d.%d", version.Major, version.Minor)
	}
	return fmt.Sprintf("%d.%d.%d", version.Major, version.Minor, version.Patch)
}

// Compare orders two versions by their major, then minor, then patch versions.
//
// Takes other (ServerVersion) which is the version compared with.
//
// Returns int which is negative when this version is older, zero when the two are the
// same and positive when this version is newer.
func (version ServerVersion) Compare(other ServerVersion) int {
	if order := cmp.Compare(version.Major, other.Major); order != 0 {
		return order
	}
	if order := cmp.Compare(version.Minor, other.Minor); order != 0 {
		return order
	}
	return cmp.Compare(version.Patch, other.Patch)
}

// AtLeast reports whether the version is the given release or a later one.
//
// Takes major (int) which is the release's major version.
// Takes minor (int) which is the release's minor version.
//
// Returns bool which is true when the version is major.minor or newer.
func (version ServerVersion) AtLeast(major, minor int) bool {
	return version.Compare(ServerVersion{Major: major, Minor: minor, Patch: 0}) >= 0
}

// Contains reports whether the range supports a version.
//
// Takes version (ServerVersion) which is the version.
//
// Returns bool which is true when the version is Oldest or newer, and its major version
// is at most NewestMajor when that is set.
func (versions ServerVersionRange) Contains(version ServerVersion) bool {
	if version.Compare(versions.Oldest) < 0 {
		return false
	}
	return versions.NewestMajor == 0 || version.Major <= versions.NewestMajor
}

// String describes the range, such as 8.4 to 9.x, or 2.0 or later when it has no newest
// major version.
//
// Returns string which is the description.
func (versions ServerVersionRange) String() string {
	if versions.NewestMajor == 0 {
		return versions.Oldest.String() + " or later"
	}
	return fmt.Sprintf("%s to %d.x", versions.Oldest, versions.NewestMajor)
}

// Resolve reads the server version a dialect is set to assume.
//
// Takes text (string) which is the version as major[.minor[.patch]], or empty for the
// default.
//
// Returns ServerVersion which is the version, or Default when the text is empty or
// refused.
// Returns error which wraps ErrUnsupportedServerVersion, and names the supported
// releases, when the text is not a version or the range does not support it.
func (versions ServerVersionRange) Resolve(text string) (ServerVersion, error) {
	if text == "" {
		return versions.Default, nil
	}
	version, err := ParseServerVersion(text)
	if err != nil {
		return versions.Default, fmt.Errorf("%w; supported versions are %s", err, versions)
	}
	if !versions.Contains(version) {
		return versions.Default, fmt.Errorf("%w %q: supported versions are %s", ErrUnsupportedServerVersion, text, versions)
	}
	return version, nil
}
