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

import (
	"slices"

	"seagull.sh/seagull/internal/sqlmodel"
)

// RoutineKind selects the routine namespace used by a DROP statement.
type RoutineKind uint8

const (
	// RoutineByName selects a dialect's name-only DROP.
	RoutineByName RoutineKind = iota

	// RoutineFunction selects a PostgreSQL-family function.
	RoutineFunction

	// RoutineProcedure selects a PostgreSQL-family procedure.
	RoutineProcedure
)

// CreateSequence declares a sequence and the columns that can be read from it.
type CreateSequence struct {
	// Sequence is the declared name.
	Sequence sqlmodel.TableName

	// Owner identifies the owning column when specified.
	Owner sqlmodel.ColumnOrigin

	// Columns holds the visible columns of the sequence relation.
	Columns []sqlmodel.Column

	// IfNotExists leaves an existing sequence unchanged.
	IfNotExists bool

	// Replaces permits replacing an existing object.
	Replaces bool
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationCreateSequence.
func (*CreateSequence) schemaKind() MutationKind { return MutationCreateSequence }

// DropSequence removes the named sequence.
type DropSequence struct {
	// Sequence names the sequence to drop.
	Sequence sqlmodel.TableName

	DropGuard
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationDropSequence.
func (*DropSequence) schemaKind() MutationKind { return MutationDropSequence }

// ExchangeTables swaps the names of two tables or views.
type ExchangeTables struct {
	// Left names the first table in the exchange.
	Left sqlmodel.TableName

	// Right names the second table in the exchange.
	Right sqlmodel.TableName

	// Cluster names the cluster in an ON CLUSTER clause.
	Cluster string
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationExchangeTables.
func (*ExchangeTables) schemaKind() MutationKind { return MutationExchangeTables }

// PartitionLink names the parent in ALTER TABLE and the child in its PARTITION clause.
type PartitionLink struct {
	// Partition names the partition being attached or detached.
	Partition sqlmodel.TableName

	AlterTableTarget
}

// LinkedPartition returns the operands of an ATTACH or DETACH PARTITION action.
//
// Returns *PartitionLink which points to the partition operands.
func (link *PartitionLink) LinkedPartition() *PartitionLink { return link }

// AttachPartition attaches an existing table as a partition.
type AttachPartition struct{ PartitionLink }

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationAttachPartition.
func (*AttachPartition) schemaKind() MutationKind { return MutationAttachPartition }

// DetachPartition detaches a partition from its parent.
type DetachPartition struct{ PartitionLink }

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationDetachPartition.
func (*DetachPartition) schemaKind() MutationKind { return MutationDetachPartition }

// CreateFunction declares a function, its body and any columns it returns.
type CreateFunction struct {
	// ProcedureInputs excludes the OUT slots needed only by CALL.
	ProcedureInputs []sqlmodel.FunctionArgument

	// Function holds the function's definition.
	Function *FunctionDefinition

	// Name holds the declared routine name.
	Name sqlmodel.TableName

	// Columns lists the routine's result columns.
	Columns []sqlmodel.Column

	// IfNotExists records an IF NOT EXISTS clause.
	IfNotExists bool

	// Replaces permits replacing an existing definition.
	Replaces bool
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationCreateFunction.
func (*CreateFunction) schemaKind() MutationKind { return MutationCreateFunction }

// DropFunction identifies the named routine and the input arguments of its overload.
type DropFunction struct {
	// Name holds the declared routine name.
	Name sqlmodel.TableName

	// Arguments lists the signature arguments used to select an overload.
	Arguments []sqlmodel.FunctionArgument

	DropGuard

	// FirstSchema confines an omitted signature to the first schema defining the name.
	FirstSchema bool

	// AllowOutputTypes permits a mode-free procedure signature to include OUT slots.
	AllowOutputTypes bool

	// Routine selects a function or procedure.
	Routine RoutineKind
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationDropFunction.
func (*DropFunction) schemaKind() MutationKind { return MutationDropFunction }

// CreateIndex declares an index on a relation, including its name scope and dependencies.
type CreateIndex struct {
	// Table names the affected table.
	Table sqlmodel.TableName

	// Elements lists the index key expressions.
	Elements []string

	// ReadingClauses records which columns each expression or constraint reads.
	ReadingClauses []ReadingClause

	// Index holds the index definition.
	Index sqlmodel.Index

	// IndexScope determines which existing indexes can conflict by name.
	IndexScope IndexNameScope

	// IfNotExists records an IF NOT EXISTS clause.
	IfNotExists bool
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationCreateIndex.
func (*CreateIndex) schemaKind() MutationKind { return MutationCreateIndex }

// NewIndex holds the ordered index keys separately from the parser's working slice.
//
// Takes name (string) which names the index.
// Takes columns ([]string) which lists the index columns in key order.
// Takes unique (bool) which marks a unique index.
// Takes fullText (bool) which marks a full-text index.
//
// Returns sqlmodel.Index which owns a copy of the column slice.
func NewIndex(name string, columns []string, unique, fullText bool) sqlmodel.Index {
	return sqlmodel.Index{Name: name, Columns: slices.Clone(columns), IsUnique: unique, IsFullText: fullText, IsPrimary: false, Origin: sqlmodel.MigrationOrigin{}}
}

// DropIndex removes an index along the search path, or from the named table when given.
type DropIndex struct {
	// Index names the index to drop.
	Index sqlmodel.TableName

	// Table names the owning table when specified.
	Table sqlmodel.TableName

	DropGuard
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationDropIndex.
func (*DropIndex) schemaKind() MutationKind { return MutationDropIndex }

// DroppedRelation names the relation and records how DROP treats its dependants.
type DroppedRelation struct {
	// Relation names the affected table or view.
	Relation sqlmodel.TableName

	// Cluster names the cluster in an ON CLUSTER clause.
	Cluster string

	DropGuard

	// Cascade records the CASCADE modifier.
	Cascade bool
}

// DropTable removes a table and, where requested, its dependants.
type DropTable struct{ DroppedRelation }

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationDropTable.
func (*DropTable) schemaKind() MutationKind { return MutationDropTable }

// DropView removes a view and, where requested, its dependants.
type DropView struct{ DroppedRelation }

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationDropView.
func (*DropView) schemaKind() MutationKind { return MutationDropView }

// NewDropTable makes a DROP TABLE statement for the given qualified name.
//
// Takes name (sqlmodel.TableName) which names the object being declared.
// Takes ifExists (bool) which permits an absent target.
//
// Returns *SchemaChange which drops the specified table.
func NewDropTable(name sqlmodel.TableName, ifExists bool) *SchemaChange {
	return NewSchemaChange(&DropTable{DroppedRelation: DroppedRelation{
		Relation:  name,
		DropGuard: DropGuard{IfExists: ifExists},
		Cluster:   "",
		Cascade:   false,
	}})
}

// NewDropView makes a DROP VIEW statement for the given qualified name.
//
// Takes name (sqlmodel.TableName) which names the object being declared.
// Takes ifExists (bool) which permits an absent target.
//
// Returns *SchemaChange which drops the specified view.
func NewDropView(name sqlmodel.TableName, ifExists bool) *SchemaChange {
	return NewSchemaChange(&DropView{DroppedRelation: DroppedRelation{
		Relation:  name,
		DropGuard: DropGuard{IfExists: ifExists},
		Cluster:   "",
		Cascade:   false,
	}})
}

// AlteredRelation names a table, view or sequence and any restriction on its kind.
type AlteredRelation struct {
	AlterTableTarget

	// TargetKind restricts the operation to this kind of relation.
	TargetKind ObjectKind
}

// RenameRelation gives a relation a new name within its schema.
type RenameRelation struct {
	// NewName gives the name after the rename.
	NewName string

	AlteredRelation

	// IndexScope determines which existing indexes can conflict by name.
	IndexScope IndexNameScope
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationAlterTableRenameTable.
func (*RenameRelation) schemaKind() MutationKind { return MutationAlterTableRenameTable }

// MoveRelation moves a relation into another schema.
type MoveRelation struct {
	// NewSchema names the destination schema.
	NewSchema string

	AlteredRelation
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationAlterTableSetSchema.
func (*MoveRelation) schemaKind() MutationKind { return MutationAlterTableSetSchema }

// Comment sets or removes a comment on an object or a relation's column.
type Comment struct {
	// BuiltinType is the fallback when an unqualified type name may refer to a user type or
	// to a built-in type on the search path.
	BuiltinType *BuiltinTypeComment

	ClusterClause

	// Object names the object receiving the comment.
	Object sqlmodel.TableName

	// Column names the affected column.
	Column string

	// Text holds the comment text.
	Text string

	// On identifies the kind of object receiving the comment.
	On ObjectKind

	// RequireObject requires the target to exist in the catalogue.
	RequireObject bool

	// IfColumnExists skips an absent column on an existing relation.
	IfColumnExists bool

	// ArrayType distinguishes the array type from the element named by Object.
	ArrayType bool

	// SchemaQualifiedType identifies a type named by exactly schema and type, for engines
	// that check the local descriptor kind.
	SchemaQualifiedType bool
}

// BuiltinTypeComment records the built-in type's search-path schema and the dialect's
// optional located refusal if that type is selected.
type BuiltinTypeComment struct {
	// Refusal is the dialect's located error when the built-in type is selected, or nil.
	Refusal error

	// Schema names the search-path schema holding the built-in type.
	Schema string

	// CatalogArray identifies a known system array which can have a distinct local namesake.
	CatalogArray bool
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationComment.
func (*Comment) schemaKind() MutationKind { return MutationComment }

// CreateView declares a view and its analysed query.
type CreateView struct {
	RelationStorage

	// View names the affected view.
	View sqlmodel.TableName

	// Definition holds the view's defining query.
	Definition *RawQueryAnalysis

	// Columns lists columns explicitly declared on the view.
	Columns []sqlmodel.Column

	// UndeclaredColumns determines how to treat undeclared view columns.
	UndeclaredColumns UndeclaredColumns

	// Kind distinguishes ordinary and materialized views.
	Kind sqlmodel.ViewKind

	// IndexScope determines which existing indexes can conflict by name.
	IndexScope IndexNameScope

	// IfNotExists records an IF NOT EXISTS clause.
	IfNotExists bool

	// Replaces permits replacing an existing definition.
	Replaces bool
}

// NewCreateView starts a view declaration under its written name.
//
// Takes name (sqlmodel.TableName) which names the object being declared.
//
// Returns *CreateView which declares an ordinary view.
func NewCreateView(name sqlmodel.TableName) *CreateView {
	return &CreateView{
		View:              name,
		RelationStorage:   RelationStorage{},
		Definition:        nil,
		Columns:           nil,
		UndeclaredColumns: UndeclaredColumnsKept,
		Kind:              sqlmodel.ViewOrdinary,
		IndexScope:        IndexNamesInSchema,
		IfNotExists:       false,
		Replaces:          false,
	}
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationCreateView.
func (*CreateView) schemaKind() MutationKind { return MutationCreateView }
