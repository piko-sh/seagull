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
	"slices"

	cataloguebuilder "seagull.sh/seagull/internal/catalogue"
	"seagull.sh/seagull/internal/diag"
	"seagull.sh/seagull/internal/gotypes"
	"seagull.sh/seagull/internal/sqlmodel"
)

// applyConfiguredDestinations binds generation options to columns in a private copy of
// the SQL catalogue. Queries retain their own declarations over their sources' defaults.
//
// Takes analysed (*analysis) which contains the SQL analysis for generation.
//
// Returns []diag.SourceError which lists problems applying the overrides.
func (p *Pipeline) applyConfiguredDestinations(analysed *analysis) []diag.SourceError {
	settings := gotypes.ColumnSettings(p.typeOverrides)
	if len(settings) == 0 {
		return nil
	}
	catalogue := cataloguebuilder.Clone(analysed.catalogue)
	diagnostics := cataloguebuilder.ApplyColumnTypeOverrides(catalogue, settings)
	analysed.catalogue = catalogue
	inherited := make(map[*sqlmodel.Column]bool)
	for _, columns := range catalogue.RelationColumns() {
		inheritDestinations(catalogue, columns, inherited)
	}
	for index, query := range analysed.queries {
		applyQueryDestinations(catalogue, query, analysed.facts[index].InheritedColumns)
	}
	return diagnostics
}

// applyQueryDestinations prepares a query's generation copy from its SQL column origins.
//
// Takes catalogue (*sqlmodel.Catalogue) which resolves source columns and named types.
// Takes query (*sqlmodel.AnalysedQuery) which contains the resolved SQL query.
// Takes inheritedColumns ([]int) which identifies output columns eligible to inherit
// their source declaration.
func applyQueryDestinations(catalogue *sqlmodel.Catalogue, query *sqlmodel.AnalysedQuery, inheritedColumns []int) {
	query.OutputColumns = slices.Clone(query.OutputColumns)
	for _, index := range inheritedColumns {
		output := &query.OutputColumns[index]
		if source := catalogue.OriginColumn(output.Origin); source != nil && output.Declaration == nil {
			output.Declaration = source.Declaration
		}
	}
	query.Parameters = slices.Clone(query.Parameters)
	for i := range query.Parameters {
		parameter := &query.Parameters[i]
		if source := catalogue.OriginColumn(parameter.Origin); parameter.Declaration == nil && source != nil {
			parameter.Declaration = source.Declaration
		}
	}
}

// inheritDestinations propagates the first explicit declaration along each copied
// column's source chain.
//
// A cycle without a declaration leaves the destination unset.
//
// Takes catalogue (*sqlmodel.Catalogue) which resolves source columns and named types.
// Takes columns ([]sqlmodel.Column) which holds the columns to update.
// Takes visited (map[*sqlmodel.Column]bool) which records columns already visited across
// source chains.
func inheritDestinations(catalogue *sqlmodel.Catalogue, columns []sqlmodel.Column, visited map[*sqlmodel.Column]bool) {
	for index := range columns {
		var path []*sqlmodel.Column
		source := &columns[index]
		for source != nil && source.Declaration == nil && source.Source != nil && !visited[source] {
			visited[source] = true
			path = append(path, source)
			source = catalogue.OriginColumn(*source.Source)
		}
		if source == nil || source.Declaration == nil {
			continue
		}
		for _, column := range path {
			column.Declaration = source.Declaration
		}
	}
}
