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
	"context"
	"fmt"
	"slices"

	"seagull.sh/seagull/internal/diag"
	"seagull.sh/seagull/internal/diagbuild"
	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/resolve"
	"seagull.sh/seagull/internal/sqlmodel"
)

// applyCreateEnum adds an enum to the catalogue.
//
// IF NOT EXISTS preserves an existing type of the same name.
//
// Takes mutation (*ast.CreateEnum) which holds the enum name and values.
// Takes origin (sqlmodel.MigrationOrigin) which locates the declaration when replaying a
// migration.
//
// Returns error when the type conflicts with an existing type without IF NOT EXISTS.
func (b *catalogueBuilder) applyCreateEnum(mutation *ast.CreateEnum, origin sqlmodel.MigrationOrigin) error {
	if protected := b.info.DDL.ReadOnlyEnumSchema; protected != "" {
		if err := b.checkEnumCreationSchema(mutation.Type.Schema, protected); err != nil {
			return err
		}
	}
	schema := b.resolveSchema(mutation.Type.Schema)
	if taken, err := b.takenTypeName(schema, mutation.Type.Name, mutation.IfNotExists); taken {
		return err
	}
	if err := b.claimEnumName(schema, mutation.Type.Name); err != nil {
		if mutation.IfNotExists {
			return nil
		}
		return err
	}
	array := b.availableArrayName(schema, mutation.Type.Name)
	enum := &sqlmodel.Enum{
		Name:       mutation.Type.Name,
		Schema:     schema.Name,
		Values:     mutation.Values,
		Array:      nil,
		Origin:     origin,
		Comment:    "",
		IsExternal: b.external,
	}
	b.assignArray(schema, arrayOwner{member: nil, enum: enum}, array)
	schema.Enums[b.key(mutation.Type.Name)] = enum
	return nil
}

// checkEnumCreationSchema refuses a written or unambiguous first creation schema. A path
// with an unknown earlier owner cannot place an enum in a read-only schema.
//
// Takes written (string) which is the enum's written schema, or empty.
// Takes protected (string) which is the read-only schema.
//
// Returns error when the enum would be created in the protected schema, or when the
// session search path leaves the creation schema uncertain.
func (b *catalogueBuilder) checkEnumCreationSchema(written, protected string) error {
	if written == "" {
		path := b.catalogue.SearchPath
		if len(path) != 0 && b.searchPaths.firstUnresolved() != 1 && b.sameName(path[0], protected) {
			written = path[0]
		} else if b.sameName(b.creationSchema(), protected) {
			return refused(errUncertainTypePath, "cannot determine the creation schema on the session search path")
		}
	}
	if b.sameName(written, protected) {
		return fmt.Errorf("schema cannot be modified: %q", protected)
	}
	return nil
}

// applyAlterEnumAddValue adds new values to an existing enum type, last or where the
// mutation's placement puts them.
//
// A value the enum already holds is skipped when the statement said IF NOT EXISTS, and is
// an error otherwise, as the database reports it. Every type that names the enum takes
// its new values.
//
// Takes mutation (*ast.AlterEnumAddValue) which holds the values to add.
//
// Returns error when the enum is not found, a value already exists or the placement's
// anchor is not one of the enum's values.
func (b *catalogueBuilder) applyAlterEnumAddValue(mutation *ast.AlterEnumAddValue) error {
	enum, err := b.findEnum(mutation.Type)
	if err != nil {
		return err
	}
	placement := mutation.Placement
	for _, value := range mutation.Values {
		if slices.Contains(enum.Values, value) {
			if mutation.IfNotExists {
				continue
			}
			return duplicateObject("enum %s already has the value %q", enum.Name, value)
		}
		if err := insertEnumValue(enum, value, placement); err != nil {
			return err
		}
		if placement.Kind != ast.PlacementDefault {
			placement = ast.Placement{Anchor: value, Kind: ast.PlacementAfter}
		}
	}
	b.refreshEnumValues(enum)
	return nil
}

// findEnum finds the enum a mutation names, in the named schema or, for an unqualified
// name, along the search path.
//
// Takes name (sqlmodel.TableName) which identifies the enum on the search path.
//
// Returns *sqlmodel.Enum which is the enum.
// Returns error when there is no such enum.
func (b *catalogueBuilder) findEnum(name sqlmodel.TableName) (*sqlmodel.Enum, error) {
	schema, _ := b.lookupType(name.Schema, name.Name)
	if schema != nil {
		if enum := schema.Enums[b.key(name.Name)]; enum != nil {
			return enum, nil
		}
	}
	return nil, unknownObject("enum %s not found in schema %s", name.Name, b.searchedSchemas(name.Schema))
}

// takenTypeName applies the rule of a CREATE TYPE or CREATE DOMAIN whose name a type of
// the schema already holds. IF NOT EXISTS makes the statement change nothing, and every
// engine with types refuses it otherwise.
//
// Takes schema (*sqlmodel.Schema) which is the schema the type is created in.
// Takes name (string) which names the proposed type.
// Takes ifNotExists (bool) which reports whether the statement specifies IF NOT EXISTS.
//
// Returns bool which is true when the name is taken.
// Returns error when the name is taken and the statement is refused.
func (b *catalogueBuilder) takenTypeName(schema *sqlmodel.Schema, name string, ifNotExists bool) (bool, error) {
	if !typeTaken(schema, b.key(name)) {
		return b.refuseOtherObjectName(schema, name, dialect.ObjectType, ifNotExists)
	}
	if ifNotExists {
		return true, nil
	}
	return true, duplicateObject("type %s already exists", qualifiedName(schema.Name, name))
}

// applyAlterEnumRenameValue renames an enum value and refreshes types referring to the
// enum.
//
// The old value slice stays intact for any types still sharing it.
//
// Takes mutation (*ast.AlterEnumRenameValue) which holds the old and new enum value
// names.
//
// Returns error when the enum is not found, it has no value of the old name, or it
// already has a value of the new name.
func (b *catalogueBuilder) applyAlterEnumRenameValue(mutation *ast.AlterEnumRenameValue) error {
	enum, err := b.findEnum(mutation.Type)
	if err != nil {
		return err
	}

	oldValue, newValue := mutation.From, mutation.To
	index := slices.Index(enum.Values, oldValue)
	if index < 0 {
		return unknownObject("enum %s has no value %q", enum.Name, oldValue)
	}
	if slices.Contains(enum.Values, newValue) {
		return duplicateObject("enum %s already has the value %q", enum.Name, newValue)
	}
	renamed := slices.Clone(enum.Values)
	renamed[index] = newValue
	enum.Values = renamed
	b.refreshEnumValues(enum)
	return nil
}

// applyDropEnum removes an enum type from the catalogue.
//
// Takes mutation (*ast.DropEnum) which identifies the enum to drop.
//
// Returns error when no enum of the name exists and the statement did not say IF EXISTS.
func (b *catalogueBuilder) applyDropEnum(mutation *ast.DropEnum) error {
	key := b.key(mutation.Type.Name)
	schema := b.schemaHolding(mutation.Type.Schema, func(candidate *sqlmodel.Schema) bool { return candidate.Enums[key] != nil })
	if schema == nil {
		return missingDropTarget(mutation.IfExists, "enum %s not found in schema %s", mutation.Type.Name, b.searchedSchemas(mutation.Type.Schema))
	}
	b.forgetEnumArray(schema, schema.Enums[key])
	delete(schema.Enums, key)
	return nil
}

// applyCreateCompositeType registers a composite type with resolved field types.
//
// IF NOT EXISTS preserves an existing type of the same name.
//
// Takes mutation (*ast.CreateCompositeType) which holds the composite type definition.
// Takes origin (sqlmodel.MigrationOrigin) which locates the declaration when replaying a
// migration.
//
// Returns error when a type of the name exists and the statement did not say IF NOT
// EXISTS.
func (b *catalogueBuilder) applyCreateCompositeType(mutation *ast.CreateCompositeType, origin sqlmodel.MigrationOrigin) error {
	schema := b.resolveSchema(mutation.Type.Schema)
	if taken, err := b.takenTypeName(schema, mutation.Type.Name, mutation.IfNotExists); taken {
		return err
	}
	fields := mutation.Fields
	for index := range fields {
		fields[index].Origin = origin
		b.resolveCustomColumnType(&fields[index])
	}
	schema.CompositeTypes[b.key(mutation.Type.Name)] = &sqlmodel.CompositeType{
		Anonymous: false,
		Name:      mutation.Type.Name,
		Schema:    schema.Name,
		Fields:    fields,
		Origin:    origin,
	}
	return nil
}

// applyCreateDomain adds a domain to the catalogue. Its base type is resolved as a
// column's type is, so a domain over another domain, an enum or a composite type takes
// that type, and a domain over a NOT NULL domain is NOT NULL too.
//
// Takes mutation (*ast.CreateDomain) which holds the domain's name and base type.
// Takes origin (sqlmodel.MigrationOrigin) which identifies the migration that declared
// the object.
//
// Returns error when the mutation carries no base type, or a type of the name exists and
// the statement did not say IF NOT EXISTS.
func (b *catalogueBuilder) applyCreateDomain(mutation *ast.CreateDomain, origin sqlmodel.MigrationOrigin) error {
	if mutation.Base == nil {
		return refused(errMalformedMutation, "CREATE DOMAIN %s has no base type", mutation.Type.Name)
	}
	schema := b.resolveSchema(mutation.Type.Schema)
	if taken, err := b.takenTypeName(schema, mutation.Type.Name, mutation.IfNotExists); taken {
		return err
	}
	base := *mutation.Base
	b.resolveCustomColumnType(&base)
	domain := &sqlmodel.Domain{
		Name:            mutation.Type.Name,
		Schema:          schema.Name,
		BaseType:        base.SQLType,
		Origin:          origin,
		ArrayDimensions: base.ArrayDimensions,
		NotNull:         !base.Nullable,
	}
	schema.Domains[b.key(mutation.Type.Name)] = domain
	if mutation.Type.Schema != "" && !mutation.IfNotExists && b.info.DDL.CheckQualifiedTypeCommentKind {
		b.domainComments.declare(domain)
	}
	return nil
}

// applyDropType removes a composite type, enum or domain from the catalogue.
//
// Takes mutation (*ast.DropType) which identifies the type to drop.
//
// Returns error when no type of the name exists and the statement did not say IF EXISTS.
func (b *catalogueBuilder) applyDropType(mutation *ast.DropType) error {
	key := b.key(mutation.Type.Name)
	schema, _, err := b.independentType(mutation.Type)
	if err != nil {
		return err
	}
	if schema == nil {
		return missingDropTarget(mutation.IfExists, "type %s not found in schema %s", mutation.Type.Name, b.searchedSchemas(mutation.Type.Schema))
	}
	if r := schema.RangeTypes[key]; r != nil {
		return b.dropRange(schema, r, mutation.Cascade)
	}
	delete(schema.CompositeTypes, key)
	b.forgetEnumArray(schema, schema.Enums[key])
	delete(schema.Enums, key)
	delete(schema.Domains, key)
	return nil
}

// applyCreateSchema adds a new empty schema to the catalogue if it does not already
// exist.
//
// Takes schema (*ast.CreateSchema) which holds the schema name.
//
// Returns error (always nil).
func (b *catalogueBuilder) applyCreateSchema(schema *ast.CreateSchema) error {
	if _, exists := b.catalogue.Schemas[b.key(schema.Name)]; !exists {
		b.catalogue.Schemas[b.key(schema.Name)] = newEmptySchema(schema.Name)
	}
	return nil
}

// applyDropSchema removes a schema and all its contents from the catalogue.
//
// Takes schema (*ast.DropSchema) which identifies the schema to drop.
//
// Returns error (always nil).
func (b *catalogueBuilder) applyDropSchema(schema *ast.DropSchema) error {
	delete(b.arrayAliases, b.catalogue.Schemas[b.key(schema.Name)])
	b.dropSource(sourceColumn(schema.Name, "", ""))
	if dropped := b.catalogue.Schemas[b.key(schema.Name)]; dropped != nil {
		for _, view := range dropped.Views {
			b.forgetView(view)
		}
	}
	delete(b.catalogue.Schemas, b.key(schema.Name))
	return nil
}

// applyCreateView adds a view with resolved output columns and any explicit column names.
//
// IF NOT EXISTS preserves an existing relation. OR REPLACE can replace an existing view.
//
// Projected table columns retain their overrides. Unknown function calls produce Q005 at
// the CREATE VIEW statement. For engines that resolve views on each query, the stored
// definition lets columns follow later table changes.
//
// Takes mutation (*ast.CreateView) which holds the view definition.
// Takes origin (sqlmodel.MigrationOrigin) which identifies the migration that declared
// the object.
// Takes unanalysed (bool) which reports whether the defining query could not be analysed.
//
// Returns error when a relation or, where the dialect refuses it, an index holds the
// view's name.
func (b *catalogueBuilder) applyCreateView(ctx context.Context, mutation *ast.CreateView, origin sqlmodel.MigrationOrigin, unanalysed bool) error {
	schema := b.resolveSchema(mutation.View.Schema)
	key := b.key(mutation.View.Name)
	if taken, err := b.refuseTakenViewName(schema, key, mutation); taken {
		return err
	}

	columns, reason, err := b.definedViewColumns(ctx, mutation, unanalysed)
	if err != nil {
		return err
	}

	columns = padDeclaredColumns(columns, mutation.Columns)

	for index := range columns {
		columns[index].Origin = origin
	}
	kind := sqlmodel.ViewOrdinary
	if mutation.Kind == sqlmodel.ViewMaterialized {
		kind = sqlmodel.ViewMaterialized
	}
	view := &sqlmodel.View{
		Name:          mutation.View.Name,
		Schema:        schema.Name,
		Columns:       columns,
		Origin:        origin,
		Definition:    "",
		Comment:       "",
		Broken:        "",
		Kind:          kind,
		ColumnsReason: reason,
		IsExternal:    b.external,
	}
	b.forgetView(schema.Views[key])
	schema.Views[key] = view
	b.recordViewReads(view, mutation)
	return nil
}

// queryColumnGap identifies a relation declared through a query whose body the dialect
// recorded as unanalysed.
//
// Takes definition (*ast.RawQueryAnalysis) which declares the relation.
// Takes unanalysed (bool) which reports whether the defining query could not be analysed.
//
// Returns diag.ResolutionReason which records an unanalysed body when present.
func queryColumnGap(definition *ast.RawQueryAnalysis, unanalysed bool) diag.ResolutionReason {
	if definition == nil && unanalysed {
		return diag.ReasonUnmodelled
	}
	return ""
}

// refuseTakenViewName applies the rule of a CREATE VIEW whose name a relation or, where
// the dialect refuses it, another object or an index already holds. IF NOT EXISTS makes
// the statement change nothing instead.
//
// Takes schema (*sqlmodel.Schema) which is the schema the view goes to.
// Takes key (string) which is the view's catalogue key.
// Takes mutation (*ast.CreateView) which holds the view definition.
//
// Returns bool which is true when the name is taken and the statement goes no further.
// Returns error which is the refusal, or nil when the statement changes nothing.
func (b *catalogueBuilder) refuseTakenViewName(schema *sqlmodel.Schema, key string, mutation *ast.CreateView) (bool, error) {
	if mutation.IfNotExists && (schema.Views[key] != nil || schema.Tables[key] != nil) {
		return true, nil
	}
	if schema.Tables[key] != nil || schema.Views[key] != nil && !mutation.Replaces {
		return true, duplicateObject(relationExistsFormat, qualifiedName(schema.Name, mutation.View.Name))
	}
	if schema.Views[key] != nil {
		return false, nil
	}
	if held, err := b.refuseOtherObjectName(schema, mutation.View.Name, dialect.ObjectView, mutation.IfNotExists); held {
		return true, err
	}
	return b.refuseIndexHeldRelationName(schema, mutation.View.Name, mutation.IndexScope, mutation.IfNotExists)
}

// definedViewColumns resolves the columns of a view's query and names them from its
// declared column list. Problems found resolving the query are reported against the view.
//
// Takes mutation (*ast.CreateView) which holds the view definition.
// Takes unanalysed (bool) which reports whether the defining query could not be analysed.
//
// Returns []sqlmodel.Column which holds the query's columns, or nil when the view has no
// definition.
// Returns diag.ResolutionReason which explains any gap in the view's columns.
// Returns error when the engine refuses the length of the declared column list.
func (b *catalogueBuilder) definedViewColumns(ctx context.Context, mutation *ast.CreateView, unanalysed bool) ([]sqlmodel.Column, diag.ResolutionReason, error) {
	if mutation.Definition == nil {
		return nil, queryColumnGap(mutation.Definition, unanalysed), nil
	}
	b.applyPendingColumnOverrides()
	columns, relation := b.resolveQueryColumns(ctx, mutation.Definition)
	if len(relation.Problems) == 0 && relation.ColumnsReason == "" {
		if err := starColumnListProblem(mutation, columns); err != nil {
			return nil, "", err
		}
	}
	b.reportViewProblems("view "+mutation.View.Name, relation.Problems)
	nameDeclaredColumns(columns, mutation.Columns)
	return columns, relation.ColumnsReason, nil
}

// starColumnListProblem compares the length of a view's declared column list with the
// columns its query gives once the catalogue has expanded a star in it, which the parser
// could not count. Every engine refuses more names than columns, and some fewer.
//
// Takes mutation (*ast.CreateView) which is the CREATE VIEW.
// Takes columns ([]sqlmodel.Column) which are the query's resolved columns.
//
// Returns error when the engine refuses the list's length.
func starColumnListProblem(mutation *ast.CreateView, columns []sqlmodel.Column) error {
	declared := len(mutation.Columns)
	if declared == 0 || mutation.UndeclaredColumns == ast.UndeclaredColumnsUnchecked ||
		!slices.ContainsFunc(mutation.Definition.OutputColumns, func(column ast.RawOutputColumn) bool { return column.IsStar }) {
		return nil
	}
	switch {
	case declared > len(columns):
		return refused(errViewColumnList,
			"the view's column list has more names than its query has columns (%d names, %d columns); the engine refuses the surplus names",
			declared, len(columns))
	case declared < len(columns) && mutation.UndeclaredColumns == ast.UndeclaredColumnsRefused:
		return refused(errViewColumnList,
			"the view's column list has fewer names than its query has columns (%d names, %d columns); the engine needs a name for every column",
			declared, len(columns))
	default:
		return nil
	}
}

// resolveQueryColumns types a stored query and copies the source overrides of its
// projected columns.
//
// Takes definition (*ast.RawQueryAnalysis) which holds the parsed query.
//
// Returns []sqlmodel.Column which holds the catalogue columns.
// Returns resolve.RelationTyping which holds the query outputs, gaps and diagnostics.
func (b *catalogueBuilder) resolveQueryColumns(
	ctx context.Context,
	definition *ast.RawQueryAnalysis,
) ([]sqlmodel.Column, resolve.RelationTyping) {
	if problem := resolve.ValidateAnalysis(definition); problem != nil {
		return nil, resolve.RelationTyping{Projection: resolve.Projection{}, Problems: []*resolve.Error{problem}, ColumnsReason: diag.ReasonUnmodelled}
	}
	typing := resolve.NewCatalogueResolver(b.bound, b.catalogue).ForQuery()
	relation := typing.TypeRelation(ctx, definition, typing.NewRootScope(resolve.ScopeKindQuery), nil)
	outputColumns := relation.Projection.Columns

	columns := make([]sqlmodel.Column, len(outputColumns))
	for index := range outputColumns {
		columns[index] = sqlmodel.NewColumn(outputColumns[index].Name, outputColumns[index].SQLType, outputColumns[index].Nullable)
		b.inheritColumnOverrides(&columns[index], &outputColumns[index])
	}
	return columns, relation
}

// inheritColumnOverrides copies source-column overrides onto an unchanged view
// projection.
//
// A cast to another SQL type inherits only the nullability override and the struct tags.
//
// Takes column (*sqlmodel.Column) which is the view column.
// Takes output (*sqlmodel.OutputColumn) which says where the column came from.
func (b *catalogueBuilder) inheritColumnOverrides(column *sqlmodel.Column, output *sqlmodel.OutputColumn) {
	source := b.catalogue.OriginColumn(output.Origin)
	if source == nil {
		return
	}
	column.FieldDeclarations = slices.Clone(source.FieldDeclarations)
	if !resolve.RestatesColumnType(output.SQLType, source.ValueType()) {
		return
	}
	column.Source = new(output.Origin)
	column.SQLTypeOverride = source.SQLTypeOverride
	column.Declaration = source.Declaration
	if source.NonNullElements != nil {
		column.NonNullElements = new(*source.NonNullElements)
	}
}

// reportViewProblems reports, at the CREATE VIEW or CREATE TABLE ...
//
// AS SELECT statement, every call in the query to a function the catalogue does not hold,
// and an analysis the dialect left with a nil node, which leaves the relation without the
// columns of its query. Other problems are left to the queries that read the relation.
//
// Takes viewName (string) which describes the relation, such as "view totals" or "table
// totals".
// Takes problems ([]*resolve.Error) which are the problems found resolving its columns.
func (b *catalogueBuilder) reportViewProblems(viewName string, problems []*resolve.Error) {
	for _, problem := range problems {
		if problem == nil || (problem.Code != diag.CodeUnknownFunction && problem.Code != diag.CodeInternalNilGuard) {
			continue
		}
		located := diagbuild.Located(
			b.statement.filename,
			diagbuild.TextSpan{Line: max(b.statement.line, 1), Column: 1, EndLine: 0, EndColumn: 0},
			problem.Code,
			problem.Severity,
			fmt.Sprintf("%s: %s", viewName, problem.Message),
			problem.Suggestion,
		)
		located.Subject = problem.Subject.Ref()
		b.statementDiagnostics = append(b.statementDiagnostics, located)
	}
}

// applyDropView removes a view from the catalogue. The views that read it are refused,
// dropped with it or broken as the engine's rule for a dropped table says.
//
// Takes mutation (*ast.DroppedRelation) which identifies the view to drop.
//
// Returns error when no view of the name exists and the statement did not say IF EXISTS,
// or the engine refuses to drop a view another view reads.
func (b *catalogueBuilder) applyDropView(mutation *ast.DroppedRelation) error {
	key := b.key(mutation.Relation.Name)
	schema := b.schemaHolding(mutation.Relation.Schema, func(candidate *sqlmodel.Schema) bool { return candidate.Views[key] != nil })
	if schema == nil {
		return missingDropTarget(mutation.IfExists, "view %s not found in schema %s", mutation.Relation.Name, b.searchedSchemas(mutation.Relation.Schema))
	}
	columns := b.recordColumns(schema.Name, schema.Views[key].Name)
	if err := b.checkDependentColumns(schema.Views[key].Name, columns, mutation.Cascade); err != nil {
		return err
	}
	if err := b.applyRelationDropToViews("view", mutation, schema.Name); err != nil {
		return err
	}
	if err := b.dropDependentColumns(columns); err != nil {
		return err
	}
	b.dropSource(sourceColumn(schema.Name, schema.Views[key].Name, ""))
	b.forgetView(schema.Views[key])
	delete(schema.Views, key)
	return nil
}

// padDeclaredColumns extends a view's resolved columns with the name-only columns the
// CREATE VIEW declares past them, and stands in for them all when none resolved.
//
// Takes columns ([]sqlmodel.Column) which are the resolved columns.
// Takes declared ([]sqlmodel.Column) which are the declared name-only columns.
//
// Returns []sqlmodel.Column which are the view's columns.
func padDeclaredColumns(columns, declared []sqlmodel.Column) []sqlmodel.Column {
	if columns == nil {
		return declared
	}
	if len(columns) >= len(declared) {
		return columns
	}
	merged := make([]sqlmodel.Column, len(declared))
	for index := range declared {
		if index < len(columns) {
			merged[index] = columns[index]
			if merged[index].Name == "" {
				merged[index].Name = declared[index].Name
			}
			continue
		}
		merged[index] = declared[index]
	}
	return merged
}

// nameDeclaredColumns gives a view's resolved columns, in order, the names the CREATE
// VIEW declares for them, and a column past the declared list keeps its own name.
//
// Takes columns ([]sqlmodel.Column) which are the resolved columns, renamed in place.
// Takes declared ([]sqlmodel.Column) which carry the declared names.
func nameDeclaredColumns(columns, declared []sqlmodel.Column) {
	for index := range min(len(columns), len(declared)) {
		if declared[index].Name != "" {
			columns[index].Name = declared[index].Name
		}
	}
}
