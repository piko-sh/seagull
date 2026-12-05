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
	"maps"
	"slices"
	"strings"

	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/sqlmodel"
)

// resolveStoredColumnType resolves a declaration before putting it into a table. A
// relation may own a name even on an engine that refuses to store its rows.
//
// Takes schema (string) which is the table's schema.
// Takes table (string) which is the table's name.
// Takes column (*sqlmodel.Column) which has its type resolved in place.
//
// Returns error when the type is a refused relation row type, a missing required type, an
// unknown self-reference, or a composite that contains the table itself.
func (b *catalogueBuilder) resolveStoredColumnType(schema, table string, column *sqlmodel.Column) error {
	rules := &b.info.DDL
	if rules.RefusesRecordColumns && column.SQLType.Category == sqlmodel.TypeCategoryUnknown {
		value := rules.RelationRowTypes.ResolveNamedType(b.catalogue, column.SQLType)
		if value.Category == sqlmodel.TypeCategoryComposite && b.relationRowType(b.catalogue.LookupSchema(value.Schema), b.key(value.EngineName)) {
			return refused(errRelationRowType, "cannot use table record type %s as a table column", qualifiedName(value.Schema, value.EngineName))
		}
	}
	if err := b.checkRequiredStoredType(&column.SQLType); err != nil {
		return err
	}
	b.resolveCustomColumnType(column)
	value := &column.SQLType
	if rules.RelationRowTypes&sqlmodel.TableRowType == 0 {
		return nil
	}
	if value.Category == sqlmodel.TypeCategoryUnknown && b.writtenTypeNames(value, schema, table) {
		return unknownObject("type %s does not exist", qualifiedName(schema, table))
	}
	if value.Category == sqlmodel.TypeCategoryComposite {
		b.noteRecordUse(value)
		if b.catalogue.LookupTable(schema, table) != nil && b.recordContains(value, typeReference{schema: schema, name: table}) {
			return refused(errDependentType, "composite type %s cannot be made a member of itself", qualifiedName(schema, table))
		}
	}
	return nil
}

// checkAlterStoredTypes binds required column descriptors before the first ALTER action
// changes the catalogue. A later missing type refuses the entire statement.
//
// Takes changes ([]*ast.SchemaChange) which are the actions of one ALTER TABLE.
//
// Returns error when an action on an existing table names a missing required type.
func (b *catalogueBuilder) checkAlterStoredTypes(changes []*ast.SchemaChange) error {
	if b.info.DDL.RequiredStoredType.Schema == "" || b.searchPaths.unresolved {
		return nil
	}
	for _, change := range changes {
		if err := b.checkAlterColumnTypes(change.Op); err != nil {
			target := change.AlteredTable().Table
			if b.catalogue.LookupTable(target.Schema, target.Name) != nil {
				return err
			}
		}
	}
	return nil
}

// checkAlterColumnTypes binds the types introduced by a single ALTER TABLE action.
//
// Takes operation (ast.SchemaOp) which is the action, and only ADD COLUMN and SET DATA
// TYPE are checked.
//
// Returns error when a column type names a missing required type.
func (b *catalogueBuilder) checkAlterColumnTypes(operation ast.SchemaOp) error {
	switch op := operation.(type) {
	case *ast.AddColumn:
		for i := range op.Columns {
			if err := b.checkRequiredStoredType(&op.Columns[i].SQLType); err != nil {
				return err
			}
		}
	case *ast.AlterColumn:
		if set, ok := op.Action.(*ast.SetColumnType); ok {
			return b.checkRequiredStoredType(&set.Definition.SQLType)
		}
	}
	return nil
}

// checkRequiredStoredType looks up just the measured qualified spelling. A type already
// bound by the dialect can come from an explicitly registered extension.
//
// Takes value (*sqlmodel.SQLType) which is the column type as written.
//
// Returns error when the dialect requires the type and the catalogue does not hold it.
func (b *catalogueBuilder) checkRequiredStoredType(value *sqlmodel.SQLType) error {
	name := sqlmodel.TableName{Schema: value.Schema, Name: value.EngineName}
	if value.Category != sqlmodel.TypeCategoryUnknown || !b.info.DDL.RequiresStoredType(name) {
		return nil
	}
	resolved := b.info.DDL.RelationRowTypes.ResolveNamedType(b.catalogue, *value)
	if resolved.Category == sqlmodel.TypeCategoryUnknown && resolved.Schema == name.Schema && resolved.EngineName == name.Name {
		return unknownObject("type %s does not exist", qualifiedName(name.Schema, name.Name))
	}
	return nil
}

// writtenTypeNames identifies a self-reference while a new table is still being defined.
//
// Takes value (*sqlmodel.SQLType) which is the column type as written.
// Takes schema (string) which is the new table's schema.
// Takes table (string) which is the new table's name.
//
// Returns bool which is true when the written type names the new table.
func (b *catalogueBuilder) writtenTypeNames(value *sqlmodel.SQLType, schema, table string) bool {
	qualifier, name := value.Schema, value.EngineName
	if prefix, suffix, found := strings.CutLast(name, "."); qualifier == "" && found {
		qualifier, name = prefix, suffix
	}
	return b.sameName(name, table) && (b.sameName(qualifier, schema) || qualifier == "" && b.catalogue.OnSearchPath(schema))
}

// recordContains walks named descriptors, visiting each at most once. Reading a catalogue
// supplied by a caller can encounter cycles Seagull would refuse to create.
//
// Takes value (*sqlmodel.SQLType) which is the composite type to walk.
// Takes target (typeReference) which is the type searched for.
//
// Returns bool which is true when value is or contains target.
func (b *catalogueBuilder) recordContains(value *sqlmodel.SQLType, target typeReference) bool {
	stack := []typeReference{{schema: value.Schema, name: value.EngineName}}
	seen := make(map[typeReference]bool)
	for len(stack) > 0 {
		last := len(stack) - 1
		current := stack[last]
		stack = stack[:last]
		if b.sameName(current.schema, target.schema) && b.sameName(current.name, target.name) {
			return true
		}
		if seen[current] {
			continue
		}
		seen[current] = true
		owner := b.catalogue.LookupSchema(current.schema)
		if owner == nil {
			continue
		}
		key := b.key(current.name)
		fields, _ := b.info.DDL.RelationRowTypes.Columns(owner, key)
		if explicit := owner.CompositeTypes[key]; explicit != nil {
			fields = explicit.Fields
		}
		for i := range fields {
			field := &fields[i].SQLType
			if field.Category == sqlmodel.TypeCategoryComposite {
				stack = append(stack, typeReference{schema: field.Schema, name: field.EngineName})
			}
		}
	}
	return false
}

// recordColumns returns stored columns that hold the row type of the relation being
// dropped. Unrelated migrations never need to enumerate the catalogue to check this
// dependency.
//
// Takes schema (string) which is the relation's schema.
// Takes name (string) which is the relation's name.
//
// Returns []ast.DropColumn which drops each dependent column, or nil when no row type has
// been used.
func (b *catalogueBuilder) recordColumns(schema, name string) []ast.DropColumn {
	if !b.hasRecordUsers {
		return nil
	}
	return b.dependentColumns(func(value *sqlmodel.SQLType) bool {
		return value.Category == sqlmodel.TypeCategoryComposite && b.sameName(value.Schema, schema) && b.sameName(value.EngineName, name)
	})
}

// checkDependentColumns checks all dependent columns before the DDL changes any of them.
//
// Takes name (string) which is the dropped type's name, for the message.
// Takes columns ([]ast.DropColumn) which are the dependent columns.
// Takes cascade (bool) which permits dropping the columns.
//
// Returns error when a column depends on the type without cascade, or a column cannot be
// dropped.
func (b *catalogueBuilder) checkDependentColumns(name string, columns []ast.DropColumn, cascade bool) error {
	for i := range columns {
		drop := &columns[i]
		if !cascade {
			return refused(errDependentType, "cannot drop type %s because column %s.%s depends on it", name, drop.Table.Name, drop.Name)
		}
		table := b.catalogue.LookupTable(drop.Table.Schema, drop.Table.Name)
		if err := b.checkColumnDrop(table, drop); err != nil {
			return err
		}
	}
	return nil
}

// dropDependentColumns removes checked columns through ordinary DROP COLUMN replay.
//
// Takes columns ([]ast.DropColumn) which are the checked dependent columns.
//
// Returns error when a column drop fails.
func (b *catalogueBuilder) dropDependentColumns(columns []ast.DropColumn) error {
	for i := range columns {
		drop := &columns[i]
		if b.catalogue.FindColumn(drop.Table.Schema, drop.Table.Name, drop.Name) != nil {
			if err := b.applyAlterTableDropColumn(drop); err != nil {
				return err
			}
		}
	}
	return nil
}

// dependentColumns finds stored columns of a named type in deterministic order.
//
// Takes uses (func(*sqlmodel.SQLType) bool) which reports whether a column type depends
// on the named type.
//
// Returns []ast.DropColumn which drops each matching column, ordered by schema and table
// key.
func (b *catalogueBuilder) dependentColumns(uses func(*sqlmodel.SQLType) bool) []ast.DropColumn {
	var columns []ast.DropColumn
	for _, schemaKey := range slices.Sorted(maps.Keys(b.catalogue.Schemas)) {
		schema := b.catalogue.Schemas[schemaKey]
		for _, tableKey := range slices.Sorted(maps.Keys(schema.Tables)) {
			table := schema.Tables[tableKey]
			for i := range table.Columns {
				column := &table.Columns[i]
				if uses(&column.SQLType) {
					columns = append(columns, ast.DropColumn{
						AlterTableTarget: ast.AlterTable(table.Schema, table.Name),
						Name:             column.Name, NestedPrefix: "", Indexes: ast.ColumnIndexesDrop,
						IfColumnExists: false, Cascade: true,
					})
				}
			}
		}
	}
	return columns
}
