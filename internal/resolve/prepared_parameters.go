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
	"slices"

	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/sqlmodel"
)

// preparedOperand is an open expression.
//
// A leaf identifies a written marker. An enclosing expression retains one link per open
// child.
type preparedOperand struct {
	// marker is the leaf's occurrence, or nil for an expression.
	marker *ast.ParameterExpression

	// children are the open inputs in SQL order.
	children []*preparedOperand
}

// preparedExpectation binds an operand to the domain supplied by an enclosing use.
type preparedExpectation struct {
	// operand receives the input type.
	operand *preparedOperand

	// typ is the domain of the marker inputs.
	typ sqlmodel.SQLType
}

// hasPreparedMarkers reports whether an enclosing use can type any inputs here.
//
// Takes expression (ast.Expression) which supplies an operand.
//
// Returns bool which is true for a marker or an expression with open inputs.
func (r *TypeResolver) hasPreparedMarkers(expression ast.Expression) bool {
	if marker, direct := expression.(*ast.ParameterExpression); direct {
		return marker != nil
	}
	return r.query.openMarkers[r.use(expression)] != nil
}

// preparedNode returns a marker or its enclosing open expression. Shared nodes are
// distinguished by the select item and lambda scope that contains each use.
//
// Takes expression (ast.Expression) which supplies the operand.
//
// Returns *preparedOperand which is nil for a closed operand.
func (r *TypeResolver) preparedNode(expression ast.Expression) *preparedOperand {
	use := r.use(expression)
	if node := r.query.openMarkers[use]; node != nil {
		return node
	}
	marker, direct := expression.(*ast.ParameterExpression)
	if !direct || marker == nil {
		return nil
	}
	if r.query.openMarkers == nil {
		r.query.openMarkers = make(map[ExpressionUse]*preparedOperand)
	}
	node := &preparedOperand{marker: marker, children: nil}
	r.query.openMarkers[use] = node
	return node
}

// expectPrepared records the domain supplied by the enclosing use. The collector resolves
// nested expectations after the outermost operation supplies its context.
//
// Takes expression (ast.Expression) which owns the inputs.
// Takes typ (sqlmodel.SQLType) which is their prepared domain.
func (r *TypeResolver) expectPrepared(expression ast.Expression, typ sqlmodel.SQLType) {
	if r.compared == nil || typ.Category == sqlmodel.TypeCategoryUnknown {
		return
	}
	if operand := r.preparedNode(expression); operand != nil {
		r.compared.expectations = append(r.compared.expectations, preparedExpectation{operand: operand, typ: typ})
	}
}

// offerPrepared links an expression to its open inputs. A chain retains each child link
// once, including when every operator leaves all descendants open.
//
// Takes expression (ast.Expression) which offers its inputs.
// Takes children (...ast.Expression) which are the operand expressions.
func (r *TypeResolver) offerPrepared(expression ast.Expression, children ...ast.Expression) {
	use := r.use(expression)
	if r.query.openMarkers[use] != nil {
		return
	}
	var open []*preparedOperand
	for _, child := range children {
		if node := r.preparedNode(child); node != nil {
			open = append(open, node)
		}
	}
	if len(open) > 0 {
		r.query.openMarkers[use] = &preparedOperand{marker: nil, children: open}
	}
}

// resolvePrepared keeps the earliest occurrence of each named input and gives that
// occurrence its outermost expectation. Each walk visits each operand and link once.
func (collected *comparisons) resolvePrepared() {
	if len(collected.expectations) == 0 {
		return
	}
	first := make(map[int]*preparedOperand)
	walk := preparedWalk{seen: make(map[*preparedOperand]bool), stack: nil}
	recordFirst := func(leaf *preparedOperand) {
		if first[leaf.marker.Number] == nil {
			first[leaf.marker.Number] = leaf
		}
	}
	for i := range collected.expectations {
		walk.visit(collected.expectations[i].operand, recordFirst)
	}
	clear(walk.seen)
	if collected.prepared == nil {
		collected.prepared = make(map[int]sqlmodel.SQLType, len(first))
	}
	for i := len(collected.expectations) - 1; i >= 0; i-- {
		event := &collected.expectations[i]
		walk.visit(event.operand, func(leaf *preparedOperand) {
			if first[leaf.marker.Number] == leaf {
				if _, earlier := collected.prepared[leaf.marker.Number]; !earlier {
					collected.prepared[leaf.marker.Number] = event.typ
				}
			}
		})
	}
	collected.expectations = nil
}

// preparedWalk visits the open operand graph once in each direction of precedence.
type preparedWalk struct {
	// seen prevents repeated work on subexpressions shared by several expectations.
	seen map[*preparedOperand]bool

	// stack holds pending operands and is reused across roots.
	stack []*preparedOperand
}

// visit calls leaf for each unvisited marker below the operand, in SQL order.
//
// Takes operand (*preparedOperand) which supplies the root.
// Takes leaf (func(*preparedOperand)) which reads a marker use.
func (walk *preparedWalk) visit(operand *preparedOperand, leaf func(*preparedOperand)) {
	walk.stack = append(walk.stack, operand)
	for len(walk.stack) > 0 {
		last := len(walk.stack) - 1
		node := walk.stack[last]
		walk.stack = walk.stack[:last]
		if walk.seen[node] {
			continue
		}
		walk.seen[node] = true
		if node.marker != nil {
			leaf(node)
			continue
		}
		for _, child := range slices.Backward(node.children) {
			walk.stack = append(walk.stack, child)
		}
	}
}

// prepareFunction applies the input and result rules of the selected overload.
//
// Takes call (*ast.FunctionCallExpression) which supplies the argument occurrences.
// Takes arguments ([]callArgument) which carries each operand's SQL type.
// Takes match (*FunctionMatch) which receives the result type.
func (r *TypeResolver) prepareFunction(call *ast.FunctionCallExpression, arguments []callArgument, match *FunctionMatch) {
	if match.preparation == nil {
		return
	}
	operands := make([]ast.PreparedArgument, len(arguments))
	for ordinal := range arguments {
		expression := call.Arguments[ordinal]
		operands[ordinal] = ast.PreparedArgument{Type: arguments[ordinal].sqlType, Open: r.hasPreparedMarkers(expression), NullLiteral: expression == nil}
	}
	result := match.preparation(operands, match.returnType)
	match.returnType = result.Result
	for i := range min(len(result.Inputs), len(call.Arguments)) {
		r.expectPrepared(call.Arguments[i], result.Inputs[i])
	}
	if result.Open {
		r.offerPrepared(call, call.Arguments...)
	}
}
