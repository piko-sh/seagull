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

package catalogue

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"seagull.sh/seagull/internal/diag"
	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/sqlmodel"
)

// duplicatedColumn finds a column a table definition declares twice, comparing names as
// the dialect does, so a definition every engine refuses is refused here rather than
// built with one column hiding the other.
//
// Takes columns ([]sqlmodel.Column) which are the declared columns.
//
// Returns string which is the repeated name.
// Returns bool which is true when a name repeats.
func (b *catalogueBuilder) duplicatedColumn(columns []sqlmodel.Column) (string, bool) {
	seen := make(map[string]bool, len(columns))
	for index := range columns {
		key := b.key(columns[index].Name)
		if seen[key] {
			return columns[index].Name, true
		}
		seen[key] = true
	}
	return "", false
}

// tableCreation carries the source location and query coverage through table replay.
type tableCreation struct {
	*ast.CreateTable

	// origin identifies the migration that created the table.
	origin sqlmodel.MigrationOrigin

	// unanalysed reports whether the query defining the table could not be analysed.
	unanalysed bool
}

// applyCreateTable adds a new table to the catalogue, resolving custom column types.
//
// Inherited columns come first, followed by declared and copied columns. Matching column
// names merge. A CREATE TABLE ... AS SELECT takes its columns from the query's output
// columns, resolved against the catalogue as it stands. A partition takes its parent's
// columns. IF NOT EXISTS skips an existing table or view.
//
// Takes mutation (*tableCreation) which holds the table definition.
//
// Returns error when a name conflicts, a referenced object is missing, or a column or
// constraint definition is invalid.
func (b *catalogueBuilder) applyCreateTable(ctx context.Context, mutation *tableCreation) error {
	if mutation.PartitionOf != nil {
		return b.applyCreatePartition(mutation)
	}
	schema := b.resolveSchema(mutation.Table.Schema)
	if taken, err := b.refuseTakenTableName(schema, mutation); taken {
		return err
	}
	if err := b.refuseMissingCopiedTables(mutation); err != nil {
		return err
	}
	if name, duplicated := b.duplicatedColumn(mutation.Columns); duplicated {
		return duplicateObject("column %s is declared more than once in table %s", name, mutation.Table.Name)
	}

	gathered, parents := b.createdTableColumns(ctx, mutation)
	columns := gathered.columns
	for index := range columns {
		columns[index].Origin = mutation.origin
		if err := b.resolveStoredColumnType(schema.Name, mutation.Table.Name, &columns[index]); err != nil {
			return err
		}
	}
	primaryKey, constraints, declared, err := b.createdTableKeys(mutation)
	if err != nil {
		return err
	}
	table := &sqlmodel.Table{
		Name:              mutation.Table.Name,
		Schema:            schema.Name,
		Columns:           columns,
		ColumnsReason:     gathered.columnsReason,
		PrimaryKey:        primaryKey,
		Constraints:       constraints,
		PartitionOf:       nil,
		IsVirtual:         mutation.IsVirtual,
		VirtualModuleName: mutation.VirtualModuleName,
		IsWithoutRowID:    mutation.IsWithoutRowID,
		IsExternal:        b.external,
		Origin:            mutation.origin,
		Comment:           mutation.Comment,
		Indexes:           b.copiedIndexes(mutation),
	}
	if err := b.refuseCreatedKeyNames(schema, table, mutation.IndexScope); err != nil {
		return err
	}
	if err := b.refuseMissingForeignKeyTargets(table, declared); err != nil {
		return err
	}
	schema.Tables[b.key(mutation.Table.Name)] = table
	b.copyParts(table, mutation)
	b.recordInheritance(table, parents, gathered.local)
	b.declareNames(table, mutation.KeyNames, mutation.AttributeNames, mutation.ReadingClauses)
	b.keepNotNull(table, table.Constraints)
	b.nameConstraints(table, 0, true)
	return nil
}

// createdTableKeys gathers the primary key and constraints of a CREATE TABLE, those of
// the tables it copies first and then those it declares.
//
// Takes mutation (*tableCreation) which holds the table definition.
//
// Returns []string which is the table's primary key.
// Returns []sqlmodel.Constraint which holds every constraint of the table.
// Returns []sqlmodel.Constraint which holds the constraints the statement declares.
// Returns error when two declared constraints share a name.
func (b *catalogueBuilder) createdTableKeys(mutation *tableCreation) (primaryKey []string, constraints, declared []sqlmodel.Constraint, err error) {
	primaryKey, constraints = b.copiedKeys(mutation)
	if len(mutation.PrimaryKey) > 0 {
		primaryKey = mutation.PrimaryKey
	}
	b.forgetCopiedKeyNames(constraints)
	constraints = b.copiedLikeConstraints(constraints)
	declaredKey := primaryKey
	if len(mutation.PrimaryKey) == 0 && slices.ContainsFunc(constraints, isPrimaryKeyConstraint) {
		declaredKey = nil
	}
	declared = b.declaredKeys(declaredKey, mutation.Constraints)
	if err := b.refuseDuplicateConstraintNames(nil, mutation.Table.Name, declared); err != nil {
		return nil, nil, nil, err
	}
	constraints = append(constraints, declared...)
	for index := range constraints {
		constraints[index].Origin = mutation.origin
	}
	return primaryKey, constraints, declared, nil
}

// refuseTakenTableName checks whether an existing object prevents creation of the table.
//
// IF NOT EXISTS skips an existing table or view. The dialect determines how other objects
// and index names conflict.
//
// Takes schema (*sqlmodel.Schema) which is the schema the table goes to.
// Takes mutation (*tableCreation) which is the CREATE TABLE.
//
// Returns bool which is true when the name is taken.
// Returns error when the name is taken and the statement is refused.
func (b *catalogueBuilder) refuseTakenTableName(schema *sqlmodel.Schema, mutation *tableCreation) (bool, error) {
	key := b.key(mutation.Table.Name)
	switch {
	case (schema.Tables[key] != nil || schema.Views[key] != nil) && mutation.IfNotExists:
		return true, nil
	case schema.Tables[key] != nil:
		return true, duplicateObject("table %s already exists", qualifiedName(schema.Name, mutation.Table.Name))
	case schema.Views[key] != nil:
		return true, duplicateObject(relationExistsFormat, qualifiedName(schema.Name, mutation.Table.Name))
	}
	if taken, err := b.refuseOtherObjectName(schema, mutation.Table.Name, dialect.ObjectTable, mutation.IfNotExists); taken {
		return true, err
	}
	return b.refuseIndexHeldRelationName(schema, mutation.Table.Name, mutation.IndexScope, mutation.IfNotExists)
}

// refuseCreatedKeyNames checks that a new table's keys, indexes and constraints can use
// their proposed names.
//
// Takes schema (*sqlmodel.Schema) which is the schema the table goes to.
// Takes table (*sqlmodel.Table) which is the table, not yet in the schema.
// Takes scope (ast.IndexNameScope) which is the namespace the dialect gives index names.
//
// Returns error when a name is refused.
func (b *catalogueBuilder) refuseCreatedKeyNames(schema *sqlmodel.Schema, table *sqlmodel.Table, scope ast.IndexNameScope) error {
	if err := b.refuseDuplicateKeyNames(nil, table.Name, table.Constraints); err != nil {
		return err
	}
	if err := b.refuseKeyIndexNames(table, table.Constraints, scope); err != nil {
		return err
	}
	if err := b.refuseIndexKeyNames(table, nil, table.Constraints); err != nil {
		return err
	}
	if err := b.refuseDatabaseConstraintNames(schema, nil, table.Constraints); err != nil {
		return err
	}
	return b.refuseGeneratedConstraintNames(schema, table, table.Constraints, 0, true)
}

// refuseAddedConstraintNames refuses constraints an ADD CONSTRAINT adds under a name the
// engine refuses, as refuseCreatedKeyNames does for a new table, and under a name a
// constraint of the table holds where the engine keeps one namespace for the two.
//
// Takes table (*sqlmodel.Table) which is the table, holding what it had before.
// Takes mutation (*ast.AddConstraint) which is the ADD CONSTRAINT.
// Takes added ([]sqlmodel.Constraint) which are the constraints it adds.
//
// Returns error when a name is refused.
func (b *catalogueBuilder) refuseAddedConstraintNames(table *sqlmodel.Table, mutation *ast.AddConstraint, added []sqlmodel.Constraint) error {
	if err := b.refuseDuplicateKeyNames(table, table.Name, added); err != nil {
		return err
	}
	if err := b.refuseDuplicateConstraintNames(table.Constraints, table.Name, added); err != nil {
		return err
	}
	if err := b.refuseKeyIndexNames(table, added, mutation.IndexScope); err != nil {
		return err
	}
	schema := b.catalogue.Schemas[b.key(table.Schema)]
	if err := b.refuseDatabaseConstraintNames(schema, table, added); err != nil {
		return err
	}
	if err := b.refuseGeneratedConstraintNames(schema, table, append(slices.Clone(table.Constraints), added...), len(table.Constraints), false); err != nil {
		return err
	}
	return b.refuseIndexKeyNames(table, mutation.PrimaryKey, added)
}

// queryTableColumns derives columns for CREATE TABLE AS SELECT.
//
// It keeps output names and types but does not inherit source-column constraints or
// overrides. Each column is nullable unless the dialect keeps NOT NULL for a column the
// query proves never NULL, as MySQL does.
//
// Takes mutation (*tableCreation) which holds the query.
//
// Returns []sqlmodel.Column which holds the table's columns.
// Returns diag.ResolutionReason which explains any gap in those columns.
func (b *catalogueBuilder) queryTableColumns(ctx context.Context, mutation *tableCreation) ([]sqlmodel.Column, diag.ResolutionReason) {
	b.applyPendingColumnOverrides()
	columns, relation := b.resolveQueryColumns(ctx, mutation.Definition)
	outputs := relation.Projection.Columns
	b.reportViewProblems("table "+mutation.Table.Name, relation.Problems)
	declared := b.bound.QueryTableTypes
	for index := range columns {
		if declared != nil {
			columns[index].SQLType = declared.QueryTableColumnType(b.copiedSourceColumn(&outputs[index]))
		}
		columns[index].Nullable = columns[index].Nullable || !b.keepsQueryColumnNotNull(&outputs[index])
		columns[index].Source = nil
		columns[index].Declaration = nil
		columns[index].SQLTypeOverride = ""
		columns[index].NullableOverride = nil
	}
	return columns, relation.ColumnsReason
}

// copiedSourceColumn returns the catalogue column a query's output column copies
// unchanged, or nil when the output is any other expression.
//
// Takes output (*sqlmodel.OutputColumn) which is the query's output column.
//
// Returns *sqlmodel.Column which is the copied column, or nil.
func (b *catalogueBuilder) copiedSourceColumn(output *sqlmodel.OutputColumn) *sqlmodel.Column {
	if output.SourceTable == "" || output.SourceColumn == "" {
		return nil
	}
	source := b.catalogue.FindColumn(output.SourceSchema, output.SourceTable, output.SourceColumn)
	if source == nil || !strings.EqualFold(source.SQLType.EngineName, output.SQLType.EngineName) {
		return nil
	}
	return source
}

// keepsQueryColumnNotNull reports whether CREATE TABLE AS SELECT preserves a non-null
// result.
//
// MySQL and MariaDB preserve non-nullability for unchanged source columns and numeric
// results.
//
// Takes output (*sqlmodel.OutputColumn) which is the query's output column.
//
// Returns bool which is true when the column may be NOT NULL.
func (b *catalogueBuilder) keepsQueryColumnNotNull(output *sqlmodel.OutputColumn) bool {
	if !b.info.QueryTablesKeepNotNull {
		return false
	}
	switch output.SQLType.Category {
	case sqlmodel.TypeCategoryInteger, sqlmodel.TypeCategoryDecimal, sqlmodel.TypeCategoryFloat, sqlmodel.TypeCategoryBoolean:
		return true
	default:
		return b.copiedSourceColumn(output) != nil
	}
}

// applyDropTable removes a table from the catalogue, with every table that inherits from
// it. A name that only a view holds leaves the view in place, unless the mutation drops
// views too.
//
// Takes mutation (*ast.DroppedRelation) which identifies the table to drop.
//
// Returns error when no table or view of the name exists and the statement did not say IF
// EXISTS.
func (b *catalogueBuilder) applyDropTable(mutation *ast.DroppedRelation) error {
	key := b.key(mutation.Relation.Name)
	schema := b.schemaHolding(mutation.Relation.Schema, func(candidate *sqlmodel.Schema) bool { return candidate.Tables[key] != nil })
	if schema == nil {
		if b.catalogue.LookupView(mutation.Relation.Schema, mutation.Relation.Name) != nil {
			if b.info.DDL.DropTableDropsView {
				return b.applyDropView(mutation)
			}
			return nil
		}
		return missingDropTarget(mutation.IfExists, tableNotFoundFormat, mutation.Relation.Name, b.searchedSchemas(mutation.Relation.Schema))
	}
	columns := b.recordColumns(schema.Name, schema.Tables[key].Name)
	if err := b.checkDependentColumns(schema.Tables[key].Name, columns, mutation.Cascade); err != nil {
		return err
	}
	if err := b.applyDropToViews(mutation, schema.Name); err != nil {
		return err
	}
	if err := b.dropDependentColumns(columns); err != nil {
		return err
	}
	b.dropSource(sourceColumn(schema.Name, schema.Tables[key].Name, ""))
	b.dropInheritors(schema.Tables[key])
	delete(schema.Tables, key)
	return nil
}

// applyAlterTableAddColumn adds columns to an existing table, last or where the
// mutation's placement puts them, and to every table that inherits from it.
//
// A column the table already has is skipped when the statement said IF NOT EXISTS, and is
// an error otherwise, as the database reports it.
//
// Takes mutation (*ast.AddColumn) which holds the columns to add.
// Takes origin (sqlmodel.MigrationOrigin) which identifies the migration that declared
// the object.
//
// Returns error when the target table is not found, a column already exists or the
// placement's anchor is missing.
func (b *catalogueBuilder) applyAlterTableAddColumn(mutation *ast.AddColumn, origin sqlmodel.MigrationOrigin) error {
	table, err := b.findTable(mutation.Table.Schema, mutation.Table.Name)
	if err != nil {
		return err
	}
	var added []sqlmodel.Column
	for index := range mutation.Columns {
		column := mutation.Columns[index]
		if b.hasColumn(table.Columns, column.Name) || b.hasColumn(added, column.Name) {
			if mutation.IfNotExists {
				continue
			}
			return duplicateObject("column %s already exists in table %s", column.Name, table.Name)
		}
		column.Origin = origin
		if err := b.resolveStoredColumnType(table.Schema, table.Name, &column); err != nil {
			return err
		}
		added = append(added, column)
	}
	if len(added) == 0 {
		return nil
	}
	index, err := b.placementIndex(table.Columns, mutation.Placement, table.Name)
	if err != nil {
		return err
	}
	table.Columns = slices.Insert(slices.Clone(table.Columns), index, added...)
	for index := range added {
		b.markLocal(table, added[index].Name)
	}
	b.declareNames(table, mutation.KeyNames, mutation.AttributeNames, mutation.ReadingClauses)
	if !mutation.Only {
		b.propagateAddedColumns(table, added)
	}
	return nil
}

// hasColumn reports whether a column list holds a column of the given name.
//
// Takes columns ([]sqlmodel.Column) which are the columns.
// Takes name (string) which is the name.
//
// Returns bool which is true when a column has the name.
func (b *catalogueBuilder) hasColumn(columns []sqlmodel.Column, name string) bool {
	return slices.ContainsFunc(columns, func(column sqlmodel.Column) bool { return b.sameName(column.Name, name) })
}

// applyAlterTableDropColumn removes a column from an existing table, and with it every
// column whose name starts with the drop's NestedPrefix, and from every table that
// inherits the column.
//
// Takes drop (*ast.DropColumn) which identifies the column to drop.
//
// Returns error when the target table is not found, or it holds no column the mutation
// drops, as the database refuses DROP COLUMN of a missing column without IF EXISTS.
func (b *catalogueBuilder) applyAlterTableDropColumn(drop *ast.DropColumn) error {
	table, err := b.findTable(drop.Table.Schema, drop.Table.Name)
	if err != nil {
		return err
	}
	filtered := make([]sqlmodel.Column, 0, len(table.Columns))
	for index := range table.Columns {
		dropped := b.columnDroppedBy(table.Columns[index].Name, drop)
		if !dropped {
			filtered = append(filtered, table.Columns[index])
		}
	}
	if len(filtered) == len(table.Columns) {
		return unknownObject("column %s not found in table %s", drop.Name, table.Name)
	}
	if err := b.checkColumnDrop(table, drop); err != nil {
		return err
	}
	for i := range table.Columns {
		name := table.Columns[i].Name
		if b.columnDroppedBy(name, drop) {
			b.dropSource(sourceColumn(table.Schema, table.Name, name))
		}
	}
	table.Columns = filtered
	dropped := func(column string) bool { return b.columnDroppedBy(column, drop) }
	dropColumnConstraints(table, sqlmodel.ConstraintCheck, dropped)
	dropColumnConstraints(table, sqlmodel.ConstraintNotNull, dropped)
	dropColumnConstraints(table, sqlmodel.ConstraintForeignKey, dropped)
	b.dropReferencingKeys(table, drop)
	b.dropAttributeNames(table, dropped)
	b.dropIndexColumns(table, drop)
	b.propagateDroppedColumn(table, drop)
	return nil
}

// checkColumnDrop verifies the dependencies of a column before changing the catalogue.
//
// Takes table (*sqlmodel.Table) which holds the column.
// Takes drop (*ast.DropColumn) which names the column to drop.
//
// Returns error when an index, check, view or reference depends on the column.
func (b *catalogueBuilder) checkColumnDrop(table *sqlmodel.Table, drop *ast.DropColumn) error {
	if err := b.checkColumnIndexDependencies(table, drop); err != nil {
		return err
	}
	if err := b.refuseCheckedColumn(table, drop.Name, true); err != nil {
		return err
	}
	if err := b.refuseReadColumnDrop(table, drop); err != nil {
		return err
	}
	if err := b.refusePartReaders(table, func(column string) bool { return b.columnDroppedBy(column, drop) }, ""); err != nil {
		return err
	}
	return b.refuseReferencedColumnDrop(table, drop)
}

// applyAlterTableAlterColumn changes a column's definition, nullability or position and
// propagates the change to inheriting tables. Metadata annotations on views leave them
// unchanged.
//
// Takes mutation (*ast.AlterColumn) which holds the new column definition or the
// nullability change.
//
// Returns error when the target table or column is not found.
func (b *catalogueBuilder) applyAlterTableAlterColumn(mutation *ast.AlterColumn) error {
	table, err := b.findTable(mutation.Table.Schema, mutation.Table.Name)
	if err != nil {
		return err
	}
	switch action := mutation.Action.(type) {
	case ast.SetNullability:
		return b.applyColumnNullability(table, mutation, bool(action))
	case ast.SetDefault:
		return b.applyColumnDefault(table, mutation, bool(action))
	case *ast.SetColumnType:
		return b.applyColumnType(table, mutation, &action.Definition)
	case *ast.ReplaceColumn:
		if action.RefusesNullKey && b.inPrimaryKey(table, mutation.Column) {
			return refused(errKeyColumnNotNull, "column %s of table %s is in a primary key, so it cannot be declared NULL", mutation.Column, table.Name)
		}
		return b.replaceColumn(table, mutation, &action.Definition)
	default:
		return b.refuseMissingAlteredColumn(table, mutation)
	}
}

// refuseMissingAlteredColumn refuses an ALTER COLUMN action the catalogue does not model,
// such as SET STATISTICS, when the column is missing, where the dialect says the engine
// does, as the PostgreSQL family does.
//
// Takes table (*sqlmodel.Table) which is the altered table.
// Takes mutation (*ast.AlterColumn) which names the column.
//
// Returns error when the column is missing on such an engine.
func (b *catalogueBuilder) refuseMissingAlteredColumn(table *sqlmodel.Table, mutation *ast.AlterColumn) error {
	if !b.info.DDL.AlterColumnNeedsColumn || mutation.Column == "" || b.hasColumn(table.Columns, mutation.Column) {
		return nil
	}
	return columnNotFound(mutation.Table.Name, mutation.Column)
}

// replaceColumn replaces a table's column with the mutation's definition, as MySQL MODIFY
// COLUMN does, and moves it where the mutation places it.
//
// Takes table (*sqlmodel.Table) which holds the column.
// Takes mutation (*ast.AlterColumn) which names the column and carries the new
// definition.
// Takes definition (*sqlmodel.Column) which supplies the replacement column definition.
//
// Returns error when the table has no such column or the placement's anchor is missing.
func (b *catalogueBuilder) replaceColumn(table *sqlmodel.Table, mutation *ast.AlterColumn, definition *sqlmodel.Column) error {
	altered := *definition
	b.resolveCustomColumnType(&altered)
	if err := b.refuseNullDropWithoutDefault(table, mutation, &altered); err != nil {
		return err
	}
	for index := range table.Columns {
		if b.sameName(table.Columns[index].Name, mutation.Column) {
			altered.Origin = table.Columns[index].Origin
			if b.info.DDL.RedefinitionKeepsUnstated {
				keepUnstated(&altered, &table.Columns[index])
			}
			b.keepKeyColumnNotNull(table, &altered, mutation.Column)
			table.Columns[index] = altered
			if b.info.DDL.ColumnChecksBelongToColumn {
				dropColumnConstraints(table, sqlmodel.ConstraintCheck, func(column string) bool { return b.sameName(column, mutation.Column) })
			}
			b.renameKeyColumns(table, mutation.Column, altered.Name)
			b.propagateColumnChange(table, mutation.Column, mutation.Only, func(column *sqlmodel.Column) {
				origin := column.Origin
				*column = cloneColumn(&altered)
				column.Origin = origin
			})
			return b.moveColumn(table, altered.Name, mutation.Placement)
		}
	}
	return columnNotFound(mutation.Table.Name, mutation.Column)
}

// applyRelationMetadata checks the relation named by a dialect-specific annotation.
//
// Takes metadata (*ast.RelationMetadata) which names the annotated relation.
//
// Returns error which reports a missing or invalid relation target.
func (b *catalogueBuilder) applyRelationMetadata(metadata *ast.RelationMetadata) error {
	if b.catalogue.LookupView(metadata.Relation.Schema, metadata.Relation.Name) != nil {
		return nil
	}
	_, err := b.findTable(metadata.Relation.Schema, metadata.Relation.Name)
	return err
}

// applyColumnNullability sets whether a table's column may hold NULL, as a SET NOT NULL
// or DROP NOT NULL does, leaving the rest of the column as it was.
//
// Takes table (*sqlmodel.Table) which holds the column.
// Takes mutation (*ast.AlterColumn) which names the column and the change.
// Takes nullable (bool) which permits NULL in the column when true.
//
// Returns error when the table has no such column.
func (b *catalogueBuilder) applyColumnNullability(table *sqlmodel.Table, mutation *ast.AlterColumn, nullable bool) error {
	for index := range table.Columns {
		if b.sameName(table.Columns[index].Name, mutation.Column) {
			if nullable && b.info.DDL.KeyColumnsRefuseDropNotNull && b.inPrimaryKey(table, table.Columns[index].Name) {
				return refused(errKeyColumnNotNull, "column %s of table %s is in a primary key, so it cannot drop NOT NULL",
					table.Columns[index].Name, table.Name)
			}
			table.Columns[index].Nullable = nullable
			if nullable {
				dropColumnConstraints(table, sqlmodel.ConstraintNotNull, func(column string) bool { return b.sameName(column, mutation.Column) })
			}
			b.propagateColumnChange(table, mutation.Column, mutation.Only, func(column *sqlmodel.Column) {
				column.Nullable = nullable
			})
			return nil
		}
	}
	return columnNotFound(mutation.Table.Name, mutation.Column)
}

// applyColumnDefault sets whether a table's column has a default, as a SET DEFAULT or
// DROP DEFAULT does, leaving the rest of the column as it was and moving it where the
// mutation places it.
//
// Takes table (*sqlmodel.Table) which holds the column.
// Takes mutation (*ast.AlterColumn) which names the column and the change.
// Takes present (bool) which reports whether the statement sets a default.
//
// Returns error when the table has no such column or the placement's anchor is missing.
func (b *catalogueBuilder) applyColumnDefault(table *sqlmodel.Table, mutation *ast.AlterColumn, present bool) error {
	column := b.namedColumn(table.Columns, mutation.Column)
	if column == nil {
		return columnNotFound(mutation.Table.Name, mutation.Column)
	}
	column.HasDefault = present
	b.propagateColumnChange(table, mutation.Column, mutation.Only, func(inherited *sqlmodel.Column) {
		inherited.HasDefault = present
	})
	return b.moveColumn(table, column.Name, mutation.Placement)
}

// applyColumnType changes the type of a table's column, as ALTER COLUMN ...
//
// TYPE does, leaving its nullability, default and overrides as they were. A type that
// names a NOT NULL domain makes the column NOT NULL.
//
// Takes table (*sqlmodel.Table) which holds the column.
// Takes mutation (*ast.AlterColumn) which names the column and carries the new type.
// Takes definition (*sqlmodel.Column) which supplies the replacement column definition.
//
// Returns error when the table has no such column.
func (b *catalogueBuilder) applyColumnType(table *sqlmodel.Table, mutation *ast.AlterColumn, definition *sqlmodel.Column) error {
	changed := *definition
	if err := b.resolveStoredColumnType(table.Schema, table.Name, &changed); err != nil {
		return err
	}
	retype := func(column *sqlmodel.Column) {
		column.SQLType = cloneSQLType(changed.SQLType)
		column.ArrayDimensions = changed.ArrayDimensions
		column.IsArray = changed.ArrayDimensions > 0
		if !changed.Nullable {
			column.Nullable = false
		}
	}
	for index := range table.Columns {
		if b.sameName(table.Columns[index].Name, mutation.Column) {
			retype(&table.Columns[index])
			b.propagateColumnChange(table, mutation.Column, mutation.Only, retype)
			return nil
		}
	}
	return columnNotFound(mutation.Table.Name, mutation.Column)
}

// applyAlterTableRenameColumn renames a column of an existing table, and of every table
// that inherits it, or of a view.
//
// Takes rename (*ast.RenameColumn) which holds the old and new column names.
//
// Returns error when the target table or column is not found, or the table already has a
// column under the new name.
func (b *catalogueBuilder) applyAlterTableRenameColumn(rename *ast.RenameColumn) error {
	table, err := b.findTable(rename.Table.Schema, rename.Table.Name)
	if err != nil {
		if _, view := b.findView(rename.Table.Schema, rename.Table.Name); view != nil {
			return b.renameViewColumn(rename)
		}
		return err
	}
	column := b.namedColumn(table.Columns, rename.From)
	if column == nil {
		return columnNotFound(rename.Table.Name, rename.From)
	}
	if !b.sameName(rename.From, rename.To) && b.hasColumn(table.Columns, rename.To) {
		return duplicateObject("column %s already exists in table %s", rename.To, table.Name)
	}
	if !b.sameName(rename.From, rename.To) {
		if err := b.refuseCheckedColumn(table, rename.From, false); err != nil {
			return err
		}
		if err := b.refusePartReaders(table, func(name string) bool { return b.sameName(name, rename.From) }, rename.To); err != nil {
			return err
		}
	}
	b.renameSource(sourceColumn(table.Schema, table.Name, column.Name), sourceColumn(table.Schema, table.Name, rename.To))
	column.Name = rename.To
	b.renameKeyColumns(table, rename.From, rename.To)
	b.renameAttributeNames(table, rename.From, rename.To)
	b.propagateColumnChange(table, rename.From, rename.Only, func(inherited *sqlmodel.Column) {
		inherited.Name = rename.To
	})
	return nil
}

// applyAlterTableRenameTable renames a table, a view or a sequence within its schema, an
// unqualified name found along the search path. A mutation restricted to one kind of
// object renames only an object of that kind.
//
// Takes mutation (*ast.RenameRelation) which holds the old and new names.
//
// Returns error when no object of the kind has the old name, or the schema already holds
// one under the new name.
func (b *catalogueBuilder) applyAlterTableRenameTable(mutation *ast.RenameRelation) error {
	switch b.relationKind(&mutation.AlteredRelation) {
	case ast.ObjectKindTable:
		return b.renameTable(mutation)
	case ast.ObjectKindView:
		return b.renameView(mutation)
	case ast.ObjectKindSequence:
		return b.moveSequence(mutation.Table.Schema, mutation.Table.Name, "", mutation.NewName)
	default:
		return b.missingRelation(&mutation.AlteredRelation)
	}
}

// applyAlterTableSetSchema moves a table, a view or a sequence from one schema to
// another, an unqualified name found along the search path.
//
// A mutation restricted to one kind of object moves only an object of that kind. Moving
// an object to the schema it is in changes nothing.
//
// Takes mutation (*ast.MoveRelation) which holds the object's name and the target
// schema's name.
//
// Returns error when no object of the kind has the name, or the target schema already
// holds one under it.
func (b *catalogueBuilder) applyAlterTableSetSchema(mutation *ast.MoveRelation) error {
	switch b.relationKind(&mutation.AlteredRelation) {
	case ast.ObjectKindTable:
		return b.moveTable(mutation)
	case ast.ObjectKindView:
		return b.moveView(mutation)
	case ast.ObjectKindSequence:
		return b.moveSequence(mutation.Table.Schema, mutation.Table.Name, mutation.NewSchema, "")
	default:
		return b.missingRelation(&mutation.AlteredRelation)
	}
}

// relationKind returns the object kind a relation rename or move applies to.
//
// The mutation's kind restriction takes precedence. Otherwise, the kind comes from the
// named schema or the first schema on the search path holding a table, view or sequence
// of that name.
//
// Takes mutation (*ast.AlteredRelation) which names the object.
//
// Returns ast.ObjectKind which is the kind, or ast.ObjectKindAny when no object has the
// name.
func (b *catalogueBuilder) relationKind(mutation *ast.AlteredRelation) ast.ObjectKind {
	if mutation.TargetKind != ast.ObjectKindAny {
		return mutation.TargetKind
	}
	key := b.key(mutation.Table.Name)
	schema := b.schemaHolding(mutation.Table.Schema, func(candidate *sqlmodel.Schema) bool {
		return candidate.Tables[key] != nil || candidate.Views[key] != nil || candidate.Sequences[key] != nil
	})
	switch {
	case schema == nil:
		return ast.ObjectKindAny
	case schema.Tables[key] != nil:
		return ast.ObjectKindTable
	case schema.Views[key] != nil:
		return ast.ObjectKindView
	default:
		return ast.ObjectKindSequence
	}
}

// missingRelation reports that a rename or a move names no table, view or sequence.
//
// Takes mutation (*ast.AlteredRelation) which names the object.
//
// Returns error which matches errUnknownObject.
func (b *catalogueBuilder) missingRelation(mutation *ast.AlteredRelation) error {
	return unknownObject(tableNotFoundFormat, mutation.Table.Name, b.searchedSchemas(mutation.Table.Schema))
}

// renameTable renames a table within its schema.
//
// Takes mutation (*ast.RenameRelation) which names the table and its new name.
//
// Returns error when there is no such table, or the schema already holds a table or view
// under the new name.
func (b *catalogueBuilder) renameTable(mutation *ast.RenameRelation) error {
	key := b.key(mutation.Table.Name)
	schema := b.schemaHolding(mutation.Table.Schema, func(candidate *sqlmodel.Schema) bool { return candidate.Tables[key] != nil })
	if schema == nil {
		return unknownObject(tableNotFoundFormat, mutation.Table.Name, b.searchedSchemas(mutation.Table.Schema))
	}
	if b.relationTaken(schema, mutation.NewName, key) {
		return duplicateObject(relationExistsFormat, qualifiedName(schema.Name, mutation.NewName))
	}
	if err := b.refuseIndexHeldNewName(schema, mutation); err != nil {
		return err
	}
	if err := b.refuseRenamedGeneratedNames(schema, schema.Tables[key], mutation.NewName); err != nil {
		return err
	}
	if err := b.applyRenameToViews(schema.Name, mutation.Table.Name, mutation.NewName); err != nil {
		return err
	}
	table := schema.Tables[key]
	b.renameSource(sourceColumn(schema.Name, table.Name, ""), sourceColumn(schema.Name, mutation.NewName, ""))
	b.retargetForeignKeys(schema.Name, table.Name, schema.Name, mutation.NewName)
	if b.hasRecordUsers {
		b.retargetType(schema.Name, table.Name, schema.Name, mutation.NewName)
	}
	b.rules.RenameGeneratedNames(table, mutation.NewName)
	delete(schema.Tables, key)
	table.Name = mutation.NewName
	schema.Tables[b.key(mutation.NewName)] = table
	b.restoreBrokenViews()
	return nil
}

// moveTable moves a table to another schema, creating the target schema when the
// catalogue does not hold it yet.
//
// Takes mutation (*ast.MoveRelation) which names the table and the target schema.
//
// Returns error when there is no such table, or the target schema already holds a table
// or view under its name.
func (b *catalogueBuilder) moveTable(mutation *ast.MoveRelation) error {
	key := b.key(mutation.Table.Name)
	source := b.schemaHolding(mutation.Table.Schema, func(candidate *sqlmodel.Schema) bool { return candidate.Tables[key] != nil })
	if source == nil {
		return unknownObject(tableNotFoundFormat, mutation.Table.Name, b.searchedSchemas(mutation.Table.Schema))
	}
	target := b.resolveSchema(mutation.NewSchema)
	if target == source {
		return nil
	}
	table := source.Tables[key]
	if b.relationTaken(target, table.Name, "") {
		return duplicateObject(relationExistsFormat, qualifiedName(target.Name, table.Name))
	}
	if err := b.applyMoveToViews(source.Name, target.Name, table.Name); err != nil {
		return err
	}
	b.renameSource(sourceColumn(source.Name, table.Name, ""), sourceColumn(target.Name, table.Name, ""))
	b.retargetForeignKeys(source.Name, table.Name, target.Name, table.Name)
	if b.hasRecordUsers {
		b.retargetType(source.Name, table.Name, target.Name, table.Name)
	}
	delete(source.Tables, key)
	table.Schema = target.Name
	target.Tables[key] = table
	b.restoreBrokenViews()
	return nil
}

// relationTaken reports whether a schema holds a table or a view under a name, other than
// the object being renamed within it.
//
// Takes schema (*sqlmodel.Schema) which is the schema the object goes to.
// Takes name (string) which is the name it takes there.
// Takes ownKey (string) which is the key the object is filed under in that schema
// already, or empty when it comes from another schema.
//
// Returns bool which is true when another table or view has the name.
func (b *catalogueBuilder) relationTaken(schema *sqlmodel.Schema, name, ownKey string) bool {
	key := b.key(name)
	if key == ownKey {
		return false
	}
	return schema.Tables[key] != nil || schema.Views[key] != nil
}

// moveSequence renames a sequence, or moves it to another schema, as ALTER SEQUENCE or
// ALTER TABLE naming a sequence does.
//
// Takes schemaName (string) which is the sequence's schema qualifier, or empty to follow
// the search path.
// Takes name (string) which is the sequence's name.
// Takes targetSchema (string) which is the schema to move it to, or empty to keep it.
// Takes newName (string) which is its new name, or empty to keep it.
//
// Returns error when there is no such sequence, or the schema it goes to already holds a
// sequence under the name it takes.
func (b *catalogueBuilder) moveSequence(schemaName, name, targetSchema, newName string) error {
	key := b.key(name)
	source := b.schemaHolding(schemaName, func(candidate *sqlmodel.Schema) bool { return candidate.Sequences[key] != nil })
	if source == nil {
		return unknownObject("sequence %s not found in schema %s", name, b.searchedSchemas(schemaName))
	}
	sequence := source.Sequences[key]
	target := source
	if targetSchema != "" {
		target = b.resolveSchema(targetSchema)
	}
	finalName := cmp.Or(newName, sequence.Name)
	ownKey := ""
	if target == source {
		ownKey = key
	}
	if finalKey := b.key(finalName); finalKey != ownKey && target.Sequences[finalKey] != nil {
		return duplicateObject("sequence %s already exists", qualifiedName(target.Name, finalName))
	}
	delete(source.Sequences, key)
	sequence.Name = finalName
	sequence.Schema = target.Name
	target.Sequences[b.key(finalName)] = sequence
	return nil
}

// applyCreateSequence adds a sequence and its queryable columns to the catalogue.
//
// IF NOT EXISTS skips an existing sequence. OR REPLACE can replace a sequence or, on
// MariaDB, a table.
//
// Takes mutation (*ast.CreateSequence) which holds the sequence definition.
// Takes origin (sqlmodel.MigrationOrigin) which identifies the migration that declared
// the object.
//
// Returns error when the sequence exists and the statement is refused.
func (b *catalogueBuilder) applyCreateSequence(mutation *ast.CreateSequence, origin sqlmodel.MigrationOrigin) error {
	schema := b.resolveSchema(mutation.Sequence.Schema)
	if held, taken := b.otherObjectNamed(schema, mutation.Sequence.Name, dialect.ObjectSequence); taken && held == dialect.ObjectTable && mutation.Replaces {
		delete(schema.Tables, b.key(mutation.Sequence.Name))
	}
	if taken, err := b.refuseOtherObjectName(schema, mutation.Sequence.Name, dialect.ObjectSequence, mutation.IfNotExists); taken {
		return err
	}
	if existing := schema.Sequences[b.key(mutation.Sequence.Name)]; existing != nil {
		if mutation.IfNotExists {
			return nil
		}
		if !mutation.Replaces {
			return duplicateObject("sequence %s already exists", qualifiedName(schema.Name, mutation.Sequence.Name))
		}
	}
	columns := cloneColumns(mutation.Columns)
	for index := range columns {
		columns[index].Origin = origin
	}
	schema.Sequences[b.key(mutation.Sequence.Name)] = &sqlmodel.Sequence{
		Name:          mutation.Sequence.Name,
		Schema:        schema.Name,
		OwnedByTable:  mutation.Owner.Table.Name,
		OwnedByColumn: mutation.Owner.Column,
		Columns:       columns,
		Origin:        origin,
	}
	return nil
}

// applyDropSequence removes a sequence from the catalogue.
//
// Takes mutation (*ast.DropSequence) which identifies the sequence to drop.
//
// Returns error when no sequence of the name exists and the statement did not say IF
// EXISTS.
func (b *catalogueBuilder) applyDropSequence(mutation *ast.DropSequence) error {
	key := b.key(mutation.Sequence.Name)
	schema := b.schemaHolding(mutation.Sequence.Schema, func(candidate *sqlmodel.Schema) bool { return candidate.Sequences[key] != nil })
	if schema == nil {
		return missingDropTarget(mutation.IfExists, "sequence %s not found in schema %s", mutation.Sequence.Name, b.searchedSchemas(mutation.Sequence.Schema))
	}
	delete(schema.Sequences, key)
	return nil
}

// applyAlterTableAddConstraint appends new constraints to an existing table, and records
// the primary key an ADD PRIMARY KEY declares.
//
// Takes mutation (*ast.AddConstraint) which holds the constraints to add.
// Takes origin (sqlmodel.MigrationOrigin) which identifies the migration that declared
// the object.
//
// Returns error when the target table is not found, or a constraint's name is taken.
func (b *catalogueBuilder) applyAlterTableAddConstraint(mutation *ast.AddConstraint, origin sqlmodel.MigrationOrigin) error {
	table, err := b.findTable(mutation.Table.Schema, mutation.Table.Name)
	if err != nil {
		return err
	}
	if b.info.DDL.AddConstraintRefusesTakenName && !mutation.FromDefinition {
		if taken, err := b.refuseTakenConstraintName(table, mutation); taken {
			return err
		}
	}
	added, err := b.newNotNull(table, slices.Clone(mutation.Constraints))
	if err != nil {
		return err
	}
	if err := b.refuseAddedConstraints(table, mutation, added); err != nil {
		return err
	}
	for index := range added {
		added[index].Origin = origin
	}
	if len(mutation.PrimaryKey) > 0 {
		added = b.withPrimaryKeyConstraint(added, mutation.PrimaryKey, primaryKeyName(table))
		if b.info.DDL.AddedPrimaryKeyReplacesHidden {
			b.dropHiddenKey(table, mutation.PrimaryKey)
		}
		dropPrimaryKey(table)
	}
	from := len(table.Constraints)
	table.Constraints = append(slices.Clip(table.Constraints), added...)
	b.keepNotNull(table, added)
	if len(mutation.PrimaryKey) > 0 {
		table.PrimaryKey = mutation.PrimaryKey
		if b.info.DDL.ForeignKeysNeedIndexes {
			b.dropImplicitIndexes(table, mutation.PrimaryKey)
		}
	}
	b.nameConstraints(table, from, false)
	b.declareNames(table, nil, nil, mutation.ReadingClauses)
	b.addUnmodelledConstraint(table, mutation)
	if len(mutation.PrimaryKey) > 0 {
		b.propagatePrimaryKey(table)
	}
	return nil
}

// refuseAddedConstraints rejects name conflicts, duplicate UNIQUE constraints and missing
// foreign key targets before adding constraints.
//
// Takes table (*sqlmodel.Table) which is the table, holding its constraints so far.
// Takes mutation (*ast.AddConstraint) which holds the constraints to add.
// Takes added ([]sqlmodel.Constraint) which are the constraints the statement adds.
//
// Returns error when an added constraint is refused.
func (b *catalogueBuilder) refuseAddedConstraints(table *sqlmodel.Table, mutation *ast.AddConstraint, added []sqlmodel.Constraint) error {
	if err := b.refuseAddedConstraintNames(table, mutation, added); err != nil {
		return err
	}
	if err := b.refuseDuplicateUnique(table, added); err != nil {
		return err
	}
	return b.refuseMissingForeignKeyTargets(table, added)
}

// refuseDuplicateUnique refuses a UNIQUE constraint over the columns, in their order, of
// a UNIQUE constraint the table has, on an engine that refuses it, as DuckDB does.
//
// Takes table (*sqlmodel.Table) which is the table, holding its constraints so far.
// Takes added ([]sqlmodel.Constraint) which are the constraints the statement adds.
//
// Returns error when an added UNIQUE constraint repeats one of the table's.
func (b *catalogueBuilder) refuseDuplicateUnique(table *sqlmodel.Table, added []sqlmodel.Constraint) error {
	if !b.info.DuplicateUniqueRefused {
		return nil
	}
	for _, constraint := range added {
		if constraint.Kind != sqlmodel.ConstraintUnique {
			continue
		}
		for _, existing := range table.Constraints {
			if existing.Kind == sqlmodel.ConstraintUnique && slices.EqualFunc(existing.Columns, constraint.Columns, b.sameName) {
				return duplicateObject("table %s already has the constraint UNIQUE(%s)", table.Name, strings.Join(constraint.Columns, ", "))
			}
		}
	}
	return nil
}

// dropHiddenKey drops the column a table is keyed by when that key is a single column the
// table hides and the table is given another key, as CockroachDB drops the rowid it keys
// a table created without a key by.
//
// Takes table (*sqlmodel.Table) which is the table.
// Takes primaryKey ([]string) which is the key the table is given.
func (b *catalogueBuilder) dropHiddenKey(table *sqlmodel.Table, primaryKey []string) {
	if len(table.PrimaryKey) != 1 || slices.ContainsFunc(primaryKey, func(name string) bool { return b.sameName(name, table.PrimaryKey[0]) }) {
		return
	}
	table.Columns = slices.DeleteFunc(slices.Clone(table.Columns), func(column sqlmodel.Column) bool {
		return column.Hidden && b.sameName(column.Name, table.PrimaryKey[0])
	})
}

// applyAlterTableDropConstraint removes a named constraint from an existing table, and
// the primary key when the constraint is the key or the mutation drops the key.
//
// Uses a freshly allocated slice rather than the in-place `table.Constraints[:0]`
// pattern, matching applyAlterTableDropColumn so both drop paths behave the same way. The
// in-place form would otherwise leak references to dropped constraints through the
// underlying array.
//
// Takes drop (*ast.DropConstraint) which identifies the constraint to drop.
//
// Returns error when the target table is not found.
func (b *catalogueBuilder) applyAlterTableDropConstraint(drop *ast.DropConstraint) error {
	table, err := b.findTable(drop.Table.Schema, drop.Table.Name)
	if err != nil {
		return err
	}
	if drop.PrimaryKey {
		dropPrimaryKey(table)
		return nil
	}
	if err := b.refuseKeyNotNullDrop(table, drop.Name); err != nil {
		return err
	}
	if b.info.DDL.DropConstraintRefusesUnknown && !drop.IfConstraintExists && !b.holdsUnmodelledConstraint(table, drop.Name) {
		if handled, err := b.dropDeclaredName(table, drop.Name); handled || err != nil {
			return err
		}
	}
	b.forgetReader(table, drop.Name)
	b.dropUnmodelledConstraint(table, drop.Name)
	filtered := make([]sqlmodel.Constraint, 0, len(table.Constraints))
	for _, constraint := range table.Constraints {
		switch {
		case !b.sameName(constraint.Name, drop.Name), b.keepsColumnCheck(&constraint):
			filtered = append(filtered, constraint)
		case constraint.Kind == sqlmodel.ConstraintPrimaryKey:
			table.PrimaryKey = nil
		case constraint.Kind == sqlmodel.ConstraintNotNull:
			b.allowNull(table, constraint.Columns)
		}
	}
	if len(filtered) == len(table.Constraints) {
		if column := b.defaultNotNullColumn(table, drop.Name); column != "" {
			b.allowNull(table, []string{column})
		}
		b.dropUniqueIndexConstraint(table, drop.Name)
	}
	table.Constraints = filtered
	return nil
}

// dropUniqueIndexConstraint drops the unique index DROP CONSTRAINT names, on an engine
// that lists every unique index as a unique constraint, as CockroachDB does since 26.4.
//
// Takes table (*sqlmodel.Table) which holds the index.
// Takes name (string) which is the name dropped.
func (b *catalogueBuilder) dropUniqueIndexConstraint(table *sqlmodel.Table, name string) {
	if !b.info.DDL.UniqueIndexesAreConstraints {
		return
	}
	table.Indexes = slices.DeleteFunc(slices.Clone(table.Indexes), func(index sqlmodel.Index) bool {
		return index.IsUnique && !index.IsPrimary && b.sameName(index.Name, name)
	})
}

// declaredNames tracks named keys and column clauses for SQLite ALTER TABLE statements.
//
// It also records which clauses read each column so DROP COLUMN can detect dependencies.
type declaredNames struct {
	// keys holds the primary key and unique constraint names.
	keys []string

	// attributes holds the DEFAULT, COLLATE and generated expression names, with the column
	// each belongs to.
	attributes []ast.ColumnClauseName

	// readers holds the checks, foreign keys and generated columns, with the columns each
	// reads.
	readers []ast.ReadingClause
}

// declareNames records the key and attribute names, and the clauses reading columns, a
// CREATE TABLE, ADD COLUMN or ADD CONSTRAINT gives.
//
// Takes table (*sqlmodel.Table) which is the table.
// Takes keys ([]string) which lists the declared key names.
// Takes attributes ([]ast.ColumnClauseName) which identifies named column clauses.
// Takes readers ([]ast.ReadingClause) which identifies clauses that reference columns.
func (b *catalogueBuilder) declareNames(table *sqlmodel.Table, keys []string, attributes []ast.ColumnClauseName, readers []ast.ReadingClause) {
	if b.declaredNames == nil || len(keys)+len(attributes)+len(readers) == 0 {
		return
	}
	names := b.declaredNames[table]
	if names == nil {
		names = &declaredNames{keys: nil, attributes: nil, readers: nil}
		b.declaredNames[table] = names
	}
	names.keys = append(names.keys, keys...)
	names.attributes = append(names.attributes, attributes...)
	names.readers = append(slices.Clip(names.readers), readers...)
}

// refuseReadColumnDrop refuses a DROP COLUMN that would leave a check, foreign key or
// generated column of the table reading a column it drops, as SQLite refuses it. A clause
// the dropped column's own definition holds goes with the column.
//
// Takes table (*sqlmodel.Table) which is the table.
// Takes drop (*ast.DropColumn) which is the DROP COLUMN.
//
// Returns error when a clause that stays reads a dropped column.
func (b *catalogueBuilder) refuseReadColumnDrop(table *sqlmodel.Table, drop *ast.DropColumn) error {
	names := b.declaredNames[table]
	if names == nil {
		return nil
	}
	dropped := func(column string) bool { return b.columnDroppedBy(column, drop) }
	for _, reader := range names.readers {
		if reader.Column != "" && dropped(reader.Column) {
			continue
		}
		if slices.ContainsFunc(reader.Reads, dropped) {
			return refused(errColumnRead, "cannot drop column %s while a check, foreign key, generated column or index of table %s reads it",
				drop.Name, table.Name)
		}
	}
	return nil
}

// dropDeclaredName applies a SQLite DROP CONSTRAINT to the names the catalogue holds no
// constraint for. It refuses a key's name or a unique constraint's, drops an attribute's
// name, and refuses a name the table does not have, as SQLite 3.54 does.
//
// Takes table (*sqlmodel.Table) which is the table.
// Takes name (string) which is the name dropped.
//
// Returns bool which is true when the name was dealt with here.
// Returns error when SQLite refuses the drop.
func (b *catalogueBuilder) dropDeclaredName(table *sqlmodel.Table, name string) (bool, error) {
	names := b.declaredNames[table]
	named := func(candidate string) bool { return b.sameName(candidate, name) }
	if names != nil && slices.ContainsFunc(names.keys, named) ||
		slices.ContainsFunc(table.Constraints, func(constraint sqlmodel.Constraint) bool {
			return b.sameName(constraint.Name, name) &&
				(constraint.Kind == sqlmodel.ConstraintUnique || constraint.Kind == sqlmodel.ConstraintPrimaryKey)
		}) {
		return true, refused(errKeyConstraintDrop, "constraint %s of table %s is a primary key or unique constraint, which "+
			"cannot be dropped", name, table.Name)
	}
	if slices.ContainsFunc(table.Constraints, func(constraint sqlmodel.Constraint) bool { return b.sameName(constraint.Name, name) }) {
		return false, nil
	}
	if names != nil {
		if index := slices.IndexFunc(names.attributes, func(attribute ast.ColumnClauseName) bool { return named(attribute.Name) }); index >= 0 {
			names.attributes = slices.Delete(slices.Clone(names.attributes), index, index+1)
			return true, nil
		}
	}
	return true, unknownObject("constraint %s not found in table %s", name, table.Name)
}

// dropAttributeNames forgets the names a SQLite table's dropped columns gave their
// DEFAULT, COLLATE and generated expression clauses, and the checks and generated
// expressions their definitions hold, as the clauses go with the column.
//
// Takes table (*sqlmodel.Table) which is the table.
// Takes dropped (func(string) bool) which reports whether a column goes.
func (b *catalogueBuilder) dropAttributeNames(table *sqlmodel.Table, dropped func(string) bool) {
	names := b.declaredNames[table]
	if names == nil {
		return
	}
	names.attributes = slices.DeleteFunc(slices.Clone(names.attributes), func(attribute ast.ColumnClauseName) bool {
		return dropped(attribute.Column)
	})
	names.readers = slices.DeleteFunc(slices.Clone(names.readers), func(reader ast.ReadingClause) bool {
		return reader.Column != "" && dropped(reader.Column)
	})
}

// forgetReader forgets the check or foreign key of a SQLite table a DROP CONSTRAINT
// drops, so it no longer holds on to the columns it read.
//
// Takes table (*sqlmodel.Table) which is the table.
// Takes name (string) which is the constraint's name.
func (b *catalogueBuilder) forgetReader(table *sqlmodel.Table, name string) {
	names := b.declaredNames[table]
	if names == nil || name == "" {
		return
	}
	names.readers = slices.DeleteFunc(slices.Clone(names.readers), func(reader ast.ReadingClause) bool {
		return reader.Name != "" && b.sameName(reader.Name, name)
	})
}

// renameAttributeNames moves the names a SQLite table's column gave its DEFAULT, COLLATE
// and generated expression clauses to the column's new name, and the clauses reading the
// column to read it under that name.
//
// Takes table (*sqlmodel.Table) which is the table.
// Takes previous (string) which is the column's name before the rename.
// Takes next (string) which is its new name.
func (b *catalogueBuilder) renameAttributeNames(table *sqlmodel.Table, previous, next string) {
	names := b.declaredNames[table]
	if names == nil {
		return
	}
	names.attributes = slices.Clone(names.attributes)
	for index := range names.attributes {
		if b.sameName(names.attributes[index].Column, previous) {
			names.attributes[index].Column = next
		}
	}
	names.readers = slices.Clone(names.readers)
	for index := range names.readers {
		reader := &names.readers[index]
		if b.sameName(reader.Column, previous) {
			reader.Column = next
		}
		reader.Reads = b.renamedNames(reader.Reads, previous, next)
	}
}

// keepKeyColumnNotNull keeps a primary key's column NOT NULL when MODIFY or CHANGE
// redefines it, where the dialect says the engine does, as MariaDB does with a definition
// that says NULL.
//
// Takes table (*sqlmodel.Table) which holds the key.
// Takes altered (*sqlmodel.Column) which is the new definition, changed in place.
// Takes name (string) which is the column's name before the change.
func (b *catalogueBuilder) keepKeyColumnNotNull(table *sqlmodel.Table, altered *sqlmodel.Column, name string) {
	if b.info.DDL.RedefinedKeyColumnsStayNotNull && b.inPrimaryKey(table, name) {
		altered.Nullable = false
	}
}

// refuseCheckedColumn refuses renaming a column a check reads, or dropping one a check
// reads with another column, where the dialect says the engine does, as MySQL refuses
// both with error 3959. Dropping the only column a check reads drops the check.
//
// Takes table (*sqlmodel.Table) which holds the checks.
// Takes column (string) which is the column renamed or dropped.
// Takes dropping (bool) which is true for a drop.
//
// Returns error when a check holds on to the column.
func (b *catalogueBuilder) refuseCheckedColumn(table *sqlmodel.Table, column string, dropping bool) error {
	if !b.info.DDL.ChecksHoldColumns || column == "" {
		return nil
	}
	for _, constraint := range table.Constraints {
		if constraint.Kind != sqlmodel.ConstraintCheck ||
			!slices.ContainsFunc(constraint.Columns, func(name string) bool { return b.sameName(name, column) }) {
			continue
		}
		if dropping && len(constraint.Columns) == 1 {
			continue
		}
		return refused(errCheckUsesColumn, "check constraint %s of table %s uses column %s, so it cannot be dropped or renamed",
			constraint.Name, table.Name, column)
	}
	return nil
}

// keepNotNull keeps the columns NOT NULL constraints name from holding NULL.
//
// Takes table (*sqlmodel.Table) which holds the columns.
// Takes constraints ([]sqlmodel.Constraint) which are the constraints added.
func (b *catalogueBuilder) keepNotNull(table *sqlmodel.Table, constraints []sqlmodel.Constraint) {
	for _, constraint := range constraints {
		if constraint.Kind != sqlmodel.ConstraintNotNull {
			continue
		}
		for index := range table.Columns {
			if slices.ContainsFunc(constraint.Columns, func(name string) bool { return b.sameName(name, table.Columns[index].Name) }) {
				table.Columns[index].Nullable = false
			}
		}
	}
}

// newNotNull leaves out of the constraints ALTER TABLE adds a NOT NULL constraint on a
// column that holds no NULL already, under the same name or none, and refuses one under
// another name, on an engine that names NOT NULL constraints, as PostgreSQL does.
//
// Takes table (*sqlmodel.Table) which holds the columns.
// Takes added ([]sqlmodel.Constraint) which are the constraints the statement adds.
//
// Returns []sqlmodel.Constraint which holds the constraints to add.
// Returns error when a NOT NULL constraint renames the one a column has.
func (b *catalogueBuilder) newNotNull(table *sqlmodel.Table, added []sqlmodel.Constraint) ([]sqlmodel.Constraint, error) {
	if !b.info.DDL.NotNullConstraintsNamed {
		return added, nil
	}
	kept := added[:0]
	for _, constraint := range added {
		var column *sqlmodel.Column
		if constraint.Kind == sqlmodel.ConstraintNotNull && len(constraint.Columns) == 1 {
			column = b.namedColumn(table.Columns, constraint.Columns[0])
		}
		if column == nil || column.Nullable {
			kept = append(kept, constraint)
			continue
		}
		if existing := b.notNullName(table, column); constraint.Name != "" && !b.sameName(existing, constraint.Name) {
			return nil, refused(errNotNullTaken, "column %s of table %s has the NOT NULL constraint %s, so %s cannot be added",
				column.Name, table.Name, existing, constraint.Name)
		}
	}
	return kept, nil
}

// notNullName finds the declared or engine-generated name of a column's NOT NULL
// constraint.
//
// Takes table (*sqlmodel.Table) which holds the column.
// Takes column (*sqlmodel.Column) which is the column, which holds no NULL.
//
// Returns string which is the name.
func (b *catalogueBuilder) notNullName(table *sqlmodel.Table, column *sqlmodel.Column) string {
	for _, constraint := range table.Constraints {
		if constraint.Kind == sqlmodel.ConstraintNotNull && len(constraint.Columns) == 1 && b.sameName(constraint.Columns[0], column.Name) {
			return constraint.Name
		}
	}
	generated := sqlmodel.Constraint{Name: "", Kind: sqlmodel.ConstraintNotNull, Columns: []string{column.Name},
		ForeignTable: "", ForeignColumns: nil, Origin: sqlmodel.MigrationOrigin{}}
	return b.rules.ConstraintNamer(table, false).Name(nameScope{builder: b}, table, &generated, nil)
}

// defaultNotNullColumn finds the column whose unnamed NOT NULL constraint the engine
// names as given, so DROP CONSTRAINT of that name lets the column hold NULL.
//
// Takes table (*sqlmodel.Table) which holds the columns.
// Takes name (string) which is the constraint's name.
//
// Returns string which is the column's name, or empty on an engine that names no NOT NULL
// constraint or when no column's constraint has the name.
func (b *catalogueBuilder) defaultNotNullColumn(table *sqlmodel.Table, name string) string {
	if !b.info.DDL.NotNullConstraintsNamed {
		return ""
	}
	for index := range table.Columns {
		column := &table.Columns[index]
		if !column.Nullable && b.sameName(b.notNullName(table, column), name) {
			return column.Name
		}
	}
	return ""
}

// refuseKeyNotNullDrop refuses dropping the NOT NULL constraint of a primary key's
// column, on an engine that names NOT NULL constraints, as PostgreSQL refuses it as the
// column is in a primary key.
//
// Takes table (*sqlmodel.Table) which holds the constraint.
// Takes name (string) which is the constraint dropped.
//
// Returns error when the constraint keeps a key column from holding NULL.
func (b *catalogueBuilder) refuseKeyNotNullDrop(table *sqlmodel.Table, name string) error {
	if !b.info.DDL.NotNullConstraintsNamed {
		return nil
	}
	for index := range table.Columns {
		column := &table.Columns[index]
		if !column.Nullable && b.inPrimaryKey(table, column.Name) && b.sameName(b.notNullName(table, column), name) {
			return refused(errKeyColumnNotNull, "column %s of table %s is in a primary key, so its NOT NULL constraint %s cannot be dropped",
				column.Name, table.Name, name)
		}
	}
	return nil
}

// inPrimaryKey reports whether a column is one of a table's primary key columns.
//
// Takes table (*sqlmodel.Table) which is the table.
// Takes column (string) which is the column's name.
//
// Returns bool which is true when the key holds it.
func (b *catalogueBuilder) inPrimaryKey(table *sqlmodel.Table, column string) bool {
	return slices.ContainsFunc(table.PrimaryKey, func(name string) bool { return b.sameName(name, column) })
}

// allowNull lets columns hold NULL, as dropping the NOT NULL constraint that kept them
// from it does.
//
// Takes table (*sqlmodel.Table) which holds the columns.
// Takes names ([]string) which name the columns.
func (b *catalogueBuilder) allowNull(table *sqlmodel.Table, names []string) {
	for index := range table.Columns {
		if slices.ContainsFunc(names, func(name string) bool { return b.sameName(name, table.Columns[index].Name) }) {
			table.Columns[index].Nullable = true
		}
	}
}

// keepsColumnCheck reports whether DROP CONSTRAINT leaves a check alone, as an engine
// whose column checks belong to their column does with a check a column declares, which
// only dropping or redefining the column removes.
//
// Takes constraint (*sqlmodel.Constraint) which is the constraint named.
//
// Returns bool which is true for such a column check.
func (b *catalogueBuilder) keepsColumnCheck(constraint *sqlmodel.Constraint) bool {
	return b.info.DDL.ColumnChecksBelongToColumn && constraint.Kind == sqlmodel.ConstraintCheck && len(constraint.Columns) > 0
}

// namedColumn finds a column by name, as the dialect compares names.
//
// Takes columns ([]sqlmodel.Column) which are a relation's columns.
// Takes name (string) which is the column's name.
//
// Returns *sqlmodel.Column which aliases the column, or nil when there is none.
func (b *catalogueBuilder) namedColumn(columns []sqlmodel.Column, name string) *sqlmodel.Column {
	for index := range columns {
		if b.sameName(columns[index].Name, name) {
			return &columns[index]
		}
	}
	return nil
}

// columnNotFound reports that an ALTER TABLE names a column its table does not have.
//
// Takes table (string) which names the table in the statement.
// Takes column (string) which names the missing column.
//
// Returns error which describes the missing column.
func columnNotFound(table, column string) error {
	return unknownObject("column %s not found in table %s", column, table)
}

// keepUnstated gives a redefined column the comment, and the default or generation
// expression, of the column it replaces where its definition states none.
//
// Takes altered (*sqlmodel.Column) which is the new definition.
// Takes previous (*sqlmodel.Column) which is the column it replaces.
func keepUnstated(altered, previous *sqlmodel.Column) {
	if altered.Comment == "" {
		altered.Comment = previous.Comment
	}
	if altered.HasDefault || altered.IsGenerated {
		return
	}
	altered.HasDefault = previous.HasDefault
	altered.IsGenerated = previous.IsGenerated
	altered.GeneratedKind = previous.GeneratedKind
	altered.Hidden = previous.Hidden
	altered.WriteOnly = previous.WriteOnly
}

// refuseNullDropWithoutDefault refuses a redefinition that makes a Nullable column
// non-Nullable while neither it nor the column gives a default, where the mutation says
// the engine refuses it.
//
// Takes table (*sqlmodel.Table) which holds the column.
// Takes mutation (*ast.AlterColumn) which is the redefinition.
// Takes altered (*sqlmodel.Column) which is the new definition.
//
// Returns error when the engine refuses the change.
func (b *catalogueBuilder) refuseNullDropWithoutDefault(table *sqlmodel.Table, mutation *ast.AlterColumn, altered *sqlmodel.Column) error {
	previous := b.namedColumn(table.Columns, mutation.Column)
	if !b.info.DDL.NonNullRedefinitionNeedsDefault || previous == nil || !previous.Nullable || altered.Nullable {
		return nil
	}
	if altered.HasDefault || altered.IsGenerated || previous.HasDefault || previous.IsGenerated {
		return nil
	}
	return refused(errNullableNeedsDefault, "column %s of table %s may hold NULL, so making it non-Nullable needs a DEFAULT "+
		"to replace its NULLs", mutation.Column, table.Name)
}

// dropColumnConstraints removes the constraints of a kind that constrain only columns a
// change drops or redefines. One naming no columns is kept, since what it reads is not
// known.
//
// Takes table (*sqlmodel.Table) which holds the constraints.
// Takes kind (sqlmodel.ConstraintKind) which is the kind removed.
// Takes dropped (func(string) bool) which reports whether a column goes.
func dropColumnConstraints(table *sqlmodel.Table, kind sqlmodel.ConstraintKind, dropped func(string) bool) {
	table.Constraints = slices.DeleteFunc(slices.Clone(table.Constraints), func(constraint sqlmodel.Constraint) bool {
		return constraint.Kind == kind && len(constraint.Columns) > 0 && !slices.ContainsFunc(constraint.Columns, func(column string) bool {
			return !dropped(column)
		})
	})
}
