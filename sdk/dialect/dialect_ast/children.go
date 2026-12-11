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
	"iter"

	"seagull.sh/seagull/internal/dialect/ast"
)

// Children yields an expression's immediate children in source order.
//
// Function calls yield arguments before FILTER. Binary operators, comparisons, subscripts
// and IN expressions yield the left or tested operand first. BETWEEN yields the tested
// expression, low bound and high bound. CASE yields each condition before its result and
// ends with ELSE. A lambda yields its body before its bindings.
//
// Constructors, COALESCE, AND and OR yield their elements in order. Unary forms yield
// their operand. A window function yields its call when present. Subqueries are leaves.
// InnerQuery exposes the nested query.
//
// A nil interface represents SQL NULL and is skipped. A typed-nil expression is yielded
// and has no children of its own.
//
// Takes expression (Expression) which supplies the parent expression, or nil for an empty
// sequence.
//
// Returns iter.Seq[Expression] which yields the children in order.
func Children(expression Expression) iter.Seq[Expression] {
	return ast.Children(expression)
}

// RewriteChildren replaces an expression's direct children in Children order.
//
// A nil interface child stays in place without calling rewrite. A nil replacement
// represents SQL NULL. A window function replaces its call only when rewrite returns a
// *FunctionCallExpression.
//
// The original nodes and lists stay unchanged. A copy shares any unchanged child lists.
//
// Takes expression (Expression) which supplies the parent. Nil and typed nil are valid.
// Takes rewrite (func(Expression) Expression) which replaces each child once, or is nil
// to leave expression unchanged.
//
// Returns Expression which is the node itself or a shallow copy holding the replacements.
func RewriteChildren(expression Expression, rewrite func(Expression) Expression) Expression {
	return ast.RewriteChildren(expression, rewrite)
}

// Walk visits each parent before its children, in Children order.
//
// Walk handles deep trees without recursion and visits shared nodes only once. It treats
// subqueries as leaves. Use InnerQuery to reach the query of an EXISTS or scalar subquery
// expression.
//
// Takes expression (Expression) which supplies the root, or is nil to visit nothing.
// Takes visit (func(Expression) bool) which reports whether to visit a node's children,
// or is nil to visit nothing.
func Walk(expression Expression, visit func(Expression) bool) {
	ast.Walk(expression, visit)
}

// Preorder returns every node of an expression tree, each parent before its children, in
// the order Walk visits them. Leaving the loop early ends the walk.
//
// Takes expression (Expression) which is the root, and nil yields nothing.
//
// Returns iter.Seq[Expression] which yields the nodes in order.
func Preorder(expression Expression) iter.Seq[Expression] {
	return ast.Preorder(expression)
}

// InnerQuery returns the subquery an EXISTS or a scalar subquery holds, which Children
// and Walk do not enter.
//
// Takes expression (Expression) which is the expression.
//
// Returns *RawQueryAnalysis which is the stored subquery, or nil if absent.
// Returns bool which reports whether an EXISTS or scalar subquery has a query to return.
func InnerQuery(expression Expression) (*RawQueryAnalysis, bool) {
	return ast.InnerQuery(expression)
}

// IsNil reports whether an expression is nil, either a nil interface, which stands for
// SQL NULL, or a node whose pointer is nil, which holds nothing to read.
//
// Takes expression (Expression) which is the expression.
//
// Returns bool which is true for a nil interface or a typed-nil node.
func IsNil(expression Expression) bool {
	return ast.IsNil(expression)
}

// CaseResults collects a CASE expression's branch results and appends ELSE when present.
//
// Takes expression (*CaseWhenExpression) which supplies the branches and may be nil.
//
// Returns []Expression which holds the original result expressions in a new slice, or nil
// when expression is nil.
func CaseResults(expression *CaseWhenExpression) []Expression {
	return ast.CaseResults(expression)
}
