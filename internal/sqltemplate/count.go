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

package sqltemplate

import (
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/sqlmodel"
)

const (
	// countProjection replaces the select list of a query whose rows are the rows it reads.
	countProjection = " COUNT(*) "

	// countFrom introduces the derived table whose rows are counted.
	countFrom = "SELECT COUNT(*) FROM "

	// countAlias names the counted derived table.
	countAlias = " sub"

	// countTrailingSeparator separates the clauses that stay last from what precedes them.
	countTrailingSeparator = " "
)

// countTemplate makes the template that counts the rows a runtime builder query returns,
// from the query's own segments, so the filter a caller adds lands in it too.
//
// When the query's rows are the rows it reads, its select list becomes COUNT(*) and
// everything from its ORDER BY, locking or terminator on is left out. Otherwise it is
// wrapped in SELECT COUNT(*) FROM (...) sub, with the same clauses removed. Wrapping
// applies to compound queries, GROUP BY, HAVING, quantifiers such as DISTINCT,
// select-list aggregates or window functions, and set-returning calls in the select list
// or ORDER BY. A statement that picks its own rows is counted by pickedRows instead.
//
// A compound statement keeps its ORDER BY and pagination, which belong to its branches on
// some engines. Any statement keeps an ORDER BY that returns a set. Clauses that must
// stay last, such as SETTINGS, follow the count in both forms.
//
// Takes root (*node) which is the query's tree.
//
// Returns count (sqlmodel.SQLTemplate) which is the count template.
// Returns applies (bool) which is false when the query is not a runtime builder query,
// does not read rows, or has no FROM to count from.
func (b *builder) countTemplate(root *node) (count sqlmodel.SQLTemplate, applies bool) {
	if b.plan.count == countNone {
		return sqlmodel.SQLTemplate{}, false
	}
	cut := b.countCut(b.input.Query.RowShape.Compound)
	var segments []sqlmodel.SQLSegment
	var ok bool
	if b.plan.count == countWrapped {
		segments, ok = b.wrappedCount(root, cut)
	} else {
		segments, ok = b.plainCount(root, cut)
	}
	if !ok {
		return sqlmodel.SQLTemplate{}, false
	}
	if trailing := b.absolute(b.spans.Trailing); trailing.Known() {
		written, trailingOK := b.segmentsWithin(root, trailing, countTreatment)
		if !trailingOK {
			return sqlmodel.SQLTemplate{}, false
		}
		segments = append(appendText(segments, countTrailingSeparator), written...)
	}
	return b.withArguments(segments), true
}

// countCut returns the end offset of the query text retained by its count.
//
// It stops at the first ORDER BY, locking clause, clause that must stay last, or
// statement terminator. A compound statement keeps its ORDER BY and pagination, and any
// statement keeps an ORDER BY that returns a set.
//
// Takes compound (bool) which is true for a compound statement.
//
// Returns int which is the offset into Input.SQL.
func (b *builder) countCut(compound bool) int {
	clauses := []ast.Span{b.spans.Locking, b.spans.Trailing, b.spans.Terminator}
	if !compound && !b.input.Query.RowShape.OrderAddsRows {
		clauses = append(clauses, b.spans.OrderBy)
	}
	return b.firstStart(b.statementEnd(), clauses...)
}

// wrappedCount writes the count that wraps the query. It writes what precedes the
// statement, then SELECT COUNT(*) FROM ( the statement up to the cut ) sub.
//
// Takes root (*node) which is the query's tree.
// Takes cut (int) which is where the part the count keeps ends.
//
// Returns []sqlmodel.SQLSegment which holds the segments.
// Returns bool which is false when the segments cannot be written.
func (b *builder) wrappedCount(root *node, cut int) ([]sqlmodel.SQLSegment, bool) {
	start := b.statement.Location
	leading, leadingOK := b.segmentsWithin(root, ast.Span{Start: 0, End: start}, nil)
	inner, innerOK := b.segmentsWithin(root, ast.Span{Start: start, End: cut}, countTreatment)
	if !leadingOK || !innerOK {
		return nil, false
	}
	return append(appendText(leading, countFrom), derivedTable(trimTrailingSpace(inner), countAlias)), true
}

// plainCount writes the count that replaces the query's select list with COUNT(*). It
// writes what precedes the select list, COUNT(*), and the query from its FROM up to the
// cut.
//
// Takes root (*node) which is the query's tree.
// Takes cut (int) which is where the part the count keeps ends.
//
// Returns []sqlmodel.SQLSegment which holds the segments.
// Returns bool which is false when the query has no FROM or the segments cannot be
// written.
func (b *builder) plainCount(root *node, cut int) ([]sqlmodel.SQLSegment, bool) {
	projection, from := b.absolute(b.spans.Projection), b.absolute(b.spans.From)
	if !projection.Known() || !from.Known() || from.Start > cut {
		return nil, false
	}
	head, headOK := b.segmentsWithin(root, ast.Span{Start: 0, End: projection.Start}, nil)
	body, bodyOK := b.segmentsWithin(root, ast.Span{Start: from.Start, End: cut}, countTreatment)
	if !headOK || !bodyOK {
		return nil, false
	}
	segments := appendText(trimTrailingSpace(head), countProjection)
	return append(segments, trimTrailingSpace(body)...), true
}

// countTreatment says how a count writes a node.
//
// The place of an ORDER BY or pagination a runtime builder edits is left out, and such a
// clause the count keeps, as a compound statement's, becomes plain text, so the count
// holds no place for them, while every other node is kept.
//
// Takes current (*node) which is the node.
//
// Returns treatment which says how to write it.
func countTreatment(current *node) treatment {
	if current.segment.Kind == sqlmodel.SegmentNativeJSON {
		return leaveOut
	}
	if current.segment.Kind != sqlmodel.SegmentOrderBy && current.segment.Kind != sqlmodel.SegmentPagination {
		return keep
	}
	if !current.span.Known() {
		return leaveOut
	}
	return unwrap
}
