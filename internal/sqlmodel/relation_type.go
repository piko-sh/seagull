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

package sqlmodel

// RowTypeRelations lists the represented relation kinds that own a type of the same name.
// Zero leaves relation-owned types unclassified.
type RowTypeRelations uint8

const (
	// TableRowType is an implicit type owned by a table.
	TableRowType RowTypeRelations = 1 << iota

	// ViewRowType is an implicit type owned by an ordinary view.
	ViewRowType

	// MaterializedViewRowType is an implicit type owned by a materialized view.
	MaterializedViewRowType
)

// Columns returns a represented relation's current columns when it owns a named row type.
// The slice belongs to the table or view whose type was selected.
//
// Takes schema (*Schema) which holds the tables and views, and nil finds nothing.
// Takes key (string) which is the folded relation name.
//
// Returns []Column which holds the relation's columns.
// Returns bool which is true when a relation of an enabled kind owns the row type.
func (kinds RowTypeRelations) Columns(schema *Schema, key string) ([]Column, bool) {
	if kinds == 0 || schema == nil {
		return nil, false
	}
	if table := schema.Tables[key]; table != nil {
		if kinds&TableRowType != 0 {
			return table.Columns, true
		}
		return nil, false
	}
	view := schema.Views[key]
	if view == nil {
		return nil, false
	}
	if view.Kind == ViewOrdinary && kinds&ViewRowType != 0 || view.Kind == ViewMaterialized && kinds&MaterializedViewRowType != 0 {
		return view.Columns, true
	}
	return nil, false
}
