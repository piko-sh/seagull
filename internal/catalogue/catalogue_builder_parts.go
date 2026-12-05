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
	"maps"
	"slices"

	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/sqlmodel"
)

const (
	// partIndex labels a data-skipping index.
	partIndex = "index"

	// partProjection labels a projection.
	partProjection = "projection"
)

// tableParts tracks a table's data-skipping indexes, projections and named constraints
// that have no other catalogue representation.
type tableParts struct {
	// reads holds the names each index and projection may read as columns.
	reads map[partKey][]string

	// skippingIndexes holds the names of the data-skipping indexes.
	skippingIndexes []string

	// projections holds the names of the projections.
	projections []string

	// constraints holds the names of the constraints the catalogue holds no model of.
	constraints []string
}

// partKey names one index or projection of a table.
type partKey struct {
	// label says what the part is, index or projection.
	label string

	// name is the part's name.
	name string
}

// partsOf returns the parts of a table the catalogue keeps the names of, making an empty
// record for a table that has none yet.
//
// Takes table (*sqlmodel.Table) which is the table.
//
// Returns *tableParts which is the table's record.
func (b *catalogueBuilder) partsOf(table *sqlmodel.Table) *tableParts {
	if b.tableParts == nil {
		b.tableParts = make(map[*sqlmodel.Table]*tableParts)
	}
	parts := b.tableParts[table]
	if parts == nil {
		parts = &tableParts{reads: make(map[partKey][]string), skippingIndexes: nil, projections: nil, constraints: nil}
		b.tableParts[table] = parts
	}
	return parts
}

// copyParts gives a created table the parts of the tables it copies with their keys, as
// ClickHouse CREATE TABLE ... AS source copies its indexes, projections and constraints,
// and the comment copyComment gives it.
//
// Takes table (*sqlmodel.Table) which is the created table.
// Takes mutation (*tableCreation) which holds the copied tables.
func (b *catalogueBuilder) copyParts(table *sqlmodel.Table, mutation *tableCreation) {
	for _, copied := range mutation.CopiedTables {
		source, err := b.findTable(copied.Table.Schema, copied.Table.Name)
		if err != nil || !copied.Keys || b.tableParts[source] == nil {
			continue
		}
		held, parts := b.tableParts[source], b.partsOf(table)
		parts.skippingIndexes = append(slices.Clip(parts.skippingIndexes), held.skippingIndexes...)
		parts.projections = append(slices.Clip(parts.projections), held.projections...)
		parts.constraints = append(slices.Clip(parts.constraints), held.constraints...)
		for key, reads := range held.reads {
			parts.reads[key] = slices.Clone(reads)
		}
	}
	b.copyComment(table, mutation)
}

// refusePartReaders refuses dropping a column a data-skipping index or projection reads,
// and renaming one a projection reads, as ClickHouse does. An index follows a renamed
// column.
//
// Takes table (*sqlmodel.Table) which is the table.
// Takes affected (func(string) bool) which reports whether a column is dropped or
// renamed.
// Takes renamed (string) which is the column's new name, or empty for a drop.
//
// Returns error when a part reads an affected column the change cannot carry it through.
func (b *catalogueBuilder) refusePartReaders(table *sqlmodel.Table, affected func(string) bool, renamed string) error {
	parts := b.tableParts[table]
	if parts == nil {
		return nil
	}
	first, firstColumn := parts.firstBlockingReader(affected, renamed != "")
	if first.label != "" {
		change := "drop"
		if renamed != "" {
			change = "rename"
		}
		return refused(errColumnRead, "cannot %s column %s of table %s because %s %s reads it", change,
			firstColumn, table.Name, first.label, first.name)
	}
	if renamed == "" {
		return nil
	}
	for key, reads := range parts.reads {
		parts.reads[key] = slices.Clone(reads)
		for index := range parts.reads[key] {
			if affected(parts.reads[key][index]) {
				parts.reads[key][index] = renamed
			}
		}
	}
	return nil
}

// firstBlockingReader selects the first index or projection that prevents the change,
// ordered by kind and name. Indexes follow a column rename.
//
// Takes affected (func(string) bool) which identifies the columns being changed.
// Takes renaming (bool) which reports whether the columns are being renamed.
//
// Returns partKey which is empty when no reader blocks the change.
// Returns string which names the first affected column the selected part reads.
func (parts *tableParts) firstBlockingReader(affected func(string) bool, renaming bool) (partKey, string) {
	var first partKey
	var firstColumn string
	for key, reads := range parts.reads {
		if renaming && key.label != partProjection {
			continue
		}
		column := slices.IndexFunc(reads, affected)
		if column < 0 {
			continue
		}
		if first.label == "" || cmp.Or(cmp.Compare(key.label, first.label), cmp.Compare(key.name, first.name)) < 0 {
			first, firstColumn = key, reads[column]
		}
	}
	return first, firstColumn
}

// copyComment gives a created table that states no comment the comment of the first table
// it copies, where the mutation says it copies the comment.
//
// Takes table (*sqlmodel.Table) which is the created table.
// Takes mutation (*tableCreation) which holds the copied tables.
func (b *catalogueBuilder) copyComment(table *sqlmodel.Table, mutation *tableCreation) {
	if table.Comment != "" || !b.info.DDL.CopiedTablesKeepComment || len(mutation.CopiedTables) == 0 {
		return
	}
	copied := mutation.CopiedTables[0].Table
	if source, err := b.findTable(copied.Schema, copied.Name); err == nil {
		table.Comment = source.Comment
	}
}

// addTablePart records the name of a part a table gains. A mutation that names no part
// changes nothing.
//
// Takes part (*ast.AddedTablePart) which names the table and, as NewName, the part.
// Takes label (string) which says what the part is, for a message.
// Takes names (func(*tableParts) *[]string) which picks the names of the part's kind.
//
// Returns error when the table is missing, or a part of the kind holds the name and the
// statement did not say IF NOT EXISTS.
func (b *catalogueBuilder) addTablePart(part *ast.AddedTablePart, label string, names func(*tableParts) *[]string) error {
	table, err := b.findTable(part.Table.Schema, part.Table.Name)
	if err != nil {
		return err
	}
	if part.Name == "" {
		return nil
	}
	held := names(b.partsOf(table))
	if slices.ContainsFunc(*held, func(name string) bool { return b.sameName(name, part.Name) }) {
		if part.IfNotExists {
			return nil
		}
		return duplicateObject("%s %s already exists in table %s", label, part.Name, table.Name)
	}
	*held = append(slices.Clip(*held), part.Name)
	if len(part.Reads) > 0 {
		b.partsOf(table).reads[partKey{label: label, name: part.Name}] = slices.Clone(part.Reads)
	}
	return nil
}

// dropTablePart forgets the name of a part a table loses. A mutation that names no part
// changes nothing.
//
// Takes part (*ast.DroppedTablePart) which names the table and, as NewName, the part.
// Takes label (string) which says what the part is, for a message.
// Takes names (func(*tableParts) *[]string) which picks the names of the part's kind.
//
// Returns error when the table is missing, or no part of the kind holds the name and the
// statement did not say IF EXISTS.
func (b *catalogueBuilder) dropTablePart(part *ast.DroppedTablePart, label string, names func(*tableParts) *[]string) error {
	table, err := b.findTable(part.Table.Schema, part.Table.Name)
	if err != nil {
		return err
	}
	if part.Name == "" {
		return nil
	}
	held := names(b.partsOf(table))
	position := slices.IndexFunc(*held, func(name string) bool { return b.sameName(name, part.Name) })
	if position < 0 {
		if part.IfPartExists {
			return nil
		}
		return unknownObject("%s %s not found in table %s", label, part.Name, table.Name)
	}
	b.partsOf(table).reads = maps.Clone(b.partsOf(table).reads)
	delete(b.partsOf(table).reads, partKey{label: label, name: (*held)[position]})
	*held = slices.Delete(slices.Clone(*held), position, position+1)
	return nil
}

// unmodelledConstraintNamed reports whether a table has a constraint of a name the
// catalogue holds no model of, such as an ASSUME constraint.
//
// Takes table (*sqlmodel.Table) which is the table.
// Takes name (string) which is the name.
//
// Returns bool which is true when such a constraint has the name.
func (b *catalogueBuilder) unmodelledConstraintNamed(table *sqlmodel.Table, name string) bool {
	parts := b.tableParts[table]
	return parts != nil && slices.ContainsFunc(parts.constraints, func(held string) bool { return b.sameName(held, name) })
}

// addUnmodelledConstraint records the name of a constraint an ADD CONSTRAINT adds that
// the catalogue holds no model of, such as an ASSUME constraint, which names a constraint
// and adds none the catalogue models.
//
// Takes table (*sqlmodel.Table) which is the table.
// Takes mutation (*ast.AddConstraint) which is the ADD CONSTRAINT.
func (b *catalogueBuilder) addUnmodelledConstraint(table *sqlmodel.Table, mutation *ast.AddConstraint) {
	if mutation.ConstraintName == "" || len(mutation.Constraints) > 0 || len(mutation.PrimaryKey) > 0 {
		return
	}
	parts := b.partsOf(table)
	parts.constraints = append(slices.Clip(parts.constraints), mutation.ConstraintName)
}

// dropUnmodelledConstraint forgets one constraint of a name the catalogue holds no model
// of, as DROP CONSTRAINT drops one constraint of the name.
//
// Takes table (*sqlmodel.Table) which is the table.
// Takes name (string) which is the name.
//
// Returns bool which is true when one was forgotten.
func (b *catalogueBuilder) dropUnmodelledConstraint(table *sqlmodel.Table, name string) bool {
	if !b.holdsUnmodelledConstraint(table, name) {
		return false
	}
	parts := b.tableParts[table]
	position := slices.IndexFunc(parts.constraints, func(held string) bool { return b.sameName(held, name) })
	parts.constraints = slices.Delete(slices.Clone(parts.constraints), position, position+1)
	return true
}

// holdsUnmodelledConstraint reports whether a table holds a constraint the catalogue
// keeps only by name, such as a ClickHouse ASSUME constraint.
//
// Takes table (*sqlmodel.Table) which is the table.
// Takes name (string) which names the constraint.
//
// Returns bool which is true when the table holds it.
func (b *catalogueBuilder) holdsUnmodelledConstraint(table *sqlmodel.Table, name string) bool {
	parts := b.tableParts[table]
	if parts == nil {
		return false
	}
	return slices.ContainsFunc(parts.constraints, func(held string) bool { return b.sameName(held, name) })
}
