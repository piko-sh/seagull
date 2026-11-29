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

package sqlmodel

import (
	"errors"
	"fmt"
	"strconv"
)

// RowQuantifier is the quantifier a query writes after SELECT.
type RowQuantifier uint8

const (
	// RowQuantifierNone is a SELECT with no quantifier.
	RowQuantifierNone RowQuantifier = iota

	// RowQuantifierAll is SELECT ALL, which keeps duplicate rows as no quantifier does.
	RowQuantifierAll

	// RowQuantifierDistinct is SELECT DISTINCT, which compares every result column.
	RowQuantifierDistinct

	// RowQuantifierDistinctOn is SELECT DISTINCT ON (...), which keeps one row for each
	// value of its keys, picked by the query's order.
	RowQuantifierDistinctOn
)

var (
	// errUnknownRowQuantifier reports a quantifier name or value no RowQuantifier holds.
	errUnknownRowQuantifier = errors.New("unknown row quantifier")

	// rowQuantifierNames names each declared quantifier, in value order.
	rowQuantifierNames = [...]string{
		RowQuantifierNone:       "none",
		RowQuantifierAll:        "all",
		RowQuantifierDistinct:   "distinct",
		RowQuantifierDistinctOn: "distinct_on",
	}
)

// RowShape says how the rows a query returns relate to the rows it reads. Analysis works
// it out once, and the runtime builder's templates are chosen from it.
type RowShape struct {
	// LiteralLimit is the upper bound from an explicit literal LIMIT or FETCH count. A nil
	// value means the statement supplies no known upper bound.
	LiteralLimit *uint64 `json:",omitempty"`

	// LimitParameter is one plus the index in Parameters of the sole LIMIT or FETCH count
	// placeholder. Zero means the count does not bind a single parameter.
	LimitParameter int `json:",omitempty"`

	// Quantifier is the quantifier the query writes after SELECT.
	Quantifier RowQuantifier

	// Compound reports a UNION, INTERSECT or EXCEPT.
	Compound bool

	// Grouped reports a GROUP BY or a HAVING.
	Grouped bool

	// ItemsShapeRows reports a select-list item that aggregates, holds a window function or
	// returns a set, outside any subquery, so the query returns rows other than those it
	// reads.
	ItemsShapeRows bool

	// OrderAddsRows reports an ORDER BY that calls a set-returning function outside any
	// subquery, which adds a row for each element of the set.
	OrderAddsRows bool

	// PicksRows reports whether pagination, DISTINCT ON, QUALIFY or LIMIT n BY selects a
	// subset of the query's rows.
	PicksRows bool
}

// ShapesRows reports whether a non-compound query groups rows, applies a quantifier, or
// folds or adds rows in the select list or ORDER BY.
//
// Returns bool which is true when the rows differ.
func (s RowShape) ShapesRows() bool {
	return s.Grouped || s.Quantifier != RowQuantifierNone || s.ItemsShapeRows || s.OrderAddsRows
}

// CountsResultRows reports whether counting the query's rows must count the rows it
// returns rather than the rows it reads, by wrapping it.
//
// Returns bool which is true when its count wraps it.
func (s RowShape) CountsResultRows() bool {
	return s.Compound || s.PicksRows || s.ShapesRows()
}

// IsZero reports whether the query writes no quantifier.
//
// Returns bool which is true for RowQuantifierNone.
func (q RowQuantifier) IsZero() bool {
	return q == RowQuantifierNone
}

// String returns the quantifier's name, such as distinct.
//
// Returns string which is the name, or RowQuantifier(n) for an undeclared value.
func (q RowQuantifier) String() string {
	if int(q) < len(rowQuantifierNames) {
		return rowQuantifierNames[q]
	}
	return "RowQuantifier(" + strconv.Itoa(int(q)) + ")"
}

// MarshalText encodes the quantifier as its name.
//
// Returns []byte which is the name.
// Returns error when the value is not a declared quantifier.
func (q RowQuantifier) MarshalText() ([]byte, error) {
	if int(q) < len(rowQuantifierNames) {
		return []byte(rowQuantifierNames[q]), nil
	}
	return nil, fmt.Errorf("%w: %d", errUnknownRowQuantifier, uint8(q))
}

// UnmarshalText decodes a quantifier from its name, exactly as MarshalText writes it.
//
// Takes text ([]byte) which is the name.
//
// Returns error when the name is not a declared quantifier's.
func (q *RowQuantifier) UnmarshalText(text []byte) error {
	for value, name := range rowQuantifierNames {
		if name == string(text) {
			*q = RowQuantifier(value)
			return nil
		}
	}
	return fmt.Errorf("%w: %q", errUnknownRowQuantifier, text)
}
