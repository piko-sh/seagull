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

// WindowFunctionExpression wraps a function call with an OVER clause.
type WindowFunctionExpression struct {
	// Function holds the call evaluated over the window.
	Function *FunctionCallExpression

	// WindowName names the window in an OVER name clause, or is empty for an inline one.
	WindowName string

	// FrameIncludesCurrent reports whether every frame includes the current row.
	FrameIncludesCurrent bool
}

// expressionKind identifies this expression as a window function.
//
// Returns string which holds the expression kind tag.
func (*WindowFunctionExpression) expressionKind() string { return "window_function" }

// ScalarSubqueryExpression represents a subquery used as a scalar value.
//
// The result is nullable when the subquery can return no rows. A subquery that always
// returns one row keeps its output column's nullability unless the dialect treats
// correlation as nullable.
type ScalarSubqueryExpression struct {
	// InnerQuery holds the parsed subquery that produces the scalar value.
	InnerQuery *RawQueryAnalysis
}

// expressionKind identifies this expression as a scalar subquery.
//
// Returns string which holds the expression kind tag.
func (*ScalarSubqueryExpression) expressionKind() string { return "scalar_subquery" }

// ArraySubscriptExpression represents indexing an array or map.
//
// The analyser treats the result as nullable and uses the element type when known.
type ArraySubscriptExpression struct {
	// Array holds the expression producing the array value.
	Array Expression

	// Index holds the expression producing the subscript index.
	Index Expression

	// Key holds the string literal used as a key, or is empty for other subscripts.
	//
	// The analyser uses Key to name a parameter compared with the entry.
	Key string
}

// expressionKind identifies this expression as an array subscript.
//
// Returns string which holds the expression kind tag.
func (*ArraySubscriptExpression) expressionKind() string { return "array_subscript" }

// LambdaExpression represents a lambda argument and takes its type from the body.
type LambdaExpression struct {
	// Body holds the expression that forms the lambda body.
	Body Expression

	// Parameters holds the names of the lambda parameters.
	Parameters []string

	// Bindings supplies values in parameter order, defaulting to collection elements in
	// argument order.
	Bindings []Expression
}

// expressionKind identifies this expression as a lambda.
//
// Returns string which holds the expression kind tag.
func (*LambdaExpression) expressionKind() string { return "lambda" }

// StructFieldAccessExpression reads a named field of a STRUCT expression.
type StructFieldAccessExpression struct {
	// Struct holds the expression producing the struct value.
	Struct Expression

	// FieldName holds the name of the field being accessed.
	FieldName string
}

// expressionKind identifies this expression as a struct field access.
//
// Returns string which holds the expression kind tag.
func (*StructFieldAccessExpression) expressionKind() string { return "struct_field_access" }

// NamedArgumentExpression lets the analyser match an argument to a named parameter.
type NamedArgumentExpression struct {
	// Value holds the argument's value.
	Value Expression

	// Name names the parameter that receives the argument.
	Name string
}

// expressionKind identifies this expression as a named argument.
//
// Returns string which holds the expression kind tag.
func (*NamedArgumentExpression) expressionKind() string { return "named_argument" }

// ParameterExpression represents a query parameter used as a value.
//
// The analyser can infer its type from a comparison with an expression such as a lambda
// parameter, even when there is no column to supply the type.
type ParameterExpression struct {
	// Number is the parameter's number, as RawParameterReference.Number gives it.
	Number int
}

// expressionKind identifies this expression as a query parameter.
//
// Returns string which holds the expression kind tag.
func (*ParameterExpression) expressionKind() string { return "parameter" }

// RowValueExpression groups values into a row, such as ROW(a, b).
type RowValueExpression struct {
	// Elements holds the row's values in order.
	Elements []Expression
}

// expressionKind identifies this expression as a row constructor.
//
// Returns string which holds the expression kind tag.
func (*RowValueExpression) expressionKind() string { return "row_value" }

// UnknownExpression represents unsupported expression forms as nullable and unknown.
type UnknownExpression struct{}

// expressionKind identifies this expression as unknown.
//
// Returns string which holds the expression kind tag.
func (*UnknownExpression) expressionKind() string { return "unknown" }
