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

// NestedQueries yields immediate query children in field order, skipping nil entries.
//
// The children include INSERT sources, compound branches, derived tables, CTEs and their
// branches, and predicate subqueries. Use InnerQuery for subqueries inside expressions.
//
// Takes raw (*RawQueryAnalysis) which supplies the parent query, or nil for an empty
// sequence.
//
// Returns iter.Seq[*RawQueryAnalysis] which yields the nested queries in field order.
func NestedQueries(raw *RawQueryAnalysis) iter.Seq[*RawQueryAnalysis] {
	return ast.NestedQueries(raw)
}
