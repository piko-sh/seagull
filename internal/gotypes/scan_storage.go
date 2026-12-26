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

package gotypes

import (
	"strings"

	"seagull.sh/seagull/internal/sqlmodel"
)

// ReusableScanDestination reports whether a scan destination can be reset without
// changing earlier results.
//
// A plain []byte can be reset, since drivers copy the bytes they read into it. Custom
// mappings, which may name a type that borrows the driver's bytes such as sql.RawBytes,
// require fresh storage.
//
// Takes value (sqlmodel.SQLType) which describes the scanned SQL type.
// Takes nullable (bool) which reports whether the destination must represent NULL.
//
// Returns bool which reports whether successive scans leave earlier results independent.
func (t *MappingTable) ReusableScanDestination(value sqlmodel.SQLType, nullable bool) bool {
	return t.reusablePart(&value, nullable, 0)
}

// reusablePart follows the same bounded element, key and field structure as Resolve.
//
// Takes value (*sqlmodel.SQLType) which describes the scanned SQL type.
// Takes nullable (bool) which reports whether the destination must represent NULL.
// Takes depth (int) which counts the current nesting level.
//
// Returns bool which reports whether successive scans leave earlier results independent.
func (t *MappingTable) reusablePart(value *sqlmodel.SQLType, nullable bool, depth int) bool {
	if value == nil || depth >= sqlmodel.MaxTypeDepth {
		return false
	}
	if exact, category := t.candidates(*value); exact != nil || category != nil {
		return false
	}
	switch value.Category {
	case sqlmodel.TypeCategoryArray:
		if value.ElementType == nil || !t.reusablePart(value.ElementType, value.ElementType.Nullable, depth+1) {
			return false
		}
		element := t.resolveDepth(*value.ElementType, value.ElementType.Nullable, depth+1)
		return element.Package != "" || element.Name != "byte" && element.Name != "uint8"
	case sqlmodel.TypeCategoryMap:
		return (t == nil || t.Slots.Map.IsZero()) && t.reusablePart(value.KeyType, false, depth+1) &&
			value.ElementType != nil && t.reusablePart(value.ElementType, value.ElementType.Nullable, depth+1)
	case sqlmodel.TypeCategoryStruct:
		return t.reusableFields(value, depth)
	case sqlmodel.TypeCategoryBinary:
		return depth == 0 && t.resolvesNaturally(value, nullable, depth)
	case sqlmodel.TypeCategoryAggregateState:
		return false
	default:
		return t.resolvesNaturally(value, nullable, depth)
	}
}

// resolvesNaturally reports whether a type keeps the Go type the generator gives it by
// itself, rather than one the caller configured or an unknown one.
//
// Takes value (*sqlmodel.SQLType) which describes the scanned SQL type.
// Takes nullable (bool) which reports whether the destination must represent NULL.
// Takes depth (int) which counts the current nesting level.
//
// Returns bool which reports whether the type is the generator's own.
func (t *MappingTable) resolvesNaturally(value *sqlmodel.SQLType, nullable bool, depth int) bool {
	var natural structuralMapper
	if t != nil {
		natural.namer = t.Namer
	}
	ordinary := natural.goType(*value, nullable)
	return strings.TrimPrefix(ordinary.Name, "*") != goTypeAny && ordinary == t.resolveDepth(*value, nullable, depth)
}

// reusableFields checks the generated fields of a named or anonymous composite.
//
// Takes value (*sqlmodel.SQLType) which describes the scanned SQL type.
// Takes depth (int) which counts the current nesting level.
//
// Returns bool which reports whether successive scans leave earlier results independent.
func (t *MappingTable) reusableFields(value *sqlmodel.SQLType, depth int) bool {
	if t != nil && !t.Slots.Struct.IsZero() || len(value.StructFields) == 0 || !hasNamedFields(value) {
		return false
	}
	for i := range value.StructFields {
		field := &value.StructFields[i]
		if !t.reusablePart(&field.SQLType, field.SQLType.Nullable, depth+1) {
			return false
		}
	}
	return true
}
