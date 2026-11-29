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

package ast

import "seagull.sh/seagull/internal/sqlmodel"

// CreateRange declares a range, its subtype and its multirange.
type CreateRange struct {
	// Type names the range type.
	Type sqlmodel.TableName

	// Companion names the range's multirange type.
	Companion sqlmodel.TableName

	// Subtype is the element type the range spans.
	Subtype sqlmodel.SQLType

	// DefaultCompanion places a derived companion in the range's own schema.
	DefaultCompanion bool
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationCreateRange.
func (*CreateRange) schemaKind() MutationKind { return MutationCreateRange }

// CreateEnum creates a named enumeration.
type CreateEnum struct {
	// Type names the affected type.
	Type sqlmodel.TableName

	// Values lists the enum labels in declaration order.
	Values []string

	// IfNotExists records an IF NOT EXISTS clause.
	IfNotExists bool
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationCreateEnum.
func (*CreateEnum) schemaKind() MutationKind { return MutationCreateEnum }

// AlterEnumAddValue adds one or more ordered enumeration labels.
type AlterEnumAddValue struct {
	// Type names the affected type.
	Type sqlmodel.TableName

	// Values lists the enum labels in declaration order.
	Values []string

	// Placement positions new labels relative to an existing label.
	Placement Placement

	// IfNotExists records an IF NOT EXISTS clause.
	IfNotExists bool
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationAlterEnumAddValue.
func (*AlterEnumAddValue) schemaKind() MutationKind { return MutationAlterEnumAddValue }

// AlterEnumRenameValue renames an enumeration label.
type AlterEnumRenameValue struct {
	// Type names the affected type.
	Type sqlmodel.TableName

	// From names the existing enum label.
	From string

	// To gives the replacement enum label.
	To string
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationAlterEnumRenameValue.
func (*AlterEnumRenameValue) schemaKind() MutationKind { return MutationAlterEnumRenameValue }

// DropEnum removes an enumeration.
type DropEnum struct {
	// Type names the affected type.
	Type sqlmodel.TableName

	DropGuard
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationDropEnum.
func (*DropEnum) schemaKind() MutationKind { return MutationDropEnum }

// CreateCompositeType declares the fields of a composite type.
type CreateCompositeType struct {
	// Type names the affected type.
	Type sqlmodel.TableName

	// Fields lists the composite type's fields in declaration order.
	Fields []sqlmodel.Column

	// IfNotExists records an IF NOT EXISTS clause.
	IfNotExists bool
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationCreateCompositeType.
func (*CreateCompositeType) schemaKind() MutationKind { return MutationCreateCompositeType }

// CreateDomain declares a domain over a base column type.
type CreateDomain struct {
	// Base describes the domain's base type and nullability.
	Base *sqlmodel.Column

	// Type names the affected type.
	Type sqlmodel.TableName

	// IfNotExists records an IF NOT EXISTS clause.
	IfNotExists bool
}

// DropType removes an enum, composite or domain.
type DropType struct {
	// Type names the affected type.
	Type sqlmodel.TableName

	DropGuard

	// Cascade records a CASCADE clause.
	Cascade bool
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationDropType.
func (*DropType) schemaKind() MutationKind { return MutationDropType }

// AlterTypeRename changes the local name of a type.
type AlterTypeRename struct {
	// Type names the affected type.
	Type sqlmodel.TableName

	// NewName gives the name after the rename.
	NewName string
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationAlterTypeRename.
func (*AlterTypeRename) schemaKind() MutationKind { return MutationAlterTypeRename }

// AlterTypeSetSchema moves a type to another schema.
type AlterTypeSetSchema struct {
	// Type names the affected type.
	Type sqlmodel.TableName

	// NewSchema names the destination schema.
	NewSchema string
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationAlterTypeSetSchema.
func (*AlterTypeSetSchema) schemaKind() MutationKind { return MutationAlterTypeSetSchema }

// NewDomain records the declared base type and dimensions, including its nullability.
//
// Takes name (sqlmodel.TableName) which names the object being declared.
// Takes baseType (sqlmodel.SQLType) which describes the domain's underlying SQL type.
// Takes dimensions (int) which counts the array dimensions.
// Takes notNull (bool) which requires a non-null domain value.
// Takes ifNotExists (bool) which permits an existing target.
//
// Returns *CreateDomain which holds the domain declaration.
func NewDomain(name sqlmodel.TableName, baseType sqlmodel.SQLType, dimensions int, notNull, ifNotExists bool) *CreateDomain {
	base := sqlmodel.NewColumn(name.Name, baseType, !notNull)
	base.ArrayDimensions = dimensions
	base.IsArray = dimensions > 0
	return &CreateDomain{Type: name, Base: &base, IfNotExists: ifNotExists}
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationCreateDomain.
func (*CreateDomain) schemaKind() MutationKind { return MutationCreateDomain }
