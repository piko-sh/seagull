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

package diag

import (
	"errors"
	"fmt"
	"strconv"
)

const (
	// OriginUnspecified identifies a diagnostic with no known source file.
	OriginUnspecified SourceOrigin = iota

	// OriginMigration identifies a file in the migration input.
	OriginMigration

	// OriginQuery identifies a file in the query input.
	OriginQuery

	// OriginSchema identifies a name supplied by a declared or live schema source.
	OriginSchema
)

var (
	// errUnknownOrigin reports an unrecognised source when encoding or decoding text.
	errUnknownOrigin = errors.New("diag: unknown diagnostic origin")

	// originNames lists the stable wire names in value order.
	originNames = [...]string{OriginUnspecified: "", OriginMigration: "migration", OriginQuery: "query", OriginSchema: "schema"}
)

// SourceOrigin identifies the input that owns a diagnostic filename.
type SourceOrigin uint8

// String returns the stable wire spelling, or identifies an unrecognised value.
//
// Returns string which is the wire name, or SourceOrigin(n) for an undeclared value.
func (origin SourceOrigin) String() string {
	if int(origin) < len(originNames) {
		return originNames[origin]
	}
	return "SourceOrigin(" + strconv.Itoa(int(origin)) + ")"
}

// MarshalText encodes a source origin by its stable name.
//
// Returns []byte which holds the name.
// Returns error when the origin is undeclared.
func (origin SourceOrigin) MarshalText() ([]byte, error) {
	if int(origin) < len(originNames) {
		return []byte(originNames[origin]), nil
	}
	return nil, fmt.Errorf("%w: %d", errUnknownOrigin, origin)
}

// UnmarshalText decodes a source origin by its stable name.
//
// Takes text ([]byte) which contains the name.
//
// Returns error when the name is undeclared.
func (origin *SourceOrigin) UnmarshalText(text []byte) error {
	for value, name := range originNames {
		if name == string(text) {
			*origin = SourceOrigin(value)
			return nil
		}
	}
	return fmt.Errorf("%w: %q", errUnknownOrigin, text)
}

// IsZero reports whether the origin is unspecified.
//
// Returns bool which is true for OriginUnspecified.
func (origin SourceOrigin) IsZero() bool { return origin == OriginUnspecified }
