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

import "seagull.sh/seagull/internal/sqlmodel"

// columnSourceChange identifies the source columns affected by a DDL change.
//
// An empty source column matches the relation. An empty source relation matches the
// schema. An empty target relation drops the source.
type columnSourceChange struct {
	// from identifies the schema, relation or column to match.
	from sqlmodel.ColumnOrigin

	// to identifies the replacement, or has an empty relation name for a drop.
	to sqlmodel.ColumnOrigin
}

// sourceColumn identifies a stored column or a relation whose source names will change.
//
// Takes schema (string) which names the schema.
// Takes table (string) which names the relation, or is empty to match the schema.
// Takes column (string) which names the column, or is empty to match the relation.
//
// Returns sqlmodel.ColumnOrigin which identifies the column or relation.
func sourceColumn(schema, table, column string) sqlmodel.ColumnOrigin {
	return sqlmodel.ColumnOrigin{Table: sqlmodel.TableName{Schema: schema, Name: table}, Column: column}
}

// rebindColumnSources updates stored column origins after a rename, move, exchange or
// drop.
//
// Drops sever links before names can be reused. All sides of an exchange use the original
// names.
//
// Takes changes (...columnSourceChange) which lists source replacements in matching
// order.
func (b *catalogueBuilder) rebindColumnSources(changes ...columnSourceChange) {
	for _, columns := range b.catalogue.RelationColumns() {
		for i := range columns {
			if columns[i].Source != nil {
				columns[i].Source = b.changedSource(columns[i].Source, changes)
			}
		}
	}
}

// changedSource returns a source's new name, the original source or nil following a drop.
//
// Takes source (*sqlmodel.ColumnOrigin) which identifies the source to update.
// Takes changes ([]columnSourceChange) which lists source replacements in matching order.
//
// Returns *sqlmodel.ColumnOrigin which points to the replacement or original source, or
// is nil after a drop.
func (b *catalogueBuilder) changedSource(source *sqlmodel.ColumnOrigin, changes []columnSourceChange) *sqlmodel.ColumnOrigin {
	for _, change := range changes {
		if !b.sameName(source.Table.Schema, change.from.Table.Schema) || change.from.Table.Name != "" && !b.sameName(source.Table.Name, change.from.Table.Name) ||
			change.from.Column != "" && !b.sameName(source.Column, change.from.Column) {
			continue
		}
		if change.to.Table.Name == "" {
			return nil
		}
		replacement := change.to
		if replacement.Column == "" {
			replacement.Column = source.Column
		}
		return &replacement
	}
	return source
}

// renameSource follows a renamed relation or column.
//
// Takes from (sqlmodel.ColumnOrigin) which identifies the previous source.
// Takes to (sqlmodel.ColumnOrigin) which identifies the replacement source.
func (b *catalogueBuilder) renameSource(from, to sqlmodel.ColumnOrigin) {
	b.rebindColumnSources(columnSourceChange{from: from, to: to})
}

// dropSource detaches derived columns from an object removed by DDL.
//
// Takes source (sqlmodel.ColumnOrigin) which identifies the original column or relation.
func (b *catalogueBuilder) dropSource(source sqlmodel.ColumnOrigin) {
	b.rebindColumnSources(columnSourceChange{from: source, to: sqlmodel.ColumnOrigin{}})
}
