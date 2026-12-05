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

package dialectkit

import "seagull.sh/seagull/internal/dialect/ast"

// ParseLogicalChain reads consecutive AND or OR operands at one precedence level. The
// single node preserves source order without growing the tree for every operand.
//
// Takes cursor (*Cursor[K]) which consumes the joining keywords.
// Takes keyword (string) which joins the operands.
// Takes operand (func() ast.Expression) which parses the next tighter precedence level.
//
// Returns ast.Expression which is the logical operation or its sole operand.
func ParseLogicalChain[K comparable](cursor *Cursor[K], keyword string, operand func() ast.Expression) ast.Expression {
	first := operand()
	if !cursor.MatchKeyword(keyword) {
		return first
	}
	operands := []ast.Expression{first, operand()}
	for cursor.MatchKeyword(keyword) {
		operands = append(operands, operand())
	}
	return &ast.LogicalOpExpression{Operator: keyword, Operands: operands}
}
