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

package postgres

import (
	"cmp"
	"slices"
	"strings"

	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/dialect/dialectkit"
)

var (
	// conditionalFunctions names the calls that derive their type from their arguments.
	conditionalFunctions = map[string]string{"nullif": "NULLIF", "greatest": "GREATEST", "least": "LEAST"}
)

// untypedBranchMemo caches an expression's untyped status for a set of typed parameters.
type untypedBranchMemo struct {
	// generation records the number of typed parameters when the status was cached.
	generation int

	// untyped reports that the expression gives PostgreSQL no type.
	untyped bool
}

// untypedBranchScan records parameters in conditional branches that default to text.
type untypedBranchScan struct {
	// typed marks parameters that already received a type.
	typed map[int]bool

	// judged marks parameters whose uses all occur in the scanned expressions.
	judged map[int]bool

	// recorded marks parameters covered by a recorded site.
	recorded map[int]bool

	// names maps each named parameter number to its placeholder name.
	names map[int]string

	// memo caches whether an expression is untyped while the typed set stays the same.
	memo map[ast.Expression]untypedBranchMemo

	// tokens locate placeholders in the statement.
	tokens []token

	// sites holds the recorded sites in parameter typing order.
	sites []ast.UntypedBranchSite
}

// untypedBranchSites finds parameters in conditionals that PostgreSQL resolves to text.
//
// CASE, COALESCE, NULLIF, GREATEST and LEAST default to text when none of their branches
// supplies a type. Untyped placeholders, quoted literals and NULL supply no type. A
// parameter is skipped if it may get its type first outside the scan, such as in a
// subquery.
//
// Takes analysis (*ast.RawQueryAnalysis) which supplies the statement's expressions.
// Takes untyped (untypedPlaces) which supplies pagination and the engine's typing mode.
// Takes tokens ([]token) which locate placeholders in the statement.
//
// Returns []ast.UntypedBranchSite which holds the sites in typing order and is nil when
// there are no sites or the engine types conditionals from context.
func untypedBranchSites(analysis *ast.RawQueryAnalysis, untyped untypedPlaces, tokens []token) []ast.UntypedBranchSite {
	if untyped.onlyNullTests || analysis == nil {
		return nil
	}
	trees := branchTrees(analysis, untyped.pagination)
	scan := &untypedBranchScan{
		typed:    make(map[int]bool),
		judged:   judgedParameters(analysis, trees),
		recorded: make(map[int]bool),
		names:    make(map[int]string),
		memo:     make(map[ast.Expression]untypedBranchMemo),
		tokens:   tokens,
		sites:    nil,
	}
	if len(scan.judged) == 0 {
		return nil
	}
	for _, reference := range analysis.ParameterReferences {
		if reference.Name != "" {
			scan.names[reference.Number] = reference.Name
		}
	}
	for _, tree := range trees {
		scan.walk(tree.expression, false, 0)
	}
	return scan.sites
}

// branchTrees collects the statement's expressions in parameter typing order.
//
// An INSERT that reads from a query ranks each SELECT result as an inserted value.
//
// Takes analysis (*ast.RawQueryAnalysis) which supplies the statement's expressions.
// Takes pagination ([]rankedTree) which holds the LIMIT and OFFSET expressions.
//
// Returns []rankedTree which holds each expression and its clause rank.
func branchTrees(analysis *ast.RawQueryAnalysis, pagination []rankedTree) []rankedTree {
	trees := rankedTrees(analysis, pagination)
	if source := analysis.InsertSelect; source != nil {
		valueRank := clauseRanks[ast.ClauseInsertValue]
		for index := range source.OutputColumns {
			trees = append(trees, rankedTree{expression: source.OutputColumns[index].Expression, rank: valueRank})
		}
		sortRankedTrees(trees)
	}
	return trees
}

// judgedParameters finds parameters that occur exclusively in the scanned expressions.
//
// Takes analysis (*ast.RawQueryAnalysis) which holds all parameter references.
// Takes trees ([]rankedTree) which holds the scanned expressions.
//
// Returns map[int]bool which marks each eligible parameter by number.
func judgedParameters(analysis *ast.RawQueryAnalysis, trees []rankedTree) map[int]bool {
	written := make(map[int]int)
	for _, reference := range analysis.ParameterReferences {
		written[reference.Number]++
	}
	var places []parameterPlace
	for _, tree := range trees {
		collectParameterPlaces(tree.expression, placeReason{}, tree.rank, &places, 0)
	}
	seen := make(map[int]int)
	for _, place := range places {
		seen[place.number]++
	}
	judged := make(map[int]bool)
	for number, count := range seen {
		if count == written[number] {
			judged[number] = true
		}
	}
	return judged
}

// walk records typed parameters and checks conditionals in PostgreSQL's typing order.
//
// Takes expression (ast.Expression) which is the expression to visit, or nil.
// Takes compared (bool) which reports that the expression is an operand of a comparison.
// Takes depth (int) which bounds the walk.
func (scan *untypedBranchScan) walk(expression ast.Expression, compared bool, depth int) {
	if ast.IsNil(expression) || depth > dialectkit.DefaultMaxParseDepth {
		return
	}
	switch typed := expression.(type) {
	case *ast.ParameterExpression:
		scan.markTyped(typed.Number)
	case *ast.IsNullExpression:
		if _, bare := typed.Inner.(*ast.ParameterExpression); !bare {
			scan.walk(typed.Inner, false, depth+1)
		}
	case *ast.ComparisonExpression:
		scan.walkComparison(typed, depth+1)
	case *ast.CaseWhenExpression:
		for _, branch := range typed.Branches {
			scan.walk(branch.Condition, false, depth+1)
		}
		scan.conditional("CASE", ast.CaseResults(typed), compared, depth+1)
	case *ast.CoalesceExpression:
		scan.conditional("COALESCE", typed.Arguments, compared, depth+1)
	case *ast.FunctionCallExpression:
		if label, isConditional := conditionalLabel(typed); isConditional {
			scan.conditional(label, typed.Arguments, compared, depth+1)
		} else {
			for _, argument := range typed.Arguments {
				scan.walk(argument, false, depth+1)
			}
		}
		scan.walk(typed.FilterExpression, false, depth+1)
	default:
		for child := range ast.Children(expression) {
			scan.walk(child, false, depth+1)
		}
	}
}

// walkComparison scans both operands for untyped branches.
//
// A bare parameter tested with IS [NOT] DISTINCT FROM NULL receives no type at that site.
//
// Takes comparison (*ast.ComparisonExpression) which is the comparison.
// Takes depth (int) which bounds the walk.
func (scan *untypedBranchScan) walkComparison(comparison *ast.ComparisonExpression, depth int) {
	nullDistinct := comparison.Right == nil &&
		(comparison.Operator == "IS DISTINCT FROM" || comparison.Operator == "IS NOT DISTINCT FROM")
	if nullDistinct {
		if _, bare := comparison.Left.(*ast.ParameterExpression); !bare {
			scan.walk(comparison.Left, false, depth)
		}
		return
	}
	scan.walk(comparison.Left, true, depth)
	scan.walk(comparison.Right, true, depth)
}

// conditional records the first eligible parameter when all branches are untyped.
//
// A conditional that defaults to text supplies a type to all its bare parameters. When
// any branch is typed, the scan visits each branch for nested conditionals.
//
// Takes construct (string) which names the conditional.
// Takes branches ([]ast.Expression) which are its value branches.
// Takes compared (bool) which reports that it is an operand of a comparison.
// Takes depth (int) which bounds the walk.
func (scan *untypedBranchScan) conditional(construct string, branches []ast.Expression, compared bool, depth int) {
	if !scan.allUntyped(branches, depth) {
		for _, branch := range branches {
			scan.walk(branch, false, depth)
		}
		return
	}
	bare := bareBranchParameters(branches, depth)
	for _, number := range bare {
		if !scan.judged[number] || scan.recorded[number] {
			continue
		}
		site := ast.UntypedBranchSite{Construct: construct, Span: ast.Span{}, Parameter: number, Compared: compared}
		if placeholder, found := firstPlaceholder(scan.tokens, placeholderText(number, scan.names[number])); found {
			site.Span = ast.Span{Start: placeholder.Start, End: placeholder.End}
		}
		scan.sites = append(scan.sites, site)
		break
	}
	for _, number := range bare {
		scan.recorded[number] = true
		scan.markTyped(number)
	}
}

// markTyped records that a place typed a parameter.
//
// Takes number (int) which is the parameter's number.
func (scan *untypedBranchScan) markTyped(number int) {
	scan.typed[number] = true
}

// allUntyped reports whether every branch gives PostgreSQL no type.
//
// Takes branches ([]ast.Expression) which are the branches.
// Takes depth (int) which bounds the walk.
//
// Returns bool which is true when there are branches and none is typed.
func (scan *untypedBranchScan) allUntyped(branches []ast.Expression, depth int) bool {
	if len(branches) == 0 {
		return false
	}
	for _, branch := range branches {
		if !scan.untyped(branch, depth) {
			return false
		}
	}
	return true
}

// untyped reports whether an expression gives PostgreSQL no type.
//
// A parameter also used outside the scan may receive a type earlier, so the scan treats
// it as typed. Cached answers remain valid until another parameter receives a type.
//
// Takes expression (ast.Expression) which is the expression to check, with nil
// representing NULL.
// Takes depth (int) which bounds the walk.
//
// Returns bool which is true when the expression is untyped.
func (scan *untypedBranchScan) untyped(expression ast.Expression, depth int) bool {
	if expression == nil {
		return true
	}
	if ast.IsNil(expression) || depth > dialectkit.DefaultMaxParseDepth {
		return false
	}
	if cached, found := scan.memo[expression]; found && cached.generation == len(scan.typed) {
		return cached.untyped
	}
	var untyped bool
	switch value := expression.(type) {
	case *ast.ParameterExpression:
		untyped = scan.judged[value.Number] && !scan.typed[value.Number]
	case *ast.LiteralExpression:
		untyped = value.Untyped || value.TypeName == ""
	case *ast.CoalesceExpression:
		untyped = scan.allUntyped(value.Arguments, depth+1)
	case *ast.CaseWhenExpression:
		untyped = scan.allUntyped(ast.CaseResults(value), depth+1)
	case *ast.FunctionCallExpression:
		_, isConditional := conditionalLabel(value)
		untyped = isConditional && scan.allUntyped(value.Arguments, depth+1)
	}
	scan.memo[expression] = untypedBranchMemo{generation: len(scan.typed), untyped: untyped}
	return untyped
}

// bareBranchParameters collects bare parameters from branches in source order.
//
// Parameters in nested conditionals count when they are themselves bare.
//
// Takes branches ([]ast.Expression) which are the branches.
// Takes depth (int) which bounds the walk.
//
// Returns []int which holds the parameter numbers.
func bareBranchParameters(branches []ast.Expression, depth int) []int {
	if depth > dialectkit.DefaultMaxParseDepth {
		return nil
	}
	var numbers []int
	for _, branch := range branches {
		numbers = append(numbers, branchParameters(branch, depth)...)
	}
	return numbers
}

// branchParameters collects bare parameters in a branch and its nested conditionals.
//
// Takes branch (ast.Expression) which is the branch.
// Takes depth (int) which bounds the walk.
//
// Returns []int which holds the parameter numbers.
func branchParameters(branch ast.Expression, depth int) []int {
	if ast.IsNil(branch) {
		return nil
	}
	switch value := branch.(type) {
	case *ast.ParameterExpression:
		return []int{value.Number}
	case *ast.CoalesceExpression:
		return bareBranchParameters(value.Arguments, depth+1)
	case *ast.CaseWhenExpression:
		return bareBranchParameters(ast.CaseResults(value), depth+1)
	case *ast.FunctionCallExpression:
		if _, isConditional := conditionalLabel(value); isConditional {
			return bareBranchParameters(value.Arguments, depth+1)
		}
	}
	return nil
}

// conditionalLabel names an unqualified or pg_catalog NULLIF, GREATEST or LEAST call.
//
// Takes call (*ast.FunctionCallExpression) which is the call.
//
// Returns string which is the uppercase name of a matching function, or empty.
// Returns bool which reports whether the function matches.
func conditionalLabel(call *ast.FunctionCallExpression) (string, bool) {
	if call == nil || (call.Schema != "" && !strings.EqualFold(call.Schema, "pg_catalog")) {
		return "", false
	}
	label, isConditional := conditionalFunctions[strings.ToLower(call.FunctionName)]
	return label, isConditional
}

// sortRankedTrees orders ranked expressions by rank, keeping the source order within one.
//
// Takes trees ([]rankedTree) which are sorted in place.
func sortRankedTrees(trees []rankedTree) {
	slices.SortStableFunc(trees, func(left, right rankedTree) int { return cmp.Compare(left.rank, right.rank) })
}
