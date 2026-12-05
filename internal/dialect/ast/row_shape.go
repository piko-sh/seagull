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

package ast

import "seagull.sh/seagull/internal/sqlmodel"

// RowShapeOf describes how the statement clauses affect the rows returned.
//
// The caller supplies any effects of the typed select list and ORDER BY clause.
//
// Takes raw (*RawQueryAnalysis) which is the statement's analysis.
//
// Returns sqlmodel.RowShape which holds what the clauses say.
func RowShapeOf(raw *RawQueryAnalysis) sqlmodel.RowShape {
	spans := &raw.Spans
	quantifier := rowQuantifier(spans.QuantifierKind)
	return sqlmodel.RowShape{
		LiteralLimit:   raw.LiteralLimit,
		LimitParameter: 0,
		Quantifier:     quantifier,
		Compound:       len(raw.CompoundBranches) > 0,
		Grouped:        spans.GroupBy.Known() || spans.Having.Known(),
		ItemsShapeRows: false,
		OrderAddsRows:  false,
		PicksRows:      spans.Pagination.Known() || len(spans.RowShaping) > 0 || quantifier == sqlmodel.RowQuantifierDistinctOn,
	}
}

// rowQuantifier returns the quantifier a row shape holds for the one a parser read.
//
// Takes kind (SelectQuantifier) which is the quantifier the parser read.
//
// Returns sqlmodel.RowQuantifier which is the same quantifier.
func rowQuantifier(kind SelectQuantifier) sqlmodel.RowQuantifier {
	switch kind {
	case QuantifierAll:
		return sqlmodel.RowQuantifierAll
	case QuantifierDistinct:
		return sqlmodel.RowQuantifierDistinct
	case QuantifierDistinctOn:
		return sqlmodel.RowQuantifierDistinctOn
	default:
		return sqlmodel.RowQuantifierNone
	}
}
