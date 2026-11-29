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

package dialect

import "seagull.sh/seagull/internal/sqlmodel"

// RowTypeRelations lists the represented relation kinds that own a type of the same name.
// Zero leaves relation-owned types unclassified.
type RowTypeRelations = sqlmodel.RowTypeRelations

const (
	// TableRowType is an implicit type owned by a table.
	TableRowType = sqlmodel.TableRowType

	// ViewRowType is an implicit type owned by an ordinary view.
	ViewRowType = sqlmodel.ViewRowType

	// MaterializedViewRowType is an implicit type owned by a materialized view.
	MaterializedViewRowType = sqlmodel.MaterializedViewRowType
)

// NameScope is what a SchemaRules strategy may ask of the catalogue it names objects in.
type NameScope interface {
	// SameName reports whether two names name one object, as the dialect compares names.
	//
	// Takes left (string) which is one name.
	// Takes right (string) which is the other.
	//
	// Returns bool which is true when they name one object.
	SameName(left, right string) bool

	// RelationNamed reports whether the schema holding a table has a table, view, sequence
	// or index of the name, counting the index behind each primary key and unique key.
	//
	// Takes table (*sqlmodel.Table) which places the schema.
	// Takes name (string) which is the candidate.
	//
	// Returns bool which is true when the name is taken.
	RelationNamed(table *sqlmodel.Table, name string) bool

	// ConstraintNamed reports whether any table of the schema holding a table has a
	// constraint of the name.
	//
	// Takes table (*sqlmodel.Table) which places the schema.
	// Takes name (string) which is the candidate.
	//
	// Returns bool which is true when the name is taken.
	ConstraintNamed(table *sqlmodel.Table, name string) bool
}

// ConstraintNamer names the constraints one statement adds to one table. It carries the
// numbering an engine keeps across the statement, such as MySQL's t_ibfk_N.
type ConstraintNamer interface {
	// Name returns the name the engine gives a constraint the statement leaves unnamed.
	//
	// Takes scope (NameScope) which answers what the catalogue holds.
	// Takes table (*sqlmodel.Table) which holds the constraint.
	// Takes constraint (*sqlmodel.Constraint) which is the constraint.
	// Takes references ([]string) which are the table's columns a check reads, in order and
	// with repeats.
	//
	// Returns string which is the name, or empty when the engine gives none.
	Name(scope NameScope, table *sqlmodel.Table, constraint *sqlmodel.Constraint, references []string) string
}

// SchemaRules defines how a dialect names constraints and indexes and detects name
// conflicts.
type SchemaRules interface {
	// ConstraintNamer starts naming the constraints one statement adds to a table.
	//
	// Takes table (*sqlmodel.Table) which holds what the table had before the statement.
	// Takes creating (bool) which is true when the statement creates the table.
	//
	// Returns ConstraintNamer which names the statement's constraints in order.
	ConstraintNamer(table *sqlmodel.Table, creating bool) ConstraintNamer

	// NameIndex returns the name the engine gives an index the migration leaves unnamed.
	//
	// Takes scope (NameScope) which answers what the catalogue holds.
	// Takes table (*sqlmodel.Table) which the index is on.
	// Takes index (*sqlmodel.Index) which is the index.
	// Takes elements ([]string) which name the index's elements, or are nil to use its
	// columns.
	//
	// Returns string which is the name, or empty when the engine gives none.
	NameIndex(scope NameScope, table *sqlmodel.Table, index *sqlmodel.Index, elements []string) string

	// ImplicitIndexName returns the name of the index an engine whose DDLRules say
	// ForeignKeysNeedIndexes creates for a foreign key.
	//
	// Takes scope (NameScope) which answers what the catalogue holds.
	// Takes table (*sqlmodel.Table) which holds the key.
	// Takes constraint (*sqlmodel.Constraint) which is the foreign key, named.
	// Takes unnamed (bool) which is true when the migration left the key unnamed.
	//
	// Returns string which is the index's name.
	ImplicitIndexName(scope NameScope, table *sqlmodel.Table, constraint *sqlmodel.Constraint, unnamed bool) string

	// RenameGeneratedNames renames the constraint names the engine generated from a table's
	// name, as renaming the table renames them.
	//
	// Takes table (*sqlmodel.Table) which is the renamed table, under its old name, changed
	// in place.
	// Takes newName (string) which is its new name.
	RenameGeneratedNames(table *sqlmodel.Table, newName string)

	// NamesClash reports whether the engine refuses two constraints of one table under one
	// name.
	//
	// Takes left (*sqlmodel.Constraint) which is one constraint.
	// Takes right (*sqlmodel.Constraint) which is the other.
	//
	// Returns bool which is true when the engine refuses the pair.
	NamesClash(left, right *sqlmodel.Constraint) bool

	// PrimaryKeyName returns the name the engine gives every primary key, which no other key
	// may take, such as MySQL's PRIMARY.
	//
	// Returns string which is the name, or empty when the engine has no such name.
	PrimaryKeyName() string

	// IndexableView reports whether CREATE INDEX may name a view of the kind. A table may
	// always carry an index.
	//
	// Takes kind (sqlmodel.ViewKind) which is the view's kind.
	//
	// Returns bool which is true when the engine indexes such a view.
	IndexableView(kind sqlmodel.ViewKind) bool
}

// UnnamedSchemaRules is the SchemaRules of an engine whose unnamed constraints and
// indexes have no name a statement can drop them by, as in SQLite, DuckDB and ClickHouse.
// Only a materialised view may carry an index.
type UnnamedSchemaRules struct{}

// unnamedNamer names nothing.
type unnamedNamer struct{}

var _ SchemaRules = UnnamedSchemaRules{}

// Name gives no name.
//
// Returns string which is always empty.
func (unnamedNamer) Name(_ NameScope, _ *sqlmodel.Table, _ *sqlmodel.Constraint, _ []string) string {
	return ""
}

// ConstraintNamer returns a namer that gives no name.
//
// Returns ConstraintNamer which names nothing.
func (UnnamedSchemaRules) ConstraintNamer(_ *sqlmodel.Table, _ bool) ConstraintNamer {
	return unnamedNamer{}
}

// NameIndex gives no name.
//
// Returns string which is always empty.
func (UnnamedSchemaRules) NameIndex(_ NameScope, _ *sqlmodel.Table, _ *sqlmodel.Index, _ []string) string {
	return ""
}

// ImplicitIndexName keeps the foreign key's name.
//
// Takes constraint (*sqlmodel.Constraint) which is the foreign key.
//
// Returns string which is the key's name.
func (UnnamedSchemaRules) ImplicitIndexName(_ NameScope, _ *sqlmodel.Table, constraint *sqlmodel.Constraint, _ bool) string {
	return constraint.Name
}

// RenameGeneratedNames renames nothing, as no name is generated.
func (UnnamedSchemaRules) RenameGeneratedNames(_ *sqlmodel.Table, _ string) {}

// NamesClash refuses no pair.
//
// Returns bool which is always false.
func (UnnamedSchemaRules) NamesClash(_ *sqlmodel.Constraint, _ *sqlmodel.Constraint) bool {
	return false
}

// PrimaryKeyName gives no reserved name.
//
// Returns string which is always empty.
func (UnnamedSchemaRules) PrimaryKeyName() string {
	return ""
}

// IndexableView lets only a materialised view carry an index.
//
// Takes kind (sqlmodel.ViewKind) which is the view's kind.
//
// Returns bool which is true for a materialised view.
func (UnnamedSchemaRules) IndexableView(kind sqlmodel.ViewKind) bool {
	return kind == sqlmodel.ViewMaterialized
}

// RequiresStoredType reports whether a stored column needs an explicitly represented
// descriptor at this exact qualified name. A nil ruleset makes no such requirement.
//
// Takes name (sqlmodel.TableName) which is the column type's qualified name.
//
// Returns bool which is true when name is schema-qualified and equals RequiredStoredType.
func (rules *DDLRules) RequiresStoredType(name sqlmodel.TableName) bool {
	return rules != nil && name.Schema != "" && name == rules.RequiredStoredType
}

// DDLRules lists the facts of how an engine applies DDL to its schema.
//
// The catalogue builder reads them once from Info.DDL. The zero value is an engine that
// does none of these things.
type DDLRules struct {
	// RequiredStoredType names a qualified column type whose SQL alias has no physical
	// descriptor. A stored column needs the named type to be explicitly represented.
	RequiredStoredType sqlmodel.TableName

	// EnumCommentIdentifierAlias is a column type alias that names an ordinary identifier in
	// COMMENT ON TYPE.
	EnumCommentIdentifierAlias string

	// ReadOnlyEnumSchema refuses CREATE TYPE AS ENUM, including IF NOT EXISTS, in the named
	// schema.
	ReadOnlyEnumSchema string

	// ProtectedCatalogTypeArray names the verified pg_catalog array that refuses COMMENT ON
	// TYPE on this release while a user type can shadow its name.
	ProtectedCatalogTypeArray string

	// MissingForeignKeyTargetsRefused is an engine that refuses a foreign key to a table, or
	// a column of it, that does not exist when the statement runs, as PostgreSQL,
	// CockroachDB and DuckDB do. MySQL and MariaDB take one while foreign_key_checks is off,
	// and SQLite always does.
	MissingForeignKeyTargetsRefused bool

	// AddConstraintRefusesTakenName is an engine whose ADD CONSTRAINT fails when any
	// constraint of the table already has its name, as SQLite's and ClickHouse's do. The
	// constraints a CREATE TABLE or a column definition declares, marked
	// ast.AddConstraint.FromDefinition, may repeat a name.
	AddConstraintRefusesTakenName bool

	// DropConstraintRefusesUnknown is an engine whose DROP CONSTRAINT without IF EXISTS
	// fails when the table has no constraint of the name, as SQLite's and ClickHouse's do.
	DropConstraintRefusesUnknown bool

	// RedefinitionKeepsUnstated is an engine whose column redefinition keeps the column's
	// default, generation expression and comment where it states none, as ClickHouse MODIFY
	// COLUMN does.
	RedefinitionKeepsUnstated bool

	// NonNullRedefinitionNeedsDefault is an engine that refuses a redefinition making a
	// Nullable column non-Nullable while neither the new definition nor the column gives a
	// default, as ClickHouse MODIFY COLUMN does from 25.12.
	NonNullRedefinitionNeedsDefault bool

	// CopiedTablesKeepComment is an engine whose CREATE TABLE copying another table takes
	// the source's comment when it states none, as ClickHouse CREATE TABLE ... AS does.
	CopiedTablesKeepComment bool

	// DropTableDropsView is an engine whose DROP TABLE also drops a view of the name, as
	// ClickHouse's does.
	DropTableDropsView bool

	// ColumnChecksBelongToColumn is an engine where a check a column declares belongs to the
	// column, as in MariaDB. DROP CONSTRAINT leaves it, and MODIFY or CHANGE of the column
	// replaces it.
	ColumnChecksBelongToColumn bool

	// AddedPrimaryKeyReplacesHidden is an engine where a primary key ALTER TABLE adds
	// replaces the hidden key of a table created without one, as CockroachDB's rowid.
	AddedPrimaryKeyReplacesHidden bool

	// ColumnCommentsOnTablesOnly is an engine that refuses COMMENT ON COLUMN for a column of
	// a view or of a composite type, as CockroachDB does.
	ColumnCommentsOnTablesOnly bool

	// PrimaryKeyColumnsUndroppable is an engine that refuses DROP COLUMN of a primary key's
	// column though it drops the column's other indexes, as CockroachDB does.
	PrimaryKeyColumnsUndroppable bool

	// ViewCommentsReachMaterialized is an engine whose COMMENT ON VIEW also names a
	// materialised view, as CockroachDB's does.
	ViewCommentsReachMaterialized bool

	// RelationRowTypes identifies relation kinds that own their names as types.
	RelationRowTypes RowTypeRelations

	// RefusesRecordColumns is an engine that recognises relation row types but refuses to
	// store a table column of any of those types.
	RefusesRecordColumns bool

	// CheckQualifiedTypeCommentKind refuses COMMENT ON TYPE on a known domain or relation
	// record in the named schema.
	CheckQualifiedTypeCommentKind bool

	// ProtectsEnumArrayNames reserves the generated names of enum arrays and refuses type
	// comments on those arrays.
	ProtectsEnumArrayNames bool

	// TypeCommentsUseSessionPath resolves unqualified type comments through a search path
	// that can depend on the session role or a runtime SQL setting.
	TypeCommentsUseSessionPath bool

	// ChecksRecordReadColumns is an engine whose check constraint records the table columns
	// it reads, which its generated name and its column rules follow, as PostgreSQL,
	// CockroachDB and MySQL do.
	ChecksRecordReadColumns bool

	// ForeignKeysNeedIndexes is an engine that creates an index for a foreign key no index
	// or key serves, and drops it when a later key or index serves the columns, as MySQL and
	// MariaDB do.
	ForeignKeysNeedIndexes bool

	// KeyNamesAreIndexNames is an engine whose keys share one namespace with the table's
	// indexes, as MySQL and MariaDB do.
	KeyNamesAreIndexNames bool

	// PrimaryKeyConstraintRecorded is an engine that records a primary key as a named
	// constraint a later statement can drop by its name, as PostgreSQL and CockroachDB do.
	PrimaryKeyConstraintRecorded bool

	// ReplacedPrimaryKeyKeepsName is an engine whose primary key replacing another takes the
	// old key's name when it states none, as CockroachDB's does.
	ReplacedPrimaryKeyKeepsName bool

	// RepeatedKeysShareIndex is an engine where a unique constraint repeating the primary
	// key or an earlier unique key of a CREATE TABLE is the same key, as PostgreSQL makes
	// one index for them.
	RepeatedKeysShareIndex bool

	// CopiedKeysRenamed is an engine whose CREATE TABLE copying another table names the
	// copied primary and unique keys afresh for the new table, as PostgreSQL does.
	CopiedKeysRenamed bool

	// CopiedTablesKeepIndexes is an engine whose CREATE TABLE ... LIKE copies the source's
	// indexes under their own names and leaves its foreign keys behind, as MySQL and MariaDB
	// do.
	CopiedTablesKeepIndexes bool

	// ConstraintNamesPerDatabase is an engine that keeps one namespace for the checks of a
	// database and one for its foreign keys, as MySQL does, rather than one per table.
	ConstraintNamesPerDatabase bool

	// ChecksHoldColumns is an engine that refuses renaming a column a check reads, or
	// dropping one a check reads with another column, as MySQL does.
	ChecksHoldColumns bool

	// NotNullConstraintsNamed is an engine that names each column's NOT NULL constraint, as
	// PostgreSQL 18 does, so a statement can add or drop it by that name.
	NotNullConstraintsNamed bool

	// UniqueIndexesAreConstraints is an engine that lists every unique index as a unique
	// constraint, so DROP CONSTRAINT and RENAME CONSTRAINT reach one, as CockroachDB does
	// since 26.4.
	UniqueIndexesAreConstraints bool

	// ViewsStayInTheirDatabase is an engine that refuses to move a view to another database,
	// as MySQL and MariaDB do.
	ViewsStayInTheirDatabase bool

	// ReferencedColumnDropNeedsCascade is an engine that refuses DROP COLUMN of a column a
	// foreign key references unless the statement says CASCADE, which drops the key, as
	// PostgreSQL and CockroachDB do.
	ReferencedColumnDropNeedsCascade bool

	// CreateTableIsAtomic is an engine whose CREATE TABLE creates nothing when any part of
	// it fails, and whose CREATE TABLE IF NOT EXISTS of a table that exists skips the whole
	// statement, as PostgreSQL and CockroachDB do.
	CreateTableIsAtomic bool

	// AlterColumnNeedsColumn is an engine that refuses an ALTER COLUMN action naming a
	// column the table lacks, even one the catalogue does not model, such as SET STATISTICS,
	// as PostgreSQL and CockroachDB do.
	AlterColumnNeedsColumn bool

	// KeyColumnsRefuseDropNotNull is an engine that refuses DROP NOT NULL on a primary key's
	// column, as PostgreSQL and CockroachDB do.
	KeyColumnsRefuseDropNotNull bool

	// RedefinedKeyColumnsStayNotNull is an engine whose MODIFY or CHANGE keeps a primary
	// key's column NOT NULL whatever the new definition says, as MySQL and MariaDB do.
	RedefinedKeyColumnsStayNotNull bool
}

// StoredRecordTypes returns the relation kinds that supply column value types.
//
// Returns RowTypeRelations which is zero when the engine refuses record columns,
// otherwise RelationRowTypes.
func (rules DDLRules) StoredRecordTypes() RowTypeRelations {
	if rules.RefusesRecordColumns {
		return 0
	}
	return rules.RelationRowTypes
}
