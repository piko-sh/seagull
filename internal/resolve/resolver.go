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
	"slices"

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/sqlmodel"
)

// Resolver shares dialect facts, catalogue and function lookup across queries.
//
// It is safe for concurrent use. ForQuery creates a separate TypeResolver for each query.
type Resolver struct {
	// capabilities holds the optional ports the dialect implements, resolved once when the
	// resolver is built.
	capabilities dialect.Capabilities

	// engine holds the dialect's type normalisation, promotion, and casting rules.
	engine dialect.TypeSystemPort

	// catalogue holds the database catalogue for table and type lookups.
	catalogue *sqlmodel.Catalogue

	// functionResolver holds the function overload resolver for function call expressions.
	functionResolver *FunctionResolver

	// operatorFeatures maps each operator that needs one to the expression feature it
	// requires, read once from the dialect's Info.
	operatorFeatures map[string]ast.ExpressionFeature

	// core holds the dialect's types for the values the resolver types itself, read once
	// from the dialect.
	core dialect.CoreTypes

	// scopeRules holds the dialect's name-resolution rules, which the scopes the resolver
	// and its scope builders create are rooted in.
	scopeRules ScopeRules

	// expressions is the set of expression kinds the dialect supports, read once from its
	// Info.
	expressions ast.ExpressionFeature

	// recursiveTypeSteps is how many rounds the engine widens a recursive CTE's types for,
	// or 0 when it keeps the anchor's types.
	recursiveTypeSteps int

	// columnLists says which column lists of another length than their relation the engine
	// takes, read once from the dialect's Info.
	columnLists dialect.ColumnListSyntax

	// ungroupedColumns is how the engine treats a column read outside every aggregate of a
	// query that aggregates without GROUP BY, read once from the dialect's Info.
	ungroupedColumns dialect.UngroupedColumnRule

	// computedTemporalAsText types a computed date or timestamp as text, read once from the
	// dialect's Info.
	computedTemporalAsText bool

	// coalesceTypedUpToNonNullable types a COALESCE only by its arguments up to the first
	// that cannot be NULL, read once from the dialect's Info.
	coalesceTypedUpToNonNullable bool

	// scalarFunctionsInFrom reports that the dialect takes a scalar call in FROM as a
	// one-row relation.
	scalarFunctionsInFrom bool

	// recordTypes identifies the relations that supply separately typed row values.
	recordTypes sqlmodel.RowTypeRelations
}

// NewResolver creates the resolver of a run over a catalogue, a function resolver and a
// dialect.
//
// Takes catalogue (*sqlmodel.Catalogue) which specifies the database catalogue for
// lookups.
// Takes functionResolver (*FunctionResolver) which specifies the function overload
// resolver.
// Takes engine (TypeRules) which supplies the dialect's type system rules and the
// expression kinds it supports.
//
// Returns *Resolver which is ready to type queries.
func NewResolver(catalogue *sqlmodel.Catalogue, functionResolver *FunctionResolver, engine TypeRules) *Resolver {
	return newResolver(catalogue, functionResolver, engine, new(engine.Info()), new(dialect.CapabilitiesOf(engine)))
}

// newResolver creates the immutable typing state from metadata and ports for engine.
//
// Takes catalogue (*sqlmodel.Catalogue) which supplies the relations.
// Takes functionResolver (*FunctionResolver) which supplies the available overloads.
// Takes engine (TypeRules) which supplies SQL type operations.
// Takes info (*dialect.Info) which describes that engine.
// Takes capabilities (*dialect.Capabilities) which holds its optional ports.
//
// Returns *Resolver which can start independent query resolutions.
func newResolver(
	catalogue *sqlmodel.Catalogue,
	functionResolver *FunctionResolver,
	engine TypeRules,
	info *dialect.Info,
	capabilities *dialect.Capabilities,
) *Resolver {
	return &Resolver{
		engine:                       engine,
		catalogue:                    catalogue,
		functionResolver:             functionResolver,
		operatorFeatures:             info.OperatorFeatures,
		capabilities:                 *capabilities,
		core:                         engine.CoreTypes(),
		recordTypes:                  info.DDL.StoredRecordTypes(),
		scopeRules:                   scopeRulesOf(engine, info, capabilities),
		expressions:                  info.Expressions,
		columnLists:                  info.ColumnLists,
		ungroupedColumns:             info.UngroupedColumns,
		recursiveTypeSteps:           info.RecursiveTypeSteps,
		computedTemporalAsText:       info.ComputedTemporalAsText,
		coalesceTypedUpToNonNullable: info.CoalesceTypedUpToNonNullable,
		scalarFunctionsInFrom:        info.ScalarFunctionsInFrom,
	}
}

// ForQuery starts the typing of one query.
//
// Returns *TypeResolver which types the query and keeps what typing it learns.
func (r *Resolver) ForQuery() *TypeResolver {
	return &TypeResolver{
		Resolver: r,
		query: &Resolution{
			openMarkers: nil, boundResults: nil,
			calls: make(map[*ast.FunctionCallExpression]resolvedCall), Expressions: nil, Nested: nil, Children: nil, legacyBodies: nil, comparisons: nil, aliases: nil, bindings: nil,
			depthLimits: nil, ChangesData: false, OrderByAddsRows: false,
		},
		params:           &parameterFacts{},
		item:             nil,
		lambda:           nil,
		compared:         nil,
		notices:          &noticeSink{list: nil},
		lambdaParameters: nil,
		offeredElements:  nil,
		typedArguments:   nil,
		expressionDepth:  0,
	}
}

// parameterFacts stores the facts used to resolve a query's parameters.
type parameterFacts struct {
	// argumentNames maps the number of each parameter a call passes by name to that name.
	argumentNames map[int]string

	// assigned holds the parameters the query assigns to a column only as part of a larger
	// expression, which the column's type does not type.
	assigned assignedParameters

	// compared records the comparison facts for each parameter when collection is enabled.
	compared comparisons

	// nullability gathers what comparisons say about NULL until every use is known.
	nullability comparedNullability

	// clauseExpressions holds the clause expressions of the query, where a problem with a
	// compared column finds the column's position.
	clauseExpressions []ast.ClauseExpression
}

// noticeSink collects the problems found while typing an expression that still typed,
// such as a function an engine resolved without declaring its data access.
type noticeSink struct {
	// list holds the notices in the order noted.
	list []*Error
}

// add keeps a notice.
//
// Takes problem (*Error) which is the notice.
func (s *noticeSink) add(problem *Error) {
	s.list = append(s.list, problem)
}

// quiet returns a copy of the resolver whose notices are kept apart, so typing through it
// reports nothing to the expression being typed.
//
// Returns *TypeResolver which is the copy.
func (r *TypeResolver) quiet() *TypeResolver {
	copied := *r
	copied.notices = &noticeSink{list: nil}
	return &copied
}

// collecting returns a copy of the resolver that adds what the expressions it types
// compare their parameters with to collected.
//
// Takes collected (*comparisons) which receives comparisons in its initialised maps.
//
// Returns *TypeResolver which is the copy.
func (r *TypeResolver) collecting(collected *comparisons) *TypeResolver {
	copied := *r
	copied.compared = collected
	return &copied
}

// withParameterFacts returns a copy of the resolver that types a query's parameters with
// what facts says of them.
//
// Takes facts (*parameterFacts) which holds how the parameters are compared, assigned and
// named.
//
// Returns *TypeResolver which is the copy.
func (r *TypeResolver) withParameterFacts(facts *parameterFacts) *TypeResolver {
	copied := *r
	copied.params = facts
	return &copied
}

// offering copies the resolver with the call's previously typed arguments and list
// element types available for lambda resolution.
//
// Takes typed (map[ast.Expression]callArgument) which holds the arguments already typed,
// or nil.
// Takes elements ([]listElement) which holds the elements offered, or nil.
//
// Returns *TypeResolver which is the copy.
func (r *TypeResolver) offering(typed map[ast.Expression]callArgument, elements []listElement) *TypeResolver {
	copied := *r
	copied.typedArguments = typed
	copied.offeredElements = elements
	return &copied
}

// binding returns a copy of the resolver that types a lambda's body, where the names the
// lambda declares refer to its parameters.
//
// Takes parameters ([]lambdaParameter) which are the lambda's parameters.
//
// Returns *TypeResolver which is the copy.
func (r *TypeResolver) binding(parameters []lambdaParameter) *TypeResolver {
	copied := *r
	copied.lambdaParameters = slices.Concat(r.lambdaParameters, parameters)
	return &copied
}

// deeper returns a copy of the resolver one level deeper in the expression being typed.
//
// Returns *TypeResolver which is the copy.
func (r *TypeResolver) deeper() *TypeResolver {
	copied := *r
	copied.expressionDepth++
	return &copied
}
