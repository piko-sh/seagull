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
	"slices"
	"strings"

	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/sqlmodel"
)

// renameKeyColumns renames a column in its table's indexes, primary key and constraints,
// and in the foreign keys that reference it.
//
// Takes table (*sqlmodel.Table) which owns the renamed column.
// Takes previous (string) which is the column's old name.
// Takes next (string) which is its new name.
func (b *catalogueBuilder) renameKeyColumns(table *sqlmodel.Table, previous, next string) {
	if previous == next {
		return
	}
	for index := range table.Indexes {
		table.Indexes[index].Columns = b.renamedNames(table.Indexes[index].Columns, previous, next)
	}
	table.PrimaryKey = b.renamedNames(table.PrimaryKey, previous, next)
	for index := range table.Constraints {
		table.Constraints[index].Columns = b.renamedNames(table.Constraints[index].Columns, previous, next)
	}
	b.eachForeignKey(func(holder *sqlmodel.Table, constraint *sqlmodel.Constraint) {
		if b.referencesTable(holder, constraint, table.Schema, table.Name) {
			constraint.ForeignColumns = b.renamedNames(constraint.ForeignColumns, previous, next)
		}
	})
}

// renamedNames returns a copy of names with one name replaced, leaving the shared slice
// untouched.
//
// Takes names ([]string) which are column names.
// Takes previous (string) which is the name to replace.
// Takes next (string) which replaces it.
//
// Returns []string which is names itself when nothing matched.
func (b *catalogueBuilder) renamedNames(names []string, previous, next string) []string {
	if !slices.ContainsFunc(names, func(name string) bool { return b.sameName(name, previous) }) {
		return names
	}
	renamed := slices.Clone(names)
	for index, name := range renamed {
		if b.sameName(name, previous) {
			renamed[index] = next
		}
	}
	return renamed
}

// retargetForeignKeys points the foreign keys that reference a renamed or moved table at
// its new name, as the database follows the table.
//
// Takes fromSchema (string) which is the table's old schema.
// Takes fromName (string) which is its old name.
// Takes toSchema (string) which is its new schema.
// Takes toName (string) which is its new name.
func (b *catalogueBuilder) retargetForeignKeys(fromSchema, fromName, toSchema, toName string) {
	b.eachForeignKey(func(holder *sqlmodel.Table, constraint *sqlmodel.Constraint) {
		if !b.referencesTable(holder, constraint, fromSchema, fromName) {
			return
		}
		schemaName, _, qualified := strings.Cut(constraint.ForeignTable, ".")
		switch {
		case !b.sameName(fromSchema, toSchema):
			constraint.ForeignTable = toSchema + "." + toName
		case qualified:
			constraint.ForeignTable = schemaName + "." + toName
		default:
			constraint.ForeignTable = toName
		}
	})
}

// eachForeignKey calls visit with every foreign key of every table.
//
// Takes visit (func(*sqlmodel.Table, *sqlmodel.Constraint)) which receives the table
// holding the key and the key itself, which it may change.
func (b *catalogueBuilder) eachForeignKey(visit func(*sqlmodel.Table, *sqlmodel.Constraint)) {
	for _, schema := range b.catalogue.Schemas {
		for _, holder := range schema.Tables {
			for index := range holder.Constraints {
				if holder.Constraints[index].Kind == sqlmodel.ConstraintForeignKey {
					visit(holder, &holder.Constraints[index])
				}
			}
		}
	}
}

// referencesTable reports whether a foreign key references a table. An unqualified
// reference names a table in its own table's schema or the default schema.
//
// Takes holder (*sqlmodel.Table) which holds the foreign key.
// Takes constraint (*sqlmodel.Constraint) which is the foreign key.
// Takes schemaName (string) which is the referenced table's schema.
// Takes name (string) which is the referenced table's name.
//
// Returns bool which is true when the key references the table.
func (b *catalogueBuilder) referencesTable(holder *sqlmodel.Table, constraint *sqlmodel.Constraint, schemaName, name string) bool {
	referencedSchema, referencedName, qualified := strings.Cut(constraint.ForeignTable, ".")
	if !qualified {
		if !b.sameName(constraint.ForeignTable, name) {
			return false
		}
		return b.sameName(holder.Schema, schemaName) || b.sameName(b.catalogue.DefaultSchema, schemaName)
	}
	return b.sameName(referencedName, name) && b.sameName(referencedSchema, schemaName)
}

// refuseReferencedColumnDrop rejects a column drop when a surviving foreign key requires
// CASCADE.
//
// Takes table (*sqlmodel.Table) which holds the dropped column.
// Takes drop (*ast.DropColumn) which is the DROP COLUMN.
//
// Returns error when a foreign key references the column and CASCADE was not written.
func (b *catalogueBuilder) refuseReferencedColumnDrop(table *sqlmodel.Table, drop *ast.DropColumn) error {
	if !b.info.DDL.ReferencedColumnDropNeedsCascade || drop.Cascade {
		return nil
	}
	var refusal error
	b.eachForeignKey(func(holder *sqlmodel.Table, constraint *sqlmodel.Constraint) {
		if refusal == nil && b.referencesDroppedColumn(holder, constraint, table, drop) {
			refusal = refused(errReferencedColumn, "cannot drop column %s of table %s because foreign key %s of table %s "+
				"references it", drop.Name, table.Name, constraint.Name, holder.Name)
		}
	})
	return refusal
}

// dropReferencingKeys drops the foreign keys that reference a column a DROP COLUMN ...
// CASCADE drops, as the PostgreSQL family does.
//
// Takes table (*sqlmodel.Table) which held the dropped column.
// Takes drop (*ast.DropColumn) which is the DROP COLUMN.
func (b *catalogueBuilder) dropReferencingKeys(table *sqlmodel.Table, drop *ast.DropColumn) {
	if !b.info.DDL.ReferencedColumnDropNeedsCascade || !drop.Cascade {
		return
	}
	for _, schema := range b.catalogue.Schemas {
		for _, holder := range schema.Tables {
			holder.Constraints = slices.DeleteFunc(slices.Clone(holder.Constraints), func(constraint sqlmodel.Constraint) bool {
				return constraint.Kind == sqlmodel.ConstraintForeignKey && b.referencesDroppedColumn(holder, &constraint, table, drop)
			})
		}
	}
}

// referencesDroppedColumn checks whether a surviving foreign key refers to a dropped
// column.
//
// An omitted target column list refers to the primary key. A key dropped with its own
// column no longer references the target.
//
// Takes holder (*sqlmodel.Table) which holds the foreign key.
// Takes constraint (*sqlmodel.Constraint) which is the foreign key.
// Takes table (*sqlmodel.Table) which holds the dropped column.
// Takes drop (*ast.DropColumn) which is the DROP COLUMN.
//
// Returns bool which is true when the key references a dropped column.
func (b *catalogueBuilder) referencesDroppedColumn(
	holder *sqlmodel.Table, constraint *sqlmodel.Constraint, table *sqlmodel.Table, drop *ast.DropColumn,
) bool {
	if !b.referencesTable(holder, constraint, table.Schema, table.Name) {
		return false
	}
	dropped := func(column string) bool { return b.columnDroppedBy(column, drop) }
	if holder == table && slices.ContainsFunc(constraint.Columns, dropped) {
		return false
	}
	referenced := constraint.ForeignColumns
	if len(referenced) == 0 {
		referenced = table.PrimaryKey
	}
	return slices.ContainsFunc(referenced, dropped)
}

// dropUniqueConstraint removes a unique constraint by name, as dropping the index behind
// it does on engines whose unique constraints are indexes.
//
// Takes table (*sqlmodel.Table) which holds the constraint.
// Takes name (string) which names the index.
//
// Returns bool which is true when a constraint was removed.
func (b *catalogueBuilder) dropUniqueConstraint(table *sqlmodel.Table, name string) bool {
	before := len(table.Constraints)
	table.Constraints = slices.DeleteFunc(slices.Clone(table.Constraints), func(constraint sqlmodel.Constraint) bool {
		return constraint.Kind == sqlmodel.ConstraintUnique && constraint.Name != "" && b.sameName(constraint.Name, name)
	})
	return len(table.Constraints) != before
}

// dropPrimaryKey removes a table's primary key and the named constraint recording it.
//
// Takes table (*sqlmodel.Table) which loses its key.
func dropPrimaryKey(table *sqlmodel.Table) {
	table.PrimaryKey = nil
	table.Constraints = slices.DeleteFunc(slices.Clone(table.Constraints), func(constraint sqlmodel.Constraint) bool {
		return constraint.Kind == sqlmodel.ConstraintPrimaryKey
	})
}

// refuseDuplicateConstraintNames refuses a constraint a statement adds under a name that
// another constraint of the table, or another the statement adds, already holds, where
// the engine keeps one namespace for the two.
//
// Takes existing ([]sqlmodel.Constraint) which are the constraints the table had before,
// or nil for a table the statement creates.
// Takes tableName (string) which is the table's name.
// Takes added ([]sqlmodel.Constraint) which are the constraints the statement adds.
//
// Returns error when two constraints share a name the engine keeps apart.
func (b *catalogueBuilder) refuseDuplicateConstraintNames(existing []sqlmodel.Constraint, tableName string, added []sqlmodel.Constraint) error {
	held := slices.Clone(existing)
	for index := range added {
		constraint := &added[index]
		clashes := func(other sqlmodel.Constraint) bool {
			return other.Name != "" && b.sameName(other.Name, constraint.Name) && b.rules.NamesClash(constraint, &other)
		}
		if constraint.Name != "" && slices.ContainsFunc(held, clashes) {
			return duplicateObject(constraintExistsFormat, constraint.Name, tableName)
		}
		held = append(held, *constraint)
	}
	return nil
}

// refuseTakenConstraintName checks a proposed constraint name against the table's
// constraints, keys and named column clauses.
//
// IF NOT EXISTS skips a conflicting constraint, including a named constraint with no
// catalogue representation.
//
// Takes table (*sqlmodel.Table) which is the table.
// Takes mutation (*ast.AddConstraint) which holds the constraints to add.
//
// Returns bool which is true when a name is taken.
// Returns error when a name is taken and the statement did not say IF NOT EXISTS.
func (b *catalogueBuilder) refuseTakenConstraintName(table *sqlmodel.Table, mutation *ast.AddConstraint) (bool, error) {
	names := b.declaredNames[table]
	added := make([]string, 0, len(mutation.Constraints)+1)
	for _, constraint := range mutation.Constraints {
		added = append(added, constraint.Name)
	}
	if len(mutation.Constraints) == 0 {
		added = append(added, mutation.ConstraintName)
	}
	for _, name := range added {
		named := func(candidate string) bool { return name != "" && b.sameName(candidate, name) }
		taken := slices.ContainsFunc(table.Constraints, func(other sqlmodel.Constraint) bool { return named(other.Name) }) ||
			name != "" && b.unmodelledConstraintNamed(table, name) ||
			names != nil && (slices.ContainsFunc(names.keys, named) ||
				slices.ContainsFunc(names.attributes, func(attribute ast.ColumnClauseName) bool { return named(attribute.Name) }))
		if !taken {
			continue
		}
		if mutation.IfNotExists {
			return true, nil
		}
		return true, duplicateObject(constraintExistsFormat, name, table.Name)
	}
	return false, nil
}

// refuseIndexKeyNames rejects added keys whose backing indexes would have conflicting
// names.
//
// The engine's primary key name is reserved. A foreign key that requires its own index
// must have a distinct name.
//
// Takes table (*sqlmodel.Table) which is the table, holding the keys and indexes it had
// before the statement.
// Takes primaryKey ([]string) which is the primary key the statement gives the table, or
// nil.
// Takes added ([]sqlmodel.Constraint) which are the constraints the statement adds.
//
// Returns error when the engine refuses a name.
func (b *catalogueBuilder) refuseIndexKeyNames(table *sqlmodel.Table, primaryKey []string, added []sqlmodel.Constraint) error {
	if !b.info.DDL.KeyNamesAreIndexNames {
		return nil
	}
	addedKey := func(test func(sqlmodel.Constraint) bool) bool {
		return slices.ContainsFunc(added, func(other sqlmodel.Constraint) bool {
			return other.Kind == sqlmodel.ConstraintUnique && test(other)
		})
	}
	for _, constraint := range added {
		served := b.servedByIndex(table, constraint.Columns) || b.leadsWith(primaryKey, constraint.Columns) ||
			addedKey(func(other sqlmodel.Constraint) bool { return b.leadsWith(other.Columns, constraint.Columns) })
		needsIndex := constraint.Kind == sqlmodel.ConstraintUnique || constraint.Kind == sqlmodel.ConstraintForeignKey && !served
		if !needsIndex || constraint.Name == "" {
			continue
		}
		taken := b.keyNameTaken(table, constraint.Name) ||
			addedKey(func(other sqlmodel.Constraint) bool { return strings.EqualFold(other.Name, constraint.Name) })
		if b.isPrimaryKeyName(constraint.Name) || constraint.Kind == sqlmodel.ConstraintForeignKey && taken {
			return b.keyNameError(table.Name, constraint.Name)
		}
	}
	return nil
}

// refuseDatabaseConstraintNames checks new checks and foreign keys against other tables
// when the engine reserves their names across the database.
//
// Takes schema (*sqlmodel.Schema) which is the database.
// Takes table (*sqlmodel.Table) which is the table the statement changes, or nil for one
// it creates.
// Takes added ([]sqlmodel.Constraint) which are the constraints the statement adds.
//
// Returns error when another table holds a name.
func (b *catalogueBuilder) refuseDatabaseConstraintNames(schema *sqlmodel.Schema, table *sqlmodel.Table, added []sqlmodel.Constraint) error {
	if !b.info.DDL.ConstraintNamesPerDatabase || schema == nil {
		return nil
	}
	for _, constraint := range added {
		if constraint.Name == "" || constraint.Kind != sqlmodel.ConstraintCheck && constraint.Kind != sqlmodel.ConstraintForeignKey {
			continue
		}
		other := otherTableHolding(schema, table, &constraint)
		switch {
		case other == nil:
		case constraint.Kind == sqlmodel.ConstraintCheck:
			return duplicateObject("check constraint %s already exists in table %s", constraint.Name, other.Name)
		default:
			return duplicateObject("foreign key %s already exists in table %s", constraint.Name, other.Name)
		}
	}
	return nil
}

// otherTableHolding finds a table of a schema, other than the one given, holding a
// constraint of the same kind and name as a constraint, comparing names regardless of
// letter case as MySQL does.
//
// Takes schema (*sqlmodel.Schema) which is the schema.
// Takes table (*sqlmodel.Table) which is the table to leave out, or nil.
// Takes constraint (*sqlmodel.Constraint) which is the constraint.
//
// Returns *sqlmodel.Table which is the table holding one, or nil when none does.
func otherTableHolding(schema *sqlmodel.Schema, table *sqlmodel.Table, constraint *sqlmodel.Constraint) *sqlmodel.Table {
	for _, other := range schema.Tables {
		if other != table && slices.ContainsFunc(other.Constraints, func(held sqlmodel.Constraint) bool {
			return held.Kind == constraint.Kind && strings.EqualFold(held.Name, constraint.Name)
		}) {
			return other
		}
	}
	return nil
}

// refuseGeneratedConstraintNames rejects generated check or foreign key names already
// reserved by the engine.
//
// MySQL rejects the collision instead of trying another number.
//
// Takes schema (*sqlmodel.Schema) which is the database.
// Takes table (*sqlmodel.Table) which is the table, holding what it had before.
// Takes constraints ([]sqlmodel.Constraint) which are the table's constraints after the
// statement.
// Takes from (int) which is the position of the first constraint the statement adds.
// Takes creating (bool) which is true when the statement creates the table.
//
// Returns error when a generated name is taken.
func (b *catalogueBuilder) refuseGeneratedConstraintNames(schema *sqlmodel.Schema, table *sqlmodel.Table, constraints []sqlmodel.Constraint, from int, creating bool) error {
	if !b.info.DDL.ConstraintNamesPerDatabase {
		return nil
	}
	namer := b.rules.ConstraintNamer(table, creating)
	named := slices.Clone(constraints)
	var generated []sqlmodel.Constraint
	for index := from; index < len(named); index++ {
		constraint := &named[index]
		if constraint.Name != "" || constraint.Kind == sqlmodel.ConstraintPrimaryKey {
			continue
		}
		constraint.Name = namer.Name(nameScope{builder: b}, table, constraint, nil)
		if constraint.Kind == sqlmodel.ConstraintCheck || constraint.Kind == sqlmodel.ConstraintForeignKey {
			generated = append(generated, *constraint)
		}
	}
	if len(generated) == 0 {
		return nil
	}
	if err := b.refuseDuplicateConstraintNames(nil, table.Name, named); err != nil {
		return err
	}
	return b.refuseDatabaseConstraintNames(schema, table, generated)
}

// refuseRenamedGeneratedNames refuses a table rename that renames a generated check or
// foreign key name to one another table of the database holds, where the engine keeps
// those names per database.
//
// Takes schema (*sqlmodel.Schema) which is the database.
// Takes table (*sqlmodel.Table) which is the table, under its old name.
// Takes newName (string) which is its new name.
//
// Returns error when a renamed name is taken.
func (b *catalogueBuilder) refuseRenamedGeneratedNames(schema *sqlmodel.Schema, table *sqlmodel.Table, newName string) error {
	if !b.info.DDL.ConstraintNamesPerDatabase {
		return nil
	}
	trial := *table
	trial.Constraints = slices.Clone(table.Constraints)
	b.rules.RenameGeneratedNames(&trial, newName)
	var renamed []sqlmodel.Constraint
	for index := range trial.Constraints {
		if trial.Constraints[index].Name != table.Constraints[index].Name {
			renamed = append(renamed, trial.Constraints[index])
		}
	}
	return b.refuseDatabaseConstraintNames(schema, table, renamed)
}

// applyAlterTableRenameConstraint renames a table's constraint, and with a key the index
// behind it. A name the catalogue holds no model of is renamed among the unmodelled
// names, and a missing name changes nothing, as DROP CONSTRAINT of one does.
//
// Takes rename (*ast.RenameConstraint) which names the table, the constraint and its new
// name.
//
// Returns error when the table is missing or the new name is taken.
func (b *catalogueBuilder) applyAlterTableRenameConstraint(rename *ast.RenameConstraint) error {
	table, err := b.findTable(rename.Table.Schema, rename.Table.Name)
	if err != nil {
		return err
	}
	position := slices.IndexFunc(table.Constraints, func(constraint sqlmodel.Constraint) bool {
		return constraint.Name != "" && b.sameName(constraint.Name, rename.From)
	})
	if position < 0 {
		b.renameUnmodelledConstraint(table, rename.From, rename.To)
		b.renameUniqueIndexConstraint(table, rename.From, rename.To)
		return nil
	}
	if b.sameName(rename.From, rename.To) {
		return duplicateObject(constraintExistsFormat, rename.To, table.Name)
	}
	renamed := table.Constraints[position]
	renamed.Name = rename.To
	others := slices.Delete(slices.Clone(table.Constraints), position, position+1)
	if err := b.refuseDuplicateConstraintNames(others, table.Name, []sqlmodel.Constraint{renamed}); err != nil {
		return err
	}
	if b.unmodelledConstraintNamed(table, rename.To) {
		return duplicateObject(constraintExistsFormat, rename.To, table.Name)
	}
	if err := b.refuseKeyIndexNames(table, []sqlmodel.Constraint{renamed}, rename.IndexScope); err != nil {
		return err
	}
	table.Constraints = slices.Clone(table.Constraints)
	table.Constraints[position] = renamed
	return nil
}

// renameUnmodelledConstraint renames a constraint the catalogue holds no model of.
//
// Takes table (*sqlmodel.Table) which is the table.
// Takes previous (string) which is the old name.
// Takes next (string) which is the new name.
func (b *catalogueBuilder) renameUnmodelledConstraint(table *sqlmodel.Table, previous, next string) {
	if b.dropUnmodelledConstraint(table, previous) {
		parts := b.partsOf(table)
		parts.constraints = append(slices.Clip(parts.constraints), next)
	}
}

// renameUniqueIndexConstraint renames the unique index RENAME CONSTRAINT names, on an
// engine that lists every unique index as a unique constraint, as CockroachDB does.
//
// Takes table (*sqlmodel.Table) which holds the index.
// Takes previous (string) which is the old name.
// Takes next (string) which is the new name.
func (b *catalogueBuilder) renameUniqueIndexConstraint(table *sqlmodel.Table, previous, next string) {
	if !b.info.DDL.UniqueIndexesAreConstraints {
		return
	}
	position := slices.IndexFunc(table.Indexes, func(index sqlmodel.Index) bool {
		return index.IsUnique && !index.IsPrimary && b.sameName(index.Name, previous)
	})
	if position < 0 {
		return
	}
	table.Indexes = slices.Clone(table.Indexes)
	table.Indexes[position].Name = next
}

// refuseMissingForeignKeyTargets refuses foreign keys to a table, or a column of it, that
// does not exist, where the dialect says the engine does. A key may reference the table
// that declares it.
//
// Takes table (*sqlmodel.Table) which declares the keys, holding its columns.
// Takes constraints ([]sqlmodel.Constraint) which are the constraints added.
//
// Returns error when a key's table or column is missing.
func (b *catalogueBuilder) refuseMissingForeignKeyTargets(table *sqlmodel.Table, constraints []sqlmodel.Constraint) error {
	if !b.info.DDL.MissingForeignKeyTargetsRefused {
		return nil
	}
	for _, constraint := range constraints {
		if constraint.Kind != sqlmodel.ConstraintForeignKey || constraint.ForeignTable == "" {
			continue
		}
		if err := b.refuseMissingForeignKeyTarget(table, constraint); err != nil {
			return err
		}
	}
	return nil
}

// refuseMissingForeignKeyTarget refuses one foreign key whose table, or a column of it,
// does not exist. A key may reference the table that declares it.
//
// Takes table (*sqlmodel.Table) which declares the key, holding its columns.
// Takes constraint (sqlmodel.Constraint) which is the foreign key.
//
// Returns error when the key's table or column is missing.
func (b *catalogueBuilder) refuseMissingForeignKeyTarget(table *sqlmodel.Table, constraint sqlmodel.Constraint) error {
	schemaName, tableName, qualified := strings.Cut(constraint.ForeignTable, ".")
	if !qualified {
		schemaName, tableName = "", constraint.ForeignTable
	}
	target := b.catalogue.LookupTable(schemaName, tableName)
	if target == nil && b.sameName(tableName, table.Name) && (schemaName == "" || b.sameName(schemaName, table.Schema)) {
		target = table
	}
	if target == nil {
		return unknownObject("relation %s referenced by a foreign key does not exist", constraint.ForeignTable)
	}
	for _, column := range constraint.ForeignColumns {
		if !slices.ContainsFunc(target.Columns, func(held sqlmodel.Column) bool { return b.sameName(held.Name, column) }) {
			return unknownObject("column %s referenced by a foreign key does not exist in table %s", column, target.Name)
		}
	}
	return nil
}
