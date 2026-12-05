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

package check

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"seagull.sh/seagull/internal/diag"
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/resolve"
)

// clauseReferencePass checks names and operators in query clauses, nested queries, UPDATE
// assignments and FROM-call arguments.
//
// An unknown column produces Q001. Unknown functions and unavailable operators produce
// Q005. Checks respect clause-specific aliases and implicit columns. INSERT VALUES,
// lambda parameters, struct fields and columns of unknown relations are excluded.
type clauseReferencePass struct {
	// dialect holds the dialect's system columns and alias rules.
	dialect *dialectFacts
}

// Analyse checks every clause expression of the query and of each query nested in it.
//
// Takes subject (*DiagnosticContext) which carries the query, its raw analysis and its
// scope.
//
// Returns []diag.SourceError which holds a Q001 warning per unknown column and a Q005
// warning per unknown function or missing operator, or nil when the context lacks what
// the pass needs.
func (p *clauseReferencePass) Analyse(ctx context.Context, subject *DiagnosticContext) []diag.SourceError {
	if subject == nil || subject.RawAnalysis == nil || subject.Scope == nil || subject.Query == nil || p.dialect == nil || subject.Resolution == nil {
		return nil
	}
	checker := newReferenceChecker(p.dialect, subject)
	checker.checkQuery(ctx, subject.RawAnalysis, subject.Scope)
	return checker.problems.finish()
}

// referenceKey identifies one reported problem, so a name reached twice, as a subquery
// reachable both from a clause expression and from the predicate subqueries is, is
// reported once.
type referenceKey struct {
	// code is the diagnostic code.
	code string

	// message is the diagnostic message.
	message string

	// start is the offset of the name.
	start int
}

// referenceChecker walks the clause expressions of one query and the queries nested in
// it.
type referenceChecker struct {
	// resolution holds the already typed expressions and nested query scopes.
	resolution *resolve.Resolution

	// problems places the problems found in the query.
	problems *queryReporter

	// reported indexes the subjects of the diagnostics the query had before the pass ran,
	// such as the parameter resolver's report of a column a placeholder is compared with.
	reported reportedSubjects

	// seen holds the problems already reported.
	seen map[referenceKey]struct{}

	// visited holds the nested queries already checked, so a query reachable both from a
	// clause expression and from the predicate subqueries is built and checked once.
	visited map[*ast.RawQueryAnalysis]struct{}

	// systemColumns lists the columns every table has without declaring them.
	systemColumns []string

	// selectAliases is the set of clauses a select-list alias is visible in.
	selectAliases ast.Clause

	// bareSelectAliases is the set of those clauses where an alias may stand only as a whole
	// item.
	bareSelectAliases ast.Clause
}

// newReferenceChecker returns the checker of one query's references.
//
// Takes facts (*dialectFacts) which gives the dialect's system columns and alias rules.
// Takes subject (*DiagnosticContext) which carries the query and its diagnostics so far,
// and its Query is not nil.
//
// Returns *referenceChecker which has reported nothing yet.
func newReferenceChecker(facts *dialectFacts, subject *DiagnosticContext) *referenceChecker {
	return &referenceChecker{
		resolution:        subject.Resolution,
		problems:          newQueryReporter(subject.Filename, subject.Query.SQL, subject.Query.Line),
		reported:          newReportedSubjects(subject.ExistingDiagnostics),
		seen:              make(map[referenceKey]struct{}),
		visited:           make(map[*ast.RawQueryAnalysis]struct{}),
		systemColumns:     facts.info.SystemColumns,
		selectAliases:     facts.info.SelectAliases,
		bareSelectAliases: facts.info.BareSelectAliases,
	}
}

// checkQuery checks the clause expressions of a query and then of every query nested in
// it.
//
// Takes raw (*ast.RawQueryAnalysis) which is the query.
// Takes scope (*resolve.ScopeChain) which resolves the query's names, and its depth is
// the query's nesting depth.
func (c *referenceChecker) checkQuery(ctx context.Context, raw *ast.RawQueryAnalysis, scope *resolve.ScopeChain) {
	if raw == nil {
		return
	}
	aliases := outputAliases(raw.OutputColumns)
	unresolved := unresolvedRelations(raw, scope)
	for index := range raw.ClauseExpressions {
		clauseExpression := &raw.ClauseExpressions[index]
		if clauseExpression.Clause.Includes(ast.ClauseInsertValue) {
			continue
		}
		c.checkExpression(ctx, clauseExpression.Expression, expressionContext{
			site:             &clauseExpression.Expression,
			scope:            scope,
			aliases:          aliases,
			lambdaParameters: nil,
			unresolved:       unresolved,
			clause:           clauseExpression.Clause,
			item:             clauseExpression.Expression,
		})
	}
	c.checkTableFunctionArguments(ctx, raw.RawTableValuedFunctions, expressionContext{
		site:             nil,
		scope:            scope,
		aliases:          nil,
		lambdaParameters: nil,
		unresolved:       unresolved,
		clause:           0,
		item:             nil,
	})
	for _, nested := range c.resolution.Children[scope] {
		c.checkNestedQuery(ctx, nested, scope)
	}
}

// checkTableFunctionArguments checks the arguments of a query's FROM-clause function
// calls in the query's whole scope, so an argument reading a relation registered later,
// as a LATERAL call may, still resolves, but the select list's aliases are not visible
// there.
//
// Takes references ([]ast.RawTableValuedFunctionReference) which are the calls.
// Takes where (expressionContext) which says where the arguments sit.
func (c *referenceChecker) checkTableFunctionArguments(
	ctx context.Context,
	references []ast.RawTableValuedFunctionReference,
	where expressionContext,
) {
	for index := range references {
		if len(references[index].Arguments) > 0 {
			where.site = &references[index].Arguments[0]
			for _, argument := range references[index].Arguments {
				c.checkExpression(ctx, argument, where)
			}
		}
		for callIndex := range references[index].Functions {
			args := references[index].Functions[callIndex].Arguments
			if len(args) == 0 {
				continue
			}
			where.site = &args[0]
			for _, argument := range args {
				c.checkExpression(ctx, argument, where)
			}
		}
	}
}

// checkNestedQuery checks a nested query against its recorded scope.
//
// The nested scope is a child of the enclosing query's scope, allowing correlated
// references and access to its CTEs, including recursive CTE references. It shares the
// enclosing depth budget, and each query is checked once. Checking stops when the context
// is done or nesting reaches resolve.MaxExpressionResolveDepth.
//
// Missing catalogue relations and ARRAY JOIN sources that could not be found or typed are
// reported unless the analyser has already reported them.
//
// Takes raw (*ast.RawQueryAnalysis) which is the nested query.
// Takes parent (*resolve.ScopeChain) which is the enclosing query's scope.
func (c *referenceChecker) checkNestedQuery(ctx context.Context, raw *ast.RawQueryAnalysis, parent *resolve.ScopeChain) {
	if raw == nil || parent.Depth() >= resolve.MaxExpressionResolveDepth || ctx.Err() != nil {
		return
	}
	if _, checked := c.visited[raw]; checked {
		return
	}
	c.visited[raw] = struct{}{}
	relation, resolved := c.resolution.Nested[raw]
	if !resolved {
		return
	}
	for _, problem := range relation.Problems {
		if problem != nil && problem.Code == diag.CodeUnknownTable {
			c.reportResolutionProblem(problem)
		}
	}
	for _, problem := range relation.ArrayJoinProblems {
		c.reportResolutionProblem(problem)
	}
	c.checkQuery(ctx, raw, relation.Scope)
	c.checkOutputColumns(ctx, raw, relation.Scope)
}

// reportResolutionProblem reports a problem building a nested query's scope found, unless
// the analyser reported it already, as it does for a CTE body or a derived table.
//
// Takes problem (*resolve.Error) which is the problem, and nil reports nothing.
func (c *referenceChecker) reportResolutionProblem(problem *resolve.Error) {
	if problem == nil || c.reported.has(problem.Code, problem.Subject) {
		return
	}
	c.report(ast.Span{Start: problem.Span.Start, End: problem.Span.End}, problem, problem.Severity, problem.Message)
}

// checkOutputColumns checks the columns a nested query's select list names, which the
// analyser types only for the query's own select list, and a star names no column.
//
// Takes raw (*ast.RawQueryAnalysis) which is the nested query.
// Takes scope (*resolve.ScopeChain) which resolves its names.
func (c *referenceChecker) checkOutputColumns(ctx context.Context, raw *ast.RawQueryAnalysis, scope *resolve.ScopeChain) {
	where := expressionContext{
		site:             nil,
		scope:            scope,
		aliases:          nil,
		lambdaParameters: nil,
		unresolved:       unresolvedRelations(raw, scope),
		clause:           ast.ClauseSelectList,
		item:             nil,
	}
	for index := range raw.OutputColumns {
		column := &raw.OutputColumns[index]
		where.site = &column.Expression
		switch {
		case column.IsStar:
			continue
		case column.Expression != nil:
			c.checkExpression(ctx, column.Expression, where)
		case column.ColumnName != "":
			c.checkColumn(&ast.ColumnRefExpression{TableAlias: column.TableAlias, ColumnName: column.ColumnName, Span: ast.Span{}}, where)
		}
	}
}

// checkExpression checks every column and function an expression names, and every query
// nested in it.
//
// The expression is walked with an explicit stack over ast.Children, so a tree of any
// depth is checked without exhausting the goroutine's stack. A lambda's body is checked
// with the lambda's parameters visible, because its bindings stand for values written
// elsewhere in the call and are checked there.
//
// Takes expression (ast.Expression) which is the expression.
// Takes where (expressionContext) which says where it sits.
func (c *referenceChecker) checkExpression(ctx context.Context, expression ast.Expression, where expressionContext) {
	stack := []pendingExpression{{expression: expression, lambda: nil, lambdaParameters: where.lambdaParameters}}
	for len(stack) > 0 {
		last := len(stack) - 1
		pending := stack[last]
		stack[last] = pendingExpression{expression: nil, lambda: nil, lambdaParameters: nil}
		stack = stack[:last]
		if pending.expression == nil {
			continue
		}
		here := where
		here.lambdaParameters = pending.lambdaParameters
		if inner, holds := ast.InnerQuery(pending.expression); holds {
			c.checkNestedQuery(ctx, inner, where.scope)
			continue
		}
		switch typed := pending.expression.(type) {
		case *ast.ColumnRefExpression:
			c.checkColumn(typed, here)
			continue
		case *ast.LambdaExpression:
			parameters := append(slices.Clone(pending.lambdaParameters), typed.Parameters...)
			stack = append(stack, pendingExpression{expression: typed.Body, lambda: typed, lambdaParameters: parameters})
			continue
		case *ast.FunctionCallExpression:
			c.checkFunction(typed, here, pending.lambda)
		case *ast.BinaryOpExpression:
			c.checkOperator(typed, here, pending.lambda)
		}
		mark := len(stack)
		for child := range ast.Children(pending.expression) {
			stack = append(stack, pendingExpression{expression: child, lambda: pending.lambda, lambdaParameters: pending.lambdaParameters})
		}
		slices.Reverse(stack[mark:])
	}
}

// checkFunction reports a function that neither the catalogue nor the engine recognises.
//
// Takes call (*ast.FunctionCallExpression) which is the call.
// Takes where (expressionContext) which says where it sits.
// Takes lambda (*ast.LambdaExpression) which is the enclosing lambda, if any.
func (c *referenceChecker) checkFunction(call *ast.FunctionCallExpression, where expressionContext, lambda *ast.LambdaExpression) {
	if call.FunctionName == "" {
		return
	}
	err := c.resolution.Expressions[resolve.ExpressionUse{Node: call, Item: where.site, Lambda: lambda}].Problem
	if resolveError, ok := errors.AsType[*resolve.Error](err); ok && resolveError.Code == diag.CodeUnknownFunction &&
		!c.reported.has(resolveError.Code, resolveError.Subject) {
		c.report(call.Span, resolveError, diag.SeverityWarning, resolveError.Message)
	}
}

// checkOperator reports an operator the engine lacks between the types of its operands,
// or has only with an extension the schema does not hold. checkExpression checks its
// operands.
//
// Takes operation (*ast.BinaryOpExpression) which is the operation.
// Takes where (expressionContext) which says where it sits.
// Takes lambda (*ast.LambdaExpression) which is the enclosing lambda, if any.
func (c *referenceChecker) checkOperator(operation *ast.BinaryOpExpression, where expressionContext, lambda *ast.LambdaExpression) {
	problem := c.resolution.Expressions[resolve.ExpressionUse{Node: operation, Item: where.site, Lambda: lambda}].OperatorProblem
	if problem == nil || c.reported.has(problem.Code, problem.Subject) {
		return
	}
	c.report(ast.Span{Start: problem.Span.Start, End: problem.Span.End}, problem, problem.Severity, problem.Message)
}

// checkColumn reports a column reference that resolves to nothing the query can see.
//
// Takes reference (*ast.ColumnRefExpression) which is the reference.
// Takes where (expressionContext) which says where it sits.
func (c *referenceChecker) checkColumn(reference *ast.ColumnRefExpression, where expressionContext) {
	if reference.ColumnName == "" {
		return
	}
	_, _, err := where.scope.ResolveColumn(reference.TableAlias, reference.ColumnName)
	if err == nil || errors.Is(err, resolve.ErrScopeChainDepthExceeded) {
		return
	}
	resolveError, ok := errors.AsType[*resolve.Error](err)
	if !ok || resolveError.Code != diag.CodeUnknownColumn || c.excused(reference, where) {
		return
	}
	if c.reported.has(resolveError.Code, resolveError.Subject) {
		return
	}
	message := resolveError.Message
	switch {
	case reference.TableAlias != "" || !c.matches(where.scope, where.aliases, reference.ColumnName):
	case c.selectAliases.Includes(where.clause):
		message = fmt.Sprintf("%s; the select list's alias %q stands only alone in %s, not inside an expression", message,
			reference.ColumnName, where.clause)
	default:
		message = fmt.Sprintf("%s; the select list's alias %q is not visible in %s", message, reference.ColumnName, where.clause)
	}
	c.report(reference.Span, resolveError, diag.SeverityWarning, message)
}

// excused reports valid references that need no column in the query's relations.
//
// Takes reference (*ast.ColumnRefExpression) which is the reference.
// Takes where (expressionContext) which says where it sits.
//
// Returns bool which is true when the reference must not be reported.
func (c *referenceChecker) excused(reference *ast.ColumnRefExpression, where expressionContext) bool {
	if c.matches(where.scope, c.systemColumns, reference.ColumnName) {
		return true
	}
	if reference.TableAlias != "" {
		return c.excusedQualified(reference, where)
	}
	if len(where.unresolved) > 0 || c.matches(where.scope, where.lambdaParameters, reference.ColumnName) {
		return true
	}
	if _, _, isRow := where.scope.ResolveRowValue(reference.ColumnName); isRow {
		return true
	}
	if c.selectAliases.Includes(where.clause) && c.matches(where.scope, where.aliases, reference.ColumnName) {
		return !c.bareSelectAliases.Includes(where.clause) || ast.Expression(reference) == where.item
	}
	for _, table := range where.scope.OrderedTables() {
		if len(table.Columns) == 0 {
			return true
		}
	}
	return false
}

// excusedQualified reports whether a qualified column reference that resolves to no
// column of the query's relations is still valid, which holds for a field of a lambda
// parameter or of a struct or composite column, or a column of a relation whose columns
// the analyser could not learn.
//
// Takes reference (*ast.ColumnRefExpression) which is the qualified reference.
// Takes where (expressionContext) which says where it sits.
//
// Returns bool which is true when the reference must not be reported.
func (c *referenceChecker) excusedQualified(reference *ast.ColumnRefExpression, where expressionContext) bool {
	if c.matches(where.scope, where.lambdaParameters, reference.TableAlias) || c.matches(where.scope, where.unresolved, reference.TableAlias) {
		return true
	}
	if _, _, err := where.scope.ResolveColumn("", reference.TableAlias); err == nil {
		return true
	}
	table, exists := where.scope.Table(reference.TableAlias)
	return exists && len(table.Columns) == 0
}

// matches reports whether a name is one of a list of names, compared under the dialect's
// identifier rules.
//
// Takes scope (*resolve.ScopeChain) which supplies the identifier rules.
// Takes names ([]string) which are the candidates.
// Takes name (string) which is the name.
//
// Returns bool which is true when the name is one of them.
func (*referenceChecker) matches(scope *resolve.ScopeChain, names []string, name string) bool {
	identifiers := scope.Rules().Identifiers
	for _, candidate := range names {
		if identifiers.Equal(identifiers.Fold(candidate, false), name) || identifiers.Equal(candidate, name) {
			return true
		}
	}
	return false
}

// report records a problem once, at the name's position when the dialect recorded it and
// on the query otherwise.
//
// Takes span (ast.Span) which locates the name in the query block's text.
// Takes problem (*resolve.Error) which gives the code, suggestion and subject.
// Takes severity (diag.ErrorSeverity) which is how serious the problem is.
// Takes message (string) which describes the problem.
func (c *referenceChecker) report(span ast.Span, problem *resolve.Error, severity diag.ErrorSeverity, message string) {
	key := referenceKey{code: problem.Code, message: message, start: span.Start}
	if _, exists := c.seen[key]; exists {
		return
	}
	c.seen[key] = struct{}{}
	c.problems.add(span, problem.Code, severity, message, problem.Suggestion, problem.Subject)
}

// expressionContext is where in a query an expression is checked.
type expressionContext struct {
	// site locates the clause item whose names are being checked.
	site *ast.Expression

	// item is the whole clause item the expression sits in, which an alias may stand as
	// where only a bare alias is visible.
	item ast.Expression

	// scope resolves the query's names.
	scope *resolve.ScopeChain

	// aliases lists the aliases the query's select list gives its columns.
	aliases []string

	// lambdaParameters lists the parameters of the lambdas the expression sits in.
	lambdaParameters []string

	// unresolved lists the names of the query's relations the analyser could not find, such
	// as an unknown table it has reported already.
	unresolved []string

	// clause is the clause the expression sits in.
	clause ast.Clause
}

// pendingExpression is an expression waiting to be checked, with the parameters of the
// lambdas it sits in.
type pendingExpression struct {
	// lambda is the nearest enclosing lambda.
	lambda *ast.LambdaExpression

	// expression is the expression.
	expression ast.Expression

	// lambdaParameters lists the parameters of the lambdas it sits in.
	lambdaParameters []string
}

// unresolvedRelations lists the names a query's relations are visible under that its
// scope does not hold, because the analyser could not find them, such as an unknown
// table, view, table-valued function or derived table, which the analyser reports itself.
//
// A name the query uses through such a relation cannot be judged, so it is not reported
// again.
//
// Takes raw (*ast.RawQueryAnalysis) which is the query.
// Takes scope (*resolve.ScopeChain) which holds the relations the analyser found.
//
// Returns []string which holds the names, or nil when every relation resolved.
func unresolvedRelations(raw *ast.RawQueryAnalysis, scope *resolve.ScopeChain) []string {
	names := make([]string, 0, len(raw.FromTables)+len(raw.JoinClauses)+len(raw.RawTableValuedFunctions)+len(raw.RawDerivedTables))
	for _, reference := range raw.FromTables {
		names = append(names, visibleName(reference))
	}
	for _, join := range raw.JoinClauses {
		names = append(names, visibleName(join.Table))
	}
	for index := range raw.RawTableValuedFunctions {
		names = append(names, raw.RawTableValuedFunctions[index].Alias)
	}
	for _, derived := range raw.RawDerivedTables {
		names = append(names, derived.Alias)
	}
	var unresolved []string
	for _, name := range names {
		if _, found := scope.Table(name); name != "" && !found {
			unresolved = append(unresolved, name)
		}
	}
	return unresolved
}

// visibleName returns the name a FROM or JOIN reference is visible under, its alias or,
// when it has none, its name.
//
// Takes reference (ast.TableReference) which names the relation and its alias.
//
// Returns string which is the visible name.
func visibleName(reference ast.TableReference) string {
	if reference.Alias != "" {
		return reference.Alias
	}
	return reference.Name
}

// outputAliases lists the names a query's select list gives its columns.
//
// Takes columns ([]ast.RawOutputColumn) which are the select list's columns.
//
// Returns []string which holds the names.
func outputAliases(columns []ast.RawOutputColumn) []string {
	aliases := make([]string, 0, len(columns))
	for _, column := range columns {
		if column.Name != "" {
			aliases = append(aliases, column.Name)
		}
	}
	return aliases
}
