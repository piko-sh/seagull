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

package dialect_kit

import (
	"seagull.sh/seagull/internal/dialect/dialectkit"
	"seagull.sh/seagull/sdk/dialect"
)

type (
	// BuiltinTypeGroup lists the names that use the same type constructor.
	BuiltinTypeGroup = dialectkit.BuiltinTypeGroup
)

// BuiltinTypes builds a dialect's spelling table. Each entry gets the result of a fresh
// constructor call, including aliases of a type with mutable attributes.
//
// Takes groups ([]BuiltinTypeGroup) which describe the dialect's built-in types.
//
// Returns map[string]dialect.SQLType which is keyed by the dialect's accepted spellings.
func BuiltinTypes(groups []BuiltinTypeGroup) map[string]dialect.SQLType {
	return dialectkit.BuiltinTypes(groups)
}

// TypesOf returns a constructor for plain built-in types of a single category.
//
// Takes category (dialect.SQLTypeCategory) which identifies the type's category.
//
// Returns func(string) dialect.SQLType which constructs the named type.
func TypesOf(category dialect.SQLTypeCategory) func(string) dialect.SQLType {
	return dialectkit.TypesOf(category)
}

// Integers returns a constructor for integers with the given storage width and
// signedness.
//
// Takes width (int) which is the storage width in bits.
// Takes unsigned (bool) which is true for an integer that holds only nonnegative values.
//
// Returns func(string) dialect.SQLType which constructs the named integer type.
func Integers(width int, unsigned bool) func(string) dialect.SQLType {
	return dialectkit.Integers(width, unsigned)
}

// Floats returns a constructor for floating-point types of the given width.
//
// Takes width (int) which is the storage width in bits.
//
// Returns func(string) dialect.SQLType which constructs the named floating-point type.
func Floats(width int) func(string) dialect.SQLType {
	return dialectkit.Floats(width)
}

// TemporalTypes returns a constructor for built-in temporal types.
//
// Takes kind (dialect.TemporalKind) which identifies the temporal value.
// Takes timeZone (bool) which is true for a zone-aware time or timestamp.
//
// Returns func(string) dialect.SQLType which constructs the named temporal type.
func TemporalTypes(kind dialect.TemporalKind, timeZone bool) func(string) dialect.SQLType {
	return dialectkit.TemporalTypes(kind, timeZone)
}
