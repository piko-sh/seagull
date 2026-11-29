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

package ast

import "iter"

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
	return func(yield func(*RawQueryAnalysis) bool) {
		if raw == nil {
			return
		}
		if !yieldQuery(yield, raw.InsertSelect) {
			return
		}
		if !yieldFromClauseQueries(yield, raw) {
			return
		}
		yieldWithAndPredicateQueries(yield, raw)
	}
}

// yieldFromClauseQueries yields a query's compound branches and derived tables.
//
// Takes yield (func(*RawQueryAnalysis) bool) which receives each query.
// Takes raw (*RawQueryAnalysis) which is the query holding them.
//
// Returns bool which is false when the caller stopped the walk.
func yieldFromClauseQueries(yield func(*RawQueryAnalysis) bool, raw *RawQueryAnalysis) bool {
	for index := range raw.CompoundBranches {
		if !yieldQuery(yield, raw.CompoundBranches[index].Query) {
			return false
		}
	}
	for index := range raw.RawDerivedTables {
		if !yieldQuery(yield, raw.RawDerivedTables[index].InnerQuery) {
			return false
		}
	}
	return true
}

// yieldWithAndPredicateQueries yields a query's CTEs and its predicate subqueries.
//
// Takes yield (func(*RawQueryAnalysis) bool) which receives each query.
// Takes raw (*RawQueryAnalysis) which is the query holding them.
//
// Returns bool which is false when the caller stopped the walk.
func yieldWithAndPredicateQueries(yield func(*RawQueryAnalysis) bool, raw *RawQueryAnalysis) bool {
	for index := range raw.CTEDefinitions {
		if !yieldCTE(yield, &raw.CTEDefinitions[index]) {
			return false
		}
	}
	for _, subquery := range raw.PredicateSubqueries {
		if !yieldQuery(yield, subquery) {
			return false
		}
	}
	return true
}

// yieldCTE yields a CTE's query and the queries of its compound branches.
//
// Takes yield (func(*RawQueryAnalysis) bool) which receives each query.
// Takes definition (*RawCTEDefinition) which is the CTE.
//
// Returns bool which is false when the caller stopped the walk.
func yieldCTE(yield func(*RawQueryAnalysis) bool, definition *RawCTEDefinition) bool {
	if !yieldQuery(yield, definition.Query) {
		return false
	}
	for index := range definition.CompoundBranches {
		if !yieldQuery(yield, definition.CompoundBranches[index].Query) {
			return false
		}
	}
	return true
}

// yieldQuery yields a query unless it is nil.
//
// Takes yield (func(*RawQueryAnalysis) bool) which receives the query.
// Takes query (*RawQueryAnalysis) which is the query, or nil.
//
// Returns bool which is false when the caller stopped the walk.
func yieldQuery(yield func(*RawQueryAnalysis) bool, query *RawQueryAnalysis) bool {
	if query == nil {
		return true
	}
	return yield(query)
}
