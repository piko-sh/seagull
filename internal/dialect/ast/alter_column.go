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

// AlterColumn changes one existing column of a relation.
type AlterColumn struct {
	AlterTableTarget

	// Column names the affected column.
	Column string

	// Action specifies the change to apply.
	Action ColumnChange

	// Placement positions the added or altered column.
	Placement Placement

	// IfColumnExists skips an absent column on an existing relation.
	IfColumnExists bool
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationAlterTableAlterColumn.
func (*AlterColumn) schemaKind() MutationKind { return MutationAlterTableAlterColumn }

// ColumnChange is the action following an ALTER COLUMN target.
type ColumnChange interface {
	// columnChange identifies an ALTER COLUMN action.
	columnChange()
}

// SetNullability records SET NOT NULL (false) or DROP NOT NULL (true).
type SetNullability bool

// columnChange identifies SetNullability as an ALTER COLUMN action.
func (SetNullability) columnChange() {}

// SetDefault records whether the default is present after SET or DROP DEFAULT.
type SetDefault bool

// columnChange identifies SetDefault as an ALTER COLUMN action.
func (SetDefault) columnChange() {}

// SetColumnType changes the type while retaining the other column attributes.
type SetColumnType struct {
	// Definition supplies the replacement column definition.
	Definition sqlmodel.Column
}

// columnChange identifies SetColumnType as an ALTER COLUMN action.
func (*SetColumnType) columnChange() {}

// ColumnType records the new type and array shape of a named column.
//
// Takes name (string) which names the column.
// Takes sqlType (sqlmodel.SQLType) which describes the new column type.
// Takes dimensions (int) which counts the array dimensions.
//
// Returns *SetColumnType which holds the replacement type and array shape.
func ColumnType(name string, sqlType sqlmodel.SQLType, dimensions int) *SetColumnType {
	column := sqlmodel.NewColumn(name, sqlType, true)
	column.ArrayDimensions = dimensions
	column.IsArray = dimensions > 0
	return &SetColumnType{Definition: column}
}

// ReplaceColumn supplies the definition and any explicit NULL clause.
type ReplaceColumn struct {
	// Definition supplies the replacement column definition.
	Definition sqlmodel.Column

	// RefusesNullKey rejects an explicitly nullable primary key column.
	RefusesNullKey bool
}

// columnChange identifies ReplaceColumn as an ALTER COLUMN action.
func (*ReplaceColumn) columnChange() {}

// RelationMetadata records dialect-specific attributes of an existing table or view.
type RelationMetadata struct {
	// Attributes maps dialect-specific properties to their new values.
	Attributes map[string]string

	// Relation names the affected table or view.
	Relation sqlmodel.TableName
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationAlterTableAlterColumn.
func (*RelationMetadata) schemaKind() MutationKind { return MutationAlterTableAlterColumn }
