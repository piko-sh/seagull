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
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/sqlmodel"
)

// exchangedRelation identifies a table or view and the schema that owns it during an
// exchange.
type exchangedRelation struct {
	// schema is the schema holding the relation.
	schema *sqlmodel.Schema

	// table is the relation when it is a table.
	table *sqlmodel.Table

	// view is the relation when it is a view.
	view *sqlmodel.View

	// name is the relation's name.
	name string
}

// applyExchangeTables swaps the names of two relations, as ClickHouse EXCHANGE TABLES
// does. Each may be a table or a view, in the same schema or not, and each keeps its
// definition under the other's name.
//
// Takes operation (*ast.ExchangeTables) which names the left relation by SchemaName and
// TableName and the right by CounterpartSchema and NewName.
//
// Returns error when either relation is missing.
func (b *catalogueBuilder) applyExchangeTables(operation *ast.ExchangeTables) error {
	left, err := b.exchangedRelation(operation.Left.Schema, operation.Left.Name)
	if err != nil {
		return err
	}
	right, err := b.exchangedRelation(operation.Right.Schema, operation.Right.Name)
	if err != nil {
		return err
	}
	from := sourceColumn(left.schema.Name, left.name, "")
	to := sourceColumn(right.schema.Name, right.name, "")
	b.rebindColumnSources(columnSourceChange{from: from, to: to}, columnSourceChange{from: to, to: from})
	b.detachRelation(left)
	b.detachRelation(right)
	b.placeRelation(left, right.schema, right.name)
	b.placeRelation(right, left.schema, left.name)
	return nil
}

// exchangedRelation identifies a table or view and the schema that owns it during an
// exchange.
//
// Takes schemaName (string) which names the schema, or is empty for the search path.
// Takes name (string) which names the relation.
//
// Returns exchangedRelation which is the relation.
// Returns error when no table or view has the name.
func (b *catalogueBuilder) exchangedRelation(schemaName, name string) (exchangedRelation, error) {
	key := b.key(name)
	schema := b.schemaHolding(schemaName, func(candidate *sqlmodel.Schema) bool {
		return candidate.Tables[key] != nil || candidate.Views[key] != nil
	})
	if schema == nil {
		return exchangedRelation{}, unknownObject(tableNotFoundFormat, name, b.searchedSchemas(schemaName))
	}
	if table := schema.Tables[key]; table != nil {
		return exchangedRelation{schema: schema, table: table, view: nil, name: table.Name}, nil
	}
	view := schema.Views[key]
	return exchangedRelation{schema: schema, table: nil, view: view, name: view.Name}, nil
}

// detachRelation removes an exchanged relation from its schema.
//
// Takes relation (exchangedRelation) which is the relation.
func (b *catalogueBuilder) detachRelation(relation exchangedRelation) {
	if relation.table != nil {
		delete(relation.schema.Tables, b.key(relation.name))
		return
	}
	delete(relation.schema.Views, b.key(relation.name))
}

// placeRelation puts an exchanged relation into a schema under a name.
//
// Takes relation (exchangedRelation) which is the relation.
// Takes schema (*sqlmodel.Schema) which receives it.
// Takes name (string) which is the name it takes.
func (b *catalogueBuilder) placeRelation(relation exchangedRelation, schema *sqlmodel.Schema, name string) {
	if relation.table != nil {
		if schema.Tables == nil {
			schema.Tables = make(map[string]*sqlmodel.Table)
		}
		relation.table.Name, relation.table.Schema = name, schema.Name
		schema.Tables[b.key(name)] = relation.table
		return
	}
	if schema.Views == nil {
		schema.Views = make(map[string]*sqlmodel.View)
	}
	relation.view.Name, relation.view.Schema = name, schema.Name
	schema.Views[b.key(name)] = relation.view
}
