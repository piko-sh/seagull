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
	// PlacementDefault puts an added column or value last and leaves an altered column where
	// it is.
	PlacementDefault = ast.PlacementDefault

	// PlacementFirst puts the column or value first, as FIRST does.
	PlacementFirst = ast.PlacementFirst

	// PlacementBefore puts the column or value just before Placement.Anchor, as BEFORE does.
	PlacementBefore = ast.PlacementBefore

	// PlacementAfter puts the column or value just after Placement.Anchor, as AFTER does.
	PlacementAfter = ast.PlacementAfter

	// IndexNamesInSchema shares names among indexes in one schema.
	IndexNamesInSchema = ast.IndexNamesInSchema

	// IndexNamesInTable shares names only among indexes on one table.
	IndexNamesInTable = ast.IndexNamesInTable

	// IndexNamesInRelations shares names with schema tables, views and sequences.
	IndexNamesInRelations = ast.IndexNamesInRelations

	// IndexNamesBesideRelations shares names among the indexes of one schema and keeps them
	// from its tables and views, as SQLite does. IF NOT EXISTS excuses only an object of the
	// kind the statement creates, so an index named as a table is refused, as is a table
	// named as an index.
	IndexNamesBesideRelations = ast.IndexNamesBesideRelations

	// ColumnIndexesUnchanged leaves index handling outside the mutation's contract.
	ColumnIndexesUnchanged = ast.ColumnIndexesUnchanged

	// ColumnIndexesDrop removes each index containing a dropped key, and each primary key,
	// unique constraint, check and foreign key of the table naming one, as PostgreSQL drops
	// the indexes and table constraints involving a dropped column.
	ColumnIndexesDrop = ast.ColumnIndexesDrop

	// ColumnIndexesTrim removes dropped keys and deletes indexes left without keys.
	ColumnIndexesTrim = ast.ColumnIndexesTrim

	// ColumnIndexesRestrict refuses to drop a column used by an index.
	ColumnIndexesRestrict = ast.ColumnIndexesRestrict

	// ColumnIndexesPreserveUnique trims ordinary indexes and rejects partial unique key
	// removal.
	ColumnIndexesPreserveUnique = ast.ColumnIndexesPreserveUnique

	// ColumnIndexesDropExceptPrimary removes what ColumnIndexesDrop removes but refuses to
	// drop a column of the primary key, as CockroachDB does.
	ColumnIndexesDropExceptPrimary = ast.ColumnIndexesDropExceptPrimary

	// ObjectKindAny is the zero value, meaning the mutation applies to whatever object its
	// kind addresses.
	ObjectKindAny = ast.ObjectKindAny

	// ObjectKindTable restricts the mutation to a table.
	ObjectKindTable = ast.ObjectKindTable

	// ObjectKindView restricts the mutation to a view.
	ObjectKindView = ast.ObjectKindView

	// ObjectKindSequence restricts the mutation to a sequence.
	ObjectKindSequence = ast.ObjectKindSequence

	// ObjectKindMaterializedView restricts the mutation to a materialised view, and marks a
	// CREATE VIEW that creates one.
	ObjectKindMaterializedView = ast.ObjectKindMaterializedView

	// ObjectKindSchema marks a COMMENT ON SCHEMA, whose schema the catalogue must hold.
	ObjectKindSchema = ast.ObjectKindSchema

	// ObjectKindFunction marks a COMMENT ON FUNCTION of a function that is not built in,
	// which the catalogue must hold.
	ObjectKindFunction = ast.ObjectKindFunction

	// ObjectKindType marks a COMMENT ON TYPE of a type the catalogue must hold, where the
	// engine refuses a comment on a type it does not hold and on a built-in one.
	ObjectKindType = ast.ObjectKindType

	// MutationCreateTable identifies [CreateTable].
	MutationCreateTable = ast.MutationCreateTable

	// MutationDropTable identifies [DropTable].
	MutationDropTable = ast.MutationDropTable

	// MutationAlterTableAddColumn identifies [AddColumn].
	MutationAlterTableAddColumn = ast.MutationAlterTableAddColumn

	// MutationAlterTableDropColumn identifies [DropColumn].
	MutationAlterTableDropColumn = ast.MutationAlterTableDropColumn

	// MutationAlterTableAlterColumn identifies [AlterColumn] or [RelationMetadata].
	MutationAlterTableAlterColumn = ast.MutationAlterTableAlterColumn

	// MutationAlterTableRenameColumn identifies [RenameColumn].
	MutationAlterTableRenameColumn = ast.MutationAlterTableRenameColumn

	// MutationAlterTableRenameTable identifies [RenameRelation].
	MutationAlterTableRenameTable = ast.MutationAlterTableRenameTable

	// MutationAlterTableSetSchema identifies [MoveRelation].
	MutationAlterTableSetSchema = ast.MutationAlterTableSetSchema

	// MutationCreateEnum identifies [CreateEnum].
	MutationCreateEnum = ast.MutationCreateEnum

	// MutationAlterEnumAddValue identifies [AlterEnumAddValue].
	MutationAlterEnumAddValue = ast.MutationAlterEnumAddValue

	// MutationAlterEnumRenameValue identifies [AlterEnumRenameValue].
	MutationAlterEnumRenameValue = ast.MutationAlterEnumRenameValue

	// MutationDropEnum identifies [DropEnum].
	MutationDropEnum = ast.MutationDropEnum

	// MutationCreateCompositeType identifies [CreateCompositeType].
	MutationCreateCompositeType = ast.MutationCreateCompositeType

	// MutationDropType identifies [DropType].
	MutationDropType = ast.MutationDropType

	// MutationCreateFunction identifies [CreateFunction].
	MutationCreateFunction = ast.MutationCreateFunction

	// MutationDropFunction identifies [DropFunction].
	MutationDropFunction = ast.MutationDropFunction

	// MutationCreateSchema identifies [CreateSchema].
	MutationCreateSchema = ast.MutationCreateSchema

	// MutationDropSchema identifies [DropSchema].
	MutationDropSchema = ast.MutationDropSchema

	// MutationCreateView identifies [CreateView].
	MutationCreateView = ast.MutationCreateView

	// MutationDropView identifies [DropView].
	MutationDropView = ast.MutationDropView

	// MutationCreateIndex identifies [CreateIndex].
	MutationCreateIndex = ast.MutationCreateIndex

	// MutationDropIndex identifies [DropIndex].
	MutationDropIndex = ast.MutationDropIndex

	// MutationCreateExtension identifies [CreateExtension].
	MutationCreateExtension = ast.MutationCreateExtension

	// MutationComment identifies [Comment].
	MutationComment = ast.MutationComment

	// MutationCreateTrigger identifies [CreateTrigger].
	MutationCreateTrigger = ast.MutationCreateTrigger

	// MutationDropTrigger identifies [DropTrigger].
	MutationDropTrigger = ast.MutationDropTrigger

	// MutationAlterTableAddConstraint identifies [AddConstraint].
	MutationAlterTableAddConstraint = ast.MutationAlterTableAddConstraint

	// MutationAlterTableDropConstraint identifies [DropConstraint].
	MutationAlterTableDropConstraint = ast.MutationAlterTableDropConstraint

	// MutationCreateSequence identifies [CreateSequence].
	MutationCreateSequence = ast.MutationCreateSequence

	// MutationDropSequence identifies [DropSequence].
	MutationDropSequence = ast.MutationDropSequence

	// MutationAsyncDataUpdate identifies [AsyncDataUpdate].
	MutationAsyncDataUpdate = ast.MutationAsyncDataUpdate

	// MutationAsyncDataDelete identifies [AsyncDataDelete].
	MutationAsyncDataDelete = ast.MutationAsyncDataDelete

	// MutationCreateDictionary identifies [CreateDictionary].
	MutationCreateDictionary = ast.MutationCreateDictionary

	// MutationDropDictionary identifies [DropDictionary].
	MutationDropDictionary = ast.MutationDropDictionary

	// MutationExchangeTables identifies [ExchangeTables].
	MutationExchangeTables = ast.MutationExchangeTables

	// MutationAlterTableAddProjection identifies [AddProjection].
	MutationAlterTableAddProjection = ast.MutationAlterTableAddProjection

	// MutationAlterTableDropProjection identifies [DropProjection].
	MutationAlterTableDropProjection = ast.MutationAlterTableDropProjection

	// MutationAlterTableMaterializeProjection identifies [MaterializeProjection].
	MutationAlterTableMaterializeProjection = ast.MutationAlterTableMaterializeProjection

	// MutationAlterTableAddSkippingIndex identifies [AddSkippingIndex].
	MutationAlterTableAddSkippingIndex = ast.MutationAlterTableAddSkippingIndex

	// MutationAlterTableDropSkippingIndex identifies [DropSkippingIndex].
	MutationAlterTableDropSkippingIndex = ast.MutationAlterTableDropSkippingIndex

	// MutationAlterTableMaterializeIndex identifies [MaterializeIndex].
	MutationAlterTableMaterializeIndex = ast.MutationAlterTableMaterializeIndex

	// MutationAlterTableAddStatistics identifies [AddStatistics].
	MutationAlterTableAddStatistics = ast.MutationAlterTableAddStatistics

	// MutationAlterTableDropStatistics identifies [DropStatistics].
	MutationAlterTableDropStatistics = ast.MutationAlterTableDropStatistics

	// MutationAlterTableMaterializeStatistics identifies [MaterializeStatistics].
	MutationAlterTableMaterializeStatistics = ast.MutationAlterTableMaterializeStatistics

	// MutationAlterTableModifyStatistics identifies [ModifyStatistics].
	MutationAlterTableModifyStatistics = ast.MutationAlterTableModifyStatistics

	// MutationAlterTableMaterializeColumn identifies [MaterializeColumn] or
	// [MaterializeTTL].
	MutationAlterTableMaterializeColumn = ast.MutationAlterTableMaterializeColumn

	// MutationAlterTableModifyColumn identifies [ModifyColumnProperty].
	MutationAlterTableModifyColumn = ast.MutationAlterTableModifyColumn

	// MutationAlterTableModifyQuery identifies [ModifyQuery].
	MutationAlterTableModifyQuery = ast.MutationAlterTableModifyQuery

	// MutationAlterTableModifyRefresh identifies [ModifyRefresh].
	MutationAlterTableModifyRefresh = ast.MutationAlterTableModifyRefresh

	// MutationAlterTablePartition identifies [PartitionAction].
	MutationAlterTablePartition = ast.MutationAlterTablePartition

	// MutationCreateUser identifies [CreateUser].
	MutationCreateUser = ast.MutationCreateUser

	// MutationAlterUser identifies [AlterUser].
	MutationAlterUser = ast.MutationAlterUser

	// MutationDropUser identifies [DropUser].
	MutationDropUser = ast.MutationDropUser

	// MutationCreateRole identifies [CreateRole].
	MutationCreateRole = ast.MutationCreateRole

	// MutationAlterRole identifies [AlterRole].
	MutationAlterRole = ast.MutationAlterRole

	// MutationDropRole identifies [DropRole].
	MutationDropRole = ast.MutationDropRole

	// MutationCreatePolicy identifies [CreatePolicy].
	MutationCreatePolicy = ast.MutationCreatePolicy

	// MutationAlterPolicy identifies [AlterPolicy].
	MutationAlterPolicy = ast.MutationAlterPolicy

	// MutationDropPolicy identifies [DropPolicy].
	MutationDropPolicy = ast.MutationDropPolicy

	// MutationCreateQuota identifies [CreateQuota].
	MutationCreateQuota = ast.MutationCreateQuota

	// MutationAlterQuota identifies [AlterQuota].
	MutationAlterQuota = ast.MutationAlterQuota

	// MutationDropQuota identifies [DropQuota].
	MutationDropQuota = ast.MutationDropQuota

	// MutationCreateSettingsProfile identifies [CreateSettingsProfile].
	MutationCreateSettingsProfile = ast.MutationCreateSettingsProfile

	// MutationAlterSettingsProfile identifies [AlterSettingsProfile].
	MutationAlterSettingsProfile = ast.MutationAlterSettingsProfile

	// MutationDropSettingsProfile identifies [DropSettingsProfile].
	MutationDropSettingsProfile = ast.MutationDropSettingsProfile

	// MutationGrantManagement identifies [Grant] or [Revoke].
	MutationGrantManagement = ast.MutationGrantManagement

	// MutationAttachTable identifies [AttachTable].
	MutationAttachTable = ast.MutationAttachTable

	// MutationDetachTable identifies [DetachTable].
	MutationDetachTable = ast.MutationDetachTable

	// MutationBackup identifies [Backup].
	MutationBackup = ast.MutationBackup

	// MutationRestore identifies [Restore].
	MutationRestore = ast.MutationRestore

	// MutationKillQuery identifies [KillQuery].
	MutationKillQuery = ast.MutationKillQuery

	// MutationKillMutation identifies [KillMutation].
	MutationKillMutation = ast.MutationKillMutation

	// MutationCreateDomain identifies [CreateDomain].
	MutationCreateDomain = ast.MutationCreateDomain

	// MutationAttachPartition identifies [AttachPartition].
	MutationAttachPartition = ast.MutationAttachPartition

	// MutationDetachPartition identifies [DetachPartition].
	MutationDetachPartition = ast.MutationDetachPartition

	// MutationAlterTypeRename identifies [AlterTypeRename].
	MutationAlterTypeRename = ast.MutationAlterTypeRename

	// MutationAlterTypeSetSchema identifies [AlterTypeSetSchema].
	MutationAlterTypeSetSchema = ast.MutationAlterTypeSetSchema

	// MutationSetSearchPath identifies [SetSearchPath].
	MutationSetSearchPath = ast.MutationSetSearchPath

	// MutationResetSearchPath identifies [ResetSearchPath].
	MutationResetSearchPath = ast.MutationResetSearchPath

	// MutationDropExtension identifies [DropExtension].
	MutationDropExtension = ast.MutationDropExtension

	// MutationAlterTableRenameConstraint identifies [RenameConstraint].
	MutationAlterTableRenameConstraint = ast.MutationAlterTableRenameConstraint

	// MutationCreateRange identifies [CreateRange].
	MutationCreateRange = ast.MutationCreateRange

	// UndeclaredColumnsKept keeps the columns past the end of a shorter declared list under
	// their own names, as PostgreSQL and DuckDB do.
	UndeclaredColumnsKept = ast.UndeclaredColumnsKept

	// UndeclaredColumnsRefused refuses a declared list shorter than the query's columns, as
	// CockroachDB, MySQL, MariaDB, SQLite and ClickHouse do.
	UndeclaredColumnsRefused = ast.UndeclaredColumnsRefused

	// UndeclaredColumnsUnchecked marks a declared list that is a target's schema, matched by
	// name, as a ClickHouse materialised view's is, so its length is not compared.
	UndeclaredColumnsUnchecked = ast.UndeclaredColumnsUnchecked
)

type (
	// CopiedTable is a table whose columns a CREATE TABLE copies, as a LIKE element does.
	CopiedTable = ast.CopiedTable

	// ColumnClauseName is the name a CONSTRAINT clause gives one clause of a column's
	// definition, such as its DEFAULT, with the column it belongs to.
	ColumnClauseName = ast.ColumnClauseName

	// ReadingClause is a CHECK, FOREIGN KEY or generated column clause of a table's
	// definition, with the columns it reads and the column whose definition holds it.
	ReadingClause = ast.ReadingClause

	// Placement says where a column or an enum value goes among its siblings.
	Placement = ast.Placement

	// PlacementKind says where a column or an enum value goes among its siblings.
	PlacementKind = ast.PlacementKind

	// IndexNameScope defines which objects share an index name namespace.
	IndexNameScope = ast.IndexNameScope

	// ColumnIndexPolicy defines how dropping a column affects its indexes.
	ColumnIndexPolicy = ast.ColumnIndexPolicy

	// ObjectKind names the kind of catalogue object a mutation is restricted to.
	ObjectKind = ast.ObjectKind

	// UndeclaredColumns is what an engine does with the columns of a view's query that the
	// view's declared column list is too short to name. Every engine refuses a list longer
	// than the query's columns.
	UndeclaredColumns = ast.UndeclaredColumns

	// MutationKind identifies the type of DDL mutation.
	MutationKind = ast.MutationKind

	// SchemaChange carries one schema operation with its replay order and source
	// diagnostics.
	SchemaChange = ast.SchemaChange

	// FunctionDefinition is the input form of a function. It holds the signature the
	// catalogue records, plus the parsed body the catalogue builder analyses to infer what
	// the signature leaves open, such as the return type or whether the function writes
	// data.
	//
	// The body never reaches the catalogue, because the builder stores only the embedded
	// Function.
	FunctionDefinition = ast.FunctionDefinition
)

// NewFunctionDefinition returns the definition of a function with no parsed body.
//
// Takes function (*dialect.Function) which is the function's signature.
//
// Returns *FunctionDefinition which carries only the signature.
func NewFunctionDefinition(function *dialect.Function) *FunctionDefinition {
	return ast.NewFunctionDefinition(function)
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
	return ast.NewFunctionReference(schemaName, functionName)
}
