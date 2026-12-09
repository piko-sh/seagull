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
	// AlterColumn changes one existing column of a relation.
	AlterColumn = ast.AlterColumn

	// ColumnChange is the action following an ALTER COLUMN target.
	ColumnChange = ast.ColumnChange

	// SetNullability records SET NOT NULL (false) or DROP NOT NULL (true).
	SetNullability = ast.SetNullability

	// SetDefault records whether the default is present after SET or DROP DEFAULT.
	SetDefault = ast.SetDefault

	// SetColumnType changes the type while retaining the other column attributes.
	SetColumnType = ast.SetColumnType

	// ReplaceColumn supplies the definition and any explicit NULL clause.
	ReplaceColumn = ast.ReplaceColumn

	// RelationMetadata records dialect-specific attributes of an existing table or view.
	RelationMetadata = ast.RelationMetadata
)

// ColumnType records the new type and array shape of a named column.
//
// Takes name (string) which names the column.
// Takes sqlType (dialect.SQLType) which describes the new column type.
// Takes dimensions (int) which counts the array dimensions.
//
// Returns *SetColumnType which holds the replacement type and array shape.
func ColumnType(name string, sqlType dialect.SQLType, dimensions int) *SetColumnType {
	return ast.ColumnType(name, sqlType, dimensions)
}
