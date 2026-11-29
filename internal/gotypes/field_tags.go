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
	"iter"
	"maps"
	"slices"
	"strings"

	cataloguebuilder "seagull.sh/seagull/internal/catalogue"
	"seagull.sh/seagull/internal/diag"
	"seagull.sh/seagull/internal/diagbuild"
	"seagull.sh/seagull/internal/sqlmodel"
	"seagull.sh/seagull/internal/structtag"
)

// FieldTags holds the validated tags for schema columns and query result declarations.
type FieldTags struct {
	// Columns uses catalogue names so the emitter's private copy keeps the same tags.
	Columns map[sqlmodel.ColumnOrigin]map[string]string

	// Outputs holds query-local declarations keyed by the analysed query and output index.
	Outputs map[*sqlmodel.AnalysedQuery]map[int]map[string]string
}

// readSchemaFields interprets historical and directly supplied field declarations once,
// keeping error locations even for a column a later migration drops.
//
// Takes catalogue (*sqlmodel.Catalogue) which contains the schema declarations.
// Takes configured ([]TypeOverride) which lists the configured overrides.
//
// Returns []diag.SourceError which lists invalid declarations.
func (o *Overlay) readSchemaFields(catalogue *sqlmodel.Catalogue, configured []TypeOverride) []diag.SourceError {
	if catalogue == nil {
		return nil
	}
	reader := fieldReader{parsed: make(map[sqlmodel.FieldDeclaration]map[string]string), diagnostics: nil}
	for _, declaration := range catalogue.FieldDeclarations {
		reader.read(declaration, "")
	}
	base := configuredFields(catalogue, configured)
	for origin, column := range orderedFields(catalogue) {
		for _, declaration := range column.FieldDeclarations {
			if tags := reader.read(declaration, origin.Table.Name+"."+origin.Column); len(tags) > 0 {
				base[column] = mergeFieldTags(base[column], tags)
			}
		}
	}
	if len(base) == 0 {
		return reader.diagnostics
	}
	o.Fields.Columns = make(map[sqlmodel.ColumnOrigin]map[string]string)
	resolved := make(map[*sqlmodel.Column]bool)
	for origin, column := range orderedFields(catalogue) {
		inheritFieldTags(catalogue, column, base, resolved)
		if len(base[column]) != 0 {
			o.Fields.Columns[origin] = base[column]
		}
	}
	return reader.diagnostics
}

// fieldReader validates each located declaration once, even where several views inherit
// it or its column no longer exists.
type fieldReader struct {
	// parsed caches parsed tags by field declaration.
	parsed map[sqlmodel.FieldDeclaration]map[string]string

	// diagnostics collects invalid field tag diagnostics.
	diagnostics []diag.SourceError
}

// read returns the validated tags and records a source diagnostic on the first failure.
//
// Takes declaration (sqlmodel.FieldDeclaration) which holds the field's tag declaration.
// Takes fallback (string) which supplies the default diagnostic location.
//
// Returns map[string]string which holds the parsed field tags.
func (r *fieldReader) read(declaration sqlmodel.FieldDeclaration, fallback string) map[string]string {
	if value, seen := r.parsed[declaration]; seen {
		return value
	}
	value, err := structtag.Parse(declaration.Text)
	r.parsed[declaration] = value
	if err != nil {
		target := declaration.Target
		if target == "" {
			target = fallback
		}
		r.diagnostics = append(r.diagnostics, diagbuild.NewErrorBuilder(declaration.Filename).At(declaration.Span,
			diag.CodeInvalidKeywordArgumentValue, fmt.Sprintf("struct_tags for %s: %s", target, err)))
	}
	return value
}

// inheritFieldTags carries configured tags from the definition a column inherits. Walking
// each source once also bounds cyclic or deep external catalogues.
//
// Takes catalogue (*sqlmodel.Catalogue) which contains the schema declarations.
// Takes column (*sqlmodel.Column) which identifies the schema column.
// Takes fields (map[*sqlmodel.Column]map[string]string) which holds field tags by column.
// Takes visited (map[*sqlmodel.Column]bool) which tracks columns already traversed.
func inheritFieldTags(catalogue *sqlmodel.Catalogue, column *sqlmodel.Column, fields map[*sqlmodel.Column]map[string]string, visited map[*sqlmodel.Column]bool) {
	var path []*sqlmodel.Column
	for column != nil && !visited[column] {
		visited[column] = true
		if column.Source == nil {
			break
		}
		path = append(path, column)
		column = catalogue.OriginColumn(*column.Source)
	}
	for _, derived := range slices.Backward(path) {
		fields[derived] = mergeFieldTags(fields[catalogue.OriginColumn(*derived.Source)], fields[derived])
	}
}

// configuredFields applies the earliest configured value for each tag key, including the
// inherited columns of partitions.
//
// Takes catalogue (*sqlmodel.Catalogue) which contains the schema declarations.
// Takes configured ([]TypeOverride) which lists the configured overrides.
//
// Returns map[*sqlmodel.Column]map[string]string which maps schema columns to their
// configured tags.
func configuredFields(catalogue *sqlmodel.Catalogue, configured []TypeOverride) map[*sqlmodel.Column]map[string]string {
	fields := make(map[*sqlmodel.Column]map[string]string)
	var names []string
	var tags []map[string]string
	for _, override := range configured {
		if override.Column != "" && len(override.StructTags) != 0 {
			names = append(names, override.Column)
			tags = append(tags, override.StructTags)
		}
	}
	cataloguebuilder.ColumnTargets(catalogue, names, func(index int, column *sqlmodel.Column) {
		fields[column] = mergeFieldTags(tags[index], fields[column])
	})
	return fields
}

// orderedFields yields table and view columns in stable catalogue order.
//
// Takes catalogue (*sqlmodel.Catalogue) which contains the schema declarations.
//
// Returns iter.Seq2[sqlmodel.ColumnOrigin, *sqlmodel.Column] which yields column origins
// and columns in schema order.
func orderedFields(catalogue *sqlmodel.Catalogue) iter.Seq2[sqlmodel.ColumnOrigin, *sqlmodel.Column] {
	return func(yield func(sqlmodel.ColumnOrigin, *sqlmodel.Column) bool) {
		for relation, columns := range catalogue.RelationColumns() {
			for index := range columns {
				if !yield(sqlmodel.ColumnOrigin{Table: relation, Column: columns[index].Name}, &columns[index]) {
					return
				}
			}
		}
	}
}

// ReadQueryFields interprets query-local annotations at their original source spans. A
// later annotation for a column replaces its earlier query-local tag list.
//
// Takes query (*sqlmodel.AnalysedQuery) which supplies the query being generated.
// Takes declarations ([]sqlmodel.FieldDeclaration) which lists field declarations in
// query order.
//
// Returns []diag.SourceError which lists invalid declarations.
func (o *Overlay) ReadQueryFields(query *sqlmodel.AnalysedQuery, declarations []sqlmodel.FieldDeclaration) []diag.SourceError {
	var diagnostics []diag.SourceError
	for _, declaration := range declarations {
		tags, err := structtag.Parse(declaration.Text)
		if err != nil {
			diagnostics = append(diagnostics, diagbuild.NewErrorBuilder(declaration.Filename).At(declaration.Span,
				diag.CodeInvalidKeywordArgumentValue, fmt.Sprintf("struct_tags for column %q: %s", declaration.Target, err)))
			continue
		}
		if query == nil {
			continue
		}
		index := slices.IndexFunc(query.OutputColumns, func(column sqlmodel.OutputColumn) bool { return strings.EqualFold(column.Name, declaration.Target) })
		if index >= 0 {
			if o.Fields.Outputs == nil {
				o.Fields.Outputs = make(map[*sqlmodel.AnalysedQuery]map[int]map[string]string)
			}
			if o.Fields.Outputs[query] == nil {
				o.Fields.Outputs[query] = make(map[int]map[string]string)
			}
			o.Fields.Outputs[query][index] = tags
		}
	}
	return diagnostics
}

// OutputFieldTags combines a result's own tags with the tags of its source column.
//
// Takes query (*sqlmodel.AnalysedQuery) which supplies the query being generated.
// Takes index (int) which selects the column by position.
// Takes inherited (map[string]string) which holds tags inherited from the source column.
//
// Returns map[string]string which holds the tags for the selected output column.
func (f *FieldTags) OutputFieldTags(query *sqlmodel.AnalysedQuery, index int, inherited map[string]string) map[string]string {
	return mergeFieldTags(inherited, f.Outputs[query][index])
}

// mergeFieldTags combines field declarations in increasing precedence.
//
// Takes base (map[string]string) which supplies the inherited tags.
// Takes own (map[string]string) which supplies tags declared on the field.
//
// Returns map[string]string which contains both sets of tags, with own taking precedence.
func mergeFieldTags(base, own map[string]string) map[string]string {
	if len(base) == 0 {
		return own
	}
	if len(own) == 0 {
		return base
	}
	values := maps.Clone(base)
	maps.Copy(values, own)
	return values
}
