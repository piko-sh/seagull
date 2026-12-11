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
	"strings"

	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/sqlmodel"
)

// noteCaseParameters infers bare parameter types from the CASE result type.
//
// A sole column in the result branches also supplies the parameter's name.
//
// Takes expression (*ast.CaseWhenExpression) which is the CASE expression.
// Takes resultType (sqlmodel.SQLType) which is the common type of the CASE branches.
func (r *TypeResolver) noteCaseParameters(expression *ast.CaseWhenExpression, resultType sqlmodel.SQLType) {
	if r.compared == nil || resultType.Category == sqlmodel.TypeCategoryUnknown {
		return
	}
	results := ast.CaseResults(expression)
	if !holdsTypedArgument(results) {
		return
	}
	sibling, named := soleColumnAmong(results)
	for _, result := range results {
		parameter, isParameter := result.(*ast.ParameterExpression)
		if !isParameter || parameter == nil {
			continue
		}
		r.noteParameterValue(parameter.Number, comparedValue{sqlType: resultType, nullable: false})
		if named {
			r.noteParameterName(parameter.Number, comparedName{name: sibling.ColumnName, reference: sibling, bound: false})
		}
	}
}

// isConditionalValueOrdinal identifies value arguments of conditional calls.
//
// Takes call (*ast.FunctionCallExpression) which is the call.
// Takes ordinal (int) which is the zero-based argument position.
//
// Returns bool which is true for a value branch or an unclassified function.
func isConditionalValueOrdinal(call *ast.FunctionCallExpression, ordinal int) bool {
	role, known := conditionalArgumentRole(call.FunctionName, ordinal, len(call.Arguments))
	return !known || role == valueArgument
}

// valueCandidates selects arguments that can supply a parameter name.
//
// Takes call (*ast.FunctionCallExpression) which is the call.
// Takes conditionalValues ([]ast.Expression) which holds value arguments when known.
//
// Returns []ast.Expression which holds the value arguments if supplied, or all arguments
// otherwise.
func valueCandidates(call *ast.FunctionCallExpression, conditionalValues []ast.Expression) []ast.Expression {
	if len(conditionalValues) > 0 {
		return conditionalValues
	}
	return call.Arguments
}

// bareConditionalParameters finds bare parameters in conditional result branches.
//
// The search follows CASE, COALESCE, NULLIF, GREATEST, LEAST, IF, IIF, IFNULL, NVL and
// NVL2.
//
// Takes expression (ast.Expression) which is the operand expression.
// Takes depth (int) which is the current nesting depth.
//
// Returns []int which holds the bare parameter numbers, or nil when none apply.
func bareConditionalParameters(expression ast.Expression, depth int) []int {
	if expression == nil || depth >= MaxExpressionResolveDepth {
		return nil
	}
	switch typed := expression.(type) {
	case *ast.ParameterExpression:
		if typed != nil && depth > 0 {
			return []int{typed.Number}
		}
	case *ast.CoalesceExpression:
		if typed != nil {
			return bareConditionalAmong(typed.Arguments, depth+1)
		}
	case *ast.CaseWhenExpression:
		return bareCaseParameters(typed, depth)
	case *ast.FunctionCallExpression:
		return bareConditionalCallParameters(typed, depth)
	}
	return nil
}

// bareCaseParameters finds bare parameters in the result branches of a CASE expression.
//
// Takes expression (*ast.CaseWhenExpression) which is the CASE expression.
// Takes depth (int) which is the current nesting depth.
//
// Returns []int which holds the collected parameter numbers.
func bareCaseParameters(expression *ast.CaseWhenExpression, depth int) []int {
	return bareConditionalAmong(ast.CaseResults(expression), depth+1)
}

// bareConditionalCallParameters finds bare parameters in a conditional call's values.
//
// Both arguments of NULLIF participate in type inference.
//
// Takes call (*ast.FunctionCallExpression) which is the call.
// Takes depth (int) which is the current nesting depth.
//
// Returns []int which holds the collected parameter numbers.
func bareConditionalCallParameters(call *ast.FunctionCallExpression, depth int) []int {
	if call == nil || call.Schema != "" {
		return nil
	}
	if strings.EqualFold(call.FunctionName, "nullif") {
		return bareConditionalAmong(call.Arguments, depth+1)
	}
	if values, _ := conditionalCallArguments(call); len(values) > 0 {
		return bareConditionalAmong(values, depth+1)
	}
	return nil
}

// bareConditionalAmong collects bare parameters across conditional expressions.
//
// Takes expressions ([]ast.Expression) which are the expressions to scan.
// Takes depth (int) which is the current nesting depth.
//
// Returns []int which holds the collected parameter numbers.
func bareConditionalAmong(expressions []ast.Expression, depth int) []int {
	numbers := make([]int, 0, len(expressions))
	for _, expression := range expressions {
		numbers = append(numbers, bareConditionalParameters(expression, depth)...)
	}
	return numbers
}
