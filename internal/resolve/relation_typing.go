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

package resolve

import (
	"context"

	"seagull.sh/seagull/internal/diag"
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/sqlmodel"
)

// RelationTyping holds the resolved columns of a query, including compound promotions,
// and the problems encountered.
type RelationTyping struct {
	// ColumnsReason explains why a star may include further columns.
	ColumnsReason diag.ResolutionReason

	// Problems lists problems in resolution order, from relation registration and ARRAY JOIN
	// through projection, compound branches and unreadable promoted columns.
	Problems []*Error

	// Projection holds the select list's columns, their origins and the select list's own
	// problems.
	Projection Projection
}

// TypeRelation resolves the output columns of a query, including ARRAY JOIN aliases and
// type promotion across compound branches.
//
// Takes raw (*ast.RawQueryAnalysis) which is the query.
// Takes scope (*ScopeChain) which receives the query's relations.
// Takes itemSpans ([]Span) which holds where each select-list item is written, or nil.
//
// Returns RelationTyping which holds the columns and the problems found.
func (r *TypeResolver) TypeRelation(ctx context.Context, raw *ast.RawQueryAnalysis, scope *ScopeChain, itemSpans []Span) RelationTyping {
	builder := r.ScopeBuilder()
	problems := builder.BuildQueryScope(ctx, raw, scope)
	problems = append(problems, builder.ResolveArrayJoinClauses(ctx, raw.ArrayJoinClauses, scope)...)
	projection := r.ResolveProjection(ctx, raw.OutputColumns, itemSpans, scope)
	problems = append(problems, projection.Problems...)
	selectTypes := make([]sqlmodel.SQLType, len(projection.Columns))
	for index := range projection.Columns {
		selectTypes[index] = projection.Columns[index].SQLType
	}
	problems = append(problems, builder.ResolveCompoundBranches(ctx, raw.CompoundBranches, projection.Columns, scope)...)
	problems = append(problems, r.UnreadablePromotedColumns(projection.Columns, selectTypes)...)
	return RelationTyping{Projection: projection, Problems: problems, ColumnsReason: scope.projectedColumnReason(raw.OutputColumns)}
}
