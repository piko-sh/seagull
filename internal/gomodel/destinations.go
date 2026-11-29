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

package gomodel

import "seagull.sh/seagull/internal/sqlmodel"

// Destinations holds the finished Go types for declared columns in an emission. The same
// declaration can reach SQL arrays with different element nullability.
type Destinations map[destinationKey]*GoType

// destinationKey identifies a Go type override for a particular SQL array shape.
type destinationKey struct {
	// declaration identifies the type override.
	declaration sqlmodel.TypeDeclaration

	// dimensions counts the enclosing array dimensions.
	dimensions int

	// nullableElements reports whether the innermost elements can be NULL.
	nullableElements bool
}

// destinationOf identifies a declared destination by its type, array depth and element
// nullability.
//
// Takes declaration (*sqlmodel.TypeDeclaration) which identifies the type override.
// Takes sqlType (*sqlmodel.SQLType) which describes the SQL type.
//
// Returns destinationKey which identifies the declaration and the array shape.
func destinationOf(declaration *sqlmodel.TypeDeclaration, sqlType *sqlmodel.SQLType) destinationKey {
	key := destinationKey{declaration: *declaration, dimensions: 0, nullableElements: false}
	for sqlType != nil && key.dimensions < sqlmodel.MaxArrayDimensions && sqlType.Category == sqlmodel.TypeCategoryArray && sqlType.ElementType != nil {
		key.dimensions++
		sqlType = sqlType.ElementType
	}
	key.nullableElements = key.dimensions != 0 && sqlType.Nullable
	return key
}

// Set records a finished destination for a declared value of the given shape.
//
// Takes declaration (*sqlmodel.TypeDeclaration) which identifies the type override.
// Takes sqlType (*sqlmodel.SQLType) which describes the SQL type.
// Takes destination (*GoType) which holds the mapped Go type.
func (d Destinations) Set(declaration *sqlmodel.TypeDeclaration, sqlType *sqlmodel.SQLType, destination *GoType) {
	d[destinationOf(declaration, sqlType)] = destination
}

// Override returns the destination for a declared value, or nil for the ordinary mapping.
//
// Takes declaration (*sqlmodel.TypeDeclaration) which identifies the type override.
// Takes sqlType (*sqlmodel.SQLType) which describes the SQL type.
//
// Returns *GoType which is the override, or nil when none applies.
func (d Destinations) Override(declaration *sqlmodel.TypeDeclaration, sqlType *sqlmodel.SQLType) *GoType {
	if declaration == nil || d == nil {
		return nil
	}
	return d[destinationOf(declaration, sqlType)]
}

// ColumnOverride returns the declared destination of a schema column.
//
// Takes resolver (GoTypeResolver) which resolves SQL types to Go types.
// Takes column (*sqlmodel.Column) which identifies the schema column.
//
// Returns *GoType which is the override, or nil when none applies.
func ColumnOverride(resolver GoTypeResolver, column *sqlmodel.Column) *GoType {
	if resolver == nil || column.Declaration == nil {
		return nil
	}
	value := column.ValueType()
	return resolver.Override(column.Declaration, &value)
}

// OutputOverride returns the declared destination of a query result.
//
// Takes resolver (GoTypeResolver) which resolves SQL types to Go types.
// Takes column (*sqlmodel.OutputColumn) which identifies the result column.
//
// Returns *GoType which is the override, or nil when none applies.
func OutputOverride(resolver GoTypeResolver, column *sqlmodel.OutputColumn) *GoType {
	if resolver == nil || column.Declaration == nil {
		return nil
	}
	return resolver.Override(column.Declaration, &column.SQLType)
}

// ParameterOverride returns the declared destination of a bind. A list bind's declaration
// names an individual element.
//
// Takes resolver (GoTypeResolver) which resolves SQL types to Go types.
// Takes parameter (*sqlmodel.QueryParameter) which describes the SQL parameter.
//
// Returns *GoType which is the override, or nil when none applies.
func ParameterOverride(resolver GoTypeResolver, parameter *sqlmodel.QueryParameter) *GoType {
	if resolver == nil || parameter.Declaration == nil {
		return nil
	}
	if parameter.IsSlice {
		return resolver.Override(parameter.Declaration, nil)
	}
	return resolver.Override(parameter.Declaration, &parameter.SQLType)
}
