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

package analyse

import (
	"slices"
	"strings"

	"seagull.sh/seagull/internal/diagbuild"
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/directive"
	"seagull.sh/seagull/internal/sqlanalysis"
	"seagull.sh/seagull/internal/sqlfile"
	"seagull.sh/seagull/internal/sqllex"
	"seagull.sh/seagull/internal/sqlmodel"
)

// queryFacts retains resolved facts and maps the parser's item and placeholder spans into
// the containing file while the statement offset is known.
//
// Takes query (*sqlmodel.AnalysedQuery) which holds the resolved query.
// Takes raw (*ast.RawQueryAnalysis) which holds its parsed spans.
// Takes block (sqlfile.QueryBlock) which holds the tokenised source.
// Takes location (statementLocation) which maps offsets to file positions.
//
// Returns *sqlanalysis.Query which holds the SQL product.
func queryFacts(query *sqlmodel.AnalysedQuery, raw *ast.RawQueryAnalysis, block sqlfile.QueryBlock, location statementLocation) *sqlanalysis.Query {
	facts := &sqlanalysis.Query{
		Name:            query.Name,
		DirectiveLine:   query.Line,
		GroupByKey:      query.GroupByKey,
		Description:     query.Description,
		Filename:        query.Filename,
		SQL:             query.SQL,
		Statement:       statementKeyword(raw, block, location),
		Command:         query.Command,
		Span:            location.statement,
		Projections:     nil,
		OutputItems:     nil,
		Placeholders:    nil,
		Parameters:      query.Parameters,
		OutputColumns:   query.OutputColumns,
		AllowedColumns:  query.AllowedColumns,
		ResultShape:     query.ResultShape,
		RowShape:        query.RowShape,
		ReadsResultRows: query.ReadsResultRows,
		ReadOnly:        query.ReadOnly,
		IsDynamic:       query.IsDynamic,
		DynamicRuntime:  query.DynamicRuntime,
		Optional:        query.Optional,
		Complete:        query.Complete,
	}
	items := raw.Spans.ProjectionItems
	if raw.HasReturning {
		items = raw.Spans.ReturningItems
	}
	if len(items) > 0 {
		facts.Projections = make([]diagbuild.TextSpan, len(items))
		for index, item := range items {
			facts.Projections[index] = location.lines.Span(location.offset+item.Span.Start, location.offset+item.Span.End)
		}
	}
	if len(raw.Spans.Placeholders) > 0 {
		facts.Placeholders = make([]sqlanalysis.Placeholder, len(raw.Spans.Placeholders))
		for index, item := range raw.Spans.Placeholders {
			facts.Placeholders[index] = sqlanalysis.Placeholder{Name: item.Name, Number: item.Number, Span: location.lines.Span(location.offset+item.Span.Start, location.offset+item.Span.End)}
		}
	}
	return facts
}

// statementKeyword returns the principal statement keyword from the parsed statement or,
// for a simple statement, its first keyword. The body of a WITH statement is identified
// by the parsed data change or select list.
//
// Takes raw (*ast.RawQueryAnalysis) which identifies the parsed operation.
// Takes block (sqlfile.QueryBlock) which holds the tokenised source.
// Takes location (statementLocation) which identifies the parsed statement.
//
// Returns string which is the SQL keyword, or empty where the dialect did not identify
// it.
func statementKeyword(raw *ast.RawQueryAnalysis, block sqlfile.QueryBlock, location statementLocation) string {
	for _, token := range block.Tokens() {
		if token.Start < location.offset || token.Kind.IsNoise() || token.Raw == "(" {
			continue
		}
		if token.IsWord("WITH") {
			return withStatementKeyword(raw, location)
		}
		if token.Kind == sqllex.KindWord {
			return strings.ToUpper(token.Raw)
		}
		break
	}
	return ""
}

// withStatementKeyword identifies the principal operation underneath a WITH clause.
//
// Takes raw (*ast.RawQueryAnalysis) which holds fallback operation and projection facts.
// Takes location (statementLocation) which contains the dialect's parsed statement.
//
// Returns string which names the operation when known.
func withStatementKeyword(raw *ast.RawQueryAnalysis, location statementLocation) string {
	if parsed, ok := location.statements[len(location.statements)-1].Raw.(ast.StatementClassifier); ok {
		if keyword := parsed.PrincipalKeyword(); keyword != "" {
			return keyword
		}
	}
	if raw.DataChange != 0 {
		return raw.DataChange.String()
	}
	if raw.Spans.Projection.End > raw.Spans.Projection.Start {
		return "SELECT"
	}
	return ""
}

// recordDeclarations retains the original SQL declarations even if the block fails.
//
// Takes directiveBlock (*directive.DirectiveBlock) which contains the query header's
// declarations.
func (facts *BlockFacts) recordDeclarations(directiveBlock *directive.DirectiveBlock) {
	if facts != nil && directiveBlock != nil {
		facts.Declarations = directiveBlock.TypeDeclarations
		facts.FieldDeclarations = directiveBlock.FieldDeclarations
	}
}

// recordParameterTypes retains every parameter's original SQL type when a parameter has
// an element type or struct fields.
//
// Takes parameters ([]sqlmodel.QueryParameter) which holds the resolved parameters in
// binding order.
func (facts *BlockFacts) recordParameterTypes(parameters []sqlmodel.QueryParameter) {
	if facts != nil && slices.ContainsFunc(parameters, func(p sqlmodel.QueryParameter) bool {
		return p.SQLType.ElementType != nil || len(p.SQLType.StructFields) > 0
	}) {
		facts.ParameterTypes = make([]sqlmodel.SQLType, len(parameters))
		for index := range parameters {
			facts.ParameterTypes[index] = parameters[index].SQLType
		}
	}
}

// recordQuery records the parsed query and the origins of its output items.
//
// Takes query (*sqlmodel.AnalysedQuery) which contains the resolved SQL query.
// Takes rawAnalysis (*ast.RawQueryAnalysis) which contains the parsed expression and
// parameter spans.
// Takes block (sqlfile.QueryBlock) which contains the query's tokens and source.
// Takes location (statementLocation) which maps statement offsets into the query file.
// Takes origins ([]int) which maps output columns to their select-list items.
func (facts *BlockFacts) recordQuery(query *sqlmodel.AnalysedQuery, rawAnalysis *ast.RawQueryAnalysis, block sqlfile.QueryBlock, location statementLocation, origins []int) {
	if facts != nil {
		facts.Query = queryFacts(query, rawAnalysis, block, location)
		facts.Query.OutputItems = origins
	}
}
