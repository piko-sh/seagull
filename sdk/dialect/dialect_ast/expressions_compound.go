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

package dialect_ast

import (
	"seagull.sh/seagull/internal/dialect/ast"
)

type (
	// WindowFunctionExpression wraps a function call with an OVER clause.
	WindowFunctionExpression = ast.WindowFunctionExpression

	// ScalarSubqueryExpression represents a scalar subquery used as a value.
	//
	// The result is nullable when the subquery can return no rows. A subquery that always
	// returns one row keeps its output column's nullability unless the dialect treats
	// correlation as nullable.
	ScalarSubqueryExpression = ast.ScalarSubqueryExpression

	// ArraySubscriptExpression represents indexing an array or map.
	//
	// The analyser treats the result as nullable and uses the element type when known.
	ArraySubscriptExpression = ast.ArraySubscriptExpression

	// LambdaExpression represents a lambda argument and takes its type from the body.
	LambdaExpression = ast.LambdaExpression

	// StructFieldAccessExpression reads a named field of a STRUCT expression.
	StructFieldAccessExpression = ast.StructFieldAccessExpression

	// NamedArgumentExpression lets the analyser match an argument to a named parameter.
	NamedArgumentExpression = ast.NamedArgumentExpression

	// ParameterExpression represents a query parameter used as a value.
	//
	// The analyser can infer its type from a comparison with an expression such as a lambda
	// parameter, even when there is no column to supply the type.
	ParameterExpression = ast.ParameterExpression

	// RowValueExpression groups values into a row, such as ROW(a, b).
	RowValueExpression = ast.RowValueExpression

	// UnknownExpression represents unsupported expression forms as nullable and unknown.
	UnknownExpression = ast.UnknownExpression
)

// Uncollated returns the value beneath consecutive COLLATE suffixes.
//
// Takes expression (Expression) which may carry a collation.
// Takes limit (int) which bounds the number of suffixes to follow.
//
// Returns Expression which is the value reached within the limit.
func Uncollated(expression Expression, limit int) Expression {
	return ast.Uncollated(expression, limit)
}
