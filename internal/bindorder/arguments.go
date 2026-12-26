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

// Package bindorder numbers SQL placeholders and determines argument order.
package bindorder

import (
	"maps"
	"slices"

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/sqlmodel"
)

// Bindings holds the placeholder numbers, lists and driver argument order of a query.
type Bindings struct {
	// Numbers maps each parameter's index to its number, counting from one.
	Numbers map[int]int

	// Listed holds the parameters written as a slice list.
	Listed map[int]bool

	// Order lists the parameter indexes in driver binding order.
	Order []int
}

// ArgumentOrder lists parameter indexes in the order a driver binds them.
//
// Named and numbered placeholders bind each parameter once. Anonymous placeholders bind
// each occurrence in SQL order. A slice entry represents all of its elements.
//
// Takes segments ([]sqlmodel.SQLSegment) which are the template's segments.
// Takes form (dialect.PlaceholderSigil) which is the form it renders in.
//
// Returns []int which holds the parameter index of each argument, or nil when the
// template binds none.
func ArgumentOrder(segments []sqlmodel.SQLSegment, form dialect.PlaceholderSigil) []int {
	if form.Kind == dialect.PlaceholderAnonymous {
		var order []int
		visitParameters(segments, nil, func(segment *sqlmodel.SQLSegment) {
			order = append(order, segment.Parameter)
		})
		return order
	}
	return ForSegments(segments, form, nil, nil).Order
}

// ExecutionForm selects the placeholder form used to execute a query.
//
// Runtime builders use positional placeholders for added predicates even on dialects that
// support named binding.
//
// Takes info (*dialect.Facts) which describes the dialect. ExecutionForm does not change
// it.
// Takes query (*sqlmodel.AnalysedQuery) which is the query.
//
// Returns dialect.PlaceholderSigil which is the form.
func ExecutionForm(info *dialect.Facts, query *sqlmodel.AnalysedQuery) dialect.PlaceholderSigil {
	if query.DynamicRuntime && info.Placeholders.BindsByName() {
		return info.Placeholders.PositionalForm()
	}
	return info.Placeholders.Execution
}

// CountsPlaceholders reports whether the dialect gives a placeholder without a number the
// number after the largest one written so far, as Placeholders.CountsBare declares.
//
// Takes info (*dialect.Facts) which describes the dialect. CountsPlaceholders does not
// change it.
// Takes form (dialect.PlaceholderSigil) which is the form the SQL is written in.
//
// Returns bool which is true for the numbered form of such a dialect.
func CountsPlaceholders(info *dialect.Facts, form dialect.PlaceholderSigil) bool {
	return info.Placeholders.CountsBare && form.Kind == dialect.PlaceholderNumbered
}

// ForSegments numbers parameters that remain after omitting clauses.
//
// Single values precede expanded lists. With anonymous placeholders the driver binds each
// occurrence in SQL order.
//
// Takes segments ([]sqlmodel.SQLSegment) which are the template's segments.
// Takes form (dialect.PlaceholderSigil) which is the placeholder form for execution.
// Takes omit (func(sqlmodel.SQLSegmentKind) bool) which reports an omitted clause, or
// nil.
// Takes whole (func(int) bool) which reports a slice parameter bound whole, or is nil.
//
// Returns Bindings which holds the numbering and the order used for execution.
func ForSegments(segments []sqlmodel.SQLSegment, form dialect.PlaceholderSigil, omit func(sqlmodel.SQLSegmentKind) bool, whole func(int) bool) Bindings {
	var occurrences []int
	single := make(map[int]bool)
	listed := make(map[int]bool)
	visitParameters(segments, omit, func(segment *sqlmodel.SQLSegment) {
		if form.Kind == dialect.PlaceholderAnonymous {
			occurrences = append(occurrences, segment.Parameter)
		}
		if segment.Kind == sqlmodel.SegmentList && (whole == nil || !whole(segment.Parameter)) {
			listed[segment.Parameter] = true
			return
		}
		single[segment.Parameter] = true
	})
	maps.DeleteFunc(single, func(parameter int, _ bool) bool { return listed[parameter] })
	order := slices.Sorted(maps.Keys(single))
	order = append(order, slices.Sorted(maps.Keys(listed))...)
	numbers := make(map[int]int, len(order))
	for index, parameter := range order {
		numbers[parameter] = index + 1
	}
	if form.Kind == dialect.PlaceholderAnonymous {
		order = occurrences
	}
	return Bindings{Numbers: numbers, Listed: listed, Order: order}
}

// visitParameters calls visit for every parameter and list segment, in the order they are
// written, leaving out the children of omitted segments.
//
// Takes segments ([]sqlmodel.SQLSegment) which are the segments to walk.
// Takes omit (func(sqlmodel.SQLSegmentKind) bool) which reports an omitted clause, or
// nil.
// Takes visit (func(segment *sqlmodel.SQLSegment)) which is called for each one.
func visitParameters(segments []sqlmodel.SQLSegment, omit func(sqlmodel.SQLSegmentKind) bool, visit func(segment *sqlmodel.SQLSegment)) {
	for index := range segments {
		segment := &segments[index]
		switch {
		case segment.Kind == sqlmodel.SegmentParameter || segment.Kind == sqlmodel.SegmentList:
			visit(segment)
		case omit == nil || !omit(segment.Kind):
			visitParameters(segment.Children, omit, visit)
		}
	}
}
