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
	// RelationStorage records the storage clauses shared by tables and materialised views.
	RelationStorage = ast.RelationStorage

	// CreateTable declares a table with its columns, inherited and copied relations, or AS
	// query.
	CreateTable = ast.CreateTable
)

// NewCreateTable starts a table declaration under its written name.
//
// Takes name (dialect.TableName) which names the object being declared.
//
// Returns *CreateTable which holds the empty table declaration.
func NewCreateTable(name dialect.TableName) *CreateTable {
	return ast.NewCreateTable(name)
}
