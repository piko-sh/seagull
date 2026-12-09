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

package dialect_ast

import (
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/sdk/dialect"
)

type (
	// CreateRange declares a range, its subtype and its multirange.
	CreateRange = ast.CreateRange

	// CreateEnum creates a named enumeration.
	CreateEnum = ast.CreateEnum

	// AlterEnumAddValue adds one or more ordered enumeration labels.
	AlterEnumAddValue = ast.AlterEnumAddValue

	// AlterEnumRenameValue renames an enumeration label.
	AlterEnumRenameValue = ast.AlterEnumRenameValue

	// DropEnum removes an enumeration.
	DropEnum = ast.DropEnum

	// CreateCompositeType declares the fields of a composite type.
	CreateCompositeType = ast.CreateCompositeType

	// CreateDomain declares a domain over a base column type.
	CreateDomain = ast.CreateDomain

	// DropType removes an enum, composite or domain.
	DropType = ast.DropType

	// AlterTypeRename changes the local name of a type.
	AlterTypeRename = ast.AlterTypeRename

	// AlterTypeSetSchema moves a type to another schema.
	AlterTypeSetSchema = ast.AlterTypeSetSchema
)

// NewDomain records the declared base type and dimensions, including its nullability.
//
// Takes name (dialect.TableName) which names the object being declared.
// Takes baseType (dialect.SQLType) which describes the domain's underlying SQL type.
// Takes dimensions (int) which counts the array dimensions.
// Takes notNull (bool) which requires a non-null domain value.
// Takes ifNotExists (bool) which permits an existing target.
//
// Returns *CreateDomain which holds the domain declaration.
func NewDomain(name dialect.TableName, baseType dialect.SQLType, dimensions int, notNull bool, ifNotExists bool) *CreateDomain {
	return ast.NewDomain(name, baseType, dimensions, notNull, ifNotExists)
}
