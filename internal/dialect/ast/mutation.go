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
	"fmt"

	"seagull.sh/seagull/internal/sqlmodel"
)

// CopiedTable is a table whose columns a CREATE TABLE copies, as a LIKE element does.
type CopiedTable struct {
	// Table names the table whose columns are copied.
	Table sqlmodel.TableName

	// Position is how many of the mutation's own Columns come before the copied columns.
	Position int

	// Keys includes the source table's primary key and constraints when copying columns, as
	// MySQL CREATE TABLE LIKE and LIKE INCLUDING INDEXES do.
	Keys bool
}

// ColumnClauseName is the name a CONSTRAINT clause gives one clause of a column's
// definition, such as its DEFAULT, with the column it belongs to.
type ColumnClauseName struct {
	// Name is the name the clause is given.
	Name string

	// Column is the column whose definition holds the clause.
	Column string
}

// ReadingClause is a CHECK, FOREIGN KEY or generated column clause of a table's
// definition, with the columns it reads and the column whose definition holds it.
type ReadingClause struct {
	// Name is the name a CONSTRAINT clause gives the clause, or empty.
	Name string

	// Column is the column whose definition holds the clause, or empty for a clause of the
	// table.
	Column string

	// Reads lists the names the clause may read as columns.
	Reads []string
}

// Placement says where a column or an enum value goes among its siblings.
type Placement struct {
	// Anchor names the column or value a PlacementBefore or PlacementAfter is relative to.
	Anchor string

	// Kind says where the column or value goes.
	Kind PlacementKind
}

// PlacementKind says where a column or an enum value goes among its siblings.
type PlacementKind uint8

const (
	// PlacementDefault puts an added column or value last and leaves an altered column where
	// it is.
	PlacementDefault PlacementKind = iota

	// PlacementFirst puts the column or value first, as FIRST does.
	PlacementFirst

	// PlacementBefore puts the column or value just before Placement.Anchor, as BEFORE does.
	PlacementBefore

	// PlacementAfter puts the column or value just after Placement.Anchor, as AFTER does.
	PlacementAfter
)

// IndexNameScope defines which objects share an index name namespace.
type IndexNameScope uint8

const (
	// IndexNamesInSchema shares names among indexes in one schema.
	IndexNamesInSchema IndexNameScope = iota

	// IndexNamesInTable shares names only among indexes on one table.
	IndexNamesInTable

	// IndexNamesInRelations shares names with schema tables, views and sequences.
	IndexNamesInRelations

	// IndexNamesBesideRelations shares names among the indexes of one schema and keeps them
	// from its tables and views, as SQLite does. IF NOT EXISTS excuses only an object of the
	// kind the statement creates, so an index named as a table is refused, as is a table
	// named as an index.
	IndexNamesBesideRelations
)

// ColumnIndexPolicy defines how dropping a column affects its indexes.
type ColumnIndexPolicy uint8

const (
	// ColumnIndexesUnchanged leaves index handling outside the mutation's contract.
	ColumnIndexesUnchanged ColumnIndexPolicy = iota

	// ColumnIndexesDrop removes each index containing a dropped key, and each primary key,
	// unique constraint, check and foreign key of the table naming one, as PostgreSQL drops
	// the indexes and table constraints involving a dropped column.
	ColumnIndexesDrop

	// ColumnIndexesTrim removes dropped keys and deletes indexes left without keys.
	ColumnIndexesTrim

	// ColumnIndexesRestrict refuses to drop a column used by an index.
	ColumnIndexesRestrict

	// ColumnIndexesPreserveUnique trims ordinary indexes and rejects partial unique key
	// removal.
	ColumnIndexesPreserveUnique

	// ColumnIndexesDropExceptPrimary removes what ColumnIndexesDrop removes but refuses to
	// drop a column of the primary key, as CockroachDB does.
	ColumnIndexesDropExceptPrimary
)

// ObjectKind names the kind of catalogue object a mutation is restricted to.
type ObjectKind uint8

const (
	// ObjectKindAny is the zero value, meaning the mutation applies to whatever object its
	// kind addresses.
	ObjectKindAny ObjectKind = iota

	// ObjectKindTable restricts the mutation to a table.
	ObjectKindTable

	// ObjectKindView restricts the mutation to a view.
	ObjectKindView

	// ObjectKindSequence restricts the mutation to a sequence.
	ObjectKindSequence

	// ObjectKindMaterializedView restricts the mutation to a materialized view, and marks a
	// CREATE VIEW that creates one.
	ObjectKindMaterializedView

	// ObjectKindSchema marks a COMMENT ON SCHEMA, whose schema the catalogue must hold.
	ObjectKindSchema

	// ObjectKindFunction marks a COMMENT ON FUNCTION of a function that is not built in,
	// which the catalogue must hold.
	ObjectKindFunction

	// ObjectKindType marks a COMMENT ON TYPE of a type the catalogue must hold, where the
	// engine refuses a comment on a type it does not hold and on a built-in one.
	ObjectKindType
)

const (
	// MutationCreateTable identifies [CreateTable].
	MutationCreateTable MutationKind = iota

	// MutationDropTable identifies [DropTable].
	MutationDropTable

	// MutationAlterTableAddColumn identifies [AddColumn].
	MutationAlterTableAddColumn

	// MutationAlterTableDropColumn identifies [DropColumn].
	MutationAlterTableDropColumn

	// MutationAlterTableAlterColumn identifies [AlterColumn] or [RelationMetadata].
	MutationAlterTableAlterColumn

	// MutationAlterTableRenameColumn identifies [RenameColumn].
	MutationAlterTableRenameColumn

	// MutationAlterTableRenameTable identifies [RenameRelation].
	MutationAlterTableRenameTable

	// MutationAlterTableSetSchema identifies [MoveRelation].
	MutationAlterTableSetSchema

	// MutationCreateEnum identifies [CreateEnum].
	MutationCreateEnum

	// MutationAlterEnumAddValue identifies [AlterEnumAddValue].
	MutationAlterEnumAddValue

	// MutationAlterEnumRenameValue identifies [AlterEnumRenameValue].
	MutationAlterEnumRenameValue

	// MutationDropEnum identifies [DropEnum].
	MutationDropEnum

	// MutationCreateCompositeType identifies [CreateCompositeType].
	MutationCreateCompositeType

	// MutationDropType identifies [DropType].
	MutationDropType

	// MutationCreateFunction identifies [CreateFunction].
	MutationCreateFunction

	// MutationDropFunction identifies [DropFunction].
	MutationDropFunction

	// MutationCreateSchema identifies [CreateSchema].
	MutationCreateSchema

	// MutationDropSchema identifies [DropSchema].
	MutationDropSchema

	// MutationCreateView identifies [CreateView].
	MutationCreateView

	// MutationDropView identifies [DropView].
	MutationDropView

	// MutationCreateIndex identifies [CreateIndex].
	MutationCreateIndex

	// MutationDropIndex identifies [DropIndex].
	MutationDropIndex

	// MutationCreateExtension identifies [CreateExtension].
	MutationCreateExtension

	// MutationComment identifies [Comment].
	MutationComment

	// MutationCreateTrigger identifies [CreateTrigger].
	MutationCreateTrigger

	// MutationDropTrigger identifies [DropTrigger].
	MutationDropTrigger

	// MutationAlterTableAddConstraint identifies [AddConstraint].
	MutationAlterTableAddConstraint

	// MutationAlterTableDropConstraint identifies [DropConstraint].
	MutationAlterTableDropConstraint

	// MutationCreateSequence identifies [CreateSequence].
	MutationCreateSequence

	// MutationDropSequence identifies [DropSequence].
	MutationDropSequence

	// MutationAsyncDataUpdate identifies [AsyncDataUpdate].
	MutationAsyncDataUpdate

	// MutationAsyncDataDelete identifies [AsyncDataDelete].
	MutationAsyncDataDelete

	// MutationCreateDictionary identifies [CreateDictionary].
	MutationCreateDictionary

	// MutationDropDictionary identifies [DropDictionary].
	MutationDropDictionary

	// MutationExchangeTables identifies [ExchangeTables].
	MutationExchangeTables

	// MutationAlterTableAddProjection identifies [AddProjection].
	MutationAlterTableAddProjection

	// MutationAlterTableDropProjection identifies [DropProjection].
	MutationAlterTableDropProjection

	// MutationAlterTableMaterializeProjection identifies [MaterializeProjection].
	MutationAlterTableMaterializeProjection

	// MutationAlterTableAddSkippingIndex identifies [AddSkippingIndex].
	MutationAlterTableAddSkippingIndex

	// MutationAlterTableDropSkippingIndex identifies [DropSkippingIndex].
	MutationAlterTableDropSkippingIndex

	// MutationAlterTableMaterializeIndex identifies [MaterializeIndex].
	MutationAlterTableMaterializeIndex

	// MutationAlterTableAddStatistics identifies [AddStatistics].
	MutationAlterTableAddStatistics

	// MutationAlterTableDropStatistics identifies [DropStatistics].
	MutationAlterTableDropStatistics

	// MutationAlterTableMaterializeStatistics identifies [MaterializeStatistics].
	MutationAlterTableMaterializeStatistics

	// MutationAlterTableModifyStatistics identifies [ModifyStatistics].
	MutationAlterTableModifyStatistics

	// MutationAlterTableMaterializeColumn identifies [MaterializeColumn] or
	// [MaterializeTTL].
	MutationAlterTableMaterializeColumn

	// MutationAlterTableModifyColumn identifies [ModifyColumnProperty].
	MutationAlterTableModifyColumn

	// MutationAlterTableModifyQuery identifies [ModifyQuery].
	MutationAlterTableModifyQuery

	// MutationAlterTableModifyRefresh identifies [ModifyRefresh].
	MutationAlterTableModifyRefresh

	// MutationAlterTablePartition identifies [PartitionAction].
	MutationAlterTablePartition

	// MutationCreateUser identifies [CreateUser].
	MutationCreateUser

	// MutationAlterUser identifies [AlterUser].
	MutationAlterUser

	// MutationDropUser identifies [DropUser].
	MutationDropUser

	// MutationCreateRole identifies [CreateRole].
	MutationCreateRole

	// MutationAlterRole identifies [AlterRole].
	MutationAlterRole

	// MutationDropRole identifies [DropRole].
	MutationDropRole

	// MutationCreatePolicy identifies [CreatePolicy].
	MutationCreatePolicy

	// MutationAlterPolicy identifies [AlterPolicy].
	MutationAlterPolicy

	// MutationDropPolicy identifies [DropPolicy].
	MutationDropPolicy

	// MutationCreateQuota identifies [CreateQuota].
	MutationCreateQuota

	// MutationAlterQuota identifies [AlterQuota].
	MutationAlterQuota

	// MutationDropQuota identifies [DropQuota].
	MutationDropQuota

	// MutationCreateSettingsProfile identifies [CreateSettingsProfile].
	MutationCreateSettingsProfile

	// MutationAlterSettingsProfile identifies [AlterSettingsProfile].
	MutationAlterSettingsProfile

	// MutationDropSettingsProfile identifies [DropSettingsProfile].
	MutationDropSettingsProfile

	// MutationGrantManagement identifies [Grant] or [Revoke].
	MutationGrantManagement

	// MutationAttachTable identifies [AttachTable].
	MutationAttachTable

	// MutationDetachTable identifies [DetachTable].
	MutationDetachTable

	// MutationBackup identifies [Backup].
	MutationBackup

	// MutationRestore identifies [Restore].
	MutationRestore

	// MutationKillQuery identifies [KillQuery].
	MutationKillQuery

	// MutationKillMutation identifies [KillMutation].
	MutationKillMutation

	// MutationCreateDomain identifies [CreateDomain].
	MutationCreateDomain

	// MutationAttachPartition identifies [AttachPartition].
	MutationAttachPartition

	// MutationDetachPartition identifies [DetachPartition].
	MutationDetachPartition

	// MutationAlterTypeRename identifies [AlterTypeRename].
	MutationAlterTypeRename

	// MutationAlterTypeSetSchema identifies [AlterTypeSetSchema].
	MutationAlterTypeSetSchema

	// MutationSetSearchPath identifies [SetSearchPath].
	MutationSetSearchPath

	// MutationResetSearchPath identifies [ResetSearchPath].
	MutationResetSearchPath

	// MutationDropExtension identifies [DropExtension].
	MutationDropExtension

	// MutationAlterTableRenameConstraint identifies [RenameConstraint].
	MutationAlterTableRenameConstraint

	// MutationCreateRange identifies [CreateRange].
	MutationCreateRange

	// mutationKindCount is one past the last declared kind, and IsValid compares with it.
	mutationKindCount
)

// UndeclaredColumns is what an engine does with the columns of a view's query that the
// view's declared column list is too short to name. Every engine refuses a list longer
// than the query's columns.
type UndeclaredColumns uint8

const (
	// UndeclaredColumnsKept keeps the columns past the end of a shorter declared list under
	// their own names, as PostgreSQL and DuckDB do.
	UndeclaredColumnsKept UndeclaredColumns = iota

	// UndeclaredColumnsRefused refuses a declared list shorter than the query's columns, as
	// CockroachDB, MySQL, MariaDB, SQLite and ClickHouse do.
	UndeclaredColumnsRefused

	// UndeclaredColumnsUnchecked marks a declared list that is a target's schema, matched by
	// name, as a ClickHouse materialized view's is, so its length is not compared.
	UndeclaredColumnsUnchecked
)

// String names the object kind, such as "sequence", or gives the number of a value that
// is not a declared kind.
//
// Returns string which is the name.
func (kind ObjectKind) String() string {
	switch kind {
	case ObjectKindAny:
		return "any"
	case ObjectKindTable:
		return "table"
	case ObjectKindView:
		return "view"
	case ObjectKindSequence:
		return "sequence"
	case ObjectKindMaterializedView:
		return "materialized view"
	case ObjectKindSchema:
		return "schema"
	case ObjectKindFunction:
		return "function"
	case ObjectKindType:
		return "type"
	default:
		return fmt.Sprintf("ObjectKind(%d)", uint8(kind))
	}
}

// MutationKind identifies the type of DDL mutation.
type MutationKind uint8

// IsValid reports whether the kind is one the ast package declares, so a consumer can
// reject a mutation whose kind it cannot know.
//
// Returns bool which is true for a declared kind.
func (kind MutationKind) IsValid() bool {
	return kind < mutationKindCount
}

// SchemaChange carries one schema operation with its replay order and source diagnostics.
type SchemaChange struct {
	// Op holds the statement-specific operands.
	Op SchemaOp

	// AdditionalMutations carries follow-up mutations produced by a single DDL statement
	// that the engine could not collapse into the primary mutation.
	//
	// The catalogue builder applies these in order immediately after the primary, with the
	// same Origin. Used for multi-action ALTER TABLE statements where a single statement
	// adds a column and also adds a constraint, for example.
	AdditionalMutations []*SchemaChange

	// Notes lists warnings about how the engine runs the statement, such as a setting under
	// which it refuses it, each with a message and the span it is about. The catalogue
	// builder reports each one at the statement.
	Notes []Warning

	// UnanalysedParts lists the parts of the statement the dialect could not analyse, such
	// as a view body whose columns it could not work out, each with a message saying what
	// was skipped and the span of the part.
	//
	// The catalogue builder reports each one at the statement, so the mutation still applies
	// but the gap is not silent.
	UnanalysedParts []Warning

	// Origin records which migration file produced this mutation. Set by the catalogue
	// builder before applying each mutation.
	Origin sqlmodel.MigrationOrigin
}

// Kind identifies the operation. A change without an operation has no valid kind.
//
// Returns MutationKind which is mutationKindCount for a nil change or missing operation.
func (change *SchemaChange) Kind() MutationKind {
	if change == nil || change.Op == nil {
		return mutationKindCount
	}
	return change.Op.schemaKind()
}

// FunctionDefinition is the input form of a function. It holds the signature the
// catalogue records, plus the parsed body the catalogue builder analyses to infer what
// the signature leaves open, such as the return type or whether the function writes data.
//
// The body never reaches the catalogue, because the builder stores only the embedded
// Function.
type FunctionDefinition struct {
	// Function is the signature the catalogue records for the function.
	*sqlmodel.Function

	// Body is the parsed expression tree of a function whose body fits in a single
	// expression, such as a ClickHouse lambda. Nil when the dialect leaves the body as text
	// in Function.BodySQL or does not capture it.
	Body Expression

	// BodyParameters lists the parameter names Body refers to, in declaration order, so the
	// analyser can bind them before resolving Body.
	BodyParameters []string
}

// NewFunctionDefinition returns the definition of a function with no parsed body.
//
// Takes function (*sqlmodel.Function) which is the function's signature.
//
// Returns *FunctionDefinition which carries only the signature.
func NewFunctionDefinition(function *sqlmodel.Function) *FunctionDefinition {
	return &FunctionDefinition{
		Function:       function,
		Body:           nil,
		BodyParameters: nil,
	}
}

// NewFunctionReference returns a definition that identifies a function by schema and name
// alone, with no arguments and a zero return type, for statements that name a function
// without declaring its full shape.
//
// Takes schemaName (string) which is the schema the function belongs to, or "" for the
// default.
// Takes functionName (string) which is the function's name.
//
// Returns *FunctionDefinition which carries only the schema and the name.
func NewFunctionReference(schemaName string, functionName string) *FunctionDefinition {
	function := sqlmodel.NewFunction(
		nil,
		sqlmodel.SQLType{},
		sqlmodel.FunctionNullableCalledOnNull,
		sqlmodel.WithFunctionName(functionName),
	)
	function.Schema = schemaName
	return NewFunctionDefinition(function)
}
