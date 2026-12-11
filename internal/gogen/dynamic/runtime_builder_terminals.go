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

package dynamic

import (
	"cmp"
	"go/ast"
	"go/token"
	"slices"

	"piko.sh/goastutil"

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/emit/emitkit"
	"seagull.sh/seagull/internal/gogen/goast"
	"seagull.sh/seagull/internal/gogen/methods"
	"seagull.sh/seagull/internal/sqlmodel"
)

const (
	// identCount is the local the Count terminal scans the count into.
	identCount = "count"

	// methodBuildQuery is the builder's unexported method assembling its query.
	methodBuildQuery = "buildQuery"

	// methodBuildCountQuery is the builder's unexported method assembling its count.
	methodBuildCountQuery = "buildCountQuery"

	// methodBuildFilteredQuery is the builder's unexported method assembling its filtered
	// form.
	methodBuildFilteredQuery = "buildFilteredQuery"

	// methodBuildFilteredCountQuery is the builder's unexported method assembling its
	// filtered form's count.
	methodBuildFilteredCountQuery = "buildFilteredCountQuery"

	// methodBegin starts the statement from the query's constant.
	methodBegin = "begin"

	// methodString returns the written statement.
	methodString = "String"

	// methodWhereOpen opens the parentheses around the condition a query writes.
	methodWhereOpen = "whereOpen"

	// methodWhereClose writes the conditions.
	methodWhereClose = "whereClose"

	// methodOrder writes the orderings.
	methodOrder = "order"

	// methodPaginate writes the pagination.
	methodPaginate = "paginate"

	// suffixStatement names the helper type a statement is written into.
	suffixStatement = "Statement"

	// suffixFilterCount names the helper that counts the conditions' values.
	suffixFilterCount = "FilterCount"

	// suffixFilterSize names the helper that sizes the conditions.
	suffixFilterSize = "FilterSize"

	// suffixOrderSize names the helper that sizes the orderings.
	suffixOrderSize = "OrderSize"

	// suffixPaginationSize names the helper that sizes the pagination.
	suffixPaginationSize = "PaginationSize"

	// suffixCheckBinds names the helper that refuses too many bound values.
	suffixCheckBinds = "CheckBinds"

	// identTrue is the predeclared true.
	identTrue = "true"

	// identFalse is the predeclared false.
	identFalse = "false"
)

const (
	// rankWhereOpen orders the parenthesis opening a condition first among edits at one
	// offset.
	rankWhereOpen = iota

	// rankList orders a slice's list next.
	rankList

	// rankWhereClose orders the conditions next.
	rankWhereClose

	// rankOrder orders the orderings next.
	rankOrder

	// rankPagination orders the pagination last.
	rankPagination
)

// edit is one write a terminal makes into its statement, at the offset in the query's
// constant where it starts.
type edit struct {
	// write is the statement that makes the write.
	write ast.Stmt

	// size is the expression of the most bytes the write adds, or nil when the write makes
	// room for itself.
	size ast.Expr

	// offset is the offset in the query's constant the write starts at.
	offset int

	// rank orders the writes at one offset as the clauses go.
	rank int
}

// assembly holds what one terminal's query is assembled from. That is the rendering, its
// marks, and where the caller's additions go.
type assembly struct {
	// arguments reads the rendering's values from the builder.
	arguments *methods.Arguments

	// constant names the constant the query starts from.
	constant string

	// orders is the builder field holding the orderings it writes.
	orders string

	// filtered names the method assembling the filtered form the builder runs instead once
	// Where added a condition, or is empty when it runs this one whatever was added.
	filtered string

	// splits holds where, among the rendering's arguments, the values the caller's
	// conditions and pagination bind go for an anonymous form.
	splits splits

	// ordered reports a terminal that writes orderings and pagination.
	ordered bool
}

// splits says where, among a rendering's arguments in binding order, the values of the
// caller's conditions and pagination go.
type splits struct {
	// filter is the number of arguments before the conditions' values.
	filter int

	// pagination is the number of arguments before the pagination's values.
	pagination int
}

// occurrenceCounter counts a template's placeholder occurrences in the order they are
// written, noting the count at the end of the filter and the start of the pagination.
type occurrenceCounter struct {
	// count is the number of occurrences seen so far.
	count int

	// filter is the count at the end of the filter, or -1 before it is seen.
	filter int

	// pagination is the count at the start of the pagination, or -1 before it is seen.
	pagination int
}

// walk counts the occurrences of segments, depth first.
//
// Takes segments ([]sqlmodel.SQLSegment) which are the segments.
func (counter *occurrenceCounter) walk(segments []sqlmodel.SQLSegment) {
	for index := range segments {
		switch segments[index].Kind {
		case sqlmodel.SegmentParameter, sqlmodel.SegmentList:
			counter.count++
		case sqlmodel.SegmentFilter:
			counter.walk(segments[index].Children)
			counter.filter = counter.count
		case sqlmodel.SegmentPagination:
			counter.pagination = counter.count
			counter.walk(segments[index].Children)
		default:
			counter.walk(segments[index].Children)
		}
	}
}

// buildQueryMethod constructs the buildQuery() method that writes the caller's
// conditions, orderings and pagination into the query's SQL and returns it with the
// values it binds.
//
// Returns *ast.FuncDecl which is the buildQuery method declaration.
func (b *builder) buildQueryMethod() *ast.FuncDecl {
	template := &b.query.Analysed.Template
	if projection := b.query.GroupedProjection; projection != nil {
		template = &projection.Rows
	}
	plan := &assembly{
		arguments: b.arguments(&b.query.Rendered),
		constant:  b.query.Naming.SQLConstant,
		orders:    fieldOrders,
		filtered:  "",
		splits:    b.splits(template.Segments, len(b.query.Rendered.Arguments)),
		ordered:   true,
	}
	if b.filtersResult() {
		plan.filtered = methodBuildFilteredQuery
	}
	return b.assembleMethod(methodBuildQuery, plan)
}

// buildFilteredQueryMethod constructs the buildFilteredQuery() method that writes the
// caller's conditions, orderings and pagination after the derived table of the query's
// filtered form, which buildQuery runs once Where added a condition.
//
// Returns *ast.FuncDecl which is the buildFilteredQuery method declaration.
func (b *builder) buildFilteredQueryMethod() *ast.FuncDecl {
	return b.assembleMethod(methodBuildFilteredQuery, &assembly{
		arguments: b.arguments(b.query.Filtered),
		constant:  b.query.Naming.FilteredConstant,
		orders:    fieldFilteredOrders,
		filtered:  "",
		splits:    b.splits(b.query.Analysed.FilteredTemplate.Segments, len(b.query.Filtered.Arguments)),
		ordered:   true,
	})
}

// buildCountQueryMethod constructs the buildCountQuery() method that writes the caller's
// conditions into the count's SQL, with its own numbering, and returns it with the values
// it binds. Orderings and pagination do not change a count.
//
// Returns *ast.FuncDecl which is the buildCountQuery method declaration.
func (b *builder) buildCountQueryMethod() *ast.FuncDecl {
	template := b.query.Analysed.CountTemplate
	if projection := b.query.GroupedProjection; projection != nil {
		template = projection.Count
	}
	plan := &assembly{
		arguments: b.arguments(b.query.Count),
		constant:  b.query.Naming.CountConstant,
		orders:    "",
		filtered:  "",
		splits:    b.splits(template.Segments, len(b.query.Count.Arguments)),
		ordered:   false,
	}
	if b.query.FilteredCount != nil {
		plan.filtered = methodBuildFilteredCountQuery
	}
	return b.assembleMethod(methodBuildCountQuery, plan)
}

// buildFilteredCountQueryMethod constructs the buildFilteredCountQuery() method that
// writes the caller's conditions after the derived table of the filtered form's count,
// which buildCountQuery runs once Where added a condition.
//
// Returns *ast.FuncDecl which is the buildFilteredCountQuery method declaration.
func (b *builder) buildFilteredCountQueryMethod() *ast.FuncDecl {
	return b.assembleMethod(methodBuildFilteredCountQuery, &assembly{
		arguments: b.arguments(b.query.FilteredCount),
		constant:  b.query.Naming.FilteredCountConstant,
		orders:    "",
		filtered:  "",
		splits:    b.splits(b.query.Analysed.FilteredCountTemplate.Segments, len(b.query.FilteredCount.Arguments)),
		ordered:   false,
	})
}

// arguments returns how a rendering's values are read from the builder.
//
// Takes rendered (*emitkit.Rendered) which is the rendering.
//
// Returns *methods.Arguments which reads them.
func (b *builder) arguments(rendered *emitkit.Rendered) *methods.Arguments {
	return &methods.Arguments{Query: b.query, Rendered: rendered, Access: b.parameterAccess}
}

// splits returns where the caller's values go among a rendering's arguments.
//
// For a numbered form, whose placeholders the helpers number after the rendering's, they
// go after them all. For an anonymous form, whose values follow the text, they go after
// the placeholders written before the condition's end and before the pagination's place.
//
// Takes segments ([]sqlmodel.SQLSegment) which are the rendered template's segments.
// Takes total (int) which is the number of the rendering's arguments.
//
// Returns splits which says where they go.
func (b *builder) splits(segments []sqlmodel.SQLSegment, total int) splits {
	if b.emission.BindForm().Kind != dialect.PlaceholderAnonymous {
		return splits{filter: total, pagination: total}
	}
	counter := &occurrenceCounter{count: 0, filter: -1, pagination: -1}
	counter.walk(segments)
	found := splits{filter: counter.filter, pagination: counter.pagination}
	if found.filter < 0 {
		found.filter = total
	}
	if found.pagination < 0 {
		found.pagination = total
	}
	return found
}

// assembleMethod builds a terminal method for a runtime query builder.
//
// A pending error returns before additions are rendered and joined to the query. Values
// are gathered in binding order and checked against the bind limit. A filtered form
// handles conditions added by Where before the other forms.
//
// Takes name (string) which names the method.
// Takes plan (*assembly) which says what it assembles.
//
// Returns *ast.FuncDecl which is the method declaration.
func (b *builder) assembleMethod(name string, plan *assembly) *ast.FuncDecl {
	const assemblyStatements = 4
	next := plan.arguments.Count(1)
	var capacity []ast.Expr
	statements := make([]ast.Stmt, 0, assemblyStatements+1+len(plan.arguments.Rendered.Arguments))
	if plan.filtered != "" {
		statements = append(statements, filteredHandover(plan.filtered))
	}
	statements = append(statements, pendingErrorGuard(goastutil.StrLit(""), goastutil.CachedIdent(goast.IdentNil)))
	if b.filters(plan) {
		capacity = append(capacity, b.helperCall("FilterCount", builderField(fieldPredicates)))
	}
	if plan.ordered && b.pagination != nil {
		capacity = append(capacity, b.helperCall("PaginationCount", builderField(fieldLimit), builderField(fieldOffset)))
	}
	statements = append(statements, goastutil.DefineStmt(goast.IdentArgs, goastutil.CallExpr(
		goastutil.CachedIdent("make"),
		&ast.ArrayType{Elt: goastutil.CachedIdent(goast.IdentAny)},
		goastutil.IntLit(0),
		sum(plan.arguments.Count(0), capacity...),
	)))
	statements = append(statements, plan.arguments.Append(b.emission, 0, plan.splits.filter)...)
	written, source := b.writeStatement(plan, next)
	statements = append(statements, written...)
	arguments := goastutil.CachedIdent(goast.IdentArgs)
	if bound := b.emission.BindRuntimeArguments(arguments); bound != arguments {
		statements = append(statements, &ast.AssignStmt{Lhs: []ast.Expr{arguments}, Tok: token.ASSIGN, Rhs: []ast.Expr{bound}})
	}
	statements = append(statements,
		b.bindLimitCheck(),
		goastutil.ReturnStmt(source, goastutil.CachedIdent(goast.IdentArgs), goastutil.CachedIdent(goast.IdentNil)),
	)
	return &ast.FuncDecl{
		Recv: b.receiver(),
		Name: goastutil.CachedIdent(name),
		Type: &ast.FuncType{Results: goastutil.FieldList(
			goastutil.Field("", goastutil.CachedIdent(goast.IdentString)),
			goastutil.Field("", &ast.ArrayType{Elt: goastutil.CachedIdent(goast.IdentAny)}),
			goastutil.Field("", goastutil.CachedIdent(goast.IdentError)),
		)},
		Body: goastutil.BlockStmt(statements...),
	}
}

// bindLimitCheck constructs the statement that returns the bind limit helper's error when
// args holds more values than the engine binds.
//
// Returns ast.Stmt which is the check.
func (b *builder) bindLimitCheck() ast.Stmt {
	return goastutil.IfStmt(
		goastutil.DefineStmt(goast.IdentErr, goastutil.CallExpr(goastutil.CachedIdent(b.helper(suffixCheckBinds)), lengthOf(goast.IdentArgs))),
		&ast.BinaryExpr{X: goastutil.CachedIdent(goast.IdentErr), Op: token.NEQ, Y: goastutil.CachedIdent(goast.IdentNil)},
		goastutil.BlockStmt(goastutil.ReturnStmt(goastutil.StrLit(""), goastutil.CachedIdent(goast.IdentNil), goastutil.CachedIdent(goast.IdentErr))),
	)
}

// writeStatement returns the statements that write a terminal's statement.
//
// They write the slices' lists and the caller's additions into the query's constant, in
// the order of their offsets, and append the values the rest of the rendering binds in
// binding order, with those up to the pagination's after the conditions, and the rest
// after the pagination. It returns the expression of the written statement, which is the
// constant itself when nothing is written into it.
//
// Takes plan (*assembly) which says what is assembled.
// Takes next (ast.Expr) which is the first placeholder number for the runtime additions.
//
// Returns []ast.Stmt which holds the statements.
// Returns ast.Expr which is the written statement.
func (b *builder) writeStatement(plan *assembly, next ast.Expr) ([]ast.Stmt, ast.Expr) {
	total := len(plan.arguments.Rendered.Arguments)
	middle := func() []ast.Stmt {
		return plan.arguments.Append(b.emission, plan.splits.filter, plan.splits.pagination)
	}
	last := func() []ast.Stmt { return plan.arguments.Append(b.emission, plan.splits.pagination, total) }
	edits := b.edits(plan, next)
	if len(edits) == 0 {
		return append(middle(), last()...), goastutil.CachedIdent(plan.constant)
	}
	var statements []ast.Stmt
	var sizes []ast.Expr
	for index := range edits {
		if edits[index].size != nil {
			sizes = append(sizes, edits[index].size)
		}
	}
	statements = append(statements,
		goastutil.VarDecl(goast.IdentQuery, goastutil.CachedIdent(b.helper(suffixStatement))),
		&ast.ExprStmt{X: statementCall(methodBegin, goastutil.CachedIdent(plan.constant), sum(goastutil.IntLit(0), sizes...))},
	)
	wroteMiddle, wroteLast := false, false
	for index := range edits {
		if edits[index].rank == rankPagination && !wroteMiddle {
			statements = append(statements, middle()...)
			wroteMiddle = true
		}
		statements = append(statements, edits[index].write)
		switch edits[index].rank {
		case rankWhereClose:
			statements = append(statements, middle()...)
			wroteMiddle = true
		case rankPagination:
			statements = append(statements, last()...)
			wroteLast = true
		}
	}
	if !wroteMiddle {
		statements = append(statements, middle()...)
	}
	if !wroteLast {
		statements = append(statements, last()...)
	}
	return statements, goastutil.CallExpr(goastutil.SelectorExprFrom(goastutil.CachedIdent(goast.IdentQuery), methodString))
}

// edits returns the writes a terminal makes into its statement, in the order of their
// offsets. They write the slices' lists and the caller's conditions, orderings and
// pagination.
//
// Takes plan (*assembly) which says what is assembled.
// Takes next (ast.Expr) which is the first placeholder number for the runtime additions.
//
// Returns []edit which holds the writes.
func (b *builder) edits(plan *assembly, next ast.Expr) []edit {
	marks := &plan.arguments.Rendered.Marks
	var edits []edit
	edits = b.listEdits(plan)
	if filter := marks.Filter; b.filters(plan) {
		predicates := builderField(fieldPredicates)
		present := boolIdent(filter.Present)
		if filter.Present {
			edits = append(edits, edit{
				write:  &ast.ExprStmt{X: statementCall(methodWhereOpen, goastutil.IntLit(filter.Condition.Start), predicates)},
				size:   nil,
				offset: filter.Condition.Start,
				rank:   rankWhereOpen,
			})
		}
		edits = append(edits, edit{
			write:  appendArgs(statementCall(methodWhereClose, goastutil.IntLit(filter.InsertAt), present, predicates, next, goastutil.CachedIdent(goast.IdentArgs))),
			size:   b.helperCall(suffixFilterSize, predicates, next),
			offset: filter.InsertAt,
			rank:   rankWhereClose,
		})
	}
	if order := marks.OrderBy; plan.ordered && b.order != nil && order != nil {
		present := order.Start != order.End
		offset := order.Start
		if present {
			offset = order.End
		}
		orders := builderField(plan.orders)
		appendOrder := b.extendOrder(present)

		edits = append(edits, edit{
			write:  &ast.ExprStmt{X: statementCall(methodOrder, goastutil.IntLit(order.Start), goastutil.IntLit(order.End), appendOrder, orders)},
			size:   b.helperCall(suffixOrderSize, orders),
			offset: offset,
			rank:   rankOrder,
		})
	}
	if pagination := marks.Pagination; plan.ordered && b.pagination != nil && pagination != nil {
		number := next
		if b.filters(plan) {
			number = sum(next, b.filterCount())
		}
		edits = append(edits, edit{
			write: appendArgs(statementCall(methodPaginate, goastutil.IntLit(pagination.Start), builderField(fieldLimit), builderField(fieldOffset),
				number, goastutil.CachedIdent(goast.IdentArgs))),
			size:   b.helperCall(suffixPaginationSize, builderField(fieldLimit), builderField(fieldOffset)),
			offset: pagination.Start,
			rank:   rankPagination,
		})
	}
	slices.SortStableFunc(edits, func(left, right edit) int {
		return cmp.Or(cmp.Compare(left.offset, right.offset), cmp.Compare(left.rank, right.rank))
	})
	return edits
}

// listEdits builds edits for expanded slice lists marked by the renderer.
//
// Runtime builders reject slice parameters, so this path handles only explicit list marks
// supplied by a renderer.
//
// Takes plan (*assembly) which describes the statement being assembled.
//
// Returns []edit which lists the SQL edits for slice parameters.
func (b *builder) listEdits(plan *assembly) []edit {
	calls := plan.arguments.ExpandCalls(b.emission)
	edits := make([]edit, 0, len(calls))
	for index, call := range calls {
		args := append([]ast.Expr{goastutil.AddressExpr(goastutil.CachedIdent(goast.IdentQuery))}, call.Args...)
		edits = append(edits, edit{
			write:  &ast.ExprStmt{X: b.helperCall("ExpandAt", args...)},
			size:   b.helperCall("ListSize", call.Args[1:]...),
			offset: plan.arguments.Rendered.Marks.Lists[index].Operator.Start,
			rank:   rankList,
		})
	}
	return edits
}

// extendOrder reports whether a caller's keys extend the written ORDER BY or replace the
// fallback supplied by a derived projection.
//
// Takes present (bool) which reports whether the SQL already contains the clause.
//
// Returns ast.Expr which reports whether to extend the existing ORDER BY clause.
func (b *builder) extendOrder(present bool) ast.Expr {
	appendOrder := boolIdent(present)
	if present && b.query.GroupedProjection != nil {
		switch {
		case b.query.Analysed.ReadsResultRows:
			appendOrder = boolIdent(false)
		case b.query.Analysed.FilteredTemplate != nil:
			appendOrder = &ast.BinaryExpr{X: lengthOfExpr(builderField(fieldPredicates)), Op: token.EQL, Y: goastutil.IntLit(0)}
		}
	}
	return appendOrder
}

// filterCount returns the call counting the values the caller's conditions bind.
//
// Returns ast.Expr which is the call.
func (b *builder) filterCount() ast.Expr {
	return b.helperCall(suffixFilterCount, builderField(fieldPredicates))
}

// statementCall returns the call query.<method>(arguments...) of the statement being
// written.
//
// Takes method (string) which names the method.
// Takes arguments (...ast.Expr) which are the call's arguments.
//
// Returns ast.Expr which is the call.
func statementCall(method string, arguments ...ast.Expr) ast.Expr {
	return goastutil.CallExpr(goastutil.SelectorExprFrom(goastutil.CachedIdent(goast.IdentQuery), method), arguments...)
}

// appendArgs returns the statement args = call, for a write that appends the values it
// binds.
//
// Takes call (ast.Expr) which is the write.
//
// Returns ast.Stmt which is the assignment.
func appendArgs(call ast.Expr) ast.Stmt {
	return goastutil.AssignStmt(goastutil.CachedIdent(goast.IdentArgs), call)
}

// filters reports whether an assembled query writes the caller's conditions, which holds
// when the builder takes conditions and the rendering has a place for them.
//
// Takes plan (*assembly) which says what is assembled.
//
// Returns bool which is true when it writes them.
func (b *builder) filters(plan *assembly) bool {
	return b.filter != nil && plan.arguments.Rendered.Marks.Filter != nil
}

// helperCall returns a call of a generated helper.
//
// Takes suffix (string) which names the helper without its prefix.
// Takes arguments (...ast.Expr) which are the call's arguments.
//
// Returns ast.Expr which is the call.
func (b *builder) helperCall(suffix string, arguments ...ast.Expr) ast.Expr {
	return goastutil.CallExpr(goastutil.CachedIdent(b.helper(suffix)), arguments...)
}

// allMethod constructs the All(ctx) terminal, which runs the assembled query and reads
// every row.
//
// Returns *ast.FuncDecl which is the All method declaration.
func (b *builder) allMethod() *ast.FuncDecl {
	row := b.query.Naming.Row
	limit := methods.LimitParameter(b.query, b.parameterAccess)
	if b.pagination != nil && limit == nil {
		limit = builderField(fieldLimit)
	}
	return b.terminal("All", &ast.ArrayType{Elt: goastutil.CachedIdent(row)}, []ast.Stmt{
		goastutil.DefineStmtMulti([]string{goast.IdentQuery, goast.IdentArgs, goast.IdentErr}, callOwn(methodBuildQuery)),
		methods.BuildErrCheck(goastutil.CachedIdent(goast.IdentNil)),
		goastutil.DefineStmtMulti([]string{goast.IdentRows, goast.IdentErr}, b.readerCall(b.emission.Driver.Connection.Query)),
		methods.BuildErrCheck(goastutil.CachedIdent(goast.IdentNil)),
		&ast.DeferStmt{Call: goastutil.CallExpr(goastutil.SelectorExprFrom(goastutil.CachedIdent(goast.IdentRows), "Close"))},
		methods.ResultsDeclaration(b.emission, goast.IdentItems, row),
		methods.CollectRows(b.emission, b.query, goast.IdentItems, limit),
		methods.BuildRowsErrCheck(),
		goastutil.ReturnStmt(goastutil.CachedIdent(goast.IdentItems), goastutil.CachedIdent(goast.IdentNil)),
	})
}

// oneMethod constructs the One(ctx) terminal, which runs the assembled query and reads
// one row. It returns the zero row with any error, never a row read in part.
//
// Returns *ast.FuncDecl which is the One method declaration.
func (b *builder) oneMethod() *ast.FuncDecl {
	const buildError = "buildErr"
	row := b.query.Naming.Row
	scan := methods.OneRowBody(b.emission, b.query, b.readerCall(b.emission.Driver.Connection.QueryRow))
	statements := make([]ast.Stmt, 0, 2+len(scan))
	statements = append(statements,
		goastutil.DefineStmtMulti([]string{goast.IdentQuery, goast.IdentArgs, buildError}, callOwn(methodBuildQuery)),
		&ast.IfStmt{
			Cond: &ast.BinaryExpr{X: goastutil.CachedIdent(buildError), Op: token.NEQ, Y: goastutil.CachedIdent(goast.IdentNil)},
			Body: goastutil.BlockStmt(goastutil.ReturnStmt(goastutil.CompositeLit(goastutil.CachedIdent(row)), goastutil.CachedIdent(buildError))),
		},
	)
	statements = append(statements, scan...)
	return b.terminal("One", goastutil.CachedIdent(row), statements)
}

// countMethod constructs the Count(ctx) terminal, which runs the assembled count and
// scans it, converting the driver's count type to int64 when it is another. It returns
// zero with any error.
//
// Returns *ast.FuncDecl which is the Count method declaration.
func (b *builder) countMethod() *ast.FuncDecl {
	countType := identInt64
	if scan := b.emission.Driver.Connection.CountScan; scan != "" {
		countType = scan
	}
	var result ast.Expr = goastutil.CachedIdent(identCount)
	if countType != identInt64 {
		result = goastutil.CallExpr(goastutil.CachedIdent(identInt64), result)
	}
	return b.terminal("Count", goastutil.CachedIdent(identInt64), []ast.Stmt{
		goastutil.DefineStmtMulti([]string{goast.IdentQuery, goast.IdentArgs, goast.IdentErr}, callOwn(methodBuildCountQuery)),
		methods.BuildErrCheck(goastutil.IntLit(0)),
		goastutil.VarDecl(identCount, goastutil.CachedIdent(countType)),
		goastutil.AssignStmt(goastutil.CachedIdent(goast.IdentErr), goastutil.CallExpr(
			goastutil.SelectorExprFrom(b.readerCall(b.emission.Driver.Connection.QueryRow), "Scan"),
			goastutil.AddressExpr(goastutil.CachedIdent(identCount)),
		)),
		methods.BuildErrCheck(goastutil.IntLit(0)),
		goastutil.ReturnStmt(result, goastutil.CachedIdent(goast.IdentNil)),
	})
}

// terminal wraps a terminal's body in its declaration, taking the context and returning a
// value and an error.
//
// Takes name (string) which names the terminal.
// Takes result (ast.Expr) which is the type of its value.
// Takes body ([]ast.Stmt) which is its body.
//
// Returns *ast.FuncDecl which is the method declaration.
func (b *builder) terminal(name string, result ast.Expr, body []ast.Stmt) *ast.FuncDecl {
	return &ast.FuncDecl{
		Recv: b.receiver(),
		Name: goastutil.CachedIdent(name),
		Type: &ast.FuncType{
			Params: goastutil.FieldList(goastutil.Field(goast.IdentCtx, goastutil.SelectorExpr(goast.IdentContext, goast.IdentContextType))),
			Results: goastutil.FieldList(
				goastutil.Field("", result),
				goastutil.Field("", goastutil.CachedIdent(goast.IdentError)),
			),
		},
		Body: goastutil.BlockStmt(body...),
	}
}

// readerCall returns the call a terminal runs its query with. The call is
// `builder.queries.<reader>.<method>(ctx, query, args...)`.
//
// Takes method (string) which is the connection method.
//
// Returns *ast.CallExpr which is the call.
func (b *builder) readerCall(method string) *ast.CallExpr {
	return &ast.CallExpr{
		Fun: goastutil.SelectorExprFrom(
			goastutil.SelectorExprFrom(builderField(goast.IdentQueriesReceiver), b.emission.Driver.Connection.Reader),
			method,
		),
		Args:     []ast.Expr{goastutil.CachedIdent(goast.IdentCtx), goastutil.CachedIdent(goast.IdentQuery), goastutil.CachedIdent(goast.IdentArgs)},
		Ellipsis: 1,
	}
}

// pendingErrorGuard constructs the guard that returns builder.pendingError, set by a
// chainable call that met an error, before anything is assembled.
//
// Takes zeroValues (...ast.Expr) which are returned ahead of the pending error.
//
// Returns *ast.IfStmt which is the guard statement.
func pendingErrorGuard(zeroValues ...ast.Expr) *ast.IfStmt {
	results := make([]ast.Expr, 0, len(zeroValues)+1)
	results = append(results, zeroValues...)
	return &ast.IfStmt{
		Cond: &ast.BinaryExpr{X: builderField(fieldPendingError), Op: token.NEQ, Y: goastutil.CachedIdent(goast.IdentNil)},
		Body: goastutil.BlockStmt(goastutil.ReturnStmt(append(results, builderField(fieldPendingError))...)),
	}
}

// callOwn returns the call builder.<method>() of the builder's own method.
//
// Takes method (string) which names the method.
//
// Returns ast.Expr which is the call.
func callOwn(method string) ast.Expr {
	return goastutil.CallExpr(goastutil.SelectorExprFrom(goastutil.CachedIdent(goast.IdentBuilder), method))
}

// lengthOf returns the call len(name).
//
// Takes name (string) which names the slice.
//
// Returns ast.Expr which is the call.
func lengthOf(name string) ast.Expr {
	return lengthOfExpr(goastutil.CachedIdent(name))
}

// lengthOfExpr builds a len call for a slice expression.
//
// Takes expression (ast.Expr) which evaluates to the slice.
//
// Returns ast.Expr which calls len with expression.
func lengthOfExpr(expression ast.Expr) ast.Expr {
	return goastutil.CallExpr(goastutil.CachedIdent("len"), expression)
}

// sum returns an expression plus others, leaving out a first term of zero when there are
// others.
//
// Takes first (ast.Expr) which is the first term.
// Takes others (...ast.Expr) which are added to it.
//
// Returns ast.Expr which is the sum.
func sum(first ast.Expr, others ...ast.Expr) ast.Expr {
	if literal, ok := first.(*ast.BasicLit); ok && literal.Value == "0" && len(others) > 0 {
		first, others = others[0], others[1:]
	}
	total := first
	for _, other := range others {
		total = &ast.BinaryExpr{X: total, Op: token.ADD, Y: other}
	}
	return total
}

// boolIdent returns the predeclared identifier of a boolean.
//
// Takes value (bool) which is the boolean.
//
// Returns ast.Expr which is true or false.
func boolIdent(value bool) ast.Expr {
	if value {
		return goastutil.CachedIdent(identTrue)
	}
	return goastutil.CachedIdent(identFalse)
}

// filteredHandover constructs the statement that runs a method's filtered form instead
// once Where added a condition.
//
// Takes method (string) which names the method assembling the filtered form.
//
// Returns ast.Stmt which is the handover.
func filteredHandover(method string) ast.Stmt {
	return &ast.IfStmt{
		Cond: &ast.BinaryExpr{X: lengthOfExpr(builderField(fieldPredicates)), Op: token.GTR, Y: goastutil.IntLit(0)},
		Body: goastutil.BlockStmt(goastutil.ReturnStmt(callOwn(method))),
	}
}
