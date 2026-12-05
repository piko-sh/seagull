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

package resolve

import (
	"seagull.sh/seagull/internal/sqlmodel"
)

// compositeField returns the type of a field of a value of a composite type the catalogue
// defines, such as the street of an address created with CREATE TYPE address AS (street
// text, ...), with any named type the field is declared with resolved as a column's is.
//
// Takes kinds (sqlmodel.RowTypeRelations) which lists the relation kinds that own a type
// of the same name.
// Takes catalogue (*sqlmodel.Catalogue) which holds the composite types. Nil holds none.
// Takes valueType (sqlmodel.SQLType) which is the value's type.
// Takes fieldName (string) which is the field as the expression names it.
//
// Returns sqlmodel.SQLType which is the field's type.
// Returns bool which is true when the field may be NULL in a value that is not.
// Returns []string which holds the names of the type's fields, or nil when the value is
// not of a composite type the catalogue defines.
// Returns bool which is true when the field was found.
func compositeField(kinds sqlmodel.RowTypeRelations, catalogue *sqlmodel.Catalogue, valueType sqlmodel.SQLType, fieldName string) (sqlmodel.SQLType, bool, []string, bool) {
	fields, row, known := compositeFields(kinds, catalogue, valueType)
	if !known {
		return sqlmodel.SQLType{}, true, nil, false
	}
	key := catalogue.Key(fieldName)
	for i := range fields {
		field := &fields[i]
		if (!row || !field.Hidden) && catalogue.Key(field.Name) == key {
			return kinds.ResolveNamedType(catalogue, field.SQLType), row || field.Nullable, nil, true
		}
	}
	names := make([]string, 0, len(fields))
	for i := range fields {
		if !row || !fields[i].Hidden {
			names = append(names, fields[i].Name)
		}
	}
	return sqlmodel.SQLType{}, true, names, false
}

// compositeFields returns the current fields and whether a relation owns them. A table's
// NOT NULL constraint does not restrict a separate record value.
//
// Takes kinds (sqlmodel.RowTypeRelations) which selects the relations that own row types.
// Takes catalogue (*sqlmodel.Catalogue) which holds the schema, and nil finds nothing.
// Takes valueType (sqlmodel.SQLType) which is the composite type to look up.
//
// Returns fields ([]sqlmodel.Column) which holds the composite's fields.
// Returns relationOwned (bool) which is true when a table or view owns the row type.
// Returns known (bool) which is true when the fields were found.
func compositeFields(kinds sqlmodel.RowTypeRelations, catalogue *sqlmodel.Catalogue, valueType sqlmodel.SQLType) (fields []sqlmodel.Column, relationOwned, known bool) {
	if catalogue == nil {
		return nil, false, false
	}
	resolved := kinds.ResolveNamedType(catalogue, valueType)
	if resolved.Category != sqlmodel.TypeCategoryComposite || resolved.EngineName == "" {
		return nil, false, false
	}
	schema := catalogue.LookupSchema(resolved.Schema)
	if schema == nil {
		return nil, false, false
	}
	key := catalogue.Key(resolved.EngineName)
	if explicit := schema.CompositeTypes[key]; explicit != nil {
		return explicit.Fields, false, true
	}
	fields, row := kinds.Columns(schema, key)
	return fields, row, row
}
