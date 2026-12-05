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

package sqltemplate

import (
	"slices"
	"strconv"
	"strings"

	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/sqllex"
	"seagull.sh/seagull/internal/sqlmodel"
)

const (
	// groupedSeparator separates identifiers or operands in a native result.
	groupedSeparator = ", "

	// openingParenthesis starts a parenthesised sort operand.
	openingParenthesis = "("

	// closingParenthesis ends a parenthesised sort operand.
	closingParenthesis = ")"
)

// groupedProjection builds an outer scan projection while keeping grouping, distinctness,
// ordering and row limits on native values.
//
// Takes root (*node) which contains the segment tree for the query.
//
// Returns *sqlmodel.GroupedProjection which describes the projection, or is nil when
// native semantics cannot be preserved.
func (b *builder) groupedProjection(root *node) *sqlmodel.GroupedProjection {
	query := b.input.Query
	if len(query.ResultShape.Grouped) == 0 || query.ResultShape.Compound || !b.spans.SelectKeyword.Known() || !b.namesDistinct() {
		return nil
	}
	sortable := sortableInput(query)
	if sortable && b.spans.QuantifierKind == ast.QuantifierDistinctOn {
		return nil
	}
	if query.DynamicRuntime && b.input.Analysis.GroupingSets != nil && !b.plan.filtersResult {
		return nil
	}
	order, ok := b.projectionOrder(sortable)
	if !ok {
		return nil
	}
	start, end := b.groupedStart(), b.derivedEnd()
	leading, leadingOK := b.segmentsWithin(root, ast.Span{Start: root.span.Start, End: start}, nativeTreatment)
	trailing, trailingOK := b.segmentsWithin(root, ast.Span{Start: end, End: root.span.End}, resultTailTreatment)
	native, nativeOK := b.nativeGroupedRows(root, order, sortable)
	clauses, clausesOK := b.projectionClauses(root, order.outer, sortable)
	if !leadingOK || !trailingOK || !nativeOK || !clausesOK {
		return nil
	}
	star, names := b.groupedColumns()
	projection := &sqlmodel.GroupedProjection{Rows: sqlmodel.SQLTemplate{}, Count: nil, Qualifier: rowsAlias}
	if query.DynamicRuntime {
		projection.Count = b.projectedCount(root, leading, names)
		if projection.Count == nil {
			return nil
		}
	}
	for _, name := range order.hiddenNames {
		names = append(names, b.input.Info.Quoting().Quote(name))
	}
	rows := append(appendText(leading, "SELECT "), star)
	rows = append(appendText(rows, " FROM "), derivedTable(native, rowsAliasClause+"("+strings.Join(names, groupedSeparator)+")"))
	rows = append(rows, clauses...)
	projection.Rows = b.withArguments(append(rows, trailing...))
	return projection
}

// groupedStart leaves top-level CTEs in front of the outer SELECT. PostgreSQL requires a
// data-modifying WITH clause to stay at the top level.
//
// Returns int which is the byte offset where the native SELECT starts.
func (b *builder) groupedStart() int {
	if len(b.tokens) > 0 && b.tokens[0].IsWord("WITH") {
		return b.absolute(b.spans.SelectKeyword).Start
	}
	return b.statement.Location
}

// groupedColumns names the native result and the columns the outer projection reads.
//
// Returns sqlmodel.SQLSegment which expands the native result columns.
// Returns []string which lists their quoted names in output order.
func (b *builder) groupedColumns() (sqlmodel.SQLSegment, []string) {
	columns := b.input.Query.OutputColumns
	star := placeSegment(sqlmodel.SegmentStar)
	star.Text = rowsAlias + ".*"
	star.Star = make([]sqlmodel.StarColumn, len(columns))
	names := make([]string, len(columns))
	for index := range columns {
		name := columns[index].Name
		star.Star[index] = sqlmodel.StarColumn{Column: index, Qualifier: rowsAlias, Name: name}
		names[index] = b.input.Info.Quoting().Quote(name)
	}
	return star, names
}

// projectionClauses puts the caller's filter, order and pagination on the native derived
// columns. A sortable method supplies its order before the authored limit.
//
// Takes root (*node) which contains the segment tree for the query.
// Takes order (string) which contains the outer ORDER BY clause, or is empty.
// Takes sortable (bool) which reports whether the caller can replace the order.
//
// Returns []sqlmodel.SQLSegment which holds the outer query clauses.
// Returns bool which reports whether the clauses can be represented.
func (b *builder) projectionClauses(root *node, order string, sortable bool) ([]sqlmodel.SQLSegment, bool) {
	var clauses []sqlmodel.SQLSegment
	runtime := b.input.Query.DynamicRuntime
	if runtime {
		clauses = append(clauses, placeSegment(sqlmodel.SegmentFilter))
	}
	if order != "" {
		segment := placeSegment(sqlmodel.SegmentOrderBy)
		segment.Present, segment.Children = true, appendText(nil, order)
		clauses = append(appendText(clauses, " "), segment)
	} else if runtime || sortable {
		clauses = append(clauses, placeSegment(sqlmodel.SegmentOrderBy))
	}
	if runtime {
		clauses = append(clauses, placeSegment(sqlmodel.SegmentPagination))
	} else if sortable && b.spans.Pagination.Known() {
		page, ok := b.segmentsWithin(root, b.absolute(b.spans.Pagination), nativeTreatment)
		return append(appendText(clauses, " "), page...), ok
	}
	return clauses, true
}

// projectedCount counts native grouped rows after any authored row selection and runtime
// predicates. Sort expressions dropped from the count contribute no parameters.
//
// Takes root (*node) which contains the segment tree for the query.
// Takes leading ([]sqlmodel.SQLSegment) which holds the segments before the grouped
// query.
// Takes names ([]string) which lists the quoted names of the derived columns.
//
// Returns *sqlmodel.SQLTemplate which counts the filtered result rows, or is nil when its
// source span cannot be represented.
func (b *builder) projectedCount(root *node, leading []sqlmodel.SQLSegment, names []string) *sqlmodel.SQLTemplate {
	cut := b.derivedEnd()
	if !b.input.Query.RowShape.PicksRows {
		cut = b.countCut(false)
	}
	native, ok := b.segmentsWithin(root, ast.Span{Start: b.groupedStart(), End: cut}, nativeTreatment)
	if !ok {
		return nil
	}
	count := append(appendText(slices.Clone(leading), countFrom), derivedTable(trimTrailingSpace(native), rowsAliasClause+"("+strings.Join(names, groupedSeparator)+")"))
	count = append(count, placeSegment(sqlmodel.SegmentFilter))
	if end := b.derivedEnd(); end < b.statementEnd() {
		trailing, ok := b.segmentsWithin(root, ast.Span{Start: end, End: b.statementEnd()}, nativeTreatment)
		if !ok {
			return nil
		}
		count = append(count, trailing...)
	}
	return new(b.withArguments(count))
}

// nativeTreatment keeps parameter binding and strips the edit points of the inner
// statement. Its projection, filters, order and pagination execute exactly as written.
//
// Takes current (*node) which identifies the segment to classify.
//
// Returns treatment which keeps bindings and unwraps other segments.
func nativeTreatment(current *node) treatment {
	switch current.segment.Kind {
	case sqlmodel.SegmentParameter, sqlmodel.SegmentList:
		return keep
	default:
		return unwrap
	}
}

// groupedOrder keeps native sort operands available to the outer projection. A sort
// expression absent from the select list is evaluated once inside the grouped query.
type groupedOrder struct {
	// outer holds the ORDER BY clause using derived column names.
	outer string

	// inner holds the ORDER BY clause using column positions.
	inner string

	// hiddenNames names sort expressions added to the inner select list.
	hiddenNames []string

	// hidden identifies the spans of the extra sort expressions.
	hidden []ast.Span
}

// projectionOrder writes the outer order in terms of native derived columns. When a sort
// expression needs a hidden column, the inner order reads its position, so that volatile
// expressions and bound parameters are evaluated exactly where the SQL puts them.
//
// Takes sortable (bool) which reports whether the caller can replace the order.
//
// Returns groupedOrder which holds the native and outer orders.
// Returns bool which reports whether every sort key can be preserved.
func (b *builder) projectionOrder(sortable bool) (groupedOrder, bool) {
	var order groupedOrder
	if sortable || !b.spans.OrderBy.Known() {
		return order, true
	}
	var expressions []ast.Expression
	for _, clause := range b.input.Analysis.ClauseExpressions {
		if clause.Clause == ast.ClauseOrderBy {
			expressions = append(expressions, clause.Expression)
		}
	}
	if len(expressions) != len(b.spans.SortKeys) || len(expressions) == 0 {
		return order, false
	}
	columns := b.input.Query.OutputColumns
	names := make(map[string]bool, len(columns))
	for index := range columns {
		names[columns[index].Name] = true
	}
	outer := make([]string, len(expressions))
	inner := make([]string, len(expressions))
	for index, expression := range expressions {
		sort := b.spans.SortKeys[index]
		name, position := b.sortTarget(expression, index, &order, names)
		if position < 0 {
			return groupedOrder{}, false
		}

		modifiers := b.absolute(sort.Modifiers)
		suffix := b.kept(modifiers.Start, modifiers.End)
		outer[index] = rowsAlias + "." + b.input.Info.Quoting().Quote(name) + suffix
		inner[index] = strconv.Itoa(position+1) + suffix
	}
	order.outer = "ORDER BY " + strings.Join(outer, groupedSeparator)
	order.inner = "ORDER BY " + strings.Join(inner, groupedSeparator)
	return order, true
}

// sortTarget maps a key to a native column or adds its expression to the inner
// projection, leaving invalid DISTINCT sorts and out-of-range ordinals refused.
//
// Takes expression (ast.Expression) which contains the expression to type.
// Takes index (int) which identifies the sort key in source order.
// Takes order (*groupedOrder) which receives any extra sort column and its source span.
// Takes names (map[string]bool) which records names already taken in the derived table.
//
// Returns string which names the derived column, or is empty for an unsupported sort.
// Returns int which is the zero-based derived column position, or -1 for an unsupported
// sort.
func (b *builder) sortTarget(expression ast.Expression, index int, order *groupedOrder, names map[string]bool) (string, int) {
	columns := b.input.Query.OutputColumns
	span := b.absolute(b.spans.SortKeys[index].Expression)
	if position := b.sortColumn(expression, span); position >= 0 {
		return columns[position].Name, position
	}
	if _, literal := expression.(*ast.LiteralExpression); literal || b.input.Query.ResultShape.Distinct || b.mayRepeatSortCall(expression) {
		return "", -1
	}
	position := len(columns) + len(order.hidden)
	base := "__seagull_order_" + strconv.Itoa(index+1)
	name := base
	if names[name] {
		name += "_"
		for number := 1; names[name]; number++ {
			name = base + "_" + strconv.Itoa(number)
		}
	}
	names[name] = true
	order.hidden = append(order.hidden, span)
	order.hiddenNames = append(order.hiddenNames, name)
	return name, position
}

// mayRepeatSortCall checks whether a sort key could repeat a projected function call.
//
// Re-evaluating a volatile call can change the sort order.
//
// Takes expression (ast.Expression) which contains the expression to type.
//
// Returns bool which reports whether another evaluation could repeat a projected call.
func (b *builder) mayRepeatSortCall(expression ast.Expression) bool {
	key := underlyingSortCall(expression)
	if key == nil {
		return false
	}
	for index := range b.input.Analysis.OutputColumns {
		call := underlyingSortCall(b.input.Analysis.OutputColumns[index].Expression)
		if call != nil && strings.EqualFold(call.FunctionName, key.FunctionName) && sameCallInputs(call.Arguments, key.Arguments) {
			return true
		}
	}
	return false
}

// underlyingSortCall finds a call after stripping casts whose semantic equivalence
// requires the engine's own function and type resolution.
//
// Takes expression (ast.Expression) which contains the expression to type.
//
// Returns *ast.FunctionCallExpression which identifies the call, or is nil for other
// expressions.
func underlyingSortCall(expression ast.Expression) *ast.FunctionCallExpression {
	for {
		switch value := expression.(type) {
		case *ast.CastExpression:
			expression = value.Inner
		case *ast.CollateExpression:
			expression = value.Inner
		case *ast.FunctionCallExpression:
			return value
		default:
			return nil
		}
	}
}

// sameCallInputs reports whether two argument lists could reference the same inputs.
//
// Takes left ([]ast.Expression) which lists arguments of the first call.
// Takes right ([]ast.Expression) which lists arguments of the other call.
//
// Returns bool which reports whether both calls could have the same inputs.
func sameCallInputs(left, right []ast.Expression) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		a, leftColumn := left[index].(*ast.ColumnRefExpression)
		b, rightColumn := right[index].(*ast.ColumnRefExpression)
		if leftColumn && rightColumn && a.ColumnName != b.ColumnName {
			return false
		}
	}
	return true
}

// nativeGroupedRows writes the original statement, exposing unprojected sort keys through
// additional inner columns only when the outer order needs them.
//
// Takes root (*node) which contains the segment tree for the query.
// Takes order (groupedOrder) which describes the native sort order.
// Takes sortable (bool) which reports whether the caller can replace the order.
//
// Returns []sqlmodel.SQLSegment which holds the segments for the native grouped query.
// Returns bool which reports whether the required source spans can be represented.
func (b *builder) nativeGroupedRows(root *node, order groupedOrder, sortable bool) ([]sqlmodel.SQLSegment, bool) {
	start, end := b.groupedStart(), b.derivedEnd()
	if sortable {
		end = b.firstStart(end, b.spans.OrderBy, b.spans.Pagination)
	}
	if len(order.hidden) == 0 {
		return b.segmentsWithin(root, ast.Span{Start: start, End: end}, nativeTreatment)
	}
	projection := b.absolute(b.spans.Projection)
	sort := b.absolute(b.spans.OrderBy)
	rows, ok := b.segmentsWithin(root, ast.Span{Start: start, End: projection.End}, nativeTreatment)
	if !ok {
		return nil, false
	}
	sortNode := root
	for _, child := range root.children {
		if child.segment.Kind == sqlmodel.SegmentOrderBy && child.span == sort {
			sortNode = child
			break
		}
	}
	for _, span := range order.hidden {
		key, available := b.segmentsWithin(sortNode, span, nativeTreatment)
		if !available {
			return nil, false
		}
		rows = appendText(rows, groupedSeparator)
		rows = append(rows, key...)
	}
	body, bodyOK := b.segmentsWithin(root, ast.Span{Start: projection.End, End: sort.Start}, nativeTreatment)
	tail, tailOK := b.segmentsWithin(root, ast.Span{Start: sort.End, End: end}, nativeTreatment)
	if !bodyOK || !tailOK {
		return nil, false
	}
	rows = append(rows, body...)
	rows = appendText(rows, order.inner)
	return append(rows, tail...), true
}

// sortableInput identifies a generated method that replaces the authored ORDER BY.
//
// Takes query (*sqlmodel.AnalysedQuery) which contains the resolved SQL query.
//
// Returns bool which reports whether the query has a sortable parameter.
func sortableInput(query *sqlmodel.AnalysedQuery) bool {
	for index := range query.Parameters {
		if query.Parameters[index].Kind == sqlmodel.ParameterDirectiveSortable {
			return true
		}
	}
	return false
}

// sortColumn resolves an ORDER BY output name, ordinal or projected input expression. An
// unqualified output alias has precedence over an input column in ORDER BY.
//
// Takes expression (ast.Expression) which contains the expression to type.
// Takes written (ast.Span) which identifies the sort expression in the SQL source.
//
// Returns int which is the zero-based output position, or -1 when no column matches.
func (b *builder) sortColumn(expression ast.Expression, written ast.Span) int {
	columns := b.input.Query.OutputColumns
	if _, literal := expression.(*ast.LiteralExpression); literal {
		tokens := b.tokensAt(written)
		if len(tokens) != 1 {
			return -1
		}
		ordinal, err := strconv.Atoi(tokens[0].Raw)
		if err == nil && ordinal > 0 && ordinal <= len(columns) {
			return ordinal - 1
		}
		return -1
	}
	reference, direct := expression.(*ast.ColumnRefExpression)
	if direct && reference.TableAlias == "" {
		if found := slices.IndexFunc(columns, func(column sqlmodel.OutputColumn) bool { return column.Name == reference.ColumnName }); found >= 0 {
			return found
		}
	}
	for index, origin := range b.input.Origins {
		if b.matchesSortColumn(index, origin, reference, written) {
			return index
		}
	}
	return -1
}

// matchesSortColumn recognises an expression in the native select list, including
// unquoted words with different case and differently spaced calls to volatile functions.
//
// Takes index (int) which identifies the resolved output column.
// Takes origin (int) which identifies the select-list item that produced the column.
// Takes reference (*ast.ColumnRefExpression) which identifies a column reference, or is
// nil for other expressions.
// Takes written (ast.Span) which identifies the sort expression in the SQL source.
//
// Returns bool which reports whether the sort key refers to the selected output.
func (b *builder) matchesSortColumn(index, origin int, reference *ast.ColumnRefExpression, written ast.Span) bool {
	if origin < 0 || origin >= len(b.spans.ProjectionItems) {
		return false
	}
	item := b.spans.ProjectionItems[origin]
	if !item.Star && item.Expression.Known() && written.Known() && slices.EqualFunc(b.tokensAt(b.absolute(item.Expression)), b.tokensAt(written), sameSQLToken) {
		return true
	}
	if reference == nil {
		return false
	}
	original := &b.input.Analysis.OutputColumns[origin]
	qualifier := b.input.Query.OutputColumns[index].SourceQualifier
	if qualifier == "" {
		qualifier = b.input.Query.OutputColumns[index].SourceTable
	}
	return original.ColumnName == reference.ColumnName && (original.TableAlias == reference.TableAlias || reference.TableAlias != "" && qualifier == reference.TableAlias)
}

// tokensAt returns significant tokens inside a parser-recorded expression span.
//
// Takes span (ast.Span) which identifies the source range of the expression.
//
// Returns []sqllex.Token which aliases the expression's tokens without enclosing
// parentheses.
func (b *builder) tokensAt(span ast.Span) []sqllex.Token {
	offset := func(token sqllex.Token, at int) int { return token.Start - at }
	first, _ := slices.BinarySearchFunc(b.tokens, span.Start, offset)
	end, _ := slices.BinarySearchFunc(b.tokens, span.End, offset)
	tokens := b.tokens[first:end]
	pairs := 0
	for pairs < len(tokens)/2 && tokens[pairs].Raw == openingParenthesis && tokens[len(tokens)-pairs-1].Raw == closingParenthesis {
		pairs++
	}
	if pairs == 0 {
		return tokens
	}
	depth, enclosing := pairs, pairs
	for _, token := range tokens[pairs : len(tokens)-pairs] {
		switch token.Raw {
		case openingParenthesis:
			depth++
		case closingParenthesis:
			depth--
			enclosing = min(enclosing, depth)
		}
	}
	enclosing = max(enclosing, 0)
	return tokens[enclosing : len(tokens)-enclosing]
}

// sameSQLToken compares PostgreSQL words without case folding quoted identifiers, strings
// or other literal values.
//
// Takes left (sqllex.Token) which holds the first token.
// Takes right (sqllex.Token) which holds the second token.
//
// Returns bool which reports whether both tokens have the same kind and equivalent text.
func sameSQLToken(left, right sqllex.Token) bool {
	return left.Kind == right.Kind && (left.Raw == right.Raw || left.IsWord(right.Raw))
}
