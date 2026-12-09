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
)

type (
	// SchemaOp is one DDL operation with its statement-specific operands.
	SchemaOp = ast.SchemaOp

	// ClusterClause identifies the cluster on which a distributed statement runs.
	ClusterClause = ast.ClusterClause

	// AlterTableTarget names the relation and records the modifiers on ALTER TABLE.
	AlterTableTarget = ast.AlterTableTarget

	// RenameColumn changes the name of an existing table or view column.
	RenameColumn = ast.RenameColumn

	// RenameConstraint changes a declared constraint name and its backing index name.
	RenameConstraint = ast.RenameConstraint

	// DropColumn removes a column, and optionally the nested fields it represents.
	DropColumn = ast.DropColumn

	// DropConstraint removes a named table constraint or its unnamed primary key.
	DropConstraint = ast.DropConstraint

	// CreateSchema creates a schema or database namespace.
	CreateSchema = ast.CreateSchema

	// DropGuard carries the IF EXISTS clause of a DROP operation.
	DropGuard = ast.DropGuard

	// DropSchema removes a namespace.
	DropSchema = ast.DropSchema

	// CreateTrigger declares a trigger on a table.
	CreateTrigger = ast.CreateTrigger

	// DropTrigger removes a named trigger.
	DropTrigger = ast.DropTrigger

	// CreateExtension installs an extension in the current database. Its objects go into
	// InstallSchema when the statement specifies WITH SCHEMA.
	CreateExtension = ast.CreateExtension

	// DropExtension unloads a database-wide extension.
	DropExtension = ast.DropExtension

	// SetSearchPath sets the session or transaction search path.
	SetSearchPath = ast.SetSearchPath

	// ResetSearchPath restores the configured search path.
	ResetSearchPath = ast.ResetSearchPath

	// AddConstraint adds table constraints and records which columns their expressions read.
	AddConstraint = ast.AddConstraint

	// AddColumn appends or inserts columns and records their named clauses.
	AddColumn = ast.AddColumn
)

// AlterTable names the relation an ALTER TABLE action operates on.
//
// Takes schema (string) which qualifies the table name.
// Takes table (string) which names the affected table.
//
// Returns AlterTableTarget which holds the qualified relation name.
func AlterTable(schema string, table string) AlterTableTarget {
	return ast.AlterTable(schema, table)
}

// NewSchemaChange attaches a typed operation to the DDL statement's replay metadata.
//
// Takes operation (SchemaOp) which identifies the DDL operation.
//
// Returns *SchemaChange which wraps the operation.
func NewSchemaChange(operation SchemaOp) *SchemaChange {
	return ast.NewSchemaChange(operation)
}
