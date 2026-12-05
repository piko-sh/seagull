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

package gotypes

import (
	"fmt"
	"slices"
	"strings"

	"seagull.sh/seagull/internal/diag"
	"seagull.sh/seagull/internal/diagbuild"
	"seagull.sh/seagull/internal/gogen/goast"
	"seagull.sh/seagull/internal/gomodel"
	"seagull.sh/seagull/internal/sqllex"
	"seagull.sh/seagull/internal/sqlmodel"
)

// Overlay holds a run's parsed destinations for schema and query declarations.
type Overlay struct {
	// Fields holds the evaluated field declarations.
	Fields FieldTags

	// Declarations holds types contributed by schema and configuration declarations.
	Declarations map[sqlmodel.TypeDeclaration]*gomodel.GoType

	// Queries holds query-specific result columns by ordinal.
	Queries QueryOverrides
}

// Destination returns the parsed type supplied by a schema declaration.
//
// Takes declaration (*sqlmodel.TypeDeclaration) which holds the text and location, or
// nil.
//
// Returns *gomodel.GoType which is the overridden type, or nil for the default mapping.
func (o *Overlay) Destination(declaration *sqlmodel.TypeDeclaration) *gomodel.GoType {
	if declaration == nil || o == nil {
		return nil
	}
	return o.Declarations[*declaration]
}

// ReadSchema parses the declarations encountered while replaying a schema and the
// configured type overrides. The resulting types are shared by all their projections.
//
// Takes catalogue (*sqlmodel.Catalogue) which holds declarations in replay order.
// Takes configured ([]TypeOverride) which holds overrides in configuration order.
//
// Returns []diag.SourceError which reports a destination the generator cannot use.
func (o *Overlay) ReadSchema(catalogue *sqlmodel.Catalogue, configured []TypeOverride) []diag.SourceError {
	diagnostics := o.readSchemaFields(catalogue, configured)
	diagnostics = append(diagnostics, o.readConfigured(configured)...)
	for _, decl := range schemaDeclarations(catalogue) {
		if _, read := o.Declarations[decl]; read {
			continue
		}
		value, reason := ParseGoTypeOverride(decl.Text)
		o.Declarations[decl] = value
		if reason != "" {
			diagnostics = append(diagnostics, diagbuild.NewErrorBuilder(decl.Filename).At(decl.Span, diag.CodeUnusableGoTypeOverride,
				fmt.Sprintf("migration go_type override %q for %s is unusable: %s", decl.Text, decl.Target, reason)))
		}
	}
	return diagnostics
}

// QueryOverrides maps a query and a result column's index to its declared destination.
type QueryOverrides map[*sqlmodel.AnalysedQuery]map[int]sqlmodel.TypeDeclaration

// ReadQuery parses the declarations for one query, including a block whose SQL could not
// be analysed. A repeated declaration of a column uses the last valid one.
//
// Takes query (*sqlmodel.AnalysedQuery) which supplies the result columns, or nil.
// Takes declarations ([]sqlmodel.TypeDeclaration) which holds the source text and spans.
//
// Returns []diag.SourceError which reports unusable types at their original values.
func (o *Overlay) ReadQuery(query *sqlmodel.AnalysedQuery, declarations []sqlmodel.TypeDeclaration) []diag.SourceError {
	var diagnostics []diag.SourceError
	for _, declaration := range declarations {
		goType, problem := ParseGoTypeOverride(declaration.Text)
		if problem != "" {
			diagnostics = append(diagnostics, diagbuild.NewErrorBuilder(declaration.Filename).At(declaration.Span,
				diag.CodeUnusableGoTypeOverride, fmt.Sprintf("go_type %q for column %q is unusable: %s",
					sqllex.Excerpt(declaration.Text, maxGoTypeLength), declaration.Target, problem)))
			continue
		}
		o.Declarations[declaration] = goType
		if query == nil {
			continue
		}
		for index := range query.OutputColumns {
			if strings.EqualFold(query.OutputColumns[index].Name, declaration.Target) {
				if o.Queries[query] == nil {
					o.Queries[query] = make(map[int]sqlmodel.TypeDeclaration)
				}
				o.Queries[query][index] = declaration
				break
			}
		}
	}
	return diagnostics
}

// schemaDeclarations includes DDL history and direct schema source declarations.
//
// Takes catalogue (*sqlmodel.Catalogue) which contains the schema declarations.
//
// Returns []sqlmodel.TypeDeclaration which lists type declarations on schema columns.
func schemaDeclarations(catalogue *sqlmodel.Catalogue) []sqlmodel.TypeDeclaration {
	if catalogue == nil {
		return nil
	}
	values := slices.Clone(catalogue.TypeDeclarations)
	for _, columns := range catalogue.RelationColumns() {
		for index := range columns {
			if decl := columns[index].Declaration; decl != nil {
				values = append(values, *decl)
			}
		}
	}
	return values
}

// Output returns the declared destination of a query result before package localisation.
//
// Takes query (*sqlmodel.AnalysedQuery) which supplies the query being generated.
// Takes index (int) which selects the column by position.
//
// Returns *gomodel.GoType which holds the output override, or is nil when none applies.
func (o *Overlay) Output(query *sqlmodel.AnalysedQuery, index int) *gomodel.GoType {
	if o == nil {
		return nil
	}
	if declaration, ok := o.Queries[query][index]; ok {
		return o.Destination(&declaration)
	}
	return o.Destination(query.OutputColumns[index].Declaration)
}

// readConfigured parses and validates destinations declared by the generation host.
//
// Takes configured ([]TypeOverride) which lists the configured overrides.
//
// Returns []diag.SourceError which lists invalid declarations.
func (o *Overlay) readConfigured(configured []TypeOverride) []diag.SourceError {
	var diagnostics []diag.SourceError
	for _, override := range configured {
		if diagnostic, unusable := UnusableTypeOverride(override); unusable {
			if decl := override.columnDeclaration(); decl != nil {
				o.Declarations[*decl] = nil
			}
			diagnostics = append(diagnostics, diagnostic)
			continue
		}
		if declaration := override.columnDeclaration(); declaration != nil {
			o.Declarations[*declaration] = new(goast.WrittenGoType(override.GoPackage, override.GoName))
		}
	}
	return diagnostics
}
