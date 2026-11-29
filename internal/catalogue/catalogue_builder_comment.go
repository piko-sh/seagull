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

	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/sqlmodel"
)

// applyComment records or removes comments on catalogue tables, views, columns and enums.
//
// A comment on a table, view or column the catalogue does not hold is refused, as the
// engine refuses it. So is one on a schema, or on a function that is not built in, that
// the dialect marks for the catalogue to find. Where the dialect says so, a column
// comment names only a table's column. Comments on other objects are ignored.
//
// Takes mutation (*ast.Comment) which names the object and holds the comment.
//
// Returns error when the table, view, column, schema or function the comment names does
// not exist.
func (b *catalogueBuilder) applyComment(mutation *ast.Comment) error {
	if mutation.Column != "" && b.info.DDL.ColumnCommentsOnTablesOnly {
		onTable := *mutation
		onTable.On = ast.ObjectKindTable
		mutation = &onTable
	}
	switch {
	case mutation.On == ast.ObjectKindSchema:
		if mutation.RequireObject && b.catalogue.Schemas[b.key(mutation.Object.Name)] == nil {
			return unknownObject("schema %s not found", mutation.Object.Name)
		}
	case mutation.On == ast.ObjectKindFunction:
		if !mutation.RequireObject {
			return nil
		}
		name := mutation.Object.Name
		if b.schemaHolding(mutation.Object.Schema, func(schema *sqlmodel.Schema) bool { return len(schema.Functions[b.key(name)]) > 0 }) == nil {
			return unknownObject("function %s not found in schema %s", name, b.searchedSchemas(mutation.Object.Schema))
		}
	case mutation.On == ast.ObjectKindType:
		return b.commentOnType(mutation)
	case mutation.Object.Name != "":
		return b.commentOnRelation(mutation)
	}
	return nil
}

// commentOnType resolves the first type on the search path and records its comment when
// the catalogue stores it. Array types have their own comments.
//
// Takes mutation (*ast.Comment) which names the type and holds the comment.
//
// Returns error when the type cannot take the comment or the dialect refuses it.
func (b *catalogueBuilder) commentOnType(mutation *ast.Comment) error {
	key := b.key(mutation.Object.Name)
	path := b.catalogue.SchemaNamesFor(mutation.Object.Schema)
	var uncertainArray bool
	if builtin := mutation.BuiltinType; builtin != nil {
		if mutation.Object.Name == b.info.DDL.EnumCommentIdentifierAlias {
			if found, err := b.commentOnIdentifierAlias(mutation, path, key); found {
				return err
			}
		}
		end := slices.Index(path, b.key(builtin.Schema))
		path = path[:max(end, 0)]
		if builtin.CatalogArray {
			path, uncertainArray = b.searchPaths.beforeCatalogArray(path, end)
		}
	}
	for _, schemaKey := range path {
		schema := b.catalogue.Schemas[schemaKey]
		if schema == nil {
			continue
		}
		if found, err := b.commentTypeInSchema(mutation, schema, key); found {
			return err
		}
	}
	return b.commentOnUnresolvedType(mutation, uncertainArray)
}

// commentOnUnresolvedType applies the dialect's fallback when no type on the searched
// path took the comment.
//
// Takes mutation (*ast.Comment) which names the type and holds the comment.
// Takes uncertainArray (bool) which is true when a catalogue array may compete with the
// built-in type.
//
// Returns error when a competing type exists, the built-in type refuses the comment, or a
// required type is missing.
func (b *catalogueBuilder) commentOnUnresolvedType(mutation *ast.Comment, uncertainArray bool) error {
	if mutation.ArrayType {
		return nil
	}
	if mutation.BuiltinType != nil {
		if uncertainArray {
			if err := b.checkCompetingType(mutation.Object.Name, nil, true); err != nil {
				return err
			}
		}
		return mutation.BuiltinType.Refusal
	}
	if mutation.RequireObject {
		return unknownObject("type %s not found in schema %s", mutation.Object.Name, b.searchedSchemas(mutation.Object.Schema))
	}
	return nil
}

// commentOnIdentifierAlias skips the system schema that has no physical type of this
// name. An earlier ordinary schema can contain an external descriptor.
//
// Takes mutation (*ast.Comment) which names the aliased built-in type.
// Takes path ([]string) which lists the schema keys to search in order.
// Takes key (string) which is the type's catalogue key.
//
// Returns bool which is true when an enum or a competing type settled the comment.
// Returns error when the comment is refused.
func (b *catalogueBuilder) commentOnIdentifierAlias(mutation *ast.Comment, path []string, key string) (bool, error) {
	if b.searchPaths.unresolved {
		return false, nil
	}
	first := b.searchPaths.firstUnresolved()
	if first > 0 {
		path = path[:min(first-1, len(path))]
	}
	for _, schema := range path {
		if schema == b.key(mutation.BuiltinType.Schema) {
			continue
		}
		owner := b.catalogue.Schemas[schema]
		if owner == nil || owner.Enums[key] == nil {
			return false, nil
		}
		resolved := *mutation
		resolved.Object.Schema = owner.Name
		return b.commentTypeInSchema(&resolved, owner, key)
	}
	if first > 0 {
		err := b.checkCompetingType(mutation.Object.Name, nil, true)
		return err != nil, err
	}
	return false, nil
}

// commentTypeInSchema stops at the first visible element or independently named array.
//
// Takes mutation (*ast.Comment) which names the type and holds the comment.
// Takes schema (*sqlmodel.Schema) which is the schema searched.
// Takes key (string) which is the type's catalogue key.
//
// Returns bool which is true when the schema holds the commented type.
// Returns error when the type path or the dialect refuses the comment.
func (b *catalogueBuilder) commentTypeInSchema(mutation *ast.Comment, schema *sqlmodel.Schema, key string) (bool, error) {
	if mutation.ArrayType {
		if !typeTaken(schema, key) && !b.relationRowType(schema, key) {
			return false, nil
		}
		if err := b.checkTypePath(mutation.Object, schema, false); err != nil {
			return true, err
		}
		b.commentOnElementArray(schema, key, mutation.Text)
		return true, nil
	}
	if owner := b.arrayNamed(schema, mutation.Object.Name); owner.exists() {
		if err := b.checkTypePath(mutation.Object, schema, false); err != nil {
			return true, err
		}
		if b.info.DDL.ProtectsEnumArrayNames {
			return true, refused(errTypeCommentKind, "cannot modify implicit array type %s", qualifiedName(schema.Name, mutation.Object.Name))
		}
		b.commentOnArray(owner, mutation.Object.Name, mutation.Text)
		return true, nil
	}
	if typeTaken(schema, key) || b.relationRowType(schema, key) {
		return true, b.commentOnDeclaredType(mutation, schema, key)
	}
	return false, nil
}

// commentOnElementArray puts a comment written as element[] on its actual array,
// including an enum array whose original spelling has been displaced.
//
// Takes schema (*sqlmodel.Schema) which holds the element type.
// Takes key (string) which is the element type's catalogue key.
// Takes comment (string) which is the comment text, or empty to remove it.
func (b *catalogueBuilder) commentOnElementArray(schema *sqlmodel.Schema, key, comment string) {
	if member := schema.RangeTypes[key]; member != nil {
		member.Array.Comment = comment
		return
	}
	enum := schema.Enums[key]
	if enum == nil {
		return
	}
	if name := b.enumArrayName(enum); name != "" {
		b.commentOnArray(arrayOwner{member: nil, enum: enum}, name, comment)
	}
}

// commentOnArray keeps exceptional spellings after COMMENT IS NULL and lets an ordinary
// enum return to its implicit array representation.
//
// Takes owner (arrayOwner) which is the range or enum that owns the array.
// Takes name (string) which is the array's written name.
// Takes comment (string) which is the comment text, or empty to remove it.
func (b *catalogueBuilder) commentOnArray(owner arrayOwner, name, comment string) {
	if owner.enum != nil && comment == "" {
		if naming, ok := b.engine.(arrayNamer); ok && naming.TypeArrayElement(name) == owner.enum.Name {
			owner.enum.Array = nil
			return
		}
	}
	owner.store(name).Comment = comment
}

// commentOnDeclaredType applies a comment to the first represented type on the path.
// Relation type comments and relation comments have separate database owners.
//
// Takes mutation (*ast.Comment) which names the type and holds the comment.
// Takes schema (*sqlmodel.Schema) which holds the type.
// Takes key (string) which is the type's catalogue key.
//
// Returns error when the type path is refused or the type is a relation row type or a
// domain the dialect will not comment on with COMMENT ON TYPE.
func (b *catalogueBuilder) commentOnDeclaredType(mutation *ast.Comment, schema *sqlmodel.Schema, key string) error {
	checkCompetingTypes := b.info.DDL.TypeCommentsUseSessionPath && schema.Enums[key] != nil && b.searchPaths.firstUnresolved() != 0
	if err := b.checkTypePath(mutation.Object, schema, checkCompetingTypes); err != nil {
		return err
	}
	if b.info.DDL.CheckQualifiedTypeCommentKind {
		if b.relationRowType(schema, key) {
			return refused(errTypeCommentKind, "cannot modify table record type %s.%s", schema.Name, mutation.Object.Name)
		}
		if domain := schema.Domains[key]; domain != nil && (mutation.SchemaQualifiedType || b.firstTypeCommentDomain(schema, domain)) {
			return refused(errTypeCommentKind, "cannot comment on domain %s.%s with COMMENT ON TYPE", schema.Name, domain.Name)
		}
	}
	if r := schema.RangeTypes[key]; r != nil {
		r.Comment = mutation.Text
	}
	if enum := schema.Enums[key]; enum != nil {
		enum.Comment = mutation.Text
	}
	return nil
}

// commentOnRelation records a comment on the table or view a mutation names, or on the
// column of it the mutation names. A mutation restricted to tables or to views finds only
// a relation of that kind.
//
// Takes mutation (*ast.Comment) which names the relation, and the column when it comments
// on one.
//
// Returns error when the relation, or the column of it, does not exist.
func (b *catalogueBuilder) commentOnRelation(mutation *ast.Comment) error {
	table, view := b.commentedRelation(mutation)
	if table == nil && view == nil {
		return b.commentOnMissingRelation(mutation)
	}
	if mutation.Column == "" {
		if table != nil {
			table.Comment = mutation.Text
		} else {
			view.Comment = mutation.Text
		}
		return nil
	}
	var columns []sqlmodel.Column
	if table != nil {
		columns = table.Columns
	} else {
		columns = view.Columns
	}
	column := b.namedColumn(columns, mutation.Column)
	if column == nil {
		if mutation.IfColumnExists {
			return nil
		}
		return columnNotFound(mutation.Object.Name, mutation.Column)
	}
	column.Comment = mutation.Text
	return nil
}

// commentOnMissingRelation answers a comment naming no table or view the catalogue holds.
// A column comment may name a field of a composite type, which the catalogue keeps no
// comment for, and any other is refused.
//
// Takes mutation (*ast.Comment) which names the relation.
//
// Returns error when no relation or composite type of the name holds the commented
// object.
func (b *catalogueBuilder) commentOnMissingRelation(mutation *ast.Comment) error {
	if mutation.Column != "" && mutation.On == ast.ObjectKindAny {
		if composite := b.compositeTypeNamed(mutation); composite != nil {
			if !mutation.IfColumnExists && b.namedColumn(composite.Fields, mutation.Column) == nil {
				return columnNotFound(mutation.Object.Name, mutation.Column)
			}
			return nil
		}
	}
	switch mutation.On {
	case ast.ObjectKindView:
		if _, view := b.findView(mutation.Object.Schema, mutation.Object.Name); view != nil {
			return unknownObject("%s is a materialized view, not a view", mutation.Object.Name)
		}
		return unknownObject("view %s not found in schema %s", mutation.Object.Name, b.searchedSchemas(mutation.Object.Schema))
	case ast.ObjectKindMaterializedView:
		return unknownObject("materialized view %s not found in schema %s", mutation.Object.Name, b.searchedSchemas(mutation.Object.Schema))
	default:
		return unknownObject(tableNotFoundFormat, mutation.Object.Name, b.searchedSchemas(mutation.Object.Schema))
	}
}

// commentedRelation finds the table or view a comment names, of the kind the mutation is
// restricted to, if any. A comment restricted to a materialized view finds only a view
// created as one.
//
// Takes mutation (*ast.Comment) which names the relation.
//
// Returns *sqlmodel.Table which is the table, or nil.
// Returns *sqlmodel.View which is the view, or nil.
func (b *catalogueBuilder) commentedRelation(mutation *ast.Comment) (*sqlmodel.Table, *sqlmodel.View) {
	if mutation.On == ast.ObjectKindMaterializedView {
		if _, view := b.findView(mutation.Object.Schema, mutation.Object.Name); view != nil {
			if view.Kind == sqlmodel.ViewMaterialized {
				return nil, view
			}
		}
		return nil, nil
	}
	if mutation.On != ast.ObjectKindView {
		if table := b.catalogue.LookupTable(mutation.Object.Schema, mutation.Object.Name); table != nil {
			return table, nil
		}
	}
	if mutation.On != ast.ObjectKindTable {
		if _, view := b.findView(mutation.Object.Schema, mutation.Object.Name); view != nil && !b.refusesViewComment(view, mutation) {
			return nil, view
		}
	}
	return nil, nil
}

// refusesViewComment reports whether a COMMENT ON VIEW names a materialised view, which
// PostgreSQL refuses as not a view, unless the dialect says the engine comments on one
// so, as CockroachDB does.
//
// Takes view (*sqlmodel.View) which is the view the comment names.
// Takes mutation (*ast.Comment) which is the comment.
//
// Returns bool which is true when the comment is refused.
func (b *catalogueBuilder) refusesViewComment(view *sqlmodel.View, mutation *ast.Comment) bool {
	if mutation.On != ast.ObjectKindView || b.info.DDL.ViewCommentsReachMaterialized {
		return false
	}
	return view.Kind == sqlmodel.ViewMaterialized
}

// compositeTypeNamed finds the composite type a column comment's relation name may name.
//
// Takes mutation (*ast.Comment) which names the relation.
//
// Returns *sqlmodel.CompositeType which is the composite type, or nil when there is none.
func (b *catalogueBuilder) compositeTypeNamed(mutation *ast.Comment) *sqlmodel.CompositeType {
	schema, _ := b.lookupType(mutation.Object.Schema, mutation.Object.Name)
	if schema == nil {
		return nil
	}
	return schema.CompositeTypes[b.key(mutation.Object.Name)]
}
