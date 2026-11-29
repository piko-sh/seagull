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
	"testing"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/sqlmodel"
)

func TestPreparedChainKeepsOneLinkPerOperand(t *testing.T) {
	t.Parallel()

	const count = 256
	r := &TypeResolver{query: &Resolution{}, compared: &comparisons{}}
	fallback := sqlmodel.NewFloatType("double", 64)
	final := sqlmodel.NewSQLType(sqlmodel.TypeCategoryDecimal, "decimal")
	var expression ast.Expression = &ast.ParameterExpression{Number: 1}
	for number := 2; number <= count; number++ {
		right := &ast.ParameterExpression{Number: number}
		operation := &ast.BinaryOpExpression{Operator: "+", Left: expression, Right: right}
		r.expectPrepared(expression, fallback)
		r.expectPrepared(right, fallback)
		r.offerPrepared(operation, expression, right)
		expression = operation
	}
	r.expectPrepared(expression, final)

	links := 0
	for _, node := range r.query.openMarkers {
		links += len(node.children)
	}
	require.Len(t, r.query.openMarkers, 2*count-1)
	require.Equal(t, 2*(count-1), links)
	require.Len(t, r.compared.expectations, 2*(count-1)+1)
	walk := preparedWalk{seen: make(map[*preparedOperand]bool)}
	leaves := 0
	for _, event := range r.compared.expectations {
		walk.visit(event.operand, func(*preparedOperand) { leaves++ })
	}
	require.Len(t, walk.seen, 2*count-1)
	require.Equal(t, count, leaves)
	r.compared.resolvePrepared()
	require.Empty(t, r.compared.expectations)
	require.Len(t, r.compared.prepared, count)
	for id := 1; id <= count; id++ {
		require.Equal(t, final, r.compared.prepared[id])
	}
}

func TestOpenPreparedCallsBelongToTheirWrittenUse(t *testing.T) {
	t.Parallel()
	r := &TypeResolver{query: &Resolution{Expressions: make(map[ExpressionUse]ResolvedExpression)}, compared: &comparisons{}}
	call := &ast.FunctionCallExpression{FunctionName: "abs"}
	marker := &ast.ParameterExpression{Number: 1}
	var first, second ast.Expression = call, call
	r.atItem(&first).offerPrepared(call, marker)
	require.True(t, r.atItem(&first).hasPreparedMarkers(call))
	require.False(t, r.atItem(&second).hasPreparedMarkers(call))
	require.False(t, r.atItem(&first).hasPreparedMarkers(nil))
	require.True(t, r.atItem(&second).hasPreparedMarkers(marker))
	r.atItem(&second).offerPrepared(call, marker)
	integer := sqlmodel.NewSQLType(sqlmodel.TypeCategoryInteger, "bigint")
	decimal := sqlmodel.NewSQLType(sqlmodel.TypeCategoryDecimal, "decimal")
	r.atItem(&first).expectPrepared(call, integer)
	r.atItem(&second).expectPrepared(call, decimal)
	r.compared.resolvePrepared()
	require.Equal(t, integer, r.compared.prepared[marker.Number])
}
