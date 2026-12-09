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
	"seagull.sh/seagull/internal/dialect/ast"
)

const (
	// QuantifierNone is a SELECT with no quantifier.
	QuantifierNone = ast.QuantifierNone

	// QuantifierAll is SELECT ALL, which keeps duplicate rows as no quantifier does.
	QuantifierAll = ast.QuantifierAll

	// QuantifierDistinct is SELECT DISTINCT, or MySQL's DISTINCTROW, which compares every
	// output column.
	QuantifierDistinct = ast.QuantifierDistinct

	// QuantifierDistinctOn is SELECT DISTINCT ON (...), which keeps one row for each value
	// of its keys, picked by the statement's order.
	QuantifierDistinctOn = ast.QuantifierDistinctOn
)

type (
	// Span is a half-open range of byte offsets, from the first byte it covers to one past
	// the last.
	//
	// The field holding a span says what its offsets count from. The zero span means the
	// dialect recorded nothing there.
	Span = ast.Span

	// SelectQuantifier is the quantifier written after SELECT.
	SelectQuantifier = ast.SelectQuantifier

	// StatementSpans locates the parts of a statement a code generator cuts or rewrites, as
	// byte offsets from the statement's first byte (ParsedStatement.Location), so that
	// ParsedStatement.Location plus an offset indexes the SQL the dialect parsed.
	//
	// A dialect records them on the top-level analysis only. The analyses nested in it, of
	// CTE bodies, derived tables, subqueries, an INSERT's SELECT and compound branches,
	// carry none, but Placeholders covers the placeholders inside them too. For a compound
	// statement only Placeholders, OrderBy, OrderByPlace, Pagination, Locking, Trailing and
	// Terminator are recorded, since the other clauses belong to its branches.
	StatementSpans = ast.StatementSpans

	// PlaceholderSpan locates one placeholder occurrence, such as "$1", "?", "?3", ":name",
	// "@p2" or "{id:UInt64}".
	PlaceholderSpan = ast.PlaceholderSpan

	// ListSpan locates an IN list whose sole element is a placeholder, so a code generator
	// can expand the placeholder into one per element of a slice.
	ListSpan = ast.ListSpan

	// SortKeySpan locates an ORDER BY operand and any direction, operator or NULL placement.
	SortKeySpan = ast.SortKeySpan

	// ItemSpan locates one item of a select list or a RETURNING clause.
	ItemSpan = ast.ItemSpan

	// TupleSpan locates one parenthesised row of an INSERT ... VALUES.
	TupleSpan = ast.TupleSpan
)
