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

package ast

// Expression is the typed representation of a SQL expression that flows between the
// dialects and the analyser's type resolver. Each concrete type corresponds to a distinct
// SQL expression form (column reference, function call, binary operation, etc.).
//
// Dialects construct concrete Expression values during query analysis. The analyser's
// type resolver dispatches on the concrete type via a type switch to perform bottom-up
// type inference.
//
// A nil Expression represents SQL NULL, resolved as TypeCategoryUnknown with
// nullable=true.
type Expression interface {
	// expressionKind returns a string tag identifying the concrete expression form.
	//
	// Returns string which holds the expression kind tag.
	expressionKind() string
}

// ColumnRefExpression represents a reference to a table column.
type ColumnRefExpression struct {
	// TableAlias holds the table alias or name qualifying this column reference.
	TableAlias string

	// ColumnName holds the name of the referenced column.
	ColumnName string

	// Span locates the column reference and its qualifiers in the parsed SQL. Zero means the
	// location was not recorded.
	Span Span
}

// expressionKind identifies this expression as a column reference.
//
// Returns string which holds the expression kind tag.
func (*ColumnRefExpression) expressionKind() string { return "column_ref" }

// FunctionCallExpression represents a SQL function invocation.
type FunctionCallExpression struct {
	// FilterExpression holds the optional FILTER (WHERE ...) clause for the call.
	FilterExpression Expression

	// FunctionName holds the name of the SQL function being invoked.
	FunctionName string

	// Schema holds the schema qualifier for the function, if specified.
	Schema string

	// Arguments holds the list of expressions passed as arguments to the function. For an
	// ordered-set aggregate, a dialect whose catalogue declares the values the WITHIN GROUP
	// clause sorts as arguments, as PostgreSQL's does, lists them after the direct
	// arguments.
	Arguments []Expression

	// Span locates the function name, including its schema, in the parsed SQL. Zero means
	// the location was not recorded.
	Span Span
}

// expressionKind identifies this expression as a function call.
//
// Returns string which holds the expression kind tag.
func (*FunctionCallExpression) expressionKind() string { return "function_call" }

// CoalesceExpression represents a COALESCE(...) call with special nullability semantics
// (not-null if any argument is not-null).
type CoalesceExpression struct {
	// Arguments holds the list of expressions passed to COALESCE.
	Arguments []Expression
}

// expressionKind identifies this expression as a coalesce call.
//
// Returns string which holds the expression kind tag.
func (*CoalesceExpression) expressionKind() string { return "coalesce" }

// CastExpression represents a CAST(expression AS type) expression.
type CastExpression struct {
	// Inner holds the expression being cast.
	Inner Expression

	// TypeName holds the target type name in the CAST.
	TypeName string
}

// expressionKind identifies this expression as a cast.
//
// Returns string which holds the expression kind tag.
func (*CastExpression) expressionKind() string { return "cast" }

// CollateExpression applies a named collation to a value.
type CollateExpression struct {
	// Inner holds the value whose comparisons use the collation.
	Inner Expression

	// Schema qualifies the collation name when the SQL gives a schema.
	Schema string

	// Name holds the collation's name.
	Name string

	// Span locates the collation name, including its qualifier, in the parsed SQL.
	Span Span
}

// expressionKind identifies a COLLATE expression.
//
// Returns string which holds the expression kind tag.
func (*CollateExpression) expressionKind() string { return "collate" }

// Uncollated returns the value beneath consecutive COLLATE suffixes.
//
// Takes expression (Expression) which may carry a collation.
// Takes limit (int) which bounds the number of suffixes to follow.
//
// Returns Expression which is the value reached within the limit.
func Uncollated(expression Expression, limit int) Expression {
	for range limit {
		collation, ok := expression.(*CollateExpression)
		if !ok || collation == nil {
			break
		}
		expression = collation.Inner
	}
	return expression
}

// LiteralExpression represents a SQL literal value (integer, text, etc.).
type LiteralExpression struct {
	// TypeName holds the inferred type name of this literal.
	TypeName string

	// Untyped reports whether the engine infers a quoted string's type from context.
	Untyped bool
}

// expressionKind identifies this expression as a literal.
//
// Returns string which holds the expression kind tag.
func (*LiteralExpression) expressionKind() string { return "literal" }

// BinaryOpExpression represents an arithmetic or string concatenation operator, one of +,
// -, *, /, % or ||.
type BinaryOpExpression struct {
	// Left holds the left-hand operand of the binary operation.
	Left Expression

	// Right holds the right-hand operand of the binary operation.
	Right Expression

	// Operator holds the operator symbol (e.g. "+", "||").
	Operator string

	// MayBeNull marks an operation that can return NULL even when neither operand is NULL,
	// such as division by zero. The dialect parser sets it so the analyser types the result
	// as nullable.
	MayBeNull bool
}

// expressionKind identifies this expression as a binary operation.
//
// Returns string which holds the expression kind tag.
func (*BinaryOpExpression) expressionKind() string { return "binary_op" }

// ComparisonExpression represents a comparison operator that produces a boolean result,
// one of =, <>, !=, <, >, <=, >=, LIKE, GLOB, REGEXP or MATCH.
type ComparisonExpression struct {
	// Left holds the left-hand operand of the comparison.
	Left Expression

	// Right holds the right-hand operand of the comparison.
	Right Expression

	// Operator holds the comparison operator (e.g. "=", "LIKE").
	Operator string

	// Quantifier is ANY, ALL or SOME for a comparison of Left with each element of the array
	// Right reads, or each row of the subquery Right is, as in id = ANY($1), and the
	// comparison then compares Left with Right's elements. It is empty for any other
	// comparison.
	Quantifier string
}

// expressionKind identifies this expression as a comparison.
//
// Returns string which holds the expression kind tag.
func (*ComparisonExpression) expressionKind() string { return "comparison" }

// IsNullExpression represents IS NULL or IS NOT NULL.
type IsNullExpression struct {
	// Inner holds the expression being tested for nullness.
	Inner Expression

	// Negated indicates whether this is IS NOT NULL (true) rather than IS NULL (false).
	Negated bool
}

// expressionKind identifies this expression as an IS NULL test.
//
// Returns string which holds the expression kind tag.
func (*IsNullExpression) expressionKind() string { return "is_null" }

// InListExpression represents expression IN (value, ...).
type InListExpression struct {
	// Inner holds the expression being tested for membership.
	Inner Expression

	// Values holds the list of expressions in the IN clause.
	Values []Expression
}

// expressionKind identifies this expression as an IN list test.
//
// Returns string which holds the expression kind tag.
func (*InListExpression) expressionKind() string { return "in_list" }

// BetweenExpression represents expression BETWEEN low AND high.
type BetweenExpression struct {
	// Inner holds the expression being range-tested.
	Inner Expression

	// Low holds the lower bound of the BETWEEN range.
	Low Expression

	// High holds the upper bound of the BETWEEN range.
	High Expression
}

// expressionKind identifies this expression as a BETWEEN range test.
//
// Returns string which holds the expression kind tag.
func (*BetweenExpression) expressionKind() string { return "between" }

// LogicalOpExpression represents AND or OR with two or more operands.
type LogicalOpExpression struct {
	// Operator holds the logical operator ("AND" or "OR").
	Operator string

	// Operands holds the list of boolean sub-expressions joined by the operator.
	Operands []Expression
}

// expressionKind identifies this expression as a logical operation.
//
// Returns string which holds the expression kind tag.
func (*LogicalOpExpression) expressionKind() string { return "logical_op" }

// UnaryOpExpression represents a unary operator, one of -, +, ~ or NOT.
type UnaryOpExpression struct {
	// Operand holds the expression the unary operator is applied to.
	Operand Expression

	// Operator holds the unary operator symbol (e.g. "-", "NOT").
	Operator string
}

// expressionKind identifies this expression as a unary operation.
//
// Returns string which holds the expression kind tag.
func (*UnaryOpExpression) expressionKind() string { return "unary_op" }

// CaseWhenExpression represents a CASE WHEN conditional expression.
type CaseWhenExpression struct {
	// ElseResult holds the optional ELSE branch expression, or nil if absent.
	ElseResult Expression

	// Branches holds the ordered list of WHEN/THEN pairs.
	Branches []CaseWhenBranch
}

// expressionKind identifies this expression as a CASE WHEN.
//
// Returns string which holds the expression kind tag.
func (*CaseWhenExpression) expressionKind() string { return "case_when" }

// CaseWhenBranch holds a single WHEN condition THEN result pair.
type CaseWhenBranch struct {
	// Condition holds the boolean expression for this WHEN clause.
	Condition Expression

	// Result holds the expression returned when Condition is true.
	Result Expression
}

// ExistsExpression represents an EXISTS(...) subquery test.
type ExistsExpression struct {
	// InnerQuery holds the parsed subquery inside the EXISTS clause.
	InnerQuery *RawQueryAnalysis
}

// expressionKind identifies this expression as an EXISTS test.
//
// Returns string which holds the expression kind tag.
func (*ExistsExpression) expressionKind() string { return "exists" }
