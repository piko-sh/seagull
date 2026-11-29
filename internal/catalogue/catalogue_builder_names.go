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

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/sqlmodel"
)

// nameConstraints names the constraints from the given position on that the migration
// left unnamed, as the engine names them, and keeps of a check's columns only the table's
// columns it reads.
//
// Takes table (*sqlmodel.Table) which holds the constraints.
// Takes from (int) which is the position of the first constraint the statement adds.
// Takes creating (bool) which is true when the statement creates the table.
func (b *catalogueBuilder) nameConstraints(table *sqlmodel.Table, from int, creating bool) {
	namer := b.rules.ConstraintNamer(table, creating)
	unnamed := make([]bool, len(table.Constraints))
	for index := from; index < len(table.Constraints); index++ {
		unnamed[index] = b.nameConstraint(namer, table, &table.Constraints[index])
	}
	if b.info.DDL.ForeignKeysNeedIndexes {
		b.addImplicitIndexes(table, from, unnamed)
	}
}

// nameConstraint names one constraint a statement adds when the migration left it
// unnamed, and keeps of a check's columns only the table's columns it reads.
//
// Takes namer (dialect.ConstraintNamer) which names the statement's constraints.
// Takes table (*sqlmodel.Table) which holds the constraint.
// Takes constraint (*sqlmodel.Constraint) which is the constraint.
//
// Returns bool which is true when the constraint was unnamed.
func (b *catalogueBuilder) nameConstraint(namer dialect.ConstraintNamer, table *sqlmodel.Table, constraint *sqlmodel.Constraint) bool {
	var references []string
	if constraint.Kind == sqlmodel.ConstraintCheck && b.info.DDL.ChecksRecordReadColumns {
		references = b.tableColumns(table, constraint.Columns)
		constraint.Columns = distinctNames(references)
	}
	if constraint.Kind == sqlmodel.ConstraintUnique && b.info.DDL.ForeignKeysNeedIndexes {
		b.dropImplicitIndexes(table, constraint.Columns)
	}
	if constraint.Name != "" {
		return false
	}
	constraint.Name = namer.Name(nameScope{builder: b}, table, constraint, references)
	return true
}

// withPrimaryKeyConstraint adds a constraint recording a primary key ahead of the
// constraints a statement declares, when none of them records it, so that the key gets
// the engine's name for it, on an engine that records a primary key as a constraint.
//
// Takes constraints ([]sqlmodel.Constraint) which are the declared constraints.
// Takes primaryKey ([]string) which is the key's columns.
// Takes previous (string) which names the key the table had before, kept where a
// replacing key takes the old key's name, or is empty.
//
// Returns []sqlmodel.Constraint which leads with the key's constraint when one is added.
func (b *catalogueBuilder) withPrimaryKeyConstraint(constraints []sqlmodel.Constraint, primaryKey []string, previous string) []sqlmodel.Constraint {
	if !b.info.DDL.PrimaryKeyConstraintRecorded || len(primaryKey) == 0 || slices.ContainsFunc(constraints, isPrimaryKeyConstraint) {
		return constraints
	}
	if !b.info.DDL.ReplacedPrimaryKeyKeepsName {
		previous = ""
	}
	key := sqlmodel.Constraint{Name: previous, ForeignTable: "", Columns: slices.Clone(primaryKey), ForeignColumns: nil,
		Origin: sqlmodel.MigrationOrigin{}, Kind: sqlmodel.ConstraintPrimaryKey}
	return append([]sqlmodel.Constraint{key}, constraints...)
}

// declaredKeys returns the constraints created with a table.
//
// A primary key constraint leads the result. Where repeated keys share an index, a unique
// constraint that repeats the primary key or an earlier unique key is omitted. The index
// keeps either name when the first key was unnamed.
//
// Takes primaryKey ([]string) which is the table's primary key.
// Takes declared ([]sqlmodel.Constraint) which are the declared constraints.
//
// Returns []sqlmodel.Constraint which is a copy holding the constraints the table gets.
func (b *catalogueBuilder) declaredKeys(primaryKey []string, declared []sqlmodel.Constraint) []sqlmodel.Constraint {
	constraints := b.withPrimaryKeyConstraint(slices.Clone(declared), primaryKey, "")
	if !b.info.DDL.RepeatedKeysShareIndex {
		return constraints
	}
	var keys []int
	if primary := slices.IndexFunc(constraints, isPrimaryKeyConstraint); primary >= 0 {
		keys = append(keys, primary)
	}
	merged := make([]bool, len(constraints))
	for index := range constraints {
		if constraints[index].Kind != sqlmodel.ConstraintUnique {
			continue
		}
		prior := slices.IndexFunc(keys, func(key int) bool {
			return slices.EqualFunc(constraints[key].Columns, constraints[index].Columns, b.sameName)
		})
		if prior < 0 {
			keys = append(keys, index)
			continue
		}
		if constraints[keys[prior]].Name == "" {
			constraints[keys[prior]].Name = constraints[index].Name
		}
		merged[index] = true
	}
	kept := constraints[:0]
	for index := range constraints {
		if !merged[index] {
			kept = append(kept, constraints[index])
		}
	}
	return kept
}

// forgetCopiedKeyNames clears the names of the primary and unique keys a CREATE TABLE
// copies from another table, on an engine that names the copied keys afresh.
//
// Takes constraints ([]sqlmodel.Constraint) which are the copied constraints.
func (b *catalogueBuilder) forgetCopiedKeyNames(constraints []sqlmodel.Constraint) {
	if !b.info.DDL.CopiedKeysRenamed {
		return
	}
	for index := range constraints {
		if kind := constraints[index].Kind; kind == sqlmodel.ConstraintPrimaryKey || kind == sqlmodel.ConstraintUnique {
			constraints[index].Name = ""
		}
	}
}

// copiedLikeConstraints selects the constraints that CREATE TABLE LIKE copies with the
// source indexes.
//
// Foreign keys are omitted. When check names must be unique across the database, copied
// checks are ordered by their old names and renamed for the new table.
//
// Takes constraints ([]sqlmodel.Constraint) which are the copied constraints.
//
// Returns []sqlmodel.Constraint which holds the constraints the new table takes.
func (b *catalogueBuilder) copiedLikeConstraints(constraints []sqlmodel.Constraint) []sqlmodel.Constraint {
	if !b.info.DDL.CopiedTablesKeepIndexes {
		return constraints
	}
	constraints = slices.DeleteFunc(constraints, func(constraint sqlmodel.Constraint) bool {
		return constraint.Kind == sqlmodel.ConstraintForeignKey
	})
	if !b.info.DDL.ConstraintNamesPerDatabase {
		return constraints
	}
	var positions []int
	var checks []sqlmodel.Constraint
	for index := range constraints {
		if constraints[index].Kind == sqlmodel.ConstraintCheck {
			positions = append(positions, index)
			checks = append(checks, constraints[index])
		}
	}
	slices.SortStableFunc(checks, func(left, right sqlmodel.Constraint) int {
		return strings.Compare(strings.ToLower(left.Name), strings.ToLower(right.Name))
	})
	for order, position := range positions {
		constraints[position] = checks[order]
		constraints[position].Name = ""
	}
	return constraints
}

// isPrimaryKeyConstraint reports whether a constraint records a primary key.
//
// Takes constraint (sqlmodel.Constraint) which is the constraint.
//
// Returns bool which is true for a primary key.
func isPrimaryKeyConstraint(constraint sqlmodel.Constraint) bool {
	return constraint.Kind == sqlmodel.ConstraintPrimaryKey
}

// primaryKeyName returns the name of the constraint recording a table's primary key.
//
// Takes table (*sqlmodel.Table) which is the table.
//
// Returns string which is empty when no constraint records it.
func primaryKeyName(table *sqlmodel.Table) string {
	for _, constraint := range table.Constraints {
		if constraint.Kind == sqlmodel.ConstraintPrimaryKey {
			return constraint.Name
		}
	}
	return ""
}

// nameIndex returns the name the engine gives an index the migration leaves unnamed.
//
// Takes table (*sqlmodel.Table) which the index is on.
// Takes index (*sqlmodel.Index) which is the index.
// Takes elements ([]string) which name the index's elements, or are nil to use its
// columns.
//
// Returns string which is the name, or empty when the engine gives none.
func (b *catalogueBuilder) nameIndex(table *sqlmodel.Table, index *sqlmodel.Index, elements []string) string {
	return b.rules.NameIndex(nameScope{builder: b}, table, index, elements)
}

// nameScope answers a dialect's SchemaRules from the catalogue being built.
type nameScope struct {
	// builder is the catalogue builder whose catalogue the names are chosen in.
	builder *catalogueBuilder
}

// SameName reports whether two names name one object, as the dialect compares names.
//
// Takes left (string) which is one name.
// Takes right (string) which is the other.
//
// Returns bool which is true when they name one object.
func (scope nameScope) SameName(left, right string) bool {
	return scope.builder.sameName(left, right)
}

// RelationNamed reports whether the schema holding a table has a relation of the name.
//
// Takes table (*sqlmodel.Table) which places the schema.
// Takes name (string) which is the candidate.
//
// Returns bool which is true when the name is taken.
func (scope nameScope) RelationNamed(table *sqlmodel.Table, name string) bool {
	return scope.builder.relationNamed(scope.builder.catalogue.Schemas[scope.builder.key(table.Schema)], name)
}

// ConstraintNamed reports whether any table of the schema holding a table has a
// constraint of the name.
//
// Takes table (*sqlmodel.Table) which places the schema.
// Takes name (string) which is the candidate.
//
// Returns bool which is true when the name is taken.
func (scope nameScope) ConstraintNamed(table *sqlmodel.Table, name string) bool {
	return scope.builder.constraintNamed(scope.builder.catalogue.Schemas[scope.builder.key(table.Schema)], name)
}

// relationNamed reports whether a schema holds a relation of the name, whether a table,
// view, sequence or index, counting the index behind each primary key and unique
// constraint.
//
// Takes schema (*sqlmodel.Schema) which is the schema, or nil.
// Takes name (string) which is the candidate.
//
// Returns bool which is true when the name is taken.
func (b *catalogueBuilder) relationNamed(schema *sqlmodel.Schema, name string) bool {
	if schema == nil {
		return false
	}
	key := b.key(name)
	if schema.Tables[key] != nil || schema.Views[key] != nil || schema.Sequences[key] != nil {
		return true
	}
	for _, table := range schema.Tables {
		if slices.ContainsFunc(table.Indexes, func(index sqlmodel.Index) bool { return b.sameName(index.Name, name) }) ||
			slices.ContainsFunc(table.Constraints, func(constraint sqlmodel.Constraint) bool {
				return (constraint.Kind == sqlmodel.ConstraintPrimaryKey || constraint.Kind == sqlmodel.ConstraintUnique) && b.sameName(constraint.Name, name)
			}) {
			return true
		}
	}
	return false
}

// constraintNamed reports whether any table of a schema has a constraint of the name.
//
// Takes schema (*sqlmodel.Schema) which is the schema, or nil.
// Takes name (string) which is the candidate.
//
// Returns bool which is true when the name is taken.
func (b *catalogueBuilder) constraintNamed(schema *sqlmodel.Schema, name string) bool {
	if schema == nil {
		return false
	}
	for _, table := range schema.Tables {
		if b.tableConstraintNamed(table, name) {
			return true
		}
	}
	return false
}

// tableConstraintNamed reports whether a table has a constraint of the name.
//
// Takes table (*sqlmodel.Table) which is the table.
// Takes name (string) which is the candidate.
//
// Returns bool which is true when the name is taken.
func (b *catalogueBuilder) tableConstraintNamed(table *sqlmodel.Table, name string) bool {
	return slices.ContainsFunc(table.Constraints, func(constraint sqlmodel.Constraint) bool { return b.sameName(constraint.Name, name) })
}

// tableIndexNamed reports whether a table has an index of the name.
//
// Takes table (*sqlmodel.Table) which is the table.
// Takes name (string) which is the candidate.
//
// Returns bool which is true when the name is taken.
func (b *catalogueBuilder) tableIndexNamed(table *sqlmodel.Table, name string) bool {
	return slices.ContainsFunc(table.Indexes, func(index sqlmodel.Index) bool { return b.sameName(index.Name, name) })
}

// addImplicitIndexes adds the indexes an engine whose foreign keys need indexes creates
// for them.
//
// A foreign key needs an index whose leading columns match its columns. The dialect names
// an implicit index. MySQL 9.7 and MariaDB 12.3 replace an implicit index for an earlier
// foreign key on the same columns with one for the new key.
//
// Takes table (*sqlmodel.Table) which holds the foreign keys.
// Takes from (int) which is the position of the first constraint the statement adds.
// Takes unnamed ([]bool) which marks the constraints the migration left unnamed.
func (b *catalogueBuilder) addImplicitIndexes(table *sqlmodel.Table, from int, unnamed []bool) {
	for index := from; index < len(table.Constraints); index++ {
		constraint := table.Constraints[index]
		if constraint.Kind != sqlmodel.ConstraintForeignKey || len(constraint.Columns) == 0 {
			continue
		}
		position := b.takeImplicitIndex(table, constraint.Columns)
		if position < 0 && b.servedByIndex(table, constraint.Columns) {
			continue
		}
		name := b.rules.ImplicitIndexName(nameScope{builder: b}, table, &constraint, unnamed[index])
		created := sqlmodel.Index{Name: name, Columns: slices.Clone(constraint.Columns), Origin: constraint.Origin,
			IsUnique: false, IsPrimary: false, IsFullText: false}
		if position < 0 {
			position = len(table.Indexes)
		}
		table.Indexes = slices.Insert(slices.Clone(table.Indexes), position, created)
		if b.implicitIndexes != nil {
			b.implicitIndexes[table] = append(b.implicitIndexes[table], name)
		}
	}
}

// takeImplicitIndex removes the index the engine created for an earlier foreign key that
// alone serves a new foreign key's columns, so the new key's index replaces it.
//
// Takes table (*sqlmodel.Table) which holds the index.
// Takes columns ([]string) which are the new foreign key's columns.
//
// Returns int which is the position the index held, or -1 when no such index alone serves
// the columns.
func (b *catalogueBuilder) takeImplicitIndex(table *sqlmodel.Table, columns []string) int {
	names := b.implicitIndexes[table]
	if len(names) == 0 || b.leadsWith(table.PrimaryKey, columns) ||
		slices.ContainsFunc(table.Constraints, func(constraint sqlmodel.Constraint) bool {
			return constraint.Kind == sqlmodel.ConstraintUnique && b.leadsWith(constraint.Columns, columns)
		}) {
		return -1
	}
	position := -1
	for candidate, index := range table.Indexes {
		if index.IsFullText || !b.leadsWith(index.Columns, columns) {
			continue
		}
		if !slices.ContainsFunc(names, func(name string) bool { return b.sameName(index.Name, name) }) {
			return -1
		}
		position = candidate
	}
	if position < 0 {
		return -1
	}
	taken := table.Indexes[position].Name
	b.implicitIndexes[table] = slices.DeleteFunc(slices.Clone(names), func(name string) bool { return b.sameName(name, taken) })
	table.Indexes = slices.Delete(slices.Clone(table.Indexes), position, position+1)
	return position
}

// servedByIndex reports whether an index or key of a table leads with the given columns.
//
// Takes table (*sqlmodel.Table) which is the table.
// Takes columns ([]string) which are the columns.
//
// Returns bool which is true when one does.
func (b *catalogueBuilder) servedByIndex(table *sqlmodel.Table, columns []string) bool {
	if b.leadsWith(table.PrimaryKey, columns) {
		return true
	}
	for _, index := range table.Indexes {
		if !index.IsFullText && b.leadsWith(index.Columns, columns) {
			return true
		}
	}
	return slices.ContainsFunc(table.Constraints, func(constraint sqlmodel.Constraint) bool {
		return constraint.Kind == sqlmodel.ConstraintUnique && b.leadsWith(constraint.Columns, columns)
	})
}

// leadsWith reports whether a key's leading columns are the given columns, in order.
//
// Takes key ([]string) which are the key's columns.
// Takes columns ([]string) which are the leading columns sought.
//
// Returns bool which is true when they lead the key.
func (b *catalogueBuilder) leadsWith(key, columns []string) bool {
	if len(columns) == 0 || len(key) < len(columns) {
		return false
	}
	for index, column := range columns {
		if !b.sameName(key[index], column) {
			return false
		}
	}
	return true
}

// dropImplicitIndexes drops the indexes the engine created for foreign keys that a new
// key on the given columns serves instead, as MySQL drops them.
//
// Takes table (*sqlmodel.Table) which gains the key.
// Takes columns ([]string) which are the new key's columns.
func (b *catalogueBuilder) dropImplicitIndexes(table *sqlmodel.Table, columns []string) {
	names := b.implicitIndexes[table]
	if len(names) == 0 {
		return
	}
	var kept []string
	for _, name := range names {
		position := slices.IndexFunc(table.Indexes, func(index sqlmodel.Index) bool { return b.sameName(index.Name, name) })
		switch {
		case position < 0:
		case b.leadsWith(columns, table.Indexes[position].Columns):
			table.Indexes = slices.Delete(slices.Clone(table.Indexes), position, position+1)
		default:
			kept = append(kept, name)
		}
	}
	b.implicitIndexes[table] = kept
}

// tableColumns keeps the names that are columns of a table, in order and with repeats.
//
// Takes table (*sqlmodel.Table) which is the table.
// Takes names ([]string) which are the candidates.
//
// Returns []string which holds the table's columns among them.
func (b *catalogueBuilder) tableColumns(table *sqlmodel.Table, names []string) []string {
	var columns []string
	for _, name := range names {
		if column := b.namedColumn(table.Columns, name); column != nil {
			columns = append(columns, column.Name)
		}
	}
	return columns
}

// distinctNames returns names without repeats, in the order each first appears.
//
// Takes names ([]string) which are the names.
//
// Returns []string which holds each once.
func distinctNames(names []string) []string {
	var distinct []string
	for _, name := range names {
		if !slices.Contains(distinct, name) {
			distinct = append(distinct, name)
		}
	}
	return distinct
}

// otherObjectNamed returns the kind of an object of another kind that holds a name the
// engine refuses an object of the created kind, as a PostgreSQL table's row type holds
// its name against a type.
//
// Takes schema (*sqlmodel.Schema) which is the schema the object goes to.
// Takes name (string) which is the object's name.
// Takes created (dialect.ObjectKind) which is the kind of the object created.
//
// Returns dialect.ObjectKind which is the kind of the object holding the name.
// Returns bool which is false when no such object holds it.
func (b *catalogueBuilder) otherObjectNamed(schema *sqlmodel.Schema, name string, created dialect.ObjectKind) (dialect.ObjectKind, bool) {
	port := b.bound.ObjectNames
	if port == nil || schema == nil {
		return created, false
	}
	key := b.key(name)
	held := map[dialect.ObjectKind]bool{
		dialect.ObjectTable:    schema.Tables[key] != nil,
		dialect.ObjectView:     schema.Views[key] != nil,
		dialect.ObjectSequence: schema.Sequences[key] != nil,
		dialect.ObjectType:     typeTaken(schema, key),
	}
	for _, kind := range []dialect.ObjectKind{dialect.ObjectTable, dialect.ObjectView, dialect.ObjectSequence, dialect.ObjectType} {
		if held[kind] && kind != created && port.RefusesTakenName(created, kind) {
			return kind, true
		}
	}
	return created, false
}

// refuseOtherObjectName applies otherObjectNamed to a statement that creates an object.
// IF NOT EXISTS makes the statement change nothing instead.
//
// Takes schema (*sqlmodel.Schema) which is the schema the object goes to.
// Takes name (string) which is the object's name.
// Takes created (dialect.ObjectKind) which is the kind of the object created.
// Takes ifNotExists (bool) which is true when the statement said IF NOT EXISTS.
//
// Returns bool which is true when another object holds the name.
// Returns error when the statement is refused.
func (b *catalogueBuilder) refuseOtherObjectName(schema *sqlmodel.Schema, name string, created dialect.ObjectKind, ifNotExists bool) (bool, error) {
	held, taken := b.otherObjectNamed(schema, name, created)
	switch {
	case !taken:
		return false, nil
	case ifNotExists:
		return true, nil
	case held == dialect.ObjectType:
		return true, duplicateObject("type %s already exists", qualifiedName(schema.Name, name))
	default:
		return true, duplicateObject(relationExistsFormat, qualifiedName(schema.Name, name))
	}
}
