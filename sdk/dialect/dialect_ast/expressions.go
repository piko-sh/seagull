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
	// Expression represents a SQL expression for type and nullability analysis.
	//
	// A nil Expression represents SQL NULL, resolved as TypeCategoryUnknown with
	// nullable=true.
	Expression = ast.Expression

	// ColumnRefExpression represents a reference to a table column.
	ColumnRefExpression = ast.ColumnRefExpression

	// FunctionCallExpression represents a SQL function invocation.
	FunctionCallExpression = ast.FunctionCallExpression

	// CoalesceExpression represents a COALESCE call, which is non-null if any argument is
	// non-null.
	CoalesceExpression = ast.CoalesceExpression

	// CastExpression represents a CAST(expression AS type) expression.
	CastExpression = ast.CastExpression

	// CollateExpression applies a named collation to a value.
	CollateExpression = ast.CollateExpression

	// LiteralExpression represents a SQL literal value (integer, text, etc.).
	LiteralExpression = ast.LiteralExpression

	// BinaryOpExpression represents an arithmetic or string concatenation operator, one of
	// +, -, *, /, % or ||.
	BinaryOpExpression = ast.BinaryOpExpression

	// ComparisonExpression represents a comparison operator that produces a boolean result,
	// one of =, <>, !=, <, >, <=, >=, LIKE, GLOB, REGEXP or MATCH.
	ComparisonExpression = ast.ComparisonExpression

	// IsNullExpression represents IS NULL or IS NOT NULL.
	IsNullExpression = ast.IsNullExpression

	// InListExpression represents expression IN (value, ...).
	InListExpression = ast.InListExpression

	// BetweenExpression represents expression BETWEEN low AND high.
	BetweenExpression = ast.BetweenExpression

	// LogicalOpExpression represents AND or OR with two or more operands.
	LogicalOpExpression = ast.LogicalOpExpression

	// UnaryOpExpression represents a unary operator, one of -, +, ~ or NOT.
	UnaryOpExpression = ast.UnaryOpExpression

	// CaseWhenExpression represents a CASE WHEN conditional expression.
	CaseWhenExpression = ast.CaseWhenExpression

	// CaseWhenBranch holds a single WHEN condition THEN result pair.
	CaseWhenBranch = ast.CaseWhenBranch

	// ExistsExpression represents an EXISTS(...) subquery test.
	ExistsExpression = ast.ExistsExpression

	// WindowFunctionExpression wraps a function call with an OVER clause.
	WindowFunctionExpression = ast.WindowFunctionExpression

	// ScalarSubqueryExpression represents a scalar subquery used as a value.
	//
	// The result is nullable when the subquery might return zero rows. A subquery known to
	// return one row keeps its output column's nullability.
	ScalarSubqueryExpression = ast.ScalarSubqueryExpression

	// ArraySubscriptExpression represents arr[n], resolved as the array element type and
	// always nullable. A string literal subscript can instead read a map entry or a named
	// struct field.
	ArraySubscriptExpression = ast.ArraySubscriptExpression

	// LambdaExpression represents a lambda passed to a function as an argument, such as x ->
	// x + 1.
	//
	// The type of the lambda is the type of its body expression.
	LambdaExpression = ast.LambdaExpression

	// StructFieldAccessExpression represents accessing a named field on a STRUCT expression
	// (e.g. s.field_name in DuckDB).
	StructFieldAccessExpression = ast.StructFieldAccessExpression

	// NamedArgumentExpression is an argument a call passes by name, such as factor => 2,
	// rather than by position. A dialect whose calls name their arguments reports each such
	// argument as one, inside FunctionCallExpression.Arguments, so the analyser matches it
	// to the parameter of that name in the function's signature.
	NamedArgumentExpression = ast.NamedArgumentExpression

	// ParameterExpression is a query parameter written where a value is expected, such as
	// the $1 of x > $1.
	//
	// A dialect that reports one lets the analyser type the parameter from what it is
	// compared with when nothing else types it, as for a parameter compared with a lambda
	// parameter, which names no column.
	ParameterExpression = ast.ParameterExpression

	// RowValueExpression is a row constructor, such as (a, b) or ROW(a, b), whose value is
	// made of the values of its elements. A comparison with a row of as many elements
	// compares it element by element, as in keyset pagination's (created_at, id) < ($1, $2).
	RowValueExpression = ast.RowValueExpression

	// UnknownExpression is the fallback for expression forms that the dialect cannot
	// structurally represent. Resolved as TypeCategoryUnknown with nullable=true.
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
