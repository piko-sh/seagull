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
)
