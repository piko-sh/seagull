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

import (
	"slices"

	"seagull.sh/seagull/internal/dialect/ast"
)

// ClauseExpressions holds clause expressions while nested queries share a parser. Each
// query marks the current length and takes the expressions following that mark.
type ClauseExpressions []ast.ClauseExpression

// Record appends each non-nil expression in source order when the clause is analysed.
//
// Takes clause (ast.Clause) which owns the expressions.
// Takes expressions ([]ast.Expression) which holds the expressions parsed in the clause.
// Takes suppressed (bool) which reports whether the parser skips names in this clause.
func (recorded *ClauseExpressions) Record(clause ast.Clause, expressions []ast.Expression, suppressed bool) {
	if suppressed {
		return
	}
	for _, expression := range expressions {
		if expression != nil {
			*recorded = append(*recorded, ast.ClauseExpression{Expression: expression, Clause: clause})
		}
	}
}

// Take removes and returns the expressions a query recorded since its mark.
//
// Takes mark (int) which is the number of expressions preceding the query.
//
// Returns []ast.ClauseExpression which stays independent of subsequent parser writes.
func (recorded *ClauseExpressions) Take(mark int) []ast.ClauseExpression {
	if mark >= len(*recorded) {
		return nil
	}
	taken := slices.Clone((*recorded)[mark:])
	*recorded = (*recorded)[:mark]
	return taken
}

// Discard removes the expressions of a clause whose names the analyser skips.
//
// Takes mark (int) which is the number of expressions to keep.
func (recorded *ClauseExpressions) Discard(mark int) {
	if mark < len(*recorded) {
		*recorded = (*recorded)[:mark]
	}
}
