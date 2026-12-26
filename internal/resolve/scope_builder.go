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
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"seagull.sh/seagull/internal/diag"
	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/sqlmodel"
)

const (
	// relationKindCTE names a CTE in a column list problem.
	relationKindCTE = "CTE"

	// relationKindDerived names a derived table in a column list problem.
	relationKindDerived = "derived table"
)

// errBrokenView marks a reference to a view the engine no longer resolves.
var errBrokenView = errors.New("the engine no longer resolves this view")

// ScopeBuilder populates scope chains from raw query analyses. It is the one place that
// turns the relations of a parsed query (CTEs, FROM and JOIN tables, table-valued
// functions, derived tables, ARRAY JOIN aliases and compound branches) into scope
// entries.
//
// The builder serves two callers with one set of primitives (relation lookup, CTE
// reference matching, table-valued function registration and column scoping):
//
//   - The reporting path (BuildQueryScope and the methods it calls) backs top-level query
//     analysis and view and function-body replay. Every relation that cannot be resolved
//     produces a diagnostic.
//   - The silent path (addRawTablesToScope and the methods it calls) backs the type
//     resolver's inner-subquery scopes. It skips anything it cannot resolve, because the
//     top-level pass owns those diagnostics.
//
// Both paths take the nesting depth of a query from the scope it is resolved in, which is
// one deeper than its enclosing query's, so every walk into a nested query, whichever
// path or caller starts it, spends the same budget of MaxExpressionResolveDepth levels.
//
// A ScopeBuilder is not safe for concurrent use because it shares its TypeResolver.
type ScopeBuilder struct {
	// engine holds the dialect used for type normalisation, promotion and table-valued
	// function schemas. It is nil when the builder was derived from a type resolver whose
	// engine only implements the type-system port, in which case table-valued functions in
	// inner subqueries are skipped.
	engine dialect.DialectPort

	// capabilities holds the optional ports the engine implements, resolved once when the
	// builder is built.
	capabilities dialect.Capabilities

	// catalogue holds the schema catalogue that relations are resolved against.
	catalogue *sqlmodel.Catalogue

	// TypeResolver holds the resolver used to type CTE, derived-table and compound-branch
	// projections.
	TypeResolver *TypeResolver
}

// NewScopeBuilder creates a scope builder over the given engine, catalogue and type
// resolver.
//
// Takes engine (dialect.DialectPort) which supplies type rules and table-valued function
// schemas.
// Takes catalogue (*sqlmodel.Catalogue) which holds the relations to resolve against.
// Takes typeResolver (*TypeResolver) which types the projections the builder registers.
//
// Returns *ScopeBuilder which is ready to populate scope chains.
func NewScopeBuilder(engine dialect.DialectPort, catalogue *sqlmodel.Catalogue, typeResolver *TypeResolver) *ScopeBuilder {
	return &ScopeBuilder{
		engine:       engine,
		capabilities: dialect.CapabilitiesOf(engine),
		catalogue:    catalogue,
		TypeResolver: typeResolver,
	}
}

// NewCatalogueScopeBuilder creates a scope builder with its own function and type
// resolvers, for replaying a view definition or a function body against the catalogue
// outside query analysis.
//
// Takes engine (dialect.DialectPort) which supplies the built-in functions and type
// rules.
// Takes catalogue (*sqlmodel.Catalogue) which holds the relations to resolve against.
//
// Returns *ScopeBuilder which is ready to populate scope chains.
func NewCatalogueScopeBuilder(engine dialect.DialectPort, catalogue *sqlmodel.Catalogue) *ScopeBuilder {
	return NewCatalogueResolver(dialect.ForAnalysis(engine), catalogue).ForQuery().ScopeBuilder()
}

// NewCatalogueResolver builds a fresh function index over the current catalogue using the
// dialect already bound for this analysis.
//
// Takes bound (*dialect.AnalysisDialect) which supplies the built-ins and typing rules.
// Takes catalogue (*sqlmodel.Catalogue) which holds the relations to resolve against.
//
// Returns *Resolver which is ready to type queries.
func NewCatalogueResolver(bound *dialect.AnalysisDialect, catalogue *sqlmodel.Catalogue) *Resolver {
	engine := bound.Dialect
	functions := newFunctionResolver(engine.BuiltinFunctions(), catalogue, engine, &bound.Capabilities)
	return newResolver(catalogue, functions, engine, new(bound.Info()), &bound.Capabilities)
}

// BuildQueryScope registers the relations of a query in scope in the order the analyser
// relies on. That order is WITH-clause CTEs, FROM and JOIN tables (with parser-resolved
// derived tables), table-valued functions, then subquery derived tables.
//
// It then records the keys the query's grouping modifier leaves out of some rows, which
// its select list reads as NULL. The query's nesting depth is the scope's, so a scope
// created as a child of an enclosing query's continues that query's depth budget.
//
// Takes raw (*ast.RawQueryAnalysis) which holds the parsed query.
// Takes scope (*ScopeChain) which receives the relations.
//
// Returns []*Error which holds the diagnostics of every phase, in phase order.
func (b *ScopeBuilder) BuildQueryScope(
	ctx context.Context,
	raw *ast.RawQueryAnalysis,
	scope *ScopeChain,
) []*Error {
	return b.buildQueryScope(ctx, raw, scope)
}

// ResolveCompoundBranches resolves UNION, INTERSECT, and EXCEPT branches and promotes
// types to match the primary SELECT.
//
// Takes branches ([]ast.RawCompoundBranch) which holds the parsed compound branches.
// Takes primaryColumns ([]sqlmodel.OutputColumn) which holds the primary SELECT output
// columns whose types are promoted in place.
// Takes outerScope (*ScopeChain) which holds the enclosing scope. Each branch's scope is
// a child of it that sees the CTEs of every enclosing WITH clause but none of its
// relations. May be nil when no outer CTEs apply.
//
// Returns []*Error which holds any diagnostics produced during branch resolution.
func (b *ScopeBuilder) ResolveCompoundBranches(
	ctx context.Context,
	branches []ast.RawCompoundBranch,
	primaryColumns []sqlmodel.OutputColumn,
	outerScope *ScopeChain,
) []*Error {
	if len(branches) > 0 && outerScope.nestedTooDeeply() {
		return []*Error{compoundDepthLimit()}
	}
	return b.resolveCompoundBranches(ctx, branches, primaryColumns, outerScope, "")
}

// buildQueryScope registers the relations of a query at the nesting depth of its scope,
// the top-level query at zero, and a derived table, CTE body or compound branch one
// deeper than the query that holds it, and then the keys its grouping modifier leaves out
// of some rows.
//
// Takes raw (*ast.RawQueryAnalysis) which holds the parsed query.
// Takes scope (*ScopeChain) which receives the relations, and whose depth is bounded by
// MaxExpressionResolveDepth.
//
// Returns []*Error which holds the diagnostics of every phase, in phase order.
func (b *ScopeBuilder) buildQueryScope(
	ctx context.Context,
	raw *ast.RawQueryAnalysis,
	scope *ScopeChain,
) []*Error {
	diagnostics := b.resolveCTEs(ctx, raw.CTEDefinitions, scope)
	scope.windowFrames = raw.NamedWindowFrames
	scope.SetFromOrder(raw.FromOrder)
	diagnostics = append(diagnostics, b.buildScopeChain(raw, scope)...)
	diagnostics = append(diagnostics, b.resolveTableValuedFunctions(ctx, raw.RawTableValuedFunctions, scope)...)
	if !scope.nestedTooDeeply() {
		diagnostics = append(diagnostics, b.resolveRawDerivedTables(ctx, raw.RawDerivedTables, scope)...)
	} else if len(raw.RawDerivedTables) > 0 {
		diagnostics = append(diagnostics, depthLimitError("derived tables nested more than %d levels deep were not analysed",
			MaxExpressionResolveDepth))
	}
	scope.registerGroupingKeys(raw.GroupingSets)
	scope.registerGrouping(raw)
	return diagnostics
}

// resolveNestedQuery builds the scope of a query nested in another, a derived table or a
// compound branch, and types its projection the way the top-level analysis types the
// whole query, with its CTEs, relations, derived tables, ARRAY JOIN aliases and compound
// branches all taking part.
//
// Takes raw (*ast.RawQueryAnalysis) which holds the nested query.
// Takes scope (*ScopeChain) which receives the nested query's relations, at its nesting
// depth.
//
// Returns []sqlmodel.OutputColumn which holds the nested query's typed projection.
// Returns []*Error which holds the diagnostics of resolving it.
func (b *ScopeBuilder) resolveNestedQuery(
	ctx context.Context,
	raw *ast.RawQueryAnalysis,
	scope *ScopeChain,
) ([]sqlmodel.OutputColumn, []*Error) {
	columns, diagnostics := b.resolveNestedProjection(ctx, raw, scope)
	diagnostics = append(diagnostics, b.resolveNestedBranches(ctx, raw, columns, scope, "")...)
	return columns, diagnostics
}

// resolveNestedProjection builds the scope of a nested query and types its select list,
// leaving its compound branches to resolveNestedBranches.
//
// Takes raw (*ast.RawQueryAnalysis) which holds the nested query.
// Takes scope (*ScopeChain) which receives the nested query's relations, at its nesting
// depth.
//
// Returns []sqlmodel.OutputColumn which holds the typed select list.
// Returns []*Error which holds the diagnostics of resolving it.
func (b *ScopeBuilder) resolveNestedProjection(
	ctx context.Context,
	raw *ast.RawQueryAnalysis,
	scope *ScopeChain,
) ([]sqlmodel.OutputColumn, []*Error) {
	diagnostics := b.buildQueryScope(ctx, raw, scope)
	arrayProblems := b.ResolveArrayJoinClauses(ctx, raw.ArrayJoinClauses, scope)
	if b.TypeResolver.query.Nested != nil {
		b.TypeResolver.query.Nested[raw] = ResolvedRelation{Scope: scope, Problems: diagnostics, ArrayJoinProblems: arrayProblems}
	}
	diagnostics = append(diagnostics, arrayProblems...)
	columns, _, columnDiagnostics := b.TypeResolver.ResolveOutputColumns(ctx, raw.OutputColumns, scope)
	return columns, append(diagnostics, columnDiagnostics...)
}

// resolveNestedBranches resolves the compound branches of a nested query into the columns
// of its select list, within the depth bound.
//
// Takes raw (*ast.RawQueryAnalysis) which holds the nested query.
// Takes columns ([]sqlmodel.OutputColumn) which holds its typed select list, updated in
// place.
// Takes scope (*ScopeChain) which is the nested query's scope, which each branch's scope
// is a child of.
// Takes recursiveName (string) which is the name of the recursive CTE the branches
// define, or empty.
//
// Returns []*Error which holds the diagnostics of resolving the branches.
func (b *ScopeBuilder) resolveNestedBranches(
	ctx context.Context,
	raw *ast.RawQueryAnalysis,
	columns []sqlmodel.OutputColumn,
	scope *ScopeChain,
	recursiveName string,
) []*Error {
	if len(raw.CompoundBranches) == 0 {
		return nil
	}
	if scope.nestedTooDeeply() {
		return []*Error{compoundDepthLimit()}
	}
	return b.resolveCompoundBranches(ctx, raw.CompoundBranches, columns, scope, recursiveName)
}

// resolveCompoundBranches resolves each branch in a child of outerScope after the depth
// check.
//
// Takes branches ([]ast.RawCompoundBranch) which holds the parsed compound branches.
// Takes primaryColumns ([]sqlmodel.OutputColumn) which holds the primary SELECT output
// columns whose types are promoted in place.
// Takes outerScope (*ScopeChain) which holds the enclosing scope whose CTEs each branch
// sees, or nil.
// Takes recursiveName (string) which is the name of the recursive CTE the branches
// define, or empty. A recursive branch contributes nullability to its anchor's types. It
// can widen the types only when Info.RecursiveTypeSteps enables widening.
//
// Returns []*Error which holds any diagnostics produced during branch resolution.
func (b *ScopeBuilder) resolveCompoundBranches(
	ctx context.Context,
	branches []ast.RawCompoundBranch,
	primaryColumns []sqlmodel.OutputColumn,
	outerScope *ScopeChain,
	recursiveName string,
) []*Error {
	var diagnostics []*Error

	for _, branch := range branches {
		if ctx.Err() != nil {
			return diagnostics
		}
		if branch.Query == nil {
			diagnostics = append(diagnostics, newError(diag.CodeInternalNilGuard, "nil compound branch query during type resolution"))
			continue
		}

		branchScope := NewRootScopeChain(ScopeKindQuery, b.TypeResolver.scopeRules)
		if outerScope != nil {
			branchScope = outerScope.CreateChildScope(ScopeKindQuery)
		}

		branchColumns, branchDiagnostics := b.resolveNestedQuery(ctx, branch.Query, branchScope)
		diagnostics = append(diagnostics, branchDiagnostics...)
		recursiveMember := recursiveName != "" && readsRelation(branch.Query, recursiveName, branchScope)

		if len(branchColumns) != len(primaryColumns) {
			if len(branchDiagnostics) == 0 {
				diagnostics = append(diagnostics, newError(diag.CodeCompoundColumnCount,
					"compound query branch has %d columns, expected %d to match primary SELECT",
					len(branchColumns), len(primaryColumns)).withSeverity(diag.SeverityError))
			}
			continue
		}
		mergeBranchNullability(primaryColumns, branchColumns)
		mergeBranchOrigins(branch.Operator, primaryColumns, branchColumns)
		if b.promotesFrom(recursiveMember) {
			diagnostics = append(diagnostics, b.promoteBranchTypes(primaryColumns, branchColumns)...)
		}
	}

	return diagnostics
}

// mergeBranchOrigins preserves a UNION column's origin only when both branches agree.
//
// Takes operator (ast.CompoundOperator) which identifies the compound query operator.
// Takes left ([]sqlmodel.OutputColumn) which holds the first branch's output columns to
// update.
// Takes right ([]sqlmodel.OutputColumn) which holds corresponding columns of the other
// branch.
func mergeBranchOrigins(operator ast.CompoundOperator, left, right []sqlmodel.OutputColumn) {
	if operator != ast.CompoundUnion && operator != ast.CompoundUnionAll {
		return
	}
	for index := range left {
		if left[index].Origin != right[index].Origin {
			left[index].Origin = sqlmodel.ColumnOrigin{}
		}
	}
}

// promoteBranchTypes widens each primary column's type to hold the matching branch
// column's, or takes the branch's type where the primary's is unknown.
//
// A recursive member is never promoted from, so the anchor keeps its types, an unknown
// one included. Where the engine has no common type for two known types the column
// becomes unknown and a Q063 warning says the engine may refuse the query or hand the
// values over in their own types. ClickHouse instead unites them as a Variant.
//
// Takes primaryColumns ([]sqlmodel.OutputColumn) which holds the primary columns, updated
// in place.
// Takes branchColumns ([]sqlmodel.OutputColumn) which holds the branch's columns, as many
// as the primary's.
//
// Returns []*Error which holds a warning for each column with no common type.
func (b *ScopeBuilder) promoteBranchTypes(primaryColumns, branchColumns []sqlmodel.OutputColumn) []*Error {
	var diagnostics []*Error
	for columnIndex := range primaryColumns {
		primary, branch := primaryColumns[columnIndex].SQLType, branchColumns[columnIndex].SQLType
		if primary.Category == sqlmodel.TypeCategoryUnknown {
			primaryColumns[columnIndex].SQLType = branch
			continue
		}
		promoted := b.TypeResolver.engine.PromoteType(primary, branch)
		if promoted.Category == sqlmodel.TypeCategoryUnknown && branch.Category != sqlmodel.TypeCategoryUnknown {
			diagnostics = append(diagnostics, newError(diag.CodeEngineReading,
				"column %q has no type both %s and %s fit, so the engine may refuse the query or read the column's values each in its own type; cast the branches to one type",
				primaryColumns[columnIndex].Name, primary.EngineName, branch.EngineName).withSeverity(diag.SeverityWarning))
		}
		primaryColumns[columnIndex].SQLType = promoted
	}
	return diagnostics
}

// buildScopeChain populates the scope chain from a raw query analysis result.
//
// FROM tables and JOIN tables are added with correct nullability adjustments. FROM
// entries that match previously resolved CTEs are registered as CTE aliases rather than
// resolved against the catalogue.
//
// Takes raw (*ast.RawQueryAnalysis) which holds the parsed FROM, JOIN, and derived table
// references.
// Takes scope (*ScopeChain) which holds the scope chain to populate.
//
// Returns []*Error which holds any warnings produced when tables cannot be resolved.
func (b *ScopeBuilder) buildScopeChain(
	raw *ast.RawQueryAnalysis,
	scope *ScopeChain,
) []*Error {
	var diagnostics []*Error

	for _, tableReference := range raw.FromTables {
		if cte, alias, ok := cteReference(tableReference, scope); ok {
			if !scope.Rules().Identifiers.Equal(alias, tableReference.Name) {
				scope.AddCTE(alias, cte.columns).columnsReason = cte.columnsReason
			}
			scope.AddCTEAsTable(alias, cte, ast.JoinInner)
			continue
		}
		if diagnostic := b.addRelation(tableReference, ast.JoinInner, scope); diagnostic != nil {
			diagnostics = append(diagnostics, diagnostic)
		}
	}

	diagnostics = append(diagnostics, b.resolveJoinClauses(raw.JoinClauses, scope)...)

	b.addConflictRow(raw, scope)

	return diagnostics
}

// addConflictRow registers the row an upsert proposed, so the subqueries of its conflict
// action can read EXCLUDED, or the dialect's row alias, like any correlated relation.
//
// Takes raw (*ast.RawQueryAnalysis) which is the INSERT's analysis.
// Takes scope (*ScopeChain) which is the INSERT's scope.
func (b *ScopeBuilder) addConflictRow(raw *ast.RawQueryAnalysis, scope *ScopeChain) {
	if raw.ConflictRow.Alias == "" {
		return
	}
	catalogueTable, err := b.resolveTableReference(raw.ConflictRow)
	if err != nil {
		return
	}
	scope.AddConflictRow(raw.ConflictRow, catalogueTable, raw.ConflictRowColumns, raw.InsertColumns)
}

// resolveJoinClauses adds each join clause to the scope chain, resolving CTE references
// or catalogue tables.
//
// Takes joinClauses ([]ast.JoinClause) which holds the parsed JOIN clauses from the
// query.
// Takes scope (*ScopeChain) which holds the scope chain to populate with join table
// entries.
//
// Returns []*Error which holds any warnings produced when join tables cannot be resolved.
func (b *ScopeBuilder) resolveJoinClauses(
	joinClauses []ast.JoinClause,
	scope *ScopeChain,
) []*Error {
	var diagnostics []*Error

	for _, joinClause := range joinClauses {
		if cte, alias, ok := cteReference(joinClause.Table, scope); ok {
			scope.AddCTE(alias, cte.columns).columnsReason = cte.columnsReason
			scope.AddCTEAsTable(alias, cte, joinClause.Kind)
			scope.joinUsing(alias, joinClause.Using)
			continue
		}
		if diagnostic := b.addRelation(joinClause.Table, joinClause.Kind, scope); diagnostic != nil {
			diagnostics = append(diagnostics, diagnostic)
			continue
		}
		scope.joinUsing(relationAlias(joinClause.Table), joinClause.Using)
	}

	return diagnostics
}

// resolveCTEs resolves each CTE definition in order and registers the results in the
// scope chain.
//
// Takes cteDefinitions ([]ast.RawCTEDefinition) which holds the parsed CTE definitions
// from the query.
// Takes scope (*ScopeChain) which holds the scope chain where resolved CTEs are
// registered, at the nesting depth of the query the WITH clause heads.
//
// Returns []*Error which holds any diagnostics produced during CTE resolution.
func (b *ScopeBuilder) resolveCTEs(
	ctx context.Context,
	cteDefinitions []ast.RawCTEDefinition,
	scope *ScopeChain,
) []*Error {
	if len(cteDefinitions) > 0 && scope.nestedTooDeeply() {
		return []*Error{depthLimitError("common table expressions nested more than %d levels deep were not analysed",
			MaxExpressionResolveDepth)}
	}
	diagnostics := make([]*Error, 0, len(cteDefinitions))

	for index := range cteDefinitions {
		if ctx.Err() != nil {
			return diagnostics
		}
		diagnostics = append(diagnostics, b.resolveSingleCTE(ctx, &cteDefinitions[index], scope)...)
	}

	return diagnostics
}

// resolveSingleCTE resolves and registers one CTE with its declared column names.
//
// The body sees enclosing CTEs and earlier siblings. Outer query relations are out of
// scope. Recursive resolution starts with anchor columns and propagates nullability, and
// types where the dialect widens them, until they stabilise.
//
// Takes cteDefinition (*ast.RawCTEDefinition) which holds the parsed CTE definition to
// resolve.
// Takes scope (*ScopeChain) which holds the parent scope where the CTE will be
// registered.
//
// Returns []*Error which holds any diagnostics produced during CTE resolution.
func (b *ScopeBuilder) resolveSingleCTE(
	ctx context.Context,
	cteDefinition *ast.RawCTEDefinition,
	scope *ScopeChain,
) []*Error {
	cteScope := scope.CreateChildScope(ScopeKindCTE)
	cteScope.groupingWithheld = cteDefinition.Query == nil
	body := b.TypeResolver.cteAnalysis(cteDefinition)

	cteColumns, diagnostics := b.resolveNestedProjection(ctx, body, cteScope)
	columnsReason := cteScope.projectedColumnReason(body.OutputColumns)
	scoped := outputColumnsToScoped(cteColumns)
	if problem := b.nameColumnsChecked(scoped, cteDefinition.ColumnNames, relationKindCTE, cteDefinition.Name); problem != nil {
		diagnostics = append(diagnostics, problem)
	}
	for index := range scoped {
		cteColumns[index].Name = scoped[index].Name
	}

	if !cteDefinition.IsRecursive || len(body.CompoundBranches) == 0 {
		diagnostics = append(diagnostics, b.resolveNestedBranches(ctx, body, cteColumns, cteScope, "")...)
		scope.AddCTE(cteDefinition.Name, outputColumnsToScoped(cteColumns)).columnsReason = columnsReason
		return diagnostics
	}

	scope.AddCTE(cteDefinition.Name, scoped).columnsReason = columnsReason
	diagnostics = append(diagnostics, b.resolveNestedBranches(ctx, body, cteColumns, cteScope, cteDefinition.Name)...)
	for range max(len(cteColumns), b.TypeResolver.recursiveTypeSteps) {
		before := outputColumnsToScoped(cteColumns)
		scope.AddCTE(cteDefinition.Name, before).columnsReason = columnsReason

		_ = b.resolveNestedBranches(ctx, body, cteColumns, cteScope, cteDefinition.Name)
		settled := recursiveColumnsSettled(before, cteColumns)
		if settled || ctx.Err() != nil {
			break
		}
	}

	scope.AddCTE(cteDefinition.Name, outputColumnsToScoped(cteColumns)).columnsReason = columnsReason

	return diagnostics
}

// promotesFrom reports whether a branch participates in type widening under the dialect's
// recursive CTE rules.
//
// Takes recursiveMember (bool) which is true for a recursive CTE's recursive member.
//
// Returns bool which is true when the branch widens the types.
func (b *ScopeBuilder) promotesFrom(recursiveMember bool) bool {
	return !recursiveMember || b.TypeResolver.recursiveTypeSteps > 0
}

// recursiveColumnsSettled reports whether another recursive member can change the
// columns' types, nullability or origins.
//
// Takes before ([]ast.ScopedColumn) which holds the columns the member read.
// Takes after ([]sqlmodel.OutputColumn) which holds the merged columns of that round.
//
// Returns bool which is true when every column has settled.
func recursiveColumnsSettled(before []ast.ScopedColumn, after []sqlmodel.OutputColumn) bool {
	for index := range before {
		old, next := &before[index], &after[index]
		if old.Nullable != next.Nullable || old.Origin != next.Origin ||
			old.SQLType.Category != next.SQLType.Category || old.SQLType.EngineName != next.SQLType.EngineName {
			return false
		}
	}
	return true
}

// resolveTableValuedFunctions resolves table-valued function references and adds them to
// the scope as derived tables.
//
// Takes tableValuedFunctions ([]ast.RawTableValuedFunctionReference) which holds the
// parsed function references.
// Takes scope (*ScopeChain) which holds the scope chain to populate with derived table
// entries.
//
// Returns []*Error which holds any warnings for unresolvable function references. An
// interruption that stops the engine ends the walk with nothing reported for the function
// it stopped on.
func (b *ScopeBuilder) resolveTableValuedFunctions(
	ctx context.Context,
	tableValuedFunctions []ast.RawTableValuedFunctionReference,
	scope *ScopeChain,
) []*Error {
	var diagnostics []*Error
	for index := range tableValuedFunctions {
		diagnostic, err := b.addTableValuedFunction(ctx, tableValuedFunctions[index], scope)
		if err != nil {
			return diagnostics
		}
		if diagnostic != nil {
			diagnostics = append(diagnostics, diagnostic)
		}
	}
	return diagnostics
}

// resolveRawDerivedTables resolves subquery-based derived tables by recursively analysing
// each inner query, including the derived tables it holds in turn.
//
// Each inner query's scope is a child of scope, so it sees the CTEs of every enclosing
// WITH clause and, as a LATERAL subquery does, the relations registered before it.
//
// Takes rawDerivedTables ([]ast.RawDerivedTableReference) which holds the raw derived
// table references.
// Takes scope (*ScopeChain) which holds the scope chain to populate with resolved derived
// tables, at the nesting depth of the query holding them.
//
// Returns []*Error which holds any diagnostics produced during derived table resolution.
func (b *ScopeBuilder) resolveRawDerivedTables(
	ctx context.Context,
	rawDerivedTables []ast.RawDerivedTableReference,
	scope *ScopeChain,
) []*Error {
	var diagnostics []*Error

	for _, rawDerived := range rawDerivedTables {
		if ctx.Err() != nil {
			return diagnostics
		}
		if rawDerived.InnerQuery == nil {
			diagnostics = append(diagnostics, newError(diag.CodeInternalNilGuard, "nil derived table query during type resolution"))
			continue
		}

		innerScope := scope.CreateChildScope(ScopeKindSubquery)
		innerColumns, innerDiagnostics := b.resolveNestedQuery(ctx, rawDerived.InnerQuery, innerScope)
		diagnostics = append(diagnostics, innerDiagnostics...)

		columns := outputColumnsToScoped(innerColumns)
		if problem := b.nameColumnsChecked(columns, rawDerived.ColumnNames, relationKindDerived, rawDerived.Alias); problem != nil {
			diagnostics = append(diagnostics, problem)
		}
		scope.AddDerivedTable(DerivedTableReference{
			FunctionResultType: nil,
			Alias:              rawDerived.Alias,
			Columns:            columns,
			JoinKind:           b.derivedJoinKind(ctx, &rawDerived, innerScope),
			Source:             DerivedSourceSubquery,
			Using:              rawDerived.Using,
		}).columnsReason = innerScope.projectedColumnReason(rawDerived.InnerQuery.OutputColumns)
	}

	return diagnostics
}

// addRawTablesToScope registers the available base tables, views, derived tables and
// function results of a subquery without reporting missing relations.
//
// Registration stops on cancellation. Derived tables beyond MaxExpressionResolveDepth are
// skipped and the depth limit is recorded.
//
// Takes raw (*ast.RawQueryAnalysis) which holds the subquery's table references.
// Takes scope (*ScopeChain) which receives relations and supplies the subquery's nesting
// depth.
func (b *ScopeBuilder) addRawTablesToScope(ctx context.Context, raw *ast.RawQueryAnalysis, scope *ScopeChain) {
	b.addRawCTEsToScope(ctx, raw.CTEDefinitions, scope)
	scope.windowFrames = raw.NamedWindowFrames
	scope.SetFromOrder(raw.FromOrder)
	b.addSilentRelations(raw.FromTables, raw.JoinClauses, scope)

	b.addRawTableValuedFunctionsToScope(ctx, raw.RawTableValuedFunctions, scope)
	if scope.nestedTooDeeply() {
		if len(raw.RawDerivedTables) > 0 {
			b.noteSilentDepthLimit()
		}
		return
	}
	for index := range raw.RawDerivedTables {
		if ctx.Err() != nil {
			return
		}
		b.addRawDerivedTableToScope(ctx, &raw.RawDerivedTables[index], scope)
	}
}

// addRawCTEsToScope resolves each WITH-clause CTE definition of an inner subquery and
// registers it in the given scope.
//
// Takes cteDefinitions ([]ast.RawCTEDefinition) which holds the parsed CTE definitions of
// the subquery.
// Takes scope (*ScopeChain) which receives the CTEs within MaxExpressionResolveDepth.
// Exceeding the limit skips registration and records a depth warning.
func (b *ScopeBuilder) addRawCTEsToScope(
	ctx context.Context,
	cteDefinitions []ast.RawCTEDefinition,
	scope *ScopeChain,
) {
	if scope.nestedTooDeeply() {
		if len(cteDefinitions) > 0 {
			b.noteSilentDepthLimit()
		}
		return
	}
	for index := range cteDefinitions {
		if ctx.Err() != nil {
			return
		}
		b.addSingleCTEToScope(ctx, &cteDefinitions[index], scope)
	}
}

// noteSilentDepthLimit records that the silent path left relations nested past
// MaxExpressionResolveDepth out of a scope.
func (b *ScopeBuilder) noteSilentDepthLimit() {
	if b.TypeResolver == nil {
		return
	}
	b.TypeResolver.noteDepthLimit(depthLimitError(
		"subqueries nest relations more than %d levels deep, so the relations beyond the limit were not followed and their columns are unknown",
		MaxExpressionResolveDepth))
}

// addSingleCTEToScope resolves one CTE definition's projected columns, names them from
// the CTE's column list and registers them under the CTE's name via AddCTE.
//
// The columns are resolved against an inner scope built from the CTE body's own
// relations, its WITH clause and derived tables included, chained to scope so an earlier
// CTE in the same WITH clause remains visible. Columns that fail to resolve are kept as
// nullable columns of unknown type.
//
// Takes cteDefinition (*ast.RawCTEDefinition) which holds the parsed CTE definition.
// Takes scope (*ScopeChain) which receives the resolved CTE.
func (b *ScopeBuilder) addSingleCTEToScope(
	ctx context.Context,
	cteDefinition *ast.RawCTEDefinition,
	scope *ScopeChain,
) {
	innerScope := NewScopeChain(ScopeKindCTE, scope)
	body := cteBody(cteDefinition)
	if len(body.CompoundBranches) > 0 {
		quiet := *b
		quiet.TypeResolver = b.TypeResolver.quiet()
		_ = quiet.resolveSingleCTE(ctx, cteDefinition, scope)
		return
	}
	b.addRawTablesToScope(ctx, body, innerScope)
	columns := b.resolveSilentColumns(ctx, body, innerScope)
	_ = nameColumns(columns, cteDefinition.ColumnNames, relationKindCTE, cteDefinition.Name)
	scope.AddCTE(cteDefinition.Name, columns).columnsReason = innerScope.projectedColumnReason(body.OutputColumns)
}

// addSilentRelations registers FROM and JOIN references in scope without reporting
// anything.
//
// A reference naming a CTE registered directly in scope becomes that CTE under its alias,
// and any other reference that resolves against the catalogue is added as a table.
// References that resolve to neither are skipped.
//
// Takes fromTables ([]ast.TableReference) which holds the FROM references.
// Takes joinClauses ([]ast.JoinClause) which holds the JOIN clauses.
// Takes scope (*ScopeChain) which receives the relations.
func (b *ScopeBuilder) addSilentRelations(
	fromTables []ast.TableReference,
	joinClauses []ast.JoinClause,
	scope *ScopeChain,
) {
	for _, tableReference := range fromTables {
		b.addSilentRelation(tableReference, ast.JoinInner, scope)
	}
	for _, joinClause := range joinClauses {
		b.addSilentRelation(joinClause.Table, joinClause.Kind, scope)
		scope.joinUsing(relationAlias(joinClause.Table), joinClause.Using)
	}
}

// addSilentRelation registers one FROM or JOIN reference in scope without reporting
// anything, preferring a CTE registered directly in scope over the catalogue.
//
// Takes reference (ast.TableReference) which names the relation and its alias.
// Takes joinKind (ast.JoinKind) which sets the nullability adjustment.
// Takes scope (*ScopeChain) which receives the relation.
func (b *ScopeBuilder) addSilentRelation(reference ast.TableReference, joinKind ast.JoinKind, scope *ScopeChain) {
	if cte, alias, ok := cteReference(reference, scope); ok {
		scope.AddCTEAsTable(alias, cte, joinKind)
		return
	}
	_ = b.addRelation(reference, joinKind, scope)
}

// addRawDerivedTableToScope resolves one FROM-clause derived table's projected columns
// and registers them under the derived table's alias.
//
// The columns are resolved against an inner scope built from the derived table's own
// relations (chained to scope so a LATERAL derived table can still reference the
// enclosing query). Columns that fail to resolve keep their place as nullable columns of
// unknown type.
//
// Takes rawDerived (*ast.RawDerivedTableReference) which holds the derived table.
// Takes scope (*ScopeChain) which receives the derived table.
func (b *ScopeBuilder) addRawDerivedTableToScope(
	ctx context.Context,
	rawDerived *ast.RawDerivedTableReference,
	scope *ScopeChain,
) {
	if rawDerived.InnerQuery == nil {
		return
	}
	innerScope := NewScopeChain(ScopeKindSubquery, scope)
	b.addRawTablesToScope(ctx, rawDerived.InnerQuery, innerScope)

	columns := b.resolveSilentColumns(ctx, rawDerived.InnerQuery, innerScope)
	_ = nameColumns(columns, rawDerived.ColumnNames, relationKindDerived, rawDerived.Alias)
	scope.AddDerivedTable(DerivedTableReference{
		FunctionResultType: nil,
		Alias:              rawDerived.Alias,
		Columns:            columns,
		JoinKind:           b.derivedJoinKind(ctx, rawDerived, innerScope),
		Source:             DerivedSourceSubquery,
		Using:              rawDerived.Using,
	}).columnsReason = innerScope.projectedColumnReason(rawDerived.InnerQuery.OutputColumns)
}

// derivedJoinKind removes right-side null extension for a LEFT JOIN ON TRUE whose
// subquery guarantees one row.
//
// The subquery's output columns retain their own nullability.
//
// Takes derived (*ast.RawDerivedTableReference) which carries this join's predicate.
// Takes innerScope (*ScopeChain) which holds the subquery's resolved relations.
//
// Returns ast.JoinKind which describes the join's effect on its columns.
func (b *ScopeBuilder) derivedJoinKind(ctx context.Context, derived *ast.RawDerivedTableReference, innerScope *ScopeChain) ast.JoinKind {
	kind := derived.JoinKind
	if kind == ast.JoinLeft && derived.JoinOnTrue && b.TypeResolver.givesOneRow(ctx, derived.InnerQuery, innerScope) {
		kind.Nullable &^= ast.JoinSideRight
	}
	return kind
}

// resolveSilentColumns types a projection against scope without reporting anything. A
// column that fails to resolve keeps its place as a nullable column of unknown type, so
// the relation still has every column the SQL projects.
//
// Takes raw (*ast.RawQueryAnalysis) which holds the projection and its compound branches.
// Takes scope (*ScopeChain) which provides the relations the projection reads.
//
// Returns []ast.ScopedColumn which holds the columns, or nil when there are none.
func (b *ScopeBuilder) resolveSilentColumns(ctx context.Context, raw *ast.RawQueryAnalysis, scope *ScopeChain) []ast.ScopedColumn {
	quiet := *b
	quiet.TypeResolver = b.TypeResolver.quiet()
	columns, _, _ := quiet.TypeResolver.ResolveOutputColumns(ctx, raw.OutputColumns, scope)
	_ = quiet.resolveNestedBranches(ctx, raw, columns, scope, "")
	return outputColumnsToScoped(columns)
}

// addRawTableValuedFunctionsToScope registers an inner subquery's FROM-clause
// table-valued functions into the given scope.
//
// This covers functions such as json_each(payload) je or generate_series(1, 10) g, so a
// column or parameter inside an EXISTS, scalar, derived, or predicate subquery that
// references the function's alias resolves against the function's columns.
//
// The silent path drops the diagnostics addTableValuedFunction reports. A function whose
// columns cannot be resolved is skipped (as an unresolvable FROM relation is), and the
// alias-count-mismatch warning is discarded. The top-level resolveTableValuedFunctions
// owns table-valued function diagnostics, and an unknown subquery function still surfaces
// downstream as its alias reference failing to resolve.
//
// Takes tableValuedFunctions ([]ast.RawTableValuedFunctionReference) which holds the
// inner query's parsed function references.
// Takes scope (*ScopeChain) which receives the function relations.
func (b *ScopeBuilder) addRawTableValuedFunctionsToScope(
	ctx context.Context,
	tableValuedFunctions []ast.RawTableValuedFunctionReference,
	scope *ScopeChain,
) {
	if len(tableValuedFunctions) == 0 || b.engine == nil {
		return
	}
	for index := range tableValuedFunctions {
		if _, err := b.addTableValuedFunction(ctx, tableValuedFunctions[index], scope); err != nil {
			return
		}
	}
}

// addTableValuedFunction resolves one table-valued function reference and, when its
// columns resolve, registers them in scope as a derived table under the call's alias. A
// function whose columns are known only when it runs, such as one reading a file, takes
// the columns the query declares for it (DeclareRuntimeColumns).
//
// Takes reference (ast.RawTableValuedFunctionReference) which holds the function
// reference.
// Takes scope (*ScopeChain) which receives the derived table.
//
// Returns *Error which is an unknown-function warning when the columns cannot be
// resolved, naming the call whose columns are not known, an error in its place when the
// call misnames or repeats an argument, a Q070 error when the engine panicked resolving
// the columns, an alias-count warning when surplus column aliases were supplied, or nil.
// Returns error which is the interruption that stopped the engine, in which case nothing
// is registered.
func (b *ScopeBuilder) addTableValuedFunction(
	ctx context.Context,
	reference ast.RawTableValuedFunctionReference,
	scope *ScopeChain,
) (*Error, error) {
	result, columnDiagnostic, err := resolveTableValuedFunctionColumns(ctx, b.engine, &b.capabilities, b.catalogue, reference,
		b.tableCallTypers(scope))
	if err != nil {
		return nil, err
	}
	if result.Columns == nil && columnDiagnostic != nil {
		return columnDiagnostic, nil
	}
	if result.Columns == nil {
		return unknownTableFunction(reference.FunctionName), nil
	}
	var columnsReason diag.ResolutionReason
	if len(result.Columns) == 0 {
		columnsReason = diag.ReasonOpaque
		result.Columns = scope.takeDeclaredColumns()
	}
	scope.AddDerivedTable(DerivedTableReference{
		Alias:              reference.Alias,
		Columns:            result.Columns,
		FunctionResultType: result.RowType,
		Source:             DerivedSourceTableFunction,
		JoinKind:           reference.JoinKind,
		Using:              nil,
	}).columnsReason = columnsReason
	if misnamed := b.misnamedTableCall(&reference); misnamed != nil {
		return misnamed, nil
	}
	return columnDiagnostic, nil
}

// misnamedTableCall reports a FROM call that passes an argument by a name no overload of
// a created function has, or passes two arguments by one name.
//
// Takes reference (*ast.RawTableValuedFunctionReference) which holds the calls.
//
// Returns *Error which is the unknown-function error of the first such call, or nil.
func (b *ScopeBuilder) misnamedTableCall(reference *ast.RawTableValuedFunctionReference) *Error {
	if b.TypeResolver == nil {
		return nil
	}
	functions := b.TypeResolver.functionResolver
	if problem := functions.misnamedArgument(reference.FunctionName, reference.Arguments); problem != nil {
		return problem
	}
	for index := range reference.Functions {
		if problem := functions.misnamedArgument(reference.Functions[index].FunctionName, reference.Functions[index].Arguments); problem != nil {
			return problem
		}
	}
	return nil
}

// tableCallTypers binds the FROM call's argument and overload resolution to the scope
// visible from its position, including earlier relations for lateral calls.
//
// Takes scope (*ScopeChain) which supplies the argument bindings.
//
// Returns callTypers which types builtins, catalogue overloads and scalar calls.
func (b *ScopeBuilder) tableCallTypers(scope *ScopeChain) callTypers {
	typers := callTypers{recordTypes: 0, arguments: b.argumentTyper(scope), scalarCall: b.scalarCallTyper(scope), selectOverload: nil}
	if b.TypeResolver != nil {
		typers.recordTypes = b.TypeResolver.recordTypes
		typers.selectOverload = func(ctx context.Context, call tableFunctionCall) *sqlmodel.Function {
			resolver := b.TypeResolver.quiet()
			schema, name := splitFunctionName(call.functionName)
			candidates := resolver.functionResolver.visibleCandidates(name, schema)
			typed := resolver.resolveCallArguments(ctx, call.arguments, scope, new(false))
			selected, ambiguous := resolver.functionResolver.findBestCandidate(candidates, typed)
			if ambiguous {
				return nil
			}
			return selected
		}
	}
	return typers
}

// argumentTyper returns the argumentTyper for the calls of a FROM clause, which types
// each argument in the scope the clause's earlier relations are registered in, so an
// argument may read a column of one, as a LATERAL call does.
//
// A problem typing an argument leaves its type unknown and is not reported here. The
// notices of the expression being typed when the FROM clause is built are kept.
//
// Takes scope (*ScopeChain) which holds the relations registered so far.
//
// Returns argumentTyper which types the arguments.
func (b *ScopeBuilder) argumentTyper(scope *ScopeChain) argumentTyper {
	return func(ctx context.Context, arguments []ast.Expression) []sqlmodel.SQLType {
		if b.TypeResolver == nil {
			return nil
		}
		typing := b.TypeResolver.quiet()
		types := make([]sqlmodel.SQLType, len(arguments))
		dataModifying := new(false)
		for index, argument := range arguments {
			argumentType, _, err := typing.resolveExpressionType(ctx, argument, scope, dataModifying)
			if err != nil {
				argumentType = sqlmodel.NewSQLType(sqlmodel.TypeCategoryUnknown, "")
			}
			types[index] = argumentType
		}
		return types
	}
}

// scalarCallTyper returns the scalarCallTyper for the calls of a FROM clause, which types
// a call of a function returning one value in the scope the clause's earlier relations
// are registered in, as a LATERAL call is typed.
//
// A typing problem leaves the call untyped. A recovered dialect panic or interruption is
// returned to the FROM item. The notices of the expression being typed when the FROM
// clause is built are kept.
//
// Takes scope (*ScopeChain) which holds the relations registered so far.
//
// Returns scalarCallTyper which types the calls, or nil when the dialect takes no scalar
// call in FROM, as Info.ScalarFunctionsInFrom says, or there is no type resolver.
func (b *ScopeBuilder) scalarCallTyper(scope *ScopeChain) scalarCallTyper {
	if b.TypeResolver == nil || !b.TypeResolver.scalarFunctionsInFrom {
		return nil
	}
	return func(ctx context.Context, functionName string, arguments []ast.Expression) (ast.ScopedColumn, bool, error) {
		return b.TypeResolver.quiet().resolveScalarCallColumn(ctx, functionName, arguments, scope)
	}
}

// addRelation resolves a FROM or JOIN reference against the catalogue and registers it in
// scope under joinKind.
//
// Takes reference (ast.TableReference) which names the relation and its alias.
// Takes joinKind (ast.JoinKind) which sets the nullability adjustment.
// Takes scope (*ScopeChain) which receives the relation.
//
// Returns *Error which is an unknown-table warning when the reference cannot be resolved,
// or nil once the relation is registered.
func (b *ScopeBuilder) addRelation(
	reference ast.TableReference,
	joinKind ast.JoinKind,
	scope *ScopeChain,
) *Error {
	catalogueTable, resolveError := b.resolveTableReference(reference)
	if errors.Is(resolveError, errBrokenView) {
		return newError(diag.CodeUnknownTable, "%s", resolveError.Error()).unresolved(diag.SubjectRelation, reference.Name, diag.ReasonInvalid).
			withSeverity(diag.SeverityError)
	}
	if resolveError != nil {
		return newError(diag.CodeUnknownTable, "%s", resolveError.Error()).unresolved(diag.SubjectRelation, reference.Name, diag.ReasonUnknown)
	}
	scope.AddTable(reference, joinKind, catalogueTable)
	return nil
}

// resolveTableReference finds a table, view or readable sequence for a reference.
//
// Views and readable sequences enter the scope as tables. The wrapper shares the source's
// column slice and preserves a view's external status.
//
// Takes reference (ast.TableReference) which names the relation and any explicit schema.
//
// Returns *sqlmodel.Table which is the matched table or a wrapper for the view or
// sequence.
// Returns error when the schema is missing, the relation cannot be found or the view is
// broken.
func (b *ScopeBuilder) resolveTableReference(
	reference ast.TableReference,
) (*sqlmodel.Table, error) {
	if reference.Schema != "" && b.catalogue.LookupSchema(reference.Schema) == nil {
		return nil, fmt.Errorf("unknown schema %s", quotedNames(b.catalogue.SchemaNamesFor(reference.Schema)))
	}

	if table := b.catalogue.LookupTable(reference.Schema, reference.Name); table != nil {
		return table, nil
	}

	if view := b.catalogue.LookupView(reference.Schema, reference.Name); view != nil {
		if view.Broken != "" {
			return nil, fmt.Errorf("%w: %s", errBrokenView, view.Broken)
		}
		return &sqlmodel.Table{
			Name:              view.Name,
			Schema:            view.Schema,
			Columns:           view.Columns,
			ColumnsReason:     view.ColumnsReason,
			Comment:           "",
			VirtualModuleName: "",
			PrimaryKey:        nil,
			Indexes:           nil,
			Constraints:       nil,
			PartitionOf:       nil,
			Origin:            sqlmodel.MigrationOrigin{},
			IsVirtual:         false,
			IsWithoutRowID:    false,
			IsExternal:        view.IsExternal,
		}, nil
	}

	if sequence := b.catalogue.LookupSequence(reference.Schema, reference.Name); sequence != nil && len(sequence.Columns) > 0 {
		return &sqlmodel.Table{
			Name:              sequence.Name,
			Schema:            sequence.Schema,
			Columns:           sequence.Columns,
			ColumnsReason:     "",
			Comment:           "",
			VirtualModuleName: "",
			PrimaryKey:        nil,
			Indexes:           nil,
			Constraints:       nil,
			PartitionOf:       nil,
			Origin:            sqlmodel.MigrationOrigin{},
			IsVirtual:         false,
			IsWithoutRowID:    false,
			IsExternal:        false,
		}, nil
	}

	schemas := slices.DeleteFunc(b.catalogue.SchemaNamesFor(reference.Schema), func(name string) bool { return name == "" })
	switch len(schemas) {
	case 0:
		return nil, fmt.Errorf("unknown table or view %q", reference.Name)
	case 1:
		return nil, fmt.Errorf("unknown table or view %q in schema %s", reference.Name, quotedNames(schemas))
	default:
		return nil, fmt.Errorf("unknown table or view %q on the search path %s", reference.Name, quotedNames(schemas))
	}
}

// ScopeBuilder creates a scope builder that shares this resolver's catalogue.
//
// Without a dialect, inner subqueries skip table-valued functions.
//
// Returns *ScopeBuilder which registers query relations and types projections through
// this resolver.
func (r *TypeResolver) ScopeBuilder() *ScopeBuilder {
	return &ScopeBuilder{
		engine:       r.capabilities.Dialect,
		capabilities: r.capabilities,
		catalogue:    r.catalogue,
		TypeResolver: r,
	}
}

// readsRelation reports whether a query's FROM clause names a relation, as the recursive
// member of a recursive CTE names the CTE.
//
// Takes raw (*ast.RawQueryAnalysis) which holds the query.
// Takes name (string) which is the relation's canonical name.
// Takes scope (*ScopeChain) which compares names under the dialect's rules.
//
// Returns bool which is true when a FROM or JOIN reference names the relation.
func readsRelation(raw *ast.RawQueryAnalysis, name string, scope *ScopeChain) bool {
	identifiers := scope.Rules().Identifiers
	for _, reference := range raw.FromTables {
		if reference.Schema == "" && identifiers.Equal(reference.Name, name) {
			return true
		}
	}
	for _, joinClause := range raw.JoinClauses {
		if joinClause.Table.Schema == "" && identifiers.Equal(joinClause.Table.Name, name) {
			return true
		}
	}
	return false
}

// relationAlias returns the name a FROM or JOIN reference is visible under, its alias or,
// when it has none, its name.
//
// Takes reference (ast.TableReference) which names the relation and its alias.
//
// Returns string which is the visible name.
func relationAlias(reference ast.TableReference) string {
	if reference.Alias != "" {
		return reference.Alias
	}
	return reference.Name
}

// cteBody returns the query a CTE's body is. That is the dialect's analysis of it, or,
// for a dialect that records none, a query made of the definition's own relations, select
// list and compound branches.
//
// Takes cteDefinition (*ast.RawCTEDefinition) which holds the CTE.
//
// Returns *ast.RawQueryAnalysis which is the body.
func cteBody(cteDefinition *ast.RawCTEDefinition) *ast.RawQueryAnalysis {
	if cteDefinition.Query != nil {
		return cteDefinition.Query
	}
	body := &ast.RawQueryAnalysis{}
	body.FromTables = cteDefinition.FromTables
	body.JoinClauses = cteDefinition.JoinClauses
	body.FromOrder = cteDefinition.FromOrder
	body.OutputColumns = cteDefinition.OutputColumns
	body.CompoundBranches = cteDefinition.CompoundBranches
	body.ParameterReferences = cteDefinition.ParameterReferences
	return body
}

// nameColumns renames a relation's columns from the column list a CTE or a derived table
// writes for it, in order. A shorter list renames the leading columns and the rest keep
// their names.
//
// Takes columns ([]ast.ScopedColumn) which holds the relation's columns, renamed in
// place.
// Takes names ([]string) which is the column list, or empty.
// Takes kind (string) which names the kind of relation for the diagnostic, such as CTE.
// Takes relation (string) which is the relation's name or alias.
//
// Returns *Error which is a warning when the list names more columns than the relation
// has, whose surplus names are ignored, or nil.
func nameColumns(columns []ast.ScopedColumn, names []string, kind string, relation string) *Error {
	for index := range min(len(columns), len(names)) {
		columns[index].Name = names[index]
	}
	if len(names) <= len(columns) {
		return nil
	}
	return newError(diag.CodeCompoundColumnCount,
		"%s %q has %d columns but its column list names %d; the surplus names are ignored",
		kind, relation, len(columns), len(names))
}

// nameColumnsChecked renames a relation's columns from its column list, as nameColumns
// does, and reports a list of another length than the relation as an error unless the
// engine takes it, when a surplus is reported as a warning and a shortfall as nothing.
//
// Takes columns ([]ast.ScopedColumn) which are the relation's columns, renamed in place.
// Takes names ([]string) which is the column list.
// Takes kind (string) which names the kind of relation, CTE or derived table.
// Takes relation (string) which names the relation.
//
// Returns *Error which describes a list of the wrong length, or nil.
func (b *ScopeBuilder) nameColumnsChecked(columns []ast.ScopedColumn, names []string, kind string, relation string) *Error {
	rules := b.TypeResolver.columnLists
	cte := kind == relationKindCTE
	if problem := nameColumns(columns, names, kind, relation); problem != nil {
		if cte && rules.SurplusCTE {
			return problem
		}
		return newError(diag.CodeCompoundColumnCount,
			"%s %q has %d columns but its column list names %d; this engine refuses the surplus names",
			kind, relation, len(columns), len(names)).withSeverity(diag.SeverityError)
	}
	shortTaken := rules.ShortDerived
	if cte {
		shortTaken = rules.ShortCTE
	}
	if len(names) > 0 && len(names) < len(columns) && !shortTaken {
		return newError(diag.CodeCompoundColumnCount,
			"%s %q has %d columns but its column list names %d; this engine needs a name for every column",
			kind, relation, len(columns), len(names)).withSeverity(diag.SeverityError)
	}
	return nil
}

// quotedNames renders names as a comma-separated list of quoted strings.
//
// Takes names ([]string) which are the names to render.
//
// Returns string which is the list, such as "main", "temp".
func quotedNames(names []string) string {
	quoted := make([]string, 0, len(names))
	for _, name := range names {
		quoted = append(quoted, strconv.Quote(name))
	}
	return strings.Join(quoted, ", ")
}

// cteReference reports whether reference names a CTE visible from lookupScope, one
// registered in it or in an enclosing scope, returning that CTE and the alias it is
// visible under, the reference's alias or, when it has none, its name.
//
// Takes reference (ast.TableReference) which names the relation and its alias.
// Takes lookupScope (*ScopeChain) which is the scope the reference is made in.
//
// Returns *ResolvedCTE which is the matched CTE.
// Returns string which is the alias the CTE is visible under.
// Returns bool which is true when the reference names a CTE.
func cteReference(reference ast.TableReference, lookupScope *ScopeChain) (*ResolvedCTE, string, bool) {
	if reference.Schema != "" {
		return nil, "", false
	}
	cte, exists := lookupScope.visibleCTE(reference.Name)
	if !exists {
		return nil, "", false
	}
	alias := reference.Alias
	if alias == "" {
		alias = reference.Name
	}
	return cte, alias, true
}

// outputColumnsToScoped converts output columns to scoped columns for CTE and
// derived-table registration.
//
// Takes columns ([]sqlmodel.OutputColumn) which holds the resolved output columns to
// convert.
//
// Returns []ast.ScopedColumn which holds the scoped column equivalents with name, type,
// and nullability.
func outputColumnsToScoped(columns []sqlmodel.OutputColumn) []ast.ScopedColumn {
	scoped := make([]ast.ScopedColumn, len(columns))
	for index := range columns {
		scoped[index] = ast.ScopedColumn{
			Origin:   columns[index].Origin,
			Name:     columns[index].Name,
			SQLType:  columns[index].SQLType,
			Nullable: columns[index].Nullable,
		}
	}
	return scoped
}

// compoundDepthLimit is the warning for the compound branches of a query nested too
// deeply for them to be analysed.
//
// Returns *Error which is the CodeDepthLimit warning.
func compoundDepthLimit() *Error {
	return depthLimitError("compound branches nested more than %d levels deep were not analysed", MaxExpressionResolveDepth)
}

// mergeBranchNullability makes each primary column nullable when the matching column of a
// compound branch is, because the compound's rows come from every branch.
//
// Takes primaryColumns ([]sqlmodel.OutputColumn) which holds the primary columns, updated
// in place.
// Takes branchColumns ([]sqlmodel.OutputColumn) which holds the branch's columns, as many
// as the primary's.
func mergeBranchNullability(primaryColumns, branchColumns []sqlmodel.OutputColumn) {
	for columnIndex := range primaryColumns {
		if branchColumns[columnIndex].Nullable {
			primaryColumns[columnIndex].Nullable = true
		}
	}
}
