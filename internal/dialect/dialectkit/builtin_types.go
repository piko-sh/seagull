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

package dialectkit

import "seagull.sh/seagull/internal/sqlmodel"

// BuiltinTypeGroup lists the names that use the same type constructor.
type BuiltinTypeGroup struct {
	// Type constructs the type using the canonical name of a spelling group.
	Type func(string) sqlmodel.SQLType

	// Names lists each canonical engine name followed by its aliases. Separate groups retain
	// separate engine names even when their other attributes are identical.
	Names [][]string
}

// BuiltinTypes builds a dialect's spelling table. Each entry gets the result of a fresh
// constructor call, including aliases of a type with mutable attributes.
//
// Takes groups ([]BuiltinTypeGroup) which describe the dialect's built-in types.
//
// Returns map[string]sqlmodel.SQLType which is keyed by the dialect's accepted spellings.
func BuiltinTypes(groups []BuiltinTypeGroup) map[string]sqlmodel.SQLType {
	count := 0
	for _, group := range groups {
		for _, names := range group.Names {
			count += len(names)
		}
	}
	types := make(map[string]sqlmodel.SQLType, count)
	for _, group := range groups {
		for _, names := range group.Names {
			for _, name := range names {
				types[name] = group.Type(names[0])
			}
		}
	}
	return types
}

// TypesOf returns a constructor for plain built-in types of a single category.
//
// Takes category (sqlmodel.SQLTypeCategory) which identifies the type's category.
//
// Returns func(string) sqlmodel.SQLType which constructs the named type.
func TypesOf(category sqlmodel.SQLTypeCategory) func(string) sqlmodel.SQLType {
	return func(name string) sqlmodel.SQLType { return sqlmodel.NewSQLType(category, name) }
}

// Integers returns a constructor for integers with the given storage width and
// signedness.
//
// Takes width (int) which is the storage width in bits.
// Takes unsigned (bool) which is true for an integer that holds only nonnegative values.
//
// Returns func(string) sqlmodel.SQLType which constructs the named integer type.
func Integers(width int, unsigned bool) func(string) sqlmodel.SQLType {
	return func(name string) sqlmodel.SQLType { return sqlmodel.NewIntegerType(name, width, unsigned) }
}

// Floats returns a constructor for floating-point types of the given width.
//
// Takes width (int) which is the storage width in bits.
//
// Returns func(string) sqlmodel.SQLType which constructs the named floating-point type.
func Floats(width int) func(string) sqlmodel.SQLType {
	return func(name string) sqlmodel.SQLType { return sqlmodel.NewFloatType(name, width) }
}

// TemporalTypes returns a constructor for built-in temporal types.
//
// Takes kind (sqlmodel.TemporalKind) which identifies the temporal value.
// Takes timeZone (bool) which is true for a zone-aware time or timestamp.
//
// Returns func(string) sqlmodel.SQLType which constructs the named temporal type.
func TemporalTypes(kind sqlmodel.TemporalKind, timeZone bool) func(string) sqlmodel.SQLType {
	return func(name string) sqlmodel.SQLType { return sqlmodel.NewTemporalType(name, kind, timeZone) }
}
