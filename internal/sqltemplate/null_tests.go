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

import "seagull.sh/seagull/internal/dialect/ast"

// placeholderWrappers limits how many casts and defaults can wrap a typed placeholder.
const placeholderWrappers = 2

// nullTestCount tracks null tests of standalone parameters across a query tree.
type nullTestCount struct {
	// counts records the number of null tests for each parameter number.
	counts map[int]int

	// visited holds the queries already walked.
	visited map[*ast.RawQueryAnalysis]struct{}

	// pending holds the queries still to walk.
	pending []*ast.RawQueryAnalysis
}

// bareNullTests counts null tests of standalone parameters, including in subqueries.
//
// The walk visits each query once and uses a work list to avoid recursion across queries.
//
// Takes analysis (*ast.RawQueryAnalysis) which supplies the parsed query and may be nil.
//
// Returns map[int]int which is keyed by parameter number and is empty for nil input.
func bareNullTests(analysis *ast.RawQueryAnalysis) map[int]int {
	count := &nullTestCount{
		counts:  make(map[int]int),
		visited: make(map[*ast.RawQueryAnalysis]struct{}),
		pending: []*ast.RawQueryAnalysis{analysis},
	}
	for len(count.pending) > 0 {
		query := count.pending[len(count.pending)-1]
		count.pending = count.pending[:len(count.pending)-1]
		count.query(query)
	}
	return count.counts
}

// query visits a query's expressions and queues its nested queries.
//
// Takes query (*ast.RawQueryAnalysis) which is skipped when nil or already visited.
func (count *nullTestCount) query(query *ast.RawQueryAnalysis) {
	if query == nil {
		return
	}
	if _, seen := count.visited[query]; seen {
		return
	}
	count.visited[query] = struct{}{}
	for index := range query.OutputColumns {
		ast.Walk(query.OutputColumns[index].Expression, count.visit)
	}
	for index := range query.ClauseExpressions {
		ast.Walk(query.ClauseExpressions[index].Expression, count.visit)
	}
	for nested := range ast.NestedQueries(query) {
		count.pending = append(count.pending, nested)
	}
}

// visit records standalone parameter null tests and queues subqueries.
//
// Takes node (ast.Expression) which is the current expression in the walk.
//
// Returns bool which is always true so the walk visits child expressions.
func (count *nullTestCount) visit(node ast.Expression) bool {
	if inner, ok := ast.InnerQuery(node); ok {
		count.pending = append(count.pending, inner)
	}
	if test, ok := node.(*ast.IsNullExpression); ok && test != nil {
		if number, isParameter := bareParameter(test.Inner); isParameter {
			count.counts[number]++
		}
	}
	return true
}

// bareParameter finds a parameter beneath casts or defaults around a typed placeholder.
//
// The token check confirms that the placeholder was written on its own, so dialect
// wrappers do not disqualify the null test.
//
// Takes operand (ast.Expression) which is the expression tested for null.
//
// Returns int which is the parameter number, or zero when no parameter is found.
// Returns bool which reports whether a parameter was found.
func bareParameter(operand ast.Expression) (int, bool) {
	for range placeholderWrappers + 1 {
		if ast.IsNil(operand) {
			return 0, false
		}
		if parameter, isParameter := operand.(*ast.ParameterExpression); isParameter {
			return parameter.Number, true
		}
		inner, wrapped := placeholderWrapped(operand)
		if !wrapped {
			return 0, false
		}
		operand = inner
	}
	return 0, false
}

// placeholderWrapped unwraps a cast or a COALESCE with a literal fallback.
//
// Takes operand (ast.Expression) which may wrap a typed placeholder.
//
// Returns ast.Expression which is the wrapped expression, or nil without a match.
// Returns bool which reports whether the operand matched either wrapper.
func placeholderWrapped(operand ast.Expression) (ast.Expression, bool) {
	switch typed := operand.(type) {
	case *ast.CastExpression:
		return typed.Inner, true
	case *ast.CoalesceExpression:
		if len(typed.Arguments) != 2 {
			return nil, false
		}
		if _, isDefault := typed.Arguments[1].(*ast.LiteralExpression); !isDefault {
			return nil, false
		}
		return typed.Arguments[0], true
	default:
		return nil, false
	}
}
