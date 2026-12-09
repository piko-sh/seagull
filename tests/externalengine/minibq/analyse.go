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

package minibq

import (
	"seagull.sh/seagull/sdk/dialect"
	"seagull.sh/seagull/sdk/dialect/dialect_ast"
	"seagull.sh/seagull/sdk/dialect/dialect_kit"
)

// parameterNumbers numbers each distinct parameter name of a statement in the order the
// names first appear, from one.
type parameterNumbers map[string]int

// number finds or assigns a parameter number in order of first appearance.
//
// Takes name (string) which is the parameter's name.
//
// Returns int which is the one-based parameter number.
func (numbers parameterNumbers) number(name string) int {
	if known, found := numbers[name]; found {
		return known
	}
	numbers[name] = len(numbers) + 1
	return numbers[name]
}

// analyseSelect builds the raw analysis of a SELECT.
//
// Takes raw (*statement) which holds the parsed SELECT.
// Takes location (int) which is the statement's offset in the script.
//
// Returns *dialect_ast.RawQueryAnalysis which records the table, select list and filter.
func analyseSelect(raw *statement, location int) *dialect_ast.RawQueryAnalysis {
	selected := raw.selection
	analysis := newAnalysis(selected.table)
	analysis.ReadOnly = true
	items := make([]dialect_ast.ItemSpan, 0, len(selected.columns))
	for _, column := range selected.columns {
		analysis.OutputColumns = append(analysis.OutputColumns, dialect_ast.RawOutputColumn{
			Expression: nil,
			Name:       column.Value,
			TableAlias: "",
			ColumnName: column.Value,
			IsStar:     false,
		})
		itemSpan := span(column.Start, column.End, location)
		items = append(items, dialect_ast.ItemSpan{Span: itemSpan, Expression: itemSpan, Alias: dialect_ast.Span{}, Star: false})
	}
	analysis.Spans.ProjectionItems = items
	analysis.Spans.Projection = span(selected.projection[0], selected.projection[1], location)
	analysis.Spans.From = span(selected.from[0], selected.from[1], location)
	statementEnd := selected.from[1]
	numbers := parameterNumbers{}
	if where := selected.where; where != nil {
		number := numbers.number(where.parameter.Value)
		column := &dialect_ast.ColumnReference{TableAlias: "", ColumnName: where.column.Value}
		analysis.ParameterReferences = append(analysis.ParameterReferences,
			parameterReference(column, where.parameter.Value, number, dialect.ParameterContextComparison))
		analysis.ClauseExpressions = append(analysis.ClauseExpressions, dialect_ast.ClauseExpression{
			Expression: &dialect_ast.ComparisonExpression{
				Left:       &dialect_ast.ColumnRefExpression{TableAlias: "", ColumnName: where.column.Value, Span: span(where.column.Start, where.column.End, location)},
				Right:      &dialect_ast.ParameterExpression{Number: number},
				Operator:   symbolEquals,
				Quantifier: "",
			},
			Clause: dialect_ast.ClauseWhere,
		})
		analysis.Spans.Where = span(selected.whereClause[0], selected.whereClause[1], location)
		analysis.Spans.WhereCondition = span(where.column.Start, where.parameter.End, location)
		statementEnd = selected.whereClause[1]
	}
	analysis.Spans.OrderByPlace = span(statementEnd, statementEnd, location)
	finishSpans(analysis, raw, location, numbers)
	return analysis
}

// analyseInsert builds the raw analysis of an INSERT.
//
// Takes raw (*statement) which holds the parsed INSERT.
// Takes location (int) which is the statement's offset in the script.
//
// Returns *dialect_ast.RawQueryAnalysis which records the target table and assignments.
// Its InsertColumns slice aliases the parsed statement's column list.
func analyseInsert(raw *statement, location int) *dialect_ast.RawQueryAnalysis {
	inserted := raw.insertion
	analysis := newAnalysis(inserted.table)
	analysis.DataChange = dialect.DataChangeInsert
	analysis.ChangesData = true
	analysis.InsertTable = inserted.table
	analysis.InsertTarget = analysis.FromTables[0]
	analysis.InsertColumns = inserted.columns
	numbers := parameterNumbers{}
	items := make([]dialect_ast.Span, 0, len(inserted.values))
	for index, value := range inserted.values {
		number := numbers.number(value.Value)
		column := &dialect_ast.ColumnReference{TableAlias: inserted.table, ColumnName: inserted.columns[index]}
		analysis.ParameterReferences = append(analysis.ParameterReferences,
			parameterReference(column, value.Value, number, dialect.ParameterContextAssignment))
		analysis.ClauseExpressions = append(analysis.ClauseExpressions, dialect_ast.ClauseExpression{
			Expression: &dialect_ast.ParameterExpression{Number: number},
			Clause:     dialect_ast.ClauseInsertValue,
		})
		items = append(items, span(value.Start, value.End, location))
	}
	analysis.Spans.Values = []dialect_ast.TupleSpan{{Items: items, Span: span(inserted.row[0], inserted.row[1], location)}}
	finishSpans(analysis, raw, location, numbers)
	return analysis
}

// newAnalysis starts the analysis of a statement over one table.
//
// Takes table (string) which is the table the statement reads or writes.
//
// Returns *dialect_ast.RawQueryAnalysis which names the table in FROM.
func newAnalysis(table string) *dialect_ast.RawQueryAnalysis {
	analysis := &dialect_ast.RawQueryAnalysis{}
	analysis.FromTables = []dialect_ast.TableReference{{Schema: "", Name: table, Alias: ""}}
	return analysis
}

// parameterReference records a parameter compared with or assigned to a column.
//
// Takes column (*dialect_ast.ColumnReference) which is the column the parameter binds to.
// Takes name (string) which is the parameter's name.
// Takes number (int) which is the parameter's number.
// Takes parameterContext (dialect.ParameterContext) which says where the parameter is
// written.
//
// Returns dialect_ast.RawParameterReference which is the reference.
func parameterReference(column *dialect_ast.ColumnReference, name string, number int, parameterContext dialect.ParameterContext) dialect_ast.RawParameterReference {
	return dialect_ast.RawParameterReference{
		ColumnReference:       column,
		CastType:              nil,
		Name:                  name,
		EnclosingFunctionName: "",
		Number:                number,
		ArgumentOrdinal:       0,
		Context:               parameterContext,
	}
}

// finishSpans records where each parameter and the terminator are written.
//
// Takes analysis (*dialect_ast.RawQueryAnalysis) which receives the spans.
// Takes raw (*statement) which holds the statement's tokens.
// Takes location (int) which is the statement's offset in the script.
// Takes numbers (parameterNumbers) which numbers the parameters.
func finishSpans(analysis *dialect_ast.RawQueryAnalysis, raw *statement, location int, numbers parameterNumbers) {
	for _, current := range raw.tokens {
		if current.Kind != kindParameter {
			continue
		}
		analysis.Spans.Placeholders = append(analysis.Spans.Placeholders, dialect_ast.PlaceholderSpan{
			Name:   current.Value,
			List:   dialect_ast.ListSpan{},
			Span:   span(current.Start, current.End, location),
			Type:   dialect_ast.Span{},
			Number: numbers.number(current.Value),
		})
	}
	end := location
	if count := len(raw.tokens); count > 0 {
		end = raw.tokens[count-1].End
	}
	analysis.Spans.Terminator = dialect_kit.TerminatorSpan(lexicalRules, raw.source, location, end)
}

// span returns a range of the script as offsets from the statement's first byte.
//
// Takes start (int) which is the offset of the range's first byte in the script.
// Takes end (int) which is the offset one past its last byte.
// Takes location (int) which is the statement's offset in the script.
//
// Returns dialect_ast.Span which is the range within the statement.
func span(start, end, location int) dialect_ast.Span {
	return dialect_ast.Span{Start: start - location, End: end - location}
}
