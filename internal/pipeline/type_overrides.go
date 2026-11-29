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

package pipeline

import (
	"fmt"
	"strings"

	cataloguebuilder "seagull.sh/seagull/internal/catalogue"
	"seagull.sh/seagull/internal/diag"
	"seagull.sh/seagull/internal/diagbuild"
	"seagull.sh/seagull/internal/fault"
	"seagull.sh/seagull/internal/gotypes"
	"seagull.sh/seagull/internal/resolve"
	"seagull.sh/seagull/internal/sqlmodel"
	"seagull.sh/seagull/internal/structtag"
)

// unmatchedElementTypes reports configured element policies with no matching SQL type.
//
// Takes catalogue (*sqlmodel.Catalogue) which resolves source columns and named types.
//
// Returns []diag.SourceError which lists warnings for unmatched overrides.
func (p *Analyser) unmatchedElementTypes(catalogue *sqlmodel.Catalogue) []diag.SourceError {
	var diagnostics []diag.SourceError
	for _, override := range p.typeNullability {
		diagnostics = p.checkTypeTarget(diagnostics, catalogue, override.SQLTypeName)
	}
	return diagnostics
}

// unmatchedTypeOverrides reports generation overrides for a SQL type the dialect does not
// recognise and no column in the catalogue uses.
//
// Takes catalogue (*sqlmodel.Catalogue) which holds the schema the overrides apply to.
//
// Returns []diag.SourceError which holds a Q061 warning for each such override.
func (p *Pipeline) unmatchedTypeOverrides(catalogue *sqlmodel.Catalogue) []diag.SourceError {
	var diagnostics []diag.SourceError
	for _, override := range p.typeOverrides {
		if override.SQLTypeName == "" || override.NonNullElements != nil {
			continue
		}
		diagnostics = p.checkTypeTarget(diagnostics, catalogue, override.SQLTypeName)
	}
	return diagnostics
}

// checkTypeTarget reports a SQL type name that matches neither a built-in nor a column.
//
// Takes diagnostics ([]diag.SourceError) which holds earlier findings.
// Takes catalogue (*sqlmodel.Catalogue) which resolves source columns and named types.
// Takes name (string) which names the configured SQL type.
//
// Returns []diag.SourceError which includes a warning when the type has no match.
func (p *Analyser) checkTypeTarget(diagnostics []diag.SourceError, catalogue *sqlmodel.Catalogue, name string) []diag.SourceError {
	element := innermostElement(resolve.DeclaredType(p.bound.Dialect.BuiltinTypes(), catalogue, name))
	if element.Category != sqlmodel.TypeCategoryUnknown || catalogueHoldsUnknownType(catalogue, element.EngineName) {
		return diagnostics
	}
	return append(diagnostics, diagbuild.Block("", 0, diag.CodeUnmatchedTypeOverride, diag.SeverityWarning, fmt.Sprintf(
		"type override for SQL type %q matches no type: the dialect knows no type %q and no column of the schema "+
			"has one, so the override changes nothing; name the type as the dialect spells it in a migration",
		name, element.EngineName)))
}

// innermostElement returns the type an array holds at its innermost depth, or the type
// itself when it is not an array.
//
// Takes sqlType (sqlmodel.SQLType) which is the type.
//
// Returns sqlmodel.SQLType which is the innermost element type.
func innermostElement(sqlType sqlmodel.SQLType) sqlmodel.SQLType {
	for depth := 0; depth < sqlmodel.MaxArrayDimensions && sqlType.Category == sqlmodel.TypeCategoryArray && sqlType.ElementType != nil; depth++ {
		sqlType = *sqlType.ElementType
	}
	return sqlType
}

// catalogueHoldsUnknownType reports whether a column of a table or a view has a type the
// dialect does not know by a name, alone or as the elements of an array.
//
// Takes catalogue (*sqlmodel.Catalogue) which holds the schema, or nil. A nil schema,
// table or view entry is passed over.
// Takes name (string) which is the type's name, compared regardless of case.
//
// Returns bool which is true when some column has such a type.
func catalogueHoldsUnknownType(catalogue *sqlmodel.Catalogue, name string) bool {
	if catalogue == nil {
		return false
	}
	for _, schema := range catalogue.Schemas {
		if schemaHoldsUnknownType(schema, name) {
			return true
		}
	}
	return false
}

// schemaHoldsUnknownType reports whether a column of one of a schema's tables or views
// has a type the dialect does not know by a name, alone or as the elements of an array.
//
// Takes schema (*sqlmodel.Schema) which holds the tables and views. Nil, and a nil table
// or view entry, is passed over.
// Takes name (string) which is the type's name, compared regardless of case.
//
// Returns bool which is true when some column has such a type.
func schemaHoldsUnknownType(schema *sqlmodel.Schema, name string) bool {
	if schema == nil {
		return false
	}
	for _, table := range schema.Tables {
		if table != nil && columnsHoldUnknownType(table.Columns, name) {
			return true
		}
	}
	for _, view := range schema.Views {
		if view != nil && columnsHoldUnknownType(view.Columns, name) {
			return true
		}
	}
	return false
}

// columnsHoldUnknownType reports whether one of the columns has a type the dialect does
// not know by a name, alone or as the elements of an array.
//
// Takes columns ([]sqlmodel.Column) which are the columns.
// Takes name (string) which is the type's name, compared regardless of case.
//
// Returns bool which is true when one has.
func columnsHoldUnknownType(columns []sqlmodel.Column, name string) bool {
	for index := range columns {
		element := innermostElement(columns[index].ValueType())
		if element.Category == sqlmodel.TypeCategoryUnknown && strings.EqualFold(element.EngineName, name) {
			return true
		}
	}
	return false
}

// TypeOverrideProblems checks the target, presence of an override and any struct tags.
//
// Takes override (*gotypes.TypeOverride) which holds the settings to validate.
//
// Returns []*fault.FieldError naming each invalid field. An empty field covers a choice
// involving multiple fields of one override.
func TypeOverrideProblems(override *gotypes.TypeOverride) []*fault.FieldError {
	var problems []*fault.FieldError
	refuse := func(field, rule string) {
		problems = append(problems, &fault.FieldError{Field: field, Rule: rule, Err: fault.ErrInvalidConfig})
	}
	if override == nil {
		return []*fault.FieldError{{Field: "", Rule: "is required", Err: fault.ErrInvalidConfig}}
	}
	if (override.SQLTypeName == "") == (override.Column == "") {
		refuse("", "set exactly one of sql and column")
	}
	if override.Column != "" {
		if _, err := cataloguebuilder.ParseColumnReference(override.Column); err != nil {
			refuse("Column", fmt.Sprintf("%q must be table.column or schema.table.column", override.Column))
		}
	}
	if override.GoName == "" && override.NonNullElements == nil && len(override.StructTags) == 0 {
		refuse("", "go, non_null_elements or struct_tags is required")
	}
	if err := structtag.CheckAll(override.StructTags); err != nil {
		refuse("StructTags", err.Error())
	}
	if override.SQLTypeName != "" && len(override.StructTags) > 0 {
		refuse("StructTags", "can only be set on a column override")
	}
	return problems
}
