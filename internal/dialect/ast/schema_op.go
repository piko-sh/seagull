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

// SchemaOp is one DDL operation with its statement-specific operands.
type SchemaOp interface {
	// schemaKind identifies the DDL operation.
	//
	// Returns MutationKind which selects the operation for replay.
	schemaKind() MutationKind
}

// ClusterClause identifies the cluster on which a distributed statement runs.
type ClusterClause struct {
	// Cluster names the cluster in an ON CLUSTER clause.
	Cluster string
}

// SetCluster records the ON CLUSTER clause shared by actions in an ALTER TABLE statement.
//
// Takes cluster (string) which names the cluster in the ON CLUSTER clause.
func (clause *ClusterClause) SetCluster(cluster string) { clause.Cluster = cluster }

// AlterTableTarget names the relation and records the modifiers on ALTER TABLE.
type AlterTableTarget struct {
	ClusterClause

	// Table holds the written qualifier and relation name.
	Table sqlmodel.TableName

	// IfExists skips the action when the relation is missing.
	IfExists bool

	// Only confines the change to the named table.
	Only bool
}

// AlterTable names the relation an ALTER TABLE action operates on.
//
// Takes schema (string) which qualifies the table name.
// Takes table (string) which names the affected table.
//
// Returns AlterTableTarget which holds the qualified relation name.
func AlterTable(schema, table string) AlterTableTarget {
	return AlterTableTarget{
		Table:         sqlmodel.TableName{Schema: schema, Name: table},
		ClusterClause: ClusterClause{},
		IfExists:      false,
		Only:          false,
	}
}

// alterTarget returns the shared ALTER TABLE operands.
//
// Returns *AlterTableTarget which points to the operation's target.
func (target *AlterTableTarget) alterTarget() *AlterTableTarget { return target }

// RenameColumn changes the name of an existing table or view column.
type RenameColumn struct {
	// From is the existing column name.
	From string

	// To is its new name.
	To string

	AlterTableTarget

	// IfColumnExists skips a missing column of an existing relation.
	IfColumnExists bool
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationAlterTableRenameColumn.
func (*RenameColumn) schemaKind() MutationKind { return MutationAlterTableRenameColumn }

// RenameConstraint changes a declared constraint name and its backing index name.
type RenameConstraint struct {
	// From is the old constraint name.
	From string

	// To is the new constraint name.
	To string

	AlterTableTarget

	// IndexScope determines which index names the new name may conflict with.
	IndexScope IndexNameScope
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationAlterTableRenameConstraint.
func (*RenameConstraint) schemaKind() MutationKind { return MutationAlterTableRenameConstraint }

// DropColumn removes a column, and optionally the nested fields it represents.
type DropColumn struct {
	// Name is the written column name.
	Name string

	// NestedPrefix selects stored fields under a flattened nested column.
	NestedPrefix string

	AlterTableTarget

	// Indexes describes the engine's treatment of dependent indexes.
	Indexes ColumnIndexPolicy

	// IfColumnExists skips an absent column on an existing relation.
	IfColumnExists bool

	// Cascade permits dropping foreign keys referencing this column.
	Cascade bool
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationAlterTableDropColumn.
func (*DropColumn) schemaKind() MutationKind { return MutationAlterTableDropColumn }

// DropConstraint removes a named table constraint or its unnamed primary key.
type DropConstraint struct {
	// Name is the constraint name. PrimaryKey selects the table's primary key instead.
	Name string

	AlterTableTarget

	// PrimaryKey is true for DROP PRIMARY KEY.
	PrimaryKey bool

	// IfConstraintExists skips an absent constraint.
	IfConstraintExists bool

	// Cascade records an explicit CASCADE clause.
	Cascade bool
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationAlterTableDropConstraint.
func (*DropConstraint) schemaKind() MutationKind { return MutationAlterTableDropConstraint }

// CreateSchema creates a schema or database namespace.
type CreateSchema struct {
	// Cluster names the cluster in an ON CLUSTER clause.
	Cluster string

	// Engine names the database engine when specified.
	Engine string

	// Comment holds the declared comment.
	Comment string

	// Name is the namespace name.
	Name string
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationCreateSchema.
func (*CreateSchema) schemaKind() MutationKind { return MutationCreateSchema }

// DropGuard carries the IF EXISTS clause of a DROP operation.
type DropGuard struct {
	// IfExists allows the target to be absent.
	IfExists bool
}

// dropGuard returns the operation's IF EXISTS guard.
//
// Returns *DropGuard which points to the operation's guard.
func (guard *DropGuard) dropGuard() *DropGuard { return guard }

// DropSchema removes a namespace.
type DropSchema struct {
	// Cluster names the cluster in an ON CLUSTER clause.
	Cluster string

	// Name is the namespace name.
	Name string

	DropGuard
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationDropSchema.
func (*DropSchema) schemaKind() MutationKind { return MutationDropSchema }

// CreateTrigger declares a trigger on a table.
type CreateTrigger struct {
	// Trigger names the trigger to create.
	Trigger sqlmodel.TableName

	// Table names the relation that fires the trigger.
	Table sqlmodel.TableName
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationCreateTrigger.
func (*CreateTrigger) schemaKind() MutationKind { return MutationCreateTrigger }

// DropTrigger removes a named trigger.
type DropTrigger struct {
	// Trigger names the trigger to remove.
	Trigger sqlmodel.TableName

	// Table is its owning relation when DROP names one.
	Table sqlmodel.TableName

	DropGuard
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationDropTrigger.
func (*DropTrigger) schemaKind() MutationKind { return MutationDropTrigger }

// ConditionalDrop reports whether a DROP operation permits its target to be absent.
//
// Returns bool which reports whether an absent target is allowed.
func (change *SchemaChange) ConditionalDrop() bool {
	if operation, ok := change.Op.(interface{ dropGuard() *DropGuard }); ok {
		return operation.dropGuard().IfExists
	}
	if extension, ok := change.Op.(*DropExtension); ok {
		return extension.IfExists
	}
	return false
}

// CreateExtension installs an extension in the current database. Its objects go into
// InstallSchema when the statement specifies WITH SCHEMA.
type CreateExtension struct {
	// Name is the database-wide extension name.
	Name string

	// InstallSchema is the schema to receive the extension's functions.
	InstallSchema string

	// IfNotExists records the written existence guard.
	IfNotExists bool
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationCreateExtension.
func (*CreateExtension) schemaKind() MutationKind { return MutationCreateExtension }

// DropExtension unloads a database-wide extension.
type DropExtension struct {
	// Name is the installed extension name.
	Name string

	// IfExists permits an absent extension.
	IfExists bool

	// Cascade permits dropping views that depend on an extension function.
	Cascade bool
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationDropExtension.
func (*DropExtension) schemaKind() MutationKind { return MutationDropExtension }

// SetSearchPath sets the session or transaction search path.
type SetSearchPath struct {
	// Schemas are the search entries in declaration order.
	Schemas []string

	// FirstUnresolved is the one-based position of an omitted session-dependent schema or
	// zero when all entries are literal names.
	FirstUnresolved int

	// FirstTypeSchemaExplicit means the first written name precedes every implicit type
	// namespace, including the current user's schema when it appears in the path.
	FirstTypeSchemaExplicit bool

	// RequireSchemas admits only schemas present in the supplied catalogue. An empty list in
	// this mode denotes a session path the schema source cannot determine.
	RequireSchemas bool

	// Local limits the setting to the current migration.
	Local bool
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationSetSearchPath.
func (*SetSearchPath) schemaKind() MutationKind { return MutationSetSearchPath }

// ResetSearchPath restores the configured search path.
type ResetSearchPath struct {
	// Local limits the reset to the current migration.
	Local bool
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationResetSearchPath.
func (*ResetSearchPath) schemaKind() MutationKind { return MutationResetSearchPath }

// NewSchemaChange attaches a typed operation to the DDL statement's replay metadata.
//
// Takes operation (SchemaOp) which identifies the DDL operation.
//
// Returns *SchemaChange which wraps the operation.
func NewSchemaChange(operation SchemaOp) *SchemaChange {
	return &SchemaChange{Op: operation, AdditionalMutations: nil, Notes: nil, UnanalysedParts: nil, Origin: sqlmodel.MigrationOrigin{}}
}

// AlteredTable returns the ALTER TABLE target that bears the statement's relation
// modifiers, or nil for a different operation.
//
// Returns *AlterTableTarget which is nil for operations without a table target.
func (change *SchemaChange) AlteredTable() *AlterTableTarget {
	op, ok := change.Op.(interface{ alterTarget() *AlterTableTarget })
	if !ok {
		return nil
	}
	return op.alterTarget()
}

// SetAlterTableTarget applies the enclosing statement's IF EXISTS and ONLY clauses to one
// of its actions.
//
// Takes ifExists (bool) which permits an absent target.
// Takes only (bool) which limits the operation to the named relation.
func (change *SchemaChange) SetAlterTableTarget(ifExists, only bool) {
	if target := change.AlteredTable(); target != nil {
		target.IfExists, target.Only = ifExists, only
		return
	}
}

// AddConstraint adds table constraints and records which columns their expressions read.
type AddConstraint struct {
	AlterTableTarget

	// ConstraintName names the constraint being added.
	ConstraintName string

	// Check describes a live check and the engines on which it can run.
	Check string

	// Constraints holds the declared table constraints.
	Constraints []sqlmodel.Constraint

	// PrimaryKey lists the primary key columns in declaration order.
	PrimaryKey []string

	// ReadingClauses records which columns each expression or constraint reads.
	ReadingClauses []ReadingClause

	// IndexScope determines which existing indexes can conflict by name.
	IndexScope IndexNameScope

	// IfNotExists records an IF NOT EXISTS clause.
	IfNotExists bool

	// FromDefinition marks a constraint declared as part of CREATE TABLE.
	FromDefinition bool
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationAlterTableAddConstraint.
func (*AddConstraint) schemaKind() MutationKind { return MutationAlterTableAddConstraint }

// AddColumn appends or inserts columns and records their named clauses.
type AddColumn struct {
	AlterTableTarget

	// Columns lists the declared columns in order.
	Columns []sqlmodel.Column

	// KeyNames lists explicitly named keys.
	KeyNames []string

	// AttributeNames lists named clauses on column definitions.
	AttributeNames []ColumnClauseName

	// ReadingClauses records which columns each expression or constraint reads.
	ReadingClauses []ReadingClause

	// Placement positions the added or altered column.
	Placement Placement

	// IfNotExists records an IF NOT EXISTS clause.
	IfNotExists bool
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationAlterTableAddColumn.
func (*AddColumn) schemaKind() MutationKind { return MutationAlterTableAddColumn }
