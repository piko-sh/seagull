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

package resolve

import (
	"context"
	"slices"

	"seagull.sh/seagull/internal/diag"
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/observe"
	"seagull.sh/seagull/internal/sqlmodel"
)

// Projection is a query's resolved select list, holding its output columns, the item of
// the list each came from, and what it tells a statement that counts the query's rows.
type Projection struct {
	// Columns holds the output columns, each star expanded into the columns it stands for.
	Columns []sqlmodel.OutputColumn

	// Origins holds, parallel to Columns, the index into the raw select list of the item
	// each column came from, so the columns of one star share an index.
	Origins []int

	// Referable holds, parallel to Columns, whether a column a star stands for can be named
	// in place of the star, as ScopeChain.StarReferable says. It is false for a column of
	// any other item.
	Referable []bool

	// Problems holds the problems found, each placed where the dialect located it or, when
	// it did not, at the expression of the item it belongs to.
	Problems []*Error

	// NamedItems lists, in order, the items a later item of the select list names by their
	// alias, where the dialect has lateral column aliases.
	NamedItems []int

	// ElementsKnown holds, parallel to Columns, whether the nullability a column's type
	// gives its elements is what the query returns, as for a column a call such as array_agg
	// over a column that is never NULL gives, rather than what the type declares.
	ElementsKnown []bool

	// DataModifying reports an item that calls a function that modifies data.
	DataModifying bool

	// ItemsShapeRows reports a select-list item that aggregates, holds a window function or
	// returns a set, so the query returns rows other than those it reads.
	ItemsShapeRows bool
}

// ResolveProjection resolves output columns and tracks their source select items.
//
// It also notes the items that make a count of the query's rows wrap the query, and
// locates errors, including values the dialect's drivers cannot read. Resolution stops,
// with nothing reported for the item it stopped at, when the context is cancelled or the
// dialect's resolver is interrupted.
//
// Takes rawColumns ([]ast.RawOutputColumn) which specifies the select list.
// Takes itemSpans ([]Span) which holds, parallel to rawColumns, where each item's
// expression is written, in the same terms as a problem's span. It may be shorter, or
// nil, when the dialect did not record the items.
// Takes scope (*ScopeChain) which provides visible tables and columns.
//
// Returns Projection which holds the columns, their origins and the problems found.
func (r *TypeResolver) ResolveProjection(
	ctx context.Context,
	rawColumns []ast.RawOutputColumn,
	itemSpans []Span,
	scope *ScopeChain,
) Projection {
	projection := r.resolveProjection(ctx, rawColumns, scope, func(problem *Error, raw ast.RawOutputColumn, index int) *Error {
		return locateItemProblem(problem, raw, itemSpanAt(itemSpans, index))
	})
	projection.Problems = append(projection.Problems, r.unreadableColumns(&projection, itemSpans)...)
	return projection
}

// resolveProjection resolves select items and reports their problems at the supplied
// locations.
//
// It also handles lateral aliases and the nullability of grouping keys omitted from
// subtotal rows.
//
// Takes rawColumns ([]ast.RawOutputColumn) which specifies the select list.
// Takes scope (*ScopeChain) which provides visible tables and columns.
// Takes place (func(*Error, ast.RawOutputColumn, int) *Error) which returns a problem
// found in the item at an index as it is to be reported.
//
// Returns Projection which holds the columns, their origins, the items named by alias and
// the problems found.
func (r *TypeResolver) resolveProjection(
	ctx context.Context,
	rawColumns []ast.RawOutputColumn,
	scope *ScopeChain,
	place func(problem *Error, raw ast.RawOutputColumn, index int) *Error,
) Projection {
	ctx, end := observe.From(ctx).Start(ctx, observe.StageResolveColumns)
	defer end(nil)

	aliases := scope.openSelectList()
	if scope != nil {
		scope.aliasOperands = nil
	}
	deactivate := scope.activateGroupingKeys()
	projection := r.resolveItems(ctx, rawColumns, scope, place, aliases)
	deactivate()
	projection.NamedItems = scope.closeSelectList(aliases)
	scope.nullGroupedAliases(rawColumns, &projection)
	r.judgeUngroupedColumns(rawColumns, scope, &projection, place)
	projection.ElementsKnown = r.knownElements(rawColumns, &projection)
	return projection
}

// resolveItems resolves the items of a select list in order, sharing each with the later
// items through the select list's aliases.
//
// Takes rawColumns ([]ast.RawOutputColumn) which specifies the select list.
// Takes scope (*ScopeChain) which provides visible tables and columns.
// Takes place (func(*Error, ast.RawOutputColumn, int) *Error) which returns a problem
// found in the item at an index as it is to be reported.
// Takes aliases (*selectListAliases) which shares the items, or is nil where the dialect
// has no lateral column aliases.
//
// Returns Projection which holds the columns, their origins and the problems found.
func (r *TypeResolver) resolveItems(
	ctx context.Context,
	rawColumns []ast.RawOutputColumn,
	scope *ScopeChain,
	place func(problem *Error, raw ast.RawOutputColumn, index int) *Error,
	aliases *selectListAliases,
) Projection {
	projection := Projection{Columns: nil, Origins: nil, Referable: nil, Problems: nil, NamedItems: nil, ElementsKnown: nil,
		DataModifying: false, ItemsShapeRows: false}
	resolved := make([]resolvedItem, len(rawColumns))
	for _, index := range itemOrder(rawColumns, scope) {
		item, finished := r.atItem(&rawColumns[index].Expression).resolveItem(ctx, rawColumns[index], index, scope, place, aliases, &projection.DataModifying)
		if !finished {
			break
		}
		resolved[index] = item
	}
	for index, raw := range rawColumns {
		if !resolved[index].done {
			break
		}
		columns := resolved[index].columns
		projection.Problems = append(projection.Problems, resolved[index].problems...)
		projection.Columns = append(projection.Columns, columns...)
		projection.Referable = append(projection.Referable, itemReferable(raw, scope, len(columns))...)
		for range columns {
			projection.Origins = append(projection.Origins, index)
		}
		projection.ItemsShapeRows = projection.ItemsShapeRows || r.itemWrapsCount(ctx, raw.Expression)
	}
	return projection
}

// resolveItem resolves one item of a select list and shares it with the other items
// through its alias.
//
// Takes raw (ast.RawOutputColumn) which is the item.
// Takes index (int) which is the item's index in the select list.
// Takes scope (*ScopeChain) which provides visible tables and columns.
// Takes place (func(problem *Error, raw ast.RawOutputColumn, index int) *Error) which
// returns a problem found in the item as it is to be reported.
// Takes aliases (*selectListAliases) which shares the item, or is nil.
// Takes dataModifying (*bool) which is set to true if the item modifies data.
//
// Returns resolvedItem which is the item resolved.
// Returns bool which is false when resolution stopped, as the context was cancelled or
// the dialect's resolver interrupted.
func (r *TypeResolver) resolveItem(
	ctx context.Context,
	raw ast.RawOutputColumn,
	index int,
	scope *ScopeChain,
	place func(problem *Error, raw ast.RawOutputColumn, index int) *Error,
	aliases *selectListAliases,
	dataModifying *bool,
) (resolvedItem, bool) {
	if ctx.Err() != nil {
		return resolvedItem{}, false
	}
	if r.item != nil && r.query.Expressions != nil && aliases != nil && len(aliases.items) > 0 {
		if r.query.aliases == nil {
			r.query.aliases = make(map[*ast.Expression][]selectListItem)
		}
		r.query.aliases[r.item] = aliases.items
	}
	r = r.quiet().collectItemParameters(raw.Expression)
	columns, problem, err := r.resolveSingleOutputColumn(ctx, raw, scope, dataModifying)
	if err != nil {
		return resolvedItem{}, false
	}
	if r.compared != nil && r.item != nil && r.query.Expressions != nil {
		if r.query.comparisons == nil {
			r.query.comparisons = make(map[*ast.Expression]comparisons)
		}
		r.compared.resolvePrepared()
		r.query.comparisons[r.item] = *r.compared
	}
	if givesAlias(raw, scope) && len(columns) == 1 {
		aliases.share(index, raw.Name, &columns[0])
		scope.addAliasOperand(index, raw.Name, &columns[0])
	}
	item := resolvedItem{columns: columns, problems: nil, done: true}
	if problem != nil {
		item.problems = append(item.problems, place(problem, raw, index))
	}
	for _, notice := range r.noted() {
		item.problems = append(item.problems, place(notice, raw, index))
	}
	return item, true
}

// resolvedItem is one select item once resolved, kept until the items are put in order.
type resolvedItem struct {
	// columns holds the item's columns.
	columns []sqlmodel.OutputColumn

	// problems holds the item's problems, placed.
	problems []*Error

	// done is true once the item is resolved.
	done bool
}

// itemOrder orders select-list items so a later alias is available to earlier references
// when the dialect permits them.
//
// Cyclic aliases retain their original order.
//
// Takes rawColumns ([]ast.RawOutputColumn) which is the select list.
// Takes scope (*ScopeChain) which holds the dialect's rules.
//
// Returns []int which holds each item's index once.
func itemOrder(rawColumns []ast.RawOutputColumn, scope *ScopeChain) []int {
	order := make([]int, 0, len(rawColumns))
	if scope == nil || !scope.rules.ForwardAliases {
		for index := range rawColumns {
			order = append(order, index)
		}
		return order
	}
	aliased := aliasedItems(rawColumns, scope)
	state := make([]uint8, len(rawColumns))
	var visit func(index int)
	visit = func(index int) {
		if state[index] != 0 {
			return
		}
		state[index] = 1
		for _, name := range unqualifiedNames(rawColumns[index]) {
			if target, named := aliased[scope.Key(name)]; named && target != index && state[target] == 0 {
				visit(target)
			}
		}
		state[index] = 2
		order = append(order, index)
	}
	for index := range rawColumns {
		visit(index)
	}
	return order
}

// aliasedItems maps each alias a select list gives to the first item giving it.
//
// Takes rawColumns ([]ast.RawOutputColumn) which is the select list.
// Takes scope (*ScopeChain) which compares names.
//
// Returns map[string]int which maps each alias's key to the item's index.
func aliasedItems(rawColumns []ast.RawOutputColumn, scope *ScopeChain) map[string]int {
	aliased := make(map[string]int)
	for index, raw := range slices.Backward(rawColumns) {
		if givesAlias(raw, scope) {
			aliased[scope.Key(raw.Name)] = index
		}
	}
	return aliased
}

// unqualifiedNames lists the unqualified column names a select item reads.
//
// Takes raw (ast.RawOutputColumn) which is the item.
//
// Returns []string which holds the names, outside subqueries.
func unqualifiedNames(raw ast.RawOutputColumn) []string {
	var names []string
	if raw.ColumnName != "" && raw.TableAlias == "" {
		names = append(names, raw.ColumnName)
	}
	for node := range preorder(raw.Expression) {
		if reference, isColumn := node.(*ast.ColumnRefExpression); isColumn && reference != nil && reference.TableAlias == "" {
			names = append(names, reference.ColumnName)
		}
	}
	return names
}

// itemWrapsCount reports whether a select-list expression holds a window function, or a
// call of an aggregate or set-returning function, anywhere outside a subquery.
//
// Takes expression (ast.Expression) which is the expression to search.
//
// Returns bool which is true when a count of the query's rows wraps the query.
func (r *TypeResolver) itemWrapsCount(ctx context.Context, expression ast.Expression) bool {
	for node := range preorder(expression) {
		switch typed := node.(type) {
		case *ast.WindowFunctionExpression:
			return true
		case *ast.FunctionCallExpression:
			if r.callWrapsCount(ctx, typed) {
				return true
			}
		}
	}
	return false
}

// callWrapsCount reports whether a call of the select list aggregates or, as its
// resolution recorded, returns a set, such as unnest or ClickHouse's arrayJoin, whose
// elements each become a row.
//
// Takes call (*ast.FunctionCallExpression) which is the call.
//
// Returns bool which is true when the call aggregates or returns a set.
func (r *TypeResolver) callWrapsCount(ctx context.Context, call *ast.FunctionCallExpression) bool {
	if call == nil {
		return false
	}
	if r.query.calls[call].returnsSet {
		return true
	}
	return r.functionResolver.isAggregate(ctx, call.FunctionName, call.Schema)
}

// knownElements returns, parallel to a projection's columns, whether the nullability a
// column's type gives its elements is what the query returns. It is true for the column
// of an item that is a call, or a window function's call, whose overload says so.
//
// Takes rawColumns ([]ast.RawOutputColumn) which is the select list.
// Takes projection (*Projection) which holds the resolved columns and their origins.
//
// Returns []bool which holds a value per column.
func (r *TypeResolver) knownElements(rawColumns []ast.RawOutputColumn, projection *Projection) []bool {
	known := make([]bool, len(projection.Columns))
	for column := range known {
		if column >= len(projection.Origins) || projection.Origins[column] >= len(rawColumns) {
			continue
		}
		expression := rawColumns[projection.Origins[column]].Expression
		if window, isWindow := expression.(*ast.WindowFunctionExpression); isWindow && window != nil {
			expression = window.Function
		}
		if call, isCall := expression.(*ast.FunctionCallExpression); isCall && call != nil {
			known[column] = r.query.calls[call].elementsKnown
		}
	}
	return known
}

// isAggregate reports whether a function a call can reach is an aggregate, judged by the
// catalogue's overloads of the name, or, for a name the catalogue does not hold, by what
// the dialect's own resolver makes of it.
//
// A resolver that panics or is interrupted makes nothing of it here. Typing the call
// reports the panic, and the analysis stops on the interruption.
//
// Takes name (string) which is the function's name.
// Takes schema (string) which is the call's schema qualifier, or empty.
//
// Returns bool which is true for an aggregate.
func (r *FunctionResolver) isAggregate(ctx context.Context, name string, schema string) bool {
	if name == "" {
		return false
	}
	candidates := r.visibleCandidates(name, schema)
	if len(candidates) == 0 {
		match, _, err := r.tryEngineResolver(ctx, name, schema, nil)
		return err == nil && match != nil && match.isAggregate
	}
	for _, candidate := range candidates {
		if candidate.IsAggregate {
			return true
		}
	}
	return false
}

// itemReferable returns, for each column an item resolved to, whether it can be named in
// place of the item. This is what ScopeChain.StarReferable says for a star whose columns
// it accounts for, and false otherwise.
//
// Takes raw (ast.RawOutputColumn) which is the item.
// Takes scope (*ScopeChain) which holds the relations the star expands, or nil for none.
// Takes count (int) which is how many columns the item resolved to.
//
// Returns []bool which holds count values.
func itemReferable(raw ast.RawOutputColumn, scope *ScopeChain, count int) []bool {
	if raw.IsStar && scope != nil {
		if referable := scope.StarReferable(raw.TableAlias); len(referable) == count {
			return referable
		}
	}
	return make([]bool, count)
}

// givesAlias reports whether a select item gives its column a name a later item could
// name it by. That is any item but a star and a bare reference to a column under the
// column's own name, which a later item naming it reads from the relations anyway.
//
// Takes raw (ast.RawOutputColumn) which is the item.
// Takes scope (*ScopeChain) which supplies the identifier rules, or nil for none.
//
// Returns bool which is true when the item gives an alias.
func givesAlias(raw ast.RawOutputColumn, scope *ScopeChain) bool {
	if raw.IsStar || raw.Name == "" || scope == nil {
		return false
	}
	return raw.ColumnName == "" || !scope.rules.Identifiers.Equal(raw.Name, raw.ColumnName)
}

// itemSpanAt returns the span of the item at an index, or the zero span when none was
// recorded for it.
//
// Takes itemSpans ([]Span) which holds the recorded spans.
// Takes index (int) which is the item's index.
//
// Returns Span which is the item's span.
func itemSpanAt(itemSpans []Span, index int) Span {
	if index < len(itemSpans) {
		return itemSpans[index]
	}
	return Span{Start: 0, End: 0}
}

// locateItemProblem places a problem the dialect did not locate at the column an item
// that is an unknown column reference names, or the function an item that calls an
// unknown function names, when the dialect recorded where it is written, and otherwise at
// the item's expression.
//
// Takes problem (*Error) which is the problem. It is copied and never changed.
// Takes raw (ast.RawOutputColumn) which is the item.
// Takes itemSpan (Span) which is where the item's expression is written, or zero.
//
// Returns *Error which is the problem, placed where it could be.
func locateItemProblem(problem *Error, raw ast.RawOutputColumn, itemSpan Span) *Error {
	if problem.Span.Known() {
		return problem
	}
	span := itemSpan
	if named, found := namedSpan(problem.Code, raw.Expression); found {
		span = named
	}
	if !span.Known() {
		return problem
	}
	located := *problem
	located.Span = span
	return &located
}

// namedSpan returns where an expression that is itself the subject of a problem is
// written. Such an expression is a column reference for an unknown column, or a function
// call or a window function for an unknown function.
//
// Takes code (string) which is the problem's code.
// Takes expression (ast.Expression) which is the item's expression.
//
// Returns Span which is where the reference or the function's name is written.
// Returns bool which is true when the expression is the subject and its span is known.
func namedSpan(code string, expression ast.Expression) (Span, bool) {
	var span ast.Span
	switch typed := expression.(type) {
	case *ast.ColumnRefExpression:
		if typed != nil && code == diag.CodeUnknownColumn {
			span = typed.Span
		}
	case *ast.FunctionCallExpression:
		if typed != nil && code == diag.CodeUnknownFunction {
			span = typed.Span
		}
	case *ast.WindowFunctionExpression:
		if typed != nil && typed.Function != nil && code == diag.CodeUnknownFunction {
			span = typed.Function.Span
		}
	}
	return Span{Start: span.Start, End: span.End}, span.Known()
}
