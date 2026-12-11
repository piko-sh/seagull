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
	"fmt"
	"slices"
	"strings"

	"seagull.sh/seagull/internal/diag"
	"seagull.sh/seagull/internal/diagbuild"
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/sqlmodel"
)

// externalTargetKind identifies the catalogue namespace for an external target.
type externalTargetKind int

const (
	// relationTarget names a table, partition or view.
	relationTarget externalTargetKind = iota

	// typeTarget names an enum or another named type.
	typeTarget
)

// externalTarget is one object a migration statement creates or changes.
type externalTarget struct {
	// name holds the object name and any schema supplied by the statement.
	name sqlmodel.TableName

	// kind identifies the relation or type namespace.
	kind externalTargetKind

	// creates makes an unqualified creation target resolve in the creation schema.
	creates bool
}

// refuseExternalTarget rejects migration changes to objects declared by external DDL.
//
// Takes mutation (*ast.SchemaChange) which is the statement's schema change.
//
// Returns error which matches errExternalObject when a migration touches an external
// object or drops its schema, or nil otherwise.
func (b *catalogueBuilder) refuseExternalTarget(mutation *ast.SchemaChange) error {
	if b.external {
		return nil
	}
	if drop, ok := mutation.Op.(*ast.DropSchema); ok {
		return b.refuseExternalSchemaDrop(drop)
	}
	for _, target := range externalTargets(mutation) {
		if described := b.externalObject(target); described != "" {
			return refused(errExternalObject, "%s is declared in an external schema, so a migration cannot create, change or drop it", described)
		}
	}
	return nil
}

// refuseExternalSchemaDrop rejects dropping a schema that holds an external object.
//
// Takes drop (*ast.DropSchema) which names the schema to drop.
//
// Returns error which matches errExternalObject when the schema holds an external object,
// or nil.
func (b *catalogueBuilder) refuseExternalSchemaDrop(drop *ast.DropSchema) error {
	schema := b.catalogue.Schemas[b.key(drop.Name)]
	if schema == nil || !holdsExternalObject(schema) {
		return nil
	}
	return refused(errExternalObject, "schema %s holds objects declared in an external schema, so a migration cannot drop it", schema.Name)
}

// externalObject describes the external object a target resolves to.
//
// Takes target (externalTarget) which is the object the statement names.
//
// Returns string which holds the object kind and qualified name, or empty when there is
// no external match.
func (b *catalogueBuilder) externalObject(target externalTarget) string {
	if target.name.Name == "" {
		return ""
	}
	schemaName := target.name.Schema
	if target.creates && schemaName == "" {
		schemaName = b.creationSchema()
	}
	if target.kind == typeTarget {
		return b.externalEnum(schemaName, target)
	}
	if table := b.catalogue.LookupTable(schemaName, target.name.Name); table != nil && table.IsExternal {
		return "table " + qualifiedName(table.Schema, table.Name)
	}
	if view := b.catalogue.LookupView(schemaName, target.name.Name); view != nil && view.IsExternal {
		return "view " + qualifiedName(view.Schema, view.Name)
	}
	return ""
}

// externalEnum describes the external enum a type target resolves to.
//
// Takes schemaName (string) which selects a schema, or the search path when empty for an
// existing object.
// Takes target (externalTarget) which is the type the statement names.
//
// Returns string which describes the external enum, or is empty when there is none.
func (b *catalogueBuilder) externalEnum(schemaName string, target externalTarget) string {
	var schema *sqlmodel.Schema
	if target.creates {
		schema = b.catalogue.Schemas[b.key(schemaName)]
	} else {
		schema, _ = b.lookupType(schemaName, target.name.Name)
	}
	if schema == nil {
		return ""
	}
	if enum := schema.Enums[b.key(target.name.Name)]; enum != nil && enum.IsExternal {
		return "enum " + qualifiedName(schema.Name, enum.Name)
	}
	return ""
}

// externalTargets lists the objects a schema change creates or changes.
//
// Takes mutation (*ast.SchemaChange) which is the schema change.
//
// Returns []externalTarget which holds applicable targets, or nil when there are none.
func externalTargets(mutation *ast.SchemaChange) []externalTarget {
	if targets := relationTargets(mutation); targets != nil {
		return targets
	}
	if targets := typeTargets(mutation); targets != nil {
		return targets
	}
	if altered := mutation.AlteredTable(); altered != nil {
		return []externalTarget{{name: altered.Table, kind: relationTarget, creates: false}}
	}
	return nil
}

// relationTargets lists relation targets of a schema change.
//
// Takes mutation (*ast.SchemaChange) which may name tables, views or partitions.
//
// Returns []externalTarget which holds relation targets, or nil when there are none.
func relationTargets(mutation *ast.SchemaChange) []externalTarget {
	switch operation := mutation.Op.(type) {
	case *ast.CreateTable:
		targets := []externalTarget{{name: operation.Table, kind: relationTarget, creates: true}}
		if operation.PartitionOf != nil {
			targets = append(targets, externalTarget{name: *operation.PartitionOf, kind: relationTarget, creates: false})
		}
		return targets
	case *ast.CreateView:
		return []externalTarget{{name: operation.View, kind: relationTarget, creates: true}}
	case *ast.DropTable:
		return []externalTarget{{name: operation.Relation, kind: relationTarget, creates: false}}
	case *ast.DropView:
		return []externalTarget{{name: operation.Relation, kind: relationTarget, creates: false}}
	case *ast.ExchangeTables:
		return []externalTarget{
			{name: operation.Left, kind: relationTarget, creates: false},
			{name: operation.Right, kind: relationTarget, creates: false},
		}
	case *ast.AttachPartition:
		return partitionTargets(&operation.PartitionLink)
	case *ast.DetachPartition:
		return partitionTargets(&operation.PartitionLink)
	case *ast.RelationMetadata:
		return []externalTarget{{name: operation.Relation, kind: relationTarget, creates: false}}
	case *ast.CreateIndex:
		return []externalTarget{{name: operation.Table, kind: relationTarget, creates: false}}
	case *ast.DropIndex:
		return []externalTarget{{name: operation.Table, kind: relationTarget, creates: false}}
	case *ast.Comment:
		return []externalTarget{
			{name: operation.Object, kind: relationTarget, creates: false},
			{name: operation.Object, kind: typeTarget, creates: false},
		}
	}
	return nil
}

// typeTargets lists the types a type change names.
//
// Takes mutation (*ast.SchemaChange) which may name a SQL type.
//
// Returns []externalTarget which holds type targets, or nil when there are none.
func typeTargets(mutation *ast.SchemaChange) []externalTarget {
	switch operation := mutation.Op.(type) {
	case *ast.CreateEnum:
		return []externalTarget{{name: operation.Type, kind: typeTarget, creates: true}}
	case *ast.CreateCompositeType:
		return []externalTarget{{name: operation.Type, kind: typeTarget, creates: true}}
	case *ast.CreateDomain:
		return []externalTarget{{name: operation.Type, kind: typeTarget, creates: true}}
	case *ast.CreateRange:
		return []externalTarget{{name: operation.Type, kind: typeTarget, creates: true}}
	case *ast.AlterEnumAddValue:
		return []externalTarget{{name: operation.Type, kind: typeTarget, creates: false}}
	case *ast.AlterEnumRenameValue:
		return []externalTarget{{name: operation.Type, kind: typeTarget, creates: false}}
	case *ast.DropEnum:
		return []externalTarget{{name: operation.Type, kind: typeTarget, creates: false}}
	case *ast.DropType:
		return []externalTarget{{name: operation.Type, kind: typeTarget, creates: false}}
	case *ast.AlterTypeRename:
		return []externalTarget{{name: operation.Type, kind: typeTarget, creates: false}}
	case *ast.AlterTypeSetSchema:
		return []externalTarget{{name: operation.Type, kind: typeTarget, creates: false}}
	}
	return nil
}

// partitionTargets lists the parent and partition of an attach or detach statement.
//
// Takes link (*ast.PartitionLink) which is the statement's partition link.
//
// Returns []externalTarget which holds the parent and the partition.
func partitionTargets(link *ast.PartitionLink) []externalTarget {
	return []externalTarget{
		{name: link.Table, kind: relationTarget, creates: false},
		{name: link.Partition, kind: relationTarget, creates: false},
	}
}

// holdsExternalObject reports whether a schema contains external objects.
//
// Takes schema (*sqlmodel.Schema) which is the schema.
//
// Returns bool which reports whether any table, view or enum is marked external.
func holdsExternalObject(schema *sqlmodel.Schema) bool {
	for _, table := range schema.Tables {
		if table.IsExternal {
			return true
		}
	}
	for _, view := range schema.Views {
		if view.IsExternal {
			return true
		}
	}
	for _, enum := range schema.Enums {
		if enum.IsExternal {
			return true
		}
	}
	return false
}

// adoptLiveObject marks a live object matched by external CREATE as external.
//
// Query analysis keeps the live definition. A difference in declared column names or enum
// values produces a warning.
//
// Takes mutation (*ast.SchemaChange) which is the external statement's schema change.
// Takes source (migrationSource) which locates the statement.
//
// Returns []diag.SourceError which holds a drift warning, or nil.
// Returns bool which reports whether a matching live object was marked external.
func (b *catalogueBuilder) adoptLiveObject(mutation *ast.SchemaChange, source migrationSource) ([]diag.SourceError, bool) {
	if !b.external || !b.adopting {
		return nil, false
	}
	switch operation := mutation.Op.(type) {
	case *ast.CreateTable:
		return b.adoptLiveRelation(operation.Table, columnNames(operation.Columns), source)
	case *ast.CreateView:
		return b.adoptLiveRelation(operation.View, columnNames(operation.Columns), source)
	case *ast.CreateEnum:
		return b.adoptLiveEnum(operation, source)
	}
	return nil, false
}

// adoptLiveRelation marks a live table or view external.
//
// Takes name (sqlmodel.TableName) which is the declared relation.
// Takes declared ([]string) which lists declared column names in order. An empty list
// skips the comparison.
// Takes source (migrationSource) which locates the statement.
//
// Returns []diag.SourceError which holds a drift warning, or nil.
// Returns bool which reports whether a matching live relation was marked external.
func (b *catalogueBuilder) adoptLiveRelation(name sqlmodel.TableName, declared []string, source migrationSource) ([]diag.SourceError, bool) {
	schema := b.catalogue.Schemas[b.key(cmp.Or(name.Schema, b.creationSchema()))]
	if schema == nil {
		return nil, false
	}
	key := b.key(name.Name)
	var live []string
	var described string
	switch {
	case schema.Tables[key] != nil:
		table := schema.Tables[key]
		table.IsExternal = true
		live, described = columnNames(table.Columns), "table "+qualifiedName(schema.Name, table.Name)
	case schema.Views[key] != nil:
		view := schema.Views[key]
		view.IsExternal = true
		live, described = columnNames(view.Columns), "view "+qualifiedName(schema.Name, view.Name)
	default:
		return nil, false
	}
	if len(declared) == 0 || b.sameNames(declared, live) {
		return nil, true
	}
	return []diag.SourceError{b.driftWarning(source, described, "columns", declared, live)}, true
}

// adoptLiveEnum marks a live enum external.
//
// Takes operation (*ast.CreateEnum) which is the declared enum.
// Takes source (migrationSource) which locates the statement.
//
// Returns []diag.SourceError which holds a drift warning, or nil.
// Returns bool which reports whether a matching live enum was marked external.
func (b *catalogueBuilder) adoptLiveEnum(operation *ast.CreateEnum, source migrationSource) ([]diag.SourceError, bool) {
	schema := b.catalogue.Schemas[b.key(cmp.Or(operation.Type.Schema, b.creationSchema()))]
	if schema == nil {
		return nil, false
	}
	enum := schema.Enums[b.key(operation.Type.Name)]
	if enum == nil {
		return nil, false
	}
	enum.IsExternal = true
	if slices.Equal(operation.Values, enum.Values) {
		return nil, true
	}
	return []diag.SourceError{b.driftWarning(source, "enum "+qualifiedName(schema.Name, enum.Name), "values", operation.Values, enum.Values)}, true
}

// sameNames compares names in order using the dialect's identifier folding.
//
// Takes declared ([]string) which are the declared names.
// Takes live ([]string) which are the live names.
//
// Returns bool which is true when the lists match.
func (b *catalogueBuilder) sameNames(declared, live []string) bool {
	return slices.EqualFunc(declared, live, func(left, right string) bool { return b.key(left) == b.key(right) })
}

// driftWarning reports an external declaration that differs from the live object.
//
// Takes source (migrationSource) which locates the statement.
// Takes described (string) which names the live object.
// Takes what (string) which names the differing property.
// Takes declared ([]string) which lists the declared columns or enum values.
// Takes live ([]string) which lists the live columns or enum values.
//
// Returns diag.SourceError which locates the Q079 warning on the declaration.
func (b *catalogueBuilder) driftWarning(source migrationSource, described, what string, declared, live []string) diag.SourceError {
	message := fmt.Sprintf("%s is declared with %s (%s) but the live schema has (%s); the live object is used",
		described, what, strings.Join(declared, ", "), strings.Join(live, ", "))
	return diagbuild.Block(source.filename, max(b.statement.line, 1), diag.CodeExternalDeclarationDrift, diag.SeverityWarning, message)
}

// columnNames lists column names in order.
//
// Takes columns ([]sqlmodel.Column) which are the columns.
//
// Returns []string which holds their names.
func columnNames(columns []sqlmodel.Column) []string {
	names := make([]string, 0, len(columns))
	for index := range columns {
		names = append(names, columns[index].Name)
	}
	return names
}
