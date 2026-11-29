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
	"maps"
	"slices"

	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/sqlmodel"
)

// Resolution holds the expression types and nested scopes of one query.
type Resolution struct {
	// Expressions gives each expression's type and any problem that prevented typing it.
	Expressions map[ExpressionUse]ResolvedExpression

	// Nested maps a nested query to the scope where its names resolve.
	Nested map[*ast.RawQueryAnalysis]ResolvedRelation

	// Children lists the structural and expression subqueries of each scope, in order.
	Children map[*ScopeChain][]*ast.RawQueryAnalysis

	// legacyBodies holds CTEs for dialects that describe their fields separately.
	legacyBodies map[*ast.RawCTEDefinition]*ast.RawQueryAnalysis

	// comparisons holds a select item's parameter comparisons in its own alias scope.
	comparisons map[*ast.Expression]comparisons

	// aliases records which lateral aliases were visible when each select item was typed.
	aliases map[*ast.Expression][]selectListItem

	// bindings keeps the parameters visible inside each resolved lambda.
	bindings map[ExpressionUse][]lambdaParameter

	// openMarkers records parameter occurrences whose type depends on an enclosing use.
	openMarkers map[ExpressionUse]*preparedOperand

	// boundResults identifies expressions whose result type is chosen at execution.
	boundResults map[ExpressionUse]bool

	// calls records properties of the overload chosen for each call.
	calls map[*ast.FunctionCallExpression]resolvedCall

	// depthLimits holds distinct depth warnings from silent resolution walks.
	depthLimits []*Error

	// ChangesData reports a call in the statement that may change data.
	ChangesData bool

	// OrderByAddsRows reports a set-returning call in the outer query's ORDER BY.
	OrderByAddsRows bool
}

// ExpressionUse identifies a node at a written use of an expression. A dialect may share
// a node between two clauses that give the same name different meanings.
type ExpressionUse struct {
	// Node is the expression being typed.
	Node ast.Expression

	// Item is the select item, clause expression or FROM argument list that contains Node.
	Item *ast.Expression

	// Lambda is the nearest enclosing lambda, or nil outside a lambda body.
	Lambda *ast.LambdaExpression
}

// ResolvedExpression records the result of typing an expression in its scope.
type ResolvedExpression struct {
	// Problem holds a failure to type the expression, or an interruption.
	Problem error

	// scope identifies the relation scope where the expression was typed.
	scope *ScopeChain

	// OperatorProblem records an operator the engine lacks for these operands.
	OperatorProblem *Error

	// Type holds the expression's engine type.
	Type sqlmodel.SQLType

	// call gives the chosen overload's facts for a function call.
	call resolvedCall

	// Nullable reports whether the expression can return NULL.
	Nullable bool
}

// ResolvedRelation holds a nested query's scope and the problems found building it.
type ResolvedRelation struct {
	// Scope holds the relations the query can see.
	Scope *ScopeChain

	// Problems holds the problems found registering relations.
	Problems []*Error

	// ArrayJoinProblems holds the problems found typing ARRAY JOIN aliases.
	ArrayJoinProblems []*Error
}

// RecordExpressions keeps the types and scopes the following resolution steps produce.
func (r *TypeResolver) RecordExpressions() {
	if r.query.Expressions == nil {
		r.query.Expressions = make(map[ExpressionUse]ResolvedExpression)
		r.query.Nested = make(map[*ast.RawQueryAnalysis]ResolvedRelation)
	}
}

// atItem returns the resolver for a written use of an expression.
//
// Takes item (*ast.Expression) which identifies the expression at this use site.
//
// Returns *TypeResolver which tracks the item's expression types when recording is
// enabled.
func (r *TypeResolver) atItem(item *ast.Expression) *TypeResolver {
	if r.query.Expressions == nil {
		return r
	}
	typed := *r
	typed.item = item
	typed.lambda = nil
	return &typed
}

// use identifies the expression under the current item and lambda bindings.
//
// Takes expr (ast.Expression) which contains the SQL expression to resolve.
//
// Returns ExpressionUse which identifies the expression and the bindings visible at this
// use.
func (r *TypeResolver) use(expr ast.Expression) ExpressionUse {
	return ExpressionUse{Node: expr, Item: r.item, Lambda: r.lambda}
}

// ResolveQuery completes expression and call facts after resolving projections and
// parameters.
//
// Even when a parent expression has an unsupported SQL feature, its operands may call
// functions that change data.
//
// Takes raw (*ast.RawQueryAnalysis) which is the outer query.
// Takes scope (*ScopeChain) which resolves the names of the outer query.
//
// Returns *Resolution which holds the expression types, nested scopes and call facts.
func (r *TypeResolver) ResolveQuery(ctx context.Context, raw *ast.RawQueryAnalysis, scope *ScopeChain) *Resolution {
	r.RecordExpressions()
	walk := resolutionWalk{typing: r.quiet(), visited: make(map[*ast.RawQueryAnalysis]bool), stopped: false}
	walk.query(ctx, raw, scope, 0)
	return r.query
}

// resolutionWalk fills the entries that projection and parameter typing left open.
type resolutionWalk struct {
	// typing resolves an expression in the scope of its query.
	typing *TypeResolver

	// visited ensures a query reached through two AST fields is entered once.
	visited map[*ast.RawQueryAnalysis]bool

	// stopped reports interruption by the dialect.
	stopped bool
}

// query resolves the expressions of a query and visits its nested queries.
//
// Takes raw (*ast.RawQueryAnalysis) which contains the parsed query.
// Takes scope (*ScopeChain) which resolves names visible at this point in the query.
// Takes depth (int) which measures the current nesting level.
func (w *resolutionWalk) query(ctx context.Context, raw *ast.RawQueryAnalysis, scope *ScopeChain, depth int) {
	if raw == nil || w.visited[raw] || w.stopped || ctx.Err() != nil {
		return
	}
	w.visited[raw] = true
	for index := range raw.OutputColumns {
		w.selectItem(ctx, &raw.OutputColumns[index].Expression, scope, depth+1)
	}
	w.clauses(ctx, raw, scope, depth)
	for index := range raw.RawTableValuedFunctions {
		w.tableFunction(ctx, &raw.RawTableValuedFunctions[index], scope, depth+1)
	}
	for index := range raw.ArrayJoinClauses {
		w.item(ctx, &raw.ArrayJoinClauses[index].Source, scope, depth+1, nil)
	}
	if raw.GroupingSets != nil {
		for index := range raw.GroupingSets.Keys {
			w.item(ctx, &raw.GroupingSets.Keys[index], scope, depth+1, nil)
		}
	}
	for nested := range ast.NestedQueries(raw) {
		w.structural(ctx, nested, scope, depth)
	}
	for index := range raw.CTEDefinitions {
		def := &raw.CTEDefinitions[index]
		if def.Query == nil {
			w.structural(ctx, w.typing.cteAnalysis(def), scope, depth)
		}
	}
}

// clauses completes clause expressions and records the outer query's ORDER BY shape.
//
// Takes raw (*ast.RawQueryAnalysis) which contains the parsed query.
// Takes scope (*ScopeChain) which resolves names visible at this point in the query.
// Takes depth (int) which measures the current nesting level.
func (w *resolutionWalk) clauses(ctx context.Context, raw *ast.RawQueryAnalysis, scope *ScopeChain, depth int) {
	for index := range raw.ClauseExpressions {
		item := &raw.ClauseExpressions[index]
		var addsRows *bool
		if depth == 0 && item.Clause.Includes(ast.ClauseOrderBy) {
			addsRows = &w.typing.query.OrderByAddsRows
		}
		w.clause(ctx, item, scope, depth+1, addsRows)
	}
}

// structural records and resolves a nested query carried outside an expression.
//
// Takes raw (*ast.RawQueryAnalysis) which contains the parsed query.
// Takes scope (*ScopeChain) which resolves names visible at this point in the query.
// Takes depth (int) which measures the current nesting level.
func (w *resolutionWalk) structural(ctx context.Context, raw *ast.RawQueryAnalysis, scope *ScopeChain, depth int) {
	w.typing.query.addChild(scope, raw)
	w.nested(ctx, raw, scope, depth+1)
}

// addChild records a nested query for the checks that consume the resolution.
//
// Takes parent (*ScopeChain) which resolves names visible in the enclosing query.
// Takes raw (*ast.RawQueryAnalysis) which contains the parsed query.
func (r *Resolution) addChild(parent *ScopeChain, raw *ast.RawQueryAnalysis) {
	if r.Children == nil {
		r.Children = make(map[*ScopeChain][]*ast.RawQueryAnalysis)
	}
	r.Children[parent] = append(r.Children[parent], raw)
}

// cteAnalysis returns the analysis shared by all consumers of a CTE, including a
// dialect's older form that stores the select list and relations directly on the CTE.
//
// Takes def (*ast.RawCTEDefinition) which contains the parsed CTE definition.
//
// Returns *ast.RawQueryAnalysis which contains the parsed or reconstructed body of the
// CTE.
func (r *TypeResolver) cteAnalysis(def *ast.RawCTEDefinition) *ast.RawQueryAnalysis {
	if def.Query != nil || r.query.Nested == nil {
		return cteBody(def)
	}
	if body, exists := r.query.legacyBodies[def]; exists {
		return body
	}
	if r.query.legacyBodies == nil {
		r.query.legacyBodies = make(map[*ast.RawCTEDefinition]*ast.RawQueryAnalysis)
	}
	body := cteBody(def)
	r.query.legacyBodies[def] = body
	return body
}

// nested gets the scope of a nested query, building one for a predicate subquery that
// projection typing never entered.
//
// Takes raw (*ast.RawQueryAnalysis) which contains the parsed query.
// Takes parent (*ScopeChain) which resolves names visible in the enclosing query.
// Takes depth (int) which measures the current nesting level.
func (w *resolutionWalk) nested(ctx context.Context, raw *ast.RawQueryAnalysis, parent *ScopeChain, depth int) {
	if raw == nil || w.visited[raw] || w.stopped || ctx.Err() != nil {
		return
	}
	if depth >= MaxExpressionResolveDepth {
		w.limit()
		return
	}
	relation, built := w.typing.query.Nested[raw]
	if !built {
		relation = w.typing.nestedScope(ctx, raw, parent)
	}
	w.query(ctx, raw, relation.Scope, depth)
}

// nestedScope builds and records the scope of a subquery that can see its outer query.
// Projection, parameter and clause checks then read the same relations.
//
// Takes raw (*ast.RawQueryAnalysis) which is the nested query.
// Takes parent (*ScopeChain) which is its enclosing scope.
//
// Returns ResolvedRelation which holds the nested scope and its problems.
func (r *TypeResolver) nestedScope(ctx context.Context, raw *ast.RawQueryAnalysis, parent *ScopeChain) ResolvedRelation {
	if relation, built := r.query.Nested[raw]; built && relation.Scope.parent == parent {
		return relation
	}
	scope := parent.CreateChildScope(ScopeKindSubquery)
	maps.Copy(scope.CTEs, parent.CTEs)
	builder := r.ScopeBuilder()
	relation := ResolvedRelation{
		Scope:             scope,
		Problems:          builder.BuildQueryScope(ctx, raw, scope),
		ArrayJoinProblems: builder.ResolveArrayJoinClauses(ctx, raw.ArrayJoinClauses, scope),
	}
	if r.query.Nested != nil {
		r.query.Nested[raw] = relation
	}
	return relation
}

// selectItem restores the lateral aliases that were visible at this point in the select
// list while completing any operand left open by its parent.
//
// Takes item (*ast.Expression) which identifies the expression at this use site.
// Takes scope (*ScopeChain) which resolves names visible at this point in the query.
// Takes depth (int) which measures the current nesting level.
func (w *resolutionWalk) selectItem(ctx context.Context, item *ast.Expression, scope *ScopeChain, depth int) {
	if aliases := w.typing.query.aliases[item]; scope != nil && len(aliases) > 0 {
		enclosing := scope.selectList
		scope.selectList = &selectListAliases{items: aliases, named: nil, outer: nil}
		defer func() { scope.selectList = enclosing }()
	}
	w.item(ctx, item, scope, depth, nil)
}

// clause supplies the binding environment shared by row-shape and expression analysis.
//
// Takes clause (*ast.ClauseExpression) which identifies the clause and its expression.
// Takes scope (*ScopeChain) which resolves names visible at this point in the query.
// Takes depth (int) which measures the current nesting level.
// Takes addsRows (*bool) which receives true for a set-returning ORDER BY call when
// supplied.
func (w *resolutionWalk) clause(ctx context.Context, clause *ast.ClauseExpression, scope *ScopeChain, depth int, addsRows *bool) {
	restore := scope.exposeAliasOperands(clause.Clause)
	defer restore()
	w.item(ctx, &clause.Expression, scope, depth, addsRows)
}

// orderCanAddRows completes ORDER BY expressions when row cardinality is needed during
// subquery typing. The enclosing query subsequently consumes the same expression table.
//
// Takes raw (*ast.RawQueryAnalysis) which contains the parsed query.
// Takes scope (*ScopeChain) which resolves names visible at this point in the query.
//
// Returns bool which reports a set-returning ORDER BY call or an interrupted check.
func (r *TypeResolver) orderCanAddRows(ctx context.Context, raw *ast.RawQueryAnalysis, scope *ScopeChain) bool {
	var walk *resolutionWalk
	var addsRows bool
	for index := range raw.ClauseExpressions {
		clause := &raw.ClauseExpressions[index]
		if !clause.Clause.Includes(ast.ClauseOrderBy) {
			continue
		}
		if walk == nil {
			r.RecordExpressions()
			walk = &resolutionWalk{typing: r.quiet(), visited: map[*ast.RawQueryAnalysis]bool{raw: true}, stopped: false}
		}
		walk.clause(ctx, clause, scope, 1, &addsRows)
		if addsRows || walk.stopped {
			return true
		}
	}
	return false
}

// item completes one expression in the binding environment that its clause provides.
//
// Takes item (*ast.Expression) which identifies the expression at this use site.
// Takes scope (*ScopeChain) which resolves names visible at this point in the query.
// Takes depth (int) which measures the current nesting level.
// Takes ordering (*bool) which receives true for a set-returning call when supplied.
func (w *resolutionWalk) item(ctx context.Context, item *ast.Expression, scope *ScopeChain, depth int, ordering *bool) {
	enclosing := w.typing
	w.typing = enclosing.atItem(item)
	w.expression(ctx, *item, scope, depth, ordering)
	w.typing = enclosing
}

// expression fills entries missing under an untyped expression and reads the chosen
// overload of every call. Only calls in the outer ORDER BY can add rows to that query.
//
// Takes expr (ast.Expression) which contains the SQL expression to resolve.
// Takes scope (*ScopeChain) which resolves names visible at this point in the query.
// Takes depth (int) which measures the current nesting level.
// Takes ordering (*bool) which receives true for a set-returning call when supplied.
func (w *resolutionWalk) expression(ctx context.Context, expr ast.Expression, scope *ScopeChain, depth int, ordering *bool) {
	if expr == nil || w.stopped || ctx.Err() != nil {
		return
	}
	if depth >= MaxExpressionResolveDepth {
		w.limit()
		w.deepReferences(ctx, expr, scope)
		return
	}
	result, typed := w.typing.query.Expressions[w.typing.use(expr)]
	if !typed || result.scope != scope {
		_, _, _ = w.typing.resolveExpressionType(ctx, expr, scope, nil)
		result = w.typing.query.Expressions[w.typing.use(expr)]
	}
	if interrupted(result.Problem) {
		w.stopped = true
		return
	}
	if call, isCall := expr.(*ast.FunctionCallExpression); isCall && call.FunctionName != "" {
		w.typing.query.ChangesData = w.typing.query.ChangesData || result.call.changesData
		if ordering != nil && result.call.returnsSet {
			*ordering = true
		}
	}
	if nested, holds := ast.InnerQuery(expr); holds {
		w.typing.query.addChild(scope, nested)
		w.nested(ctx, nested, scope, depth+1)
	}
	enclosing := w.typing
	w.typing = enclosing.forOperands(expr)
	for operand := range operands(expr) {
		w.expression(ctx, operand, scope, depth+1, ordering)
	}
	w.typing = enclosing
}

// forOperands returns the lexical bindings of the operands of an expression. A lambda can
// have an untyped parent, so its declared parameters can lack an offered list.
//
// Takes expr (ast.Expression) which contains the SQL expression to resolve.
//
// Returns *TypeResolver which resolves operands with their enclosing lambda bindings.
func (r *TypeResolver) forOperands(expr ast.Expression) *TypeResolver {
	lambda, isLambda := expr.(*ast.LambdaExpression)
	if !isLambda {
		return r
	}
	bound := *r
	bound.lambda = lambda
	if parameters, resolved := r.query.bindings[r.use(lambda)]; resolved {
		bound.lambdaParameters = parameters
	} else {
		bound.lambdaParameters = slices.Clone(r.lambdaParameters)
		for _, name := range lambda.Parameters {
			bound.lambdaParameters = append(bound.lambdaParameters, lambdaParameter{
				name: name, sqlType: sqlmodel.NewSQLType(sqlmodel.TypeCategoryUnknown, ""), nullable: true,
			})
		}
	}
	return &bound
}

// deepReferences resolves names and operators beyond the expression depth limit while
// leaving the enclosing type unknown.
//
// Takes expr (ast.Expression) which contains the SQL expression to resolve.
// Takes scope (*ScopeChain) which resolves names visible at this point in the query.
func (w *resolutionWalk) deepReferences(ctx context.Context, expr ast.Expression, scope *ScopeChain) {
	type pending struct {
		node   ast.Expression
		typing *TypeResolver
	}
	stack := []pending{{node: expr, typing: w.typing}}
	for len(stack) != 0 && !w.stopped && ctx.Err() == nil {
		last := len(stack) - 1
		entry := stack[last]
		stack = stack[:last]
		if inner, holds := ast.InnerQuery(entry.node); holds {
			w.typing.query.addChild(scope, inner)
			w.nested(ctx, inner, scope, scope.Depth()+1)
		}
		if w.referenceNeedsType(entry.node) {
			result, resolved := entry.typing.query.Expressions[entry.typing.use(entry.node)]
			if !resolved || result.scope != scope {
				_, _, result.Problem = entry.typing.resolveExpressionType(ctx, entry.node, scope, nil)
			}
			w.stopped = interrupted(result.Problem)
		}
		bound := entry.typing.forOperands(entry.node)
		for operand := range operands(entry.node) {
			stack = append(stack, pending{node: operand, typing: bound})
		}
		slices.Reverse(stack[last:])
	}
}

// referenceNeedsType reports a name or operator whose diagnostic needs an engine type.
//
// Takes node (ast.Expression) which identifies the expression being checked.
//
// Returns bool which reports whether checking the reference requires its type.
func (w *resolutionWalk) referenceNeedsType(node ast.Expression) bool {
	switch typed := node.(type) {
	case *ast.FunctionCallExpression:
		return typed.FunctionName != ""
	case *ast.BinaryOpExpression:
		port := w.typing.capabilities.OperatorRequirements
		return port != nil && port.RequiresOperands(typed.Operator)
	default:
		return false
	}
}

// limit records the part of a query whose calls could not be checked.
func (w *resolutionWalk) limit() {
	w.typing.query.ChangesData = true
	w.typing.noteDepthLimit(depthLimitError(
		"the query nests expressions or subqueries more than %d levels deep, so it was not checked for calls that change data "+
			"beyond the limit and is taken to change data", MaxExpressionResolveDepth))
}

// tableFunction resolves the calls a FROM item reads and their arguments.
//
// Takes ref (*ast.RawTableValuedFunctionReference) which describes the functions in the
// FROM item.
// Takes scope (*ScopeChain) which resolves names visible at this point in the query.
// Takes depth (int) which measures the current nesting level.
func (w *resolutionWalk) tableFunction(ctx context.Context, ref *ast.RawTableValuedFunctionReference, scope *ScopeChain, depth int) {
	if len(ref.Functions) == 0 {
		w.fromCall(ctx, ref.FunctionName, ref.Arguments, scope, depth)
		return
	}
	for index := range ref.Functions {
		w.fromCall(ctx, ref.Functions[index].FunctionName, ref.Functions[index].Arguments, scope, depth)
	}
}

// fromCall records the data access of a known FROM function. An unknown table-valued
// function is treated as read-only.
//
// Takes name (string) which names the function in the FROM clause.
// Takes arguments ([]ast.Expression) which lists the function's argument expressions.
// Takes scope (*ScopeChain) which resolves names visible at this point in the query.
// Takes depth (int) which measures the current nesting level.
func (w *resolutionWalk) fromCall(ctx context.Context, name string, arguments []ast.Expression, scope *ScopeChain, depth int) {
	if w.stopped || ctx.Err() != nil {
		return
	}
	enclosing := w.typing
	if len(arguments) > 0 {
		w.typing = enclosing.atItem(&arguments[0])
		defer func() { w.typing = enclosing }()
	}
	schema, base := splitFunctionName(name)
	typed := w.typing.resolveCallArguments(ctx, arguments, scope, nil)
	match, problem, err := w.typing.functionResolver.resolveCall(ctx, base, schema, typed)
	if err != nil {
		w.stopped = true
		return
	}
	if problem == nil && match != nil && match.dataAccess != sqlmodel.DataAccessReadOnly {
		w.typing.query.ChangesData = true
	}
	for _, arg := range arguments {
		w.expression(ctx, arg, scope, depth+1, nil)
	}
}
