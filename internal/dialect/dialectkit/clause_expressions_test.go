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

package dialectkit_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/dialect/dialectkit"
)

func TestClauseExpressionsKeepNestedQueriesIndependent(t *testing.T) {
	t.Parallel()
	outer := &ast.ColumnRefExpression{ColumnName: "outer_id"}
	inner := &ast.ColumnRefExpression{ColumnName: "inner_id"}
	var recorded dialectkit.ClauseExpressions
	recorded.Record(ast.ClauseGroupBy, []ast.Expression{nil, outer}, false)
	mark := len(recorded)
	recorded.Record(ast.ClauseWhere, []ast.Expression{outer}, true)
	require.Nil(t, recorded.Take(mark))
	recorded.Record(ast.ClauseOrderBy, []ast.Expression{inner}, false)
	taken := recorded.Take(mark)
	recorded.Record(ast.ClauseWhere, []ast.Expression{outer}, false)
	recorded.Discard(mark)
	recorded.Discard(mark + 1)
	require.Equal(t, []ast.ClauseExpression{{Expression: inner, Clause: ast.ClauseOrderBy}}, taken)
	require.Equal(t, []ast.ClauseExpression{{Expression: outer, Clause: ast.ClauseGroupBy}}, recorded.Take(0))
}
