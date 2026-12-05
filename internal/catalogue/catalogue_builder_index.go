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
	"fmt"
	"maps"
	"slices"
	"strings"

	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/sqlmodel"
)

// applyCreateIndex adds an index record to the target table.
//
// An index named as one the catalogue holds in the namespace the dialect gives index
// names is refused, unless the statement said IF NOT EXISTS.
//
// An index on a view the dialect says the engine indexes, such as a materialized view, is
// accepted and not modelled, since a view holds no indexes in the catalogue. An index on
// another view is refused.
//
// Takes mutation (*ast.CreateIndex) which holds the index definition.
// Takes origin (sqlmodel.MigrationOrigin) which identifies the migration that declared
// the object.
//
// Returns error when no table or materialized view of that name exists, as the engine
// refuses an index on a missing relation even with IF NOT EXISTS, which only covers the
// index's own name, when the relation is a view the engine does not index, or when the
// index's name is taken.
func (b *catalogueBuilder) applyCreateIndex(mutation *ast.CreateIndex, origin sqlmodel.MigrationOrigin) error {
	table, err := b.findTable(mutation.Table.Schema, mutation.Table.Name)
	if err != nil {
		return b.indexOnView(mutation, err)
	}
	definition := mutation.Index
	definition.Columns = slices.Clone(definition.Columns)
	definition.Origin = origin
	if b.info.DDL.ForeignKeysNeedIndexes && !definition.IsFullText {
		if mutation.IfNotExists && b.tableIndexNamed(table, definition.Name) {
			return nil
		}
		b.dropImplicitIndexes(table, definition.Columns)
	}
	if definition.Name == "" {
		definition.Name = b.nameIndex(table, &definition, mutation.Elements)
	}
	if mutation.IndexScope == ast.IndexNamesBesideRelations && b.relationTaken(b.catalogue.Schemas[b.key(table.Schema)], definition.Name, "") {
		return duplicateObject("there is already a table or view named %s", definition.Name)
	}
	if mutation.IfNotExists && b.indexExists(table, definition.Name, mutation.IndexScope) {
		return nil
	}
	if b.info.DDL.KeyNamesAreIndexNames && b.keyNameTaken(table, definition.Name) {
		return b.keyNameError(table.Name, definition.Name)
	}
	if b.indexExists(table, definition.Name, mutation.IndexScope) {
		return indexNameTaken(definition.Name, table, mutation.IndexScope)
	}
	table.Indexes = append(table.Indexes, definition)
	b.declareNames(table, nil, nil, mutation.ReadingClauses)
	return nil
}

// indexOnView settles CREATE INDEX on a name no table holds. An index on a view the
// engine indexes is accepted and not modelled, and one on another view is refused.
//
// Takes mutation (*ast.CreateIndex) which holds the index definition.
// Takes missing (error) which is the error for the missing table.
//
// Returns error which is missing when no view holds the name either, a refusal for a view
// the engine does not index, or nil for one it does.
func (b *catalogueBuilder) indexOnView(mutation *ast.CreateIndex, missing error) error {
	_, view := b.findView(mutation.Table.Schema, mutation.Table.Name)
	if view == nil {
		return missing
	}
	if !b.rules.IndexableView(view.Kind) {
		return refused(errViewIndexed, "cannot create an index on view %s, as only a table or a materialized view can carry one", view.Name)
	}
	return nil
}

// indexNameTaken returns the error for an index named as an object already in the
// namespace the dialect gives index names.
//
// Takes name (string) which is the index's name.
// Takes table (*sqlmodel.Table) which is the table the index is on.
// Takes scope (ast.IndexNameScope) which is the namespace.
//
// Returns error which matches errDuplicateObject.
func indexNameTaken(name string, table *sqlmodel.Table, scope ast.IndexNameScope) error {
	switch scope {
	case ast.IndexNamesInTable:
		return duplicateObject("index %s already exists in table %s", name, table.Name)
	case ast.IndexNamesInRelations:
		return duplicateObject(relationExistsFormat, qualifiedName(table.Schema, name))
	default:
		return duplicateObject("index %s already exists in schema %s", name, table.Schema)
	}
}

// keyNameTaken checks a proposed name against the primary key name, indexes and unique
// keys in a table's shared key namespace.
//
// Takes table (*sqlmodel.Table) which is the table.
// Takes name (string) which is the name.
//
// Returns bool which is true when a key holds the name.
func (b *catalogueBuilder) keyNameTaken(table *sqlmodel.Table, name string) bool {
	if name == "" {
		return false
	}
	return b.isPrimaryKeyName(name) || b.tableIndexNamed(table, name) ||
		slices.ContainsFunc(table.Constraints, func(constraint sqlmodel.Constraint) bool {
			return constraint.Kind == sqlmodel.ConstraintUnique && strings.EqualFold(constraint.Name, name)
		})
}

// isPrimaryKeyName reports whether a name is the one the engine gives every primary key,
// which no other key may take.
//
// Takes name (string) which is the name.
//
// Returns bool which is true for that name.
func (b *catalogueBuilder) isPrimaryKeyName(name string) bool {
	reserved := b.rules.PrimaryKeyName()
	return reserved != "" && strings.EqualFold(name, reserved)
}

// keyNameError returns the error for a key named as a key of the table already is. The
// name is the engine's primary key name, which only the primary key takes, or another
// key's name.
//
// Takes tableName (string) which is the table's name.
// Takes name (string) which is the key's name.
//
// Returns error which says why the engine refuses the name.
func (b *catalogueBuilder) keyNameError(tableName, name string) error {
	if b.isPrimaryKeyName(name) {
		return refused(errIncorrectIndexName, "incorrect index name %s, which only the primary key takes", name)
	}
	return duplicateObject("key name %s is already used in table %s", name, tableName)
}

// refuseDuplicateKeyNames refuses unique keys a statement adds under a name a key of the
// table, or another the statement adds, already holds, where keys share one namespace
// with indexes.
//
// Takes table (*sqlmodel.Table) which holds the keys the table had before, or nil for a
// table the statement creates.
// Takes tableName (string) which is the table's name.
// Takes added ([]sqlmodel.Constraint) which are the constraints the statement adds.
//
// Returns error when two keys share a name.
func (b *catalogueBuilder) refuseDuplicateKeyNames(table *sqlmodel.Table, tableName string, added []sqlmodel.Constraint) error {
	if !b.info.DDL.KeyNamesAreIndexNames {
		return nil
	}
	seen := make(map[string]bool)
	for _, constraint := range added {
		if constraint.Kind != sqlmodel.ConstraintUnique || constraint.Name == "" {
			continue
		}
		key := strings.ToLower(constraint.Name)
		if seen[key] || table != nil && b.keyNameTaken(table, constraint.Name) {
			return b.keyNameError(tableName, constraint.Name)
		}
		seen[key] = true
	}
	return nil
}

// applyDropIndex removes a named index from its table or the visible schema.
//
// Takes mutation (*ast.DropIndex) which names an index and optional table.
//
// Returns error when a table-qualified drop names a missing table.
func (b *catalogueBuilder) applyDropIndex(mutation *ast.DropIndex) error {
	if mutation.Table.Name != "" {
		table, err := b.findTable(mutation.Table.Schema, mutation.Table.Name)
		if err != nil {
			if mutation.IfExists && !b.relationTargetExists(mutation.Table, ast.ObjectKindAny) {
				return nil
			}
			return err
		}
		b.removeIndex(table, mutation.Index.Name)
		return nil
	}
	for _, name := range b.catalogue.SchemaNamesFor(mutation.Index.Schema) {
		schema := b.catalogue.Schemas[name]
		if schema == nil {
			continue
		}
		for _, table := range schema.Tables {
			if b.removeIndex(table, mutation.Index.Name) {
				return nil
			}
		}
	}
	return nil
}

// removeIndex deletes a matching index, or the unique constraint an index of that name
// backs, while preserving every other declaration.
//
// The indexes are copied first, as another table or a replay snapshot may share them.
//
// Takes table (*sqlmodel.Table) which owns the candidate index.
// Takes name (string) which is compared using the dialect's identifier rules.
//
// Returns bool which reports whether an index or constraint was removed.
func (b *catalogueBuilder) removeIndex(table *sqlmodel.Table, name string) bool {
	b.forgetReader(table, name)
	before := len(table.Indexes)
	table.Indexes = slices.DeleteFunc(slices.Clone(table.Indexes), func(index sqlmodel.Index) bool { return b.sameName(index.Name, name) })
	return len(table.Indexes) != before || b.dropUniqueConstraint(table, name)
}

// indexExists searches the table or schema namespace used by CREATE INDEX. Where index
// names are the table's or the schema's relations', the index behind a primary key or
// unique constraint holds the constraint's name there.
//
// Takes table (*sqlmodel.Table) which is the proposed index owner.
// Takes name (string) which identifies the new index.
// Takes scope (ast.IndexNameScope) which selects the objects sharing names.
//
// Returns bool which reports an existing index in the required namespace.
func (b *catalogueBuilder) indexExists(table *sqlmodel.Table, name string, scope ast.IndexNameScope) bool {
	switch scope {
	case ast.IndexNamesInTable:
		return b.tableIndexNamed(table, name) || b.tableKeyNamed(table, name)
	case ast.IndexNamesInRelations:
		return b.relationNamed(b.catalogue.Schemas[b.key(table.Schema)], name)
	default:
		return b.schemaIndexNamed(b.catalogue.Schemas[b.key(table.Schema)], name)
	}
}

// schemaIndexNamed reports whether a table of a schema has an index of a name.
//
// Takes schema (*sqlmodel.Schema) which is the schema, or nil.
// Takes name (string) which is the name.
//
// Returns bool which is true when an index has the name.
func (b *catalogueBuilder) schemaIndexNamed(schema *sqlmodel.Schema, name string) bool {
	if schema == nil {
		return false
	}
	for _, candidate := range schema.Tables {
		if b.tableIndexNamed(candidate, name) {
			return true
		}
	}
	return false
}

// tableKeyNamed reports whether a table has a primary key or unique constraint of a name,
// which the index behind it takes.
//
// Takes table (*sqlmodel.Table) which is the table.
// Takes name (string) which is the name.
//
// Returns bool which is true when a key has the name.
func (b *catalogueBuilder) tableKeyNamed(table *sqlmodel.Table, name string) bool {
	return slices.ContainsFunc(table.Constraints, func(constraint sqlmodel.Constraint) bool {
		return (constraint.Kind == sqlmodel.ConstraintPrimaryKey || constraint.Kind == sqlmodel.ConstraintUnique) &&
			constraint.Name != "" && b.sameName(constraint.Name, name)
	})
}

// refuseIndexHeldRelationName checks whether the requested relation name is already
// reserved.
//
// IF NOT EXISTS ignores a conflict in a shared relation namespace. A separately named
// index that blocks a relation still causes an error.
//
// Takes schema (*sqlmodel.Schema) which is the schema the relation goes to.
// Takes name (string) which is the relation's name.
// Takes scope (ast.IndexNameScope) which selects the dialect's index namespace.
// Takes ifNotExists (bool) which reports whether the statement specifies IF NOT EXISTS.
//
// Returns bool which reports whether the name is reserved.
// Returns error when the name is taken and the statement is refused.
func (b *catalogueBuilder) refuseIndexHeldRelationName(schema *sqlmodel.Schema, name string, scope ast.IndexNameScope, ifNotExists bool) (bool, error) {
	switch scope {
	case ast.IndexNamesInRelations:
		if !b.relationNamed(schema, name) {
			return false, nil
		}
		if ifNotExists {
			return true, nil
		}
		return true, duplicateObject(relationExistsFormat, qualifiedName(schema.Name, name))
	case ast.IndexNamesBesideRelations:
		if !b.schemaIndexNamed(schema, name) {
			return false, nil
		}
		return true, duplicateObject("there is already an index named %s", name)
	default:
		return false, nil
	}
}

// refuseKeyIndexNames checks that each new primary or unique key can name its backing
// index in the dialect's namespace.
//
// Takes table (*sqlmodel.Table) which is the table, holding the keys it had before the
// statement.
// Takes added ([]sqlmodel.Constraint) which are the constraints the statement adds.
// Takes scope (ast.IndexNameScope) which is the namespace the dialect gives index names.
//
// Returns error when a key's name is taken.
func (b *catalogueBuilder) refuseKeyIndexNames(table *sqlmodel.Table, added []sqlmodel.Constraint, scope ast.IndexNameScope) error {
	schema := b.catalogue.Schemas[b.key(table.Schema)]
	for _, constraint := range added {
		isKey := constraint.Kind == sqlmodel.ConstraintPrimaryKey || constraint.Kind == sqlmodel.ConstraintUnique
		if !isKey || constraint.Name == "" {
			continue
		}
		switch {
		case scope == ast.IndexNamesInRelations && (b.relationNamed(schema, constraint.Name) || b.sameName(constraint.Name, table.Name)):
			return duplicateObject(relationExistsFormat, qualifiedName(table.Schema, constraint.Name))
		case scope == ast.IndexNamesInTable && b.tableIndexNamed(table, constraint.Name):
			return duplicateObject("index %s already exists in table %s", constraint.Name, table.Name)
		}
	}
	return nil
}

// columnDroppedBy reports whether a column belongs to a DROP COLUMN mutation.
//
// Takes name (string) which identifies a column or index key.
// Takes drop (*ast.DropColumn) which specifies the dropped names.
//
// Returns bool which includes any flattened nested columns.
func (b *catalogueBuilder) columnDroppedBy(name string, drop *ast.DropColumn) bool {
	prefix := b.key(drop.NestedPrefix)
	return b.sameName(name, drop.Name) || prefix != "" && strings.HasPrefix(b.key(name), prefix)
}

// checkColumnIndexDependencies rejects drops of columns protected by an index or key
// under the dialect's rules.
//
// Takes table (*sqlmodel.Table) which owns the column and indexes.
// Takes drop (*ast.DropColumn) which specifies the dependency policy.
//
// Returns error when a tracked index or key prevents the column drop.
func (b *catalogueBuilder) checkColumnIndexDependencies(table *sqlmodel.Table, drop *ast.DropColumn) error {
	policy := b.droppedColumnIndexes(drop)
	if policy == ast.ColumnIndexesDropExceptPrimary &&
		slices.ContainsFunc(table.PrimaryKey, func(column string) bool { return b.columnDroppedBy(column, drop) }) {
		return fmt.Errorf("cannot drop column %s while the primary key of table %s holds it", drop.Name, table.Name)
	}
	if policy != ast.ColumnIndexesRestrict && policy != ast.ColumnIndexesPreserveUnique {
		return nil
	}
	if policy == ast.ColumnIndexesRestrict && b.keyHoldsDroppedColumn(table, drop) {
		return fmt.Errorf("cannot drop column %s while the primary key or a unique constraint of table %s holds it",
			drop.Name, table.Name)
	}
	for _, index := range table.Indexes {
		dropped := 0
		for _, column := range index.Columns {
			if b.columnDroppedBy(column, drop) {
				dropped++
			}
		}
		if indexBlocksDrop(policy, index, dropped) {
			return fmt.Errorf("cannot drop column %s while index %s depends on it", drop.Name, index.Name)
		}
	}
	return nil
}

// droppedColumnIndexes selects the mutation's rule for index dependencies while
// preserving any engine restriction on dropping primary key columns.
//
// Takes drop (*ast.DropColumn) which is the DROP COLUMN.
//
// Returns ast.ColumnIndexPolicy which is the rule to follow.
func (b *catalogueBuilder) droppedColumnIndexes(drop *ast.DropColumn) ast.ColumnIndexPolicy {
	if drop.Indexes == ast.ColumnIndexesDrop && b.info.DDL.PrimaryKeyColumnsUndroppable {
		return ast.ColumnIndexesDropExceptPrimary
	}
	return drop.Indexes
}

// keyHoldsDroppedColumn reports whether a table's primary key or one of its unique
// constraints holds a column a DROP COLUMN drops.
//
// Takes table (*sqlmodel.Table) which holds the keys.
// Takes drop (*ast.DropColumn) which names the dropped columns.
//
// Returns bool which is true when a key holds a dropped column.
func (b *catalogueBuilder) keyHoldsDroppedColumn(table *sqlmodel.Table, drop *ast.DropColumn) bool {
	drops := func(column string) bool { return b.columnDroppedBy(column, drop) }
	if slices.ContainsFunc(table.PrimaryKey, drops) {
		return true
	}
	return slices.ContainsFunc(table.Constraints, func(constraint sqlmodel.Constraint) bool {
		isKey := constraint.Kind == sqlmodel.ConstraintUnique || constraint.Kind == sqlmodel.ConstraintPrimaryKey
		return isKey && slices.ContainsFunc(constraint.Columns, drops)
	})
}

// dropIndexColumns applies the dialect's dependency rule after a column drop. A dialect
// that drops the indexes holding a dropped column drops the table's keys, checks and
// foreign keys naming one too.
//
// The indexes and their columns are copied before they change, as another table or a
// replay snapshot may share them.
//
// Takes table (*sqlmodel.Table) which owns the affected indexes.
// Takes drop (*ast.DropColumn) which identifies dropped columns and their policy.
func (b *catalogueBuilder) dropIndexColumns(table *sqlmodel.Table, drop *ast.DropColumn) {
	policy := b.droppedColumnIndexes(drop)
	drops := func(column string) bool { return b.columnDroppedBy(column, drop) }
	if policy == ast.ColumnIndexesDrop || policy == ast.ColumnIndexesDropExceptPrimary {
		table.Indexes = slices.DeleteFunc(slices.Clone(table.Indexes), func(index sqlmodel.Index) bool {
			return slices.ContainsFunc(index.Columns, drops)
		})
		table.Constraints = slices.DeleteFunc(slices.Clone(table.Constraints), func(constraint sqlmodel.Constraint) bool {
			return constraint.Kind != sqlmodel.ConstraintNotNull && slices.ContainsFunc(constraint.Columns, drops)
		})
		if slices.ContainsFunc(table.PrimaryKey, drops) {
			table.PrimaryKey = nil
		}
		return
	}
	if policy != ast.ColumnIndexesTrim && policy != ast.ColumnIndexesPreserveUnique {
		return
	}
	kept := make([]sqlmodel.Index, 0, len(table.Indexes))
	for _, index := range table.Indexes {
		before := len(index.Columns)
		index.Columns = slices.DeleteFunc(slices.Clone(index.Columns), drops)
		if before == 0 || len(index.Columns) > 0 {
			kept = append(kept, index)
		}
	}
	table.Indexes = kept
}

// indexBlocksDrop reports whether an index prevents a column drop.
//
// A restricting dialect refuses any drop an index depends on. A dialect that keeps unique
// indexes refuses only a drop that would leave a unique index on fewer columns, which
// would change what it enforces.
//
// Takes policy (ast.ColumnIndexPolicy) which is the dialect's rule.
// Takes index (sqlmodel.Index) which is the index.
// Takes dropped (int) which counts the index's columns the drop removes.
//
// Returns bool which is true when the drop must be refused.
func indexBlocksDrop(policy ast.ColumnIndexPolicy, index sqlmodel.Index, dropped int) bool {
	if dropped == 0 {
		return false
	}
	if policy == ast.ColumnIndexesRestrict {
		return true
	}
	return index.IsUnique && dropped < len(index.Columns)
}

// refuseIndexHeldNewName checks index and relation name conflicts before renaming a table
// or view.
//
// A shared relation namespace also includes sequences and indexes backing keys.
//
// Takes schema (*sqlmodel.Schema) which holds the relation.
// Takes mutation (*ast.RenameRelation) which is the rename.
//
// Returns error when an index holds the new name.
func (b *catalogueBuilder) refuseIndexHeldNewName(schema *sqlmodel.Schema, mutation *ast.RenameRelation) error {
	name := mutation.NewName
	held := false
	switch mutation.IndexScope {
	case ast.IndexNamesInRelations:
		held = b.schemaIndexNamed(schema, name) || schema.Sequences[b.key(name)] != nil ||
			slices.ContainsFunc(slices.Collect(maps.Values(schema.Tables)), func(table *sqlmodel.Table) bool { return b.tableKeyNamed(table, name) })
	case ast.IndexNamesBesideRelations:
		held = b.schemaIndexNamed(schema, name)
	default:
	}
	if held {
		return duplicateObject(relationExistsFormat, qualifiedName(schema.Name, name))
	}
	return nil
}
