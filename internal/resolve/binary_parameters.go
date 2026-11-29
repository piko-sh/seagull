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
	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/sqlmodel"
)

// preparedBinaryOperands obtains the domains of open operands from the dialect using both
// original peers. A typed operand ends propagation from the surrounding expression.
//
// Takes expression (*ast.BinaryOpExpression) which is the binary operation.
// Takes left (sqlmodel.SQLType) which is the left operand's resolved type.
// Takes right (sqlmodel.SQLType) which is the right operand's resolved type.
//
// Returns leftInput (sqlmodel.SQLType) which is the left operand's type after the dialect
// assigns a domain to an open marker.
// Returns rightInput (sqlmodel.SQLType) which is the right operand's type after the
// dialect assigns a domain to an open marker.
func (r *TypeResolver) preparedBinaryOperands(expression *ast.BinaryOpExpression, left, right sqlmodel.SQLType) (leftInput, rightInput sqlmodel.SQLType) {
	typer := r.capabilities.PreparedOperands
	if typer == nil {
		return left, right
	}
	leftPeer, rightPeer := r.preparedPeer(expression.Left), r.preparedPeer(expression.Right)
	newLeft, newRight := left, right
	var leftOpen, rightOpen bool
	if leftPeer == dialect.PreparedMarker {
		if input, ok := typer.BinaryOperand(expression.Operator, 0, right, rightPeer); ok {
			r.expectPrepared(expression.Left, input.Type)
			newLeft, leftOpen = input.Type, input.Open
		}
	}
	if rightPeer == dialect.PreparedMarker {
		if input, ok := typer.BinaryOperand(expression.Operator, 1, left, leftPeer); ok {
			r.expectPrepared(expression.Right, input.Type)
			newRight, rightOpen = input.Type, input.Open
		}
	}
	if leftOpen && rightOpen {
		r.offerPrepared(expression, expression.Left, expression.Right)
	}
	return newLeft, newRight
}

// preparedPeer distinguishes an open marker and literal NULL from an unresolved value.
//
// Takes expression (ast.Expression) which is the operand, and nil counts as literal NULL.
//
// Returns dialect.PreparedPeer which is PreparedNull, PreparedMarker or PreparedValue.
func (r *TypeResolver) preparedPeer(expression ast.Expression) dialect.PreparedPeer {
	if expression == nil {
		return dialect.PreparedNull
	}
	if r.hasPreparedMarkers(expression) {
		return dialect.PreparedMarker
	}
	return dialect.PreparedValue
}

// openBinaryResult lets the dialect handle a literal NULL or a result whose type depends
// on binding. A surrounding operation can see when that result is still open.
//
// Takes expression (*ast.BinaryOpExpression) which is the binary operation.
// Takes left (sqlmodel.SQLType) which is the left operand's type.
// Takes right (sqlmodel.SQLType) which is the right operand's type.
//
// Returns sqlmodel.SQLType which is the result type the dialect assigns.
// Returns bool which is true when the dialect handled the operation.
func (r *TypeResolver) openBinaryResult(expression *ast.BinaryOpExpression, left, right sqlmodel.SQLType) (sqlmodel.SQLType, bool) {
	typer := r.capabilities.OpenBinaryResults
	if typer == nil {
		return sqlmodel.SQLType{}, false
	}
	first, second := r.boundPeer(expression.Left), r.boundPeer(expression.Right)
	if first == dialect.PreparedValue && second == dialect.PreparedValue {
		return sqlmodel.SQLType{}, false
	}
	typ, found := typer.OpenBinaryResult(expression.Operator, left, right, first, second)
	if found && typ.Category == sqlmodel.TypeCategoryUnknown && (first == dialect.PreparedMarker || second == dialect.PreparedMarker) {
		r.markBoundResult(expression)
	}
	return typ, found
}

// boundPeer includes an operation whose output type depends on a binding. Its own
// parameters can already have their prepared input domains.
//
// Takes expression (ast.Expression) which is the operand.
//
// Returns dialect.PreparedPeer which is PreparedMarker for a binding-dependent operation,
// and otherwise what preparedPeer reports.
func (r *TypeResolver) boundPeer(expression ast.Expression) dialect.PreparedPeer {
	if r.query.boundResults != nil && r.query.boundResults[r.use(expression)] {
		return dialect.PreparedMarker
	}
	return r.preparedPeer(expression)
}

// markBoundResult records that an expression's result type depends on a binding, so
// boundPeer treats it as an open marker.
//
// Takes expression (ast.Expression) which is the operation to record.
func (r *TypeResolver) markBoundResult(expression ast.Expression) {
	if r.query.boundResults == nil {
		r.query.boundResults = make(map[ExpressionUse]bool)
	}
	r.query.boundResults[r.use(expression)] = true
}
