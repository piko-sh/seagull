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

const (
	// RoutineByName selects a dialect's name-only DROP.
	RoutineByName = ast.RoutineByName

	// RoutineFunction selects a PostgreSQL-family function.
	RoutineFunction = ast.RoutineFunction

	// RoutineProcedure selects a PostgreSQL-family procedure.
	RoutineProcedure = ast.RoutineProcedure
)

type (
	// RoutineKind selects the routine namespace used by a DROP statement.
	RoutineKind = ast.RoutineKind

	// CreateSequence declares a sequence and the columns that can be read from it.
	CreateSequence = ast.CreateSequence

	// DropSequence removes the named sequence.
	DropSequence = ast.DropSequence

	// ExchangeTables swaps the names of two tables or views.
	ExchangeTables = ast.ExchangeTables

	// PartitionLink names the parent in ALTER TABLE and the child in its PARTITION clause.
	PartitionLink = ast.PartitionLink

	// AttachPartition attaches an existing table as a partition.
	AttachPartition = ast.AttachPartition

	// DetachPartition detaches a partition from its parent.
	DetachPartition = ast.DetachPartition

	// CreateFunction declares a function, its body and any columns it returns.
	CreateFunction = ast.CreateFunction

	// DropFunction identifies the named routine and the input arguments of its overload.
	DropFunction = ast.DropFunction

	// CreateIndex declares an index on a relation, including its name scope and
	// dependencies.
	CreateIndex = ast.CreateIndex

	// DropIndex removes an index along the search path, or from the named table when given.
	DropIndex = ast.DropIndex

	// DroppedRelation names the relation and records how DROP treats its dependants.
	DroppedRelation = ast.DroppedRelation

	// DropTable removes a table and, where requested, its dependants.
	DropTable = ast.DropTable

	// DropView removes a view and, where requested, its dependants.
	DropView = ast.DropView

	// AlteredRelation names a table, view or sequence and any restriction on its kind.
	AlteredRelation = ast.AlteredRelation

	// RenameRelation gives a relation a new name within its schema.
	RenameRelation = ast.RenameRelation

	// MoveRelation moves a relation into another schema.
	MoveRelation = ast.MoveRelation

	// Comment sets or removes a comment on an object or a relation's column.
	Comment = ast.Comment

	// BuiltinTypeComment records the built-in type's search-path schema and the dialect's
	// optional located refusal if that type is selected.
	BuiltinTypeComment = ast.BuiltinTypeComment

	// CreateView declares a view and its analysed query.
	CreateView = ast.CreateView
)

// NewIndex holds the ordered index keys separately from the parser's working slice.
//
// Takes name (string) which names the index.
// Takes columns ([]string) which lists the index columns in key order.
// Takes unique (bool) which marks a unique index.
// Takes fullText (bool) which marks a full-text index.
//
// Returns dialect.Index which owns a copy of the column slice.
func NewIndex(name string, columns []string, unique bool, fullText bool) dialect.Index {
	return ast.NewIndex(name, columns, unique, fullText)
}

// NewDropTable makes a DROP TABLE statement for the given qualified name.
//
// Takes name (dialect.TableName) which names the object being declared.
// Takes ifExists (bool) which permits an absent target.
//
// Returns *SchemaChange which drops the specified table.
func NewDropTable(name dialect.TableName, ifExists bool) *SchemaChange {
	return ast.NewDropTable(name, ifExists)
}

// NewDropView makes a DROP VIEW statement for the given qualified name.
//
// Takes name (dialect.TableName) which names the object being declared.
// Takes ifExists (bool) which permits an absent target.
//
// Returns *SchemaChange which drops the specified view.
func NewDropView(name dialect.TableName, ifExists bool) *SchemaChange {
	return ast.NewDropView(name, ifExists)
}

// NewCreateView starts a view declaration under its written name.
//
// Takes name (dialect.TableName) which names the object being declared.
//
// Returns *CreateView which declares an ordinary view.
func NewCreateView(name dialect.TableName) *CreateView {
	return ast.NewCreateView(name)
}
