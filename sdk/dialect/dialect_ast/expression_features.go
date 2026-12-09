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

const (
	// SQLFeaturesBase is the set of expression features supported by most SQL dialects,
	// covering arithmetic, comparisons, string concat, CASE, IS NULL, IN, BETWEEN, logical
	// ops, unary ops, and pattern matching. Dialects compose this baseline with their own
	// additions or removals.
	SQLFeaturesBase = ast.SQLFeaturesBase

	// SQLFeatureBinaryArithmetic allows arithmetic operators (+, -, *, /, %).
	SQLFeatureBinaryArithmetic = ast.SQLFeatureBinaryArithmetic

	// SQLFeatureBinaryComparison allows comparison operators (=, <>, <, >, <=, >=).
	SQLFeatureBinaryComparison = ast.SQLFeatureBinaryComparison

	// SQLFeatureStringConcat allows the string concatenation operator (||).
	SQLFeatureStringConcat = ast.SQLFeatureStringConcat

	// SQLFeatureCaseWhen allows CASE WHEN/THEN/ELSE/END expressions.
	SQLFeatureCaseWhen = ast.SQLFeatureCaseWhen

	// SQLFeatureScalarSubquery allows scalar subqueries in expression position.
	SQLFeatureScalarSubquery = ast.SQLFeatureScalarSubquery

	// SQLFeatureExists allows EXISTS(...) subquery expressions.
	SQLFeatureExists = ast.SQLFeatureExists

	// SQLFeatureIsNull allows IS NULL and IS NOT NULL expressions, and the comparisons that
	// compare NULL as a value, such as IS DISTINCT FROM, which are never NULL.
	SQLFeatureIsNull = ast.SQLFeatureIsNull

	// SQLFeatureInList allows IN (...) expressions.
	SQLFeatureInList = ast.SQLFeatureInList

	// SQLFeatureBetween allows BETWEEN x AND y expressions.
	SQLFeatureBetween = ast.SQLFeatureBetween

	// SQLFeatureLogicalOp allows AND, OR logical operators.
	SQLFeatureLogicalOp = ast.SQLFeatureLogicalOp

	// SQLFeatureUnaryOp allows unary operators (-, +, ~, NOT).
	SQLFeatureUnaryOp = ast.SQLFeatureUnaryOp

	// SQLFeatureWindowFunction allows window functions with OVER clauses.
	SQLFeatureWindowFunction = ast.SQLFeatureWindowFunction

	// SQLFeatureArraySubscript allows array subscript access (arr[1]).
	SQLFeatureArraySubscript = ast.SQLFeatureArraySubscript

	// SQLFeatureJSONOp allows JSON operators (->, ->>, #>, #>>).
	SQLFeatureJSONOp = ast.SQLFeatureJSONOp

	// SQLFeaturePatternMatch allows LIKE, GLOB, REGEXP, MATCH operators.
	SQLFeaturePatternMatch = ast.SQLFeaturePatternMatch

	// SQLFeatureBitwiseOp allows bitwise operators (&, |, <<, >>).
	SQLFeatureBitwiseOp = ast.SQLFeatureBitwiseOp

	// SQLFeatureLambda allows lambda expressions (x -> x + 1) in function arguments.
	SQLFeatureLambda = ast.SQLFeatureLambda

	// SQLFeatureStructFieldAccess allows struct field access (s.field_name).
	SQLFeatureStructFieldAccess = ast.SQLFeatureStructFieldAccess

	// SQLFeatureStructConstruction allows building a struct value from named fields, such as
	// {'a': 1} or struct_pack(a := 1).
	SQLFeatureStructConstruction = ast.SQLFeatureStructConstruction
)

type (
	// ExpressionFeature is a bitmask that declares which SQL expression kinds a dialect
	// supports. Each dialect reports its supported set in dialect.Info.Expressions, allowing
	// the type resolver to validate expressions against dialect capabilities.
	ExpressionFeature = ast.ExpressionFeature
)

// RequiredFeature identifies the dialect feature needed by an expression's own kind.
//
// Nested expressions are checked separately. The resolver and conformance suite use this
// same classification.
//
// Takes expression (Expression) which is the expression to judge.
// Takes operatorFeatures (map[string]ExpressionFeature) which maps each operator that
// needs a feature of its own to it, keyed as the dialect's parser spells the operator.
//
// Returns ExpressionFeature which is the feature, or zero for a kind every dialect has,
// such as a column reference, a literal or a function call.
func RequiredFeature(expression Expression, operatorFeatures map[string]ExpressionFeature) ExpressionFeature {
	return ast.RequiredFeature(expression, operatorFeatures)
}
