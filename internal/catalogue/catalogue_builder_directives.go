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
	"strings"

	"seagull.sh/seagull/internal/diag"
	"seagull.sh/seagull/internal/diagbuild"
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/directive"
	"seagull.sh/seagull/internal/directive/syntax"
	"seagull.sh/seagull/internal/sqlmodel"
)

// readColumnDirectives reads column names, destination types and struct tags from
// migration directives.
//
// Takes overrides ([]syntax.MigrationColumnOverride) which are the directives.
// Takes filename (string) which names the source file.
//
// Returns []columnDirective which holds one read directive per override, in order.
func (b *catalogueBuilder) readColumnDirectives(overrides []syntax.MigrationColumnOverride, filename string) []columnDirective {
	if len(overrides) == 0 {
		return nil
	}
	directives := make([]columnDirective, len(overrides))
	for index := range overrides {
		override := &overrides[index]
		read := &directives[index]
		read.override = override
		read.schema, read.table, read.column, read.named = b.columnDirectiveNames(override)
		if override.StructTags != "" {
			read.field = &sqlmodel.FieldDeclaration{Target: override.Table + "." + override.Column, Text: override.StructTags,
				Filename: filename, Span: override.StructTagsSpan}
		}
		if override.GoType != "" {
			read.declaration = &sqlmodel.TypeDeclaration{Target: override.Table + "." + override.Column,
				Text: override.GoType, Filename: filename, Span: override.GoTypeSpan}
		}
	}
	return directives
}

// columnDirectiveNames folds unquoted identifiers in a column directive and preserves
// quoted spellings.
//
// Takes override (*syntax.MigrationColumnOverride) which is the directive.
//
// Returns string which is the canonical schema name, or empty for none.
// Returns string which is the canonical table name.
// Returns string which is the canonical column name.
// Returns bool which is false when the name does not read as a column of a table.
func (b *catalogueBuilder) columnDirectiveNames(override *syntax.MigrationColumnOverride) (schema, table, column string, named bool) {
	parts, split := syntax.SplitQualifiedName(override.Table + "." + override.Column)
	if !split || len(parts) < 2 {
		return "", "", "", false
	}
	names := make([]string, len(parts))
	for position, part := range parts {
		names[position] = b.catalogue.Identifiers.Fold(part.Name, part.Quoted)
	}
	if len(names) > 2 {
		schema = names[0]
	}
	return schema, names[len(names)-2], names[len(names)-1], true
}

// applyMigrationColumnOverrides applies migration directives to named catalogue columns.
//
// A missing column produces Q037 on the directive's line, with a suggested spelling when
// one is available.
//
// Takes directives ([]columnDirective) which are the migration's column directives.
// Takes filename (string) which identifies the file for diagnostic messages.
//
// Returns []diag.SourceError which holds any override diagnostics, nil when none.
func (b *catalogueBuilder) applyMigrationColumnOverrides(directives []columnDirective, filename string) []diag.SourceError {
	if len(directives) == 0 {
		return nil
	}

	var knownColumns []string
	errorBuilder := diagbuild.NewErrorBuilder(filename)

	var diagnostics []diag.SourceError
	for index := range directives {
		read := &directives[index]
		override := read.override
		column := b.columnDirectiveTarget(read)
		if column == nil {
			if knownColumns == nil {
				knownColumns = collectKnownTableColumns(b.catalogue, b.directiveColumnName)
			}
			line := max(override.GoTypeSpan.Line, 1)
			diagnostics = append(diagnostics, errorBuilder.UnknownOverrideMigrationColumn(
				diagbuild.TextSpan{Line: line, Column: 1, EndLine: line, EndColumn: 1},
				b.prefixes.Qualify(directive.RoleColumn),
				override.Table+"."+override.Column,
				knownColumns,
			))
			continue
		}
		if read.field != nil {
			b.catalogue.FieldDeclarations = append(b.catalogue.FieldDeclarations, *read.field)
		}
		applyColumnDirective(column, read)
		if read.declaration != nil {
			b.catalogue.TypeDeclarations = append(b.catalogue.TypeDeclarations, *read.declaration)
		}
	}
	return diagnostics
}

// applyPendingColumnOverrides applies migration and configured overrides to existing
// columns before views inherit their declarations.
//
// Migration directives are checked after the migration has been applied. Configured
// overrides are checked after all migrations.
func (b *catalogueBuilder) applyPendingColumnOverrides() {
	for index := range b.pendingColumnDirectives {
		read := &b.pendingColumnDirectives[index]
		if column := b.columnDirectiveTarget(read); column != nil {
			applyColumnDirective(column, read)
		}
	}
	for index := range b.columnOverrides {
		configured := &b.columnOverrides[index]
		if column := findReferencedColumn(b.catalogue, configured.reference); column != nil {
			applyColumnTypeOverride(column, configured.override)
		}
	}
}

// columnDirectiveTarget finds the column a migration column directive names.
//
// Takes read (*columnDirective) which is the directive.
//
// Returns *sqlmodel.Column which aliases the catalogue's column, or nil when there is
// none.
func (b *catalogueBuilder) columnDirectiveTarget(read *columnDirective) *sqlmodel.Column {
	if !read.named {
		return nil
	}
	return b.catalogue.FindColumn(read.schema, read.table, read.column)
}

// directiveColumnName formats a column name for a migration directive, quoting names that
// would otherwise fold differently or fail to parse as identifiers.
//
// Takes name (string) which is a canonical name.
//
// Returns string which is the name as a directive writes it.
func (b *catalogueBuilder) directiveColumnName(name string) string {
	if b.catalogue.Identifiers.Fold(name, false) == name && isPlainIdentifier(name) {
		return name
	}
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

// columnDirective holds a migration directive's folded column name, Go type and struct
// tags.
type columnDirective struct {
	// override is the directive as the migration writes it.
	override *syntax.MigrationColumnOverride

	// declaration holds the destination spelling and source range.
	declaration *sqlmodel.TypeDeclaration

	// field holds the source annotation and its position, when present.
	field *sqlmodel.FieldDeclaration

	// schema is the canonical name of the schema the directive names, or empty for none.
	schema string

	// table is the canonical name of the table the directive names.
	table string

	// column is the canonical name of the column the directive names.
	column string

	// named reports whether the directive's name reads as a column of a table.
	named bool
}

// configuredColumnOverride holds a parsed column reference and its configured
// destination.
type configuredColumnOverride struct {
	// reference names the column.
	reference ColumnReference

	// override is the configured override.
	override sqlmodel.ColumnOverride
}

// collectKnownTableColumns walks every schema's tables in the catalogue and produces the
// full list of table.column references, each name written by render. The result serves as
// the Levenshtein candidate set for Q037.
//
// Takes catalogue (*sqlmodel.Catalogue) which holds the schemas to walk.
// Takes render (func(string) string) which writes a table or column name as the
// suggestion shows it.
//
// Returns []string which is the sorted list of table.column references.
func collectKnownTableColumns(catalogue *sqlmodel.Catalogue, render func(string) string) []string {
	if catalogue == nil {
		return nil
	}
	var known []string
	for _, schema := range catalogue.Schemas {
		if schema == nil {
			continue
		}
		for _, table := range schema.Tables {
			if table == nil {
				continue
			}
			for columnIndex := range table.Columns {
				known = append(known, render(table.Name)+"."+render(table.Columns[columnIndex].Name))
			}
		}
	}

	slices.Sort(known)
	return known
}

// applyColumnDirective sets what a migration column directive declares on its column, its
// struct tags over those already there key by key. A go_type the generator cannot write
// is not set.
//
// Takes column (*sqlmodel.Column) which receives the overrides.
// Takes read (*columnDirective) which is the directive, read once.
func applyColumnDirective(column *sqlmodel.Column, read *columnDirective) {
	if read.override.SQLType != "" {
		column.SQLTypeOverride = read.override.SQLType
	}
	if read.override.Nullable != nil {
		column.NullableOverride = new(*read.override.Nullable)
		column.Nullable = *read.override.Nullable
	}
	if read.override.NonNullElements != nil {
		column.NonNullElements = new(*read.override.NonNullElements)
	}
	if read.field != nil && !slices.Contains(column.FieldDeclarations, *read.field) {
		column.FieldDeclarations = append(column.FieldDeclarations, *read.field)
	}
	if read.declaration != nil {
		column.Declaration = read.declaration
	}
}

// applyMigrationReadOnlyOverride sets the data access level of a CREATE FUNCTION mutation
// made by a statement a read-only directive precedes.
//
// Takes mutation (*ast.SchemaChange) which is the mutation to update.
// Takes readOnly (*bool) which is the directive's value, or nil when no directive
// precedes the statement.
func applyMigrationReadOnlyOverride(mutation *ast.SchemaChange, readOnly *bool) {
	if readOnly == nil || mutation == nil {
		return
	}
	operation, ok := mutation.Op.(*ast.CreateFunction)
	if !ok {
		return
	}
	if operation.Function == nil || operation.Function.Function == nil {
		return
	}
	if *readOnly {
		operation.Function.DataAccess = sqlmodel.DataAccessReadOnly
	} else {
		operation.Function.DataAccess = sqlmodel.DataAccessModifiesData
	}
}

// readConfiguredColumnOverrides collects usable column references and Go destinations.
// Invalid overrides are reported after migration replay.
//
// Takes overrides ([]sqlmodel.ColumnOverride) which are the configured overrides.
//
// Returns []configuredColumnOverride which holds the usable column overrides, in order.
func readConfiguredColumnOverrides(overrides []sqlmodel.ColumnOverride) []configuredColumnOverride {
	var configured []configuredColumnOverride
	for _, override := range overrides {
		if override.Column == "" {
			continue
		}
		reference, err := ParseColumnReference(override.Column)
		if err != nil {
			continue
		}
		configured = append(configured, configuredColumnOverride{reference: reference, override: override})
	}
	return configured
}
