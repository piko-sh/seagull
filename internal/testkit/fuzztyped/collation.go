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

package fuzztyped

import (
	"cmp"
	"slices"
	"strings"

	"seagull.sh/seagull/internal/testkit/engineprofile"
)

const (
	// exprSortAlias reads a bare output alias in the sort list.
	exprSortAlias = "ExprSortAlias"

	// exprSortCollatedAlias reads an output-only alias under a collation.
	exprSortCollatedAlias = "ExprSortCollatedAlias"

	// exprSortCollatedColumn reads the source column under a collation.
	exprSortCollatedColumn = "ExprSortCollatedColumn"

	// exprCollatedColumnLeft compares a collated column with a bound value on its right.
	exprCollatedColumnLeft = "ExprCollatedColumnLeft"

	// exprCollatedColumnRight compares a bound value with a collated column on its right.
	exprCollatedColumnRight = "ExprCollatedColumnRight"

	// sortProjection limits the locale-sensitive order to empty strings and one ASCII word.
	sortProjection = "SELECT id, s AS sort_label FROM typed_expr WHERE s IN ('', 'abc') ORDER BY "

	// inputScope describes where PostgreSQL resolves a name within a sort expression.
	inputScope = "An output-only alias is not visible inside a PostgreSQL-family ORDER BY expression."
)

var (
	// collatedOutputAliasRefusals records the native undefined-column results.
	collatedOutputAliasRefusals = map[string]string{engineprofile.Postgres: inputScope, engineprofile.TimescaleDB: inputScope, engineprofile.CockroachDB: inputScope}

	// collatedPredicateRefusals records the native syntax error in both operand orders.
	collatedPredicateRefusals = map[string]string{engineprofile.ClickHouse: "ClickHouse admits COLLATE on a sort key and rejects it in a comparison predicate."}
)

// collation spells a natively checked collation for the engine.
//
// Takes engine (string) which names the dialect.
//
// Returns string which can be written after COLLATE.
func collation(engine string) string {
	switch engine {
	case engineprofile.MySQL, engineprofile.MariaDB:
		return "utf8mb4_bin"
	case engineprofile.SQLite, engineprofile.DuckDB:
		return "NOCASE"
	case engineprofile.ClickHouse:
		return "'en'"
	default:
		return `"C"`
	}
}

// collatedComparison gives the collation's name to an integer column as well. A binder
// that selects that column instead of s will receive a text argument for an integer.
//
// Takes engine (string) which determines the collation.
// Takes parameter (string) which supplies the placeholder.
// Takes parameterFirst (bool) which puts the placeholder to the left of equals.
//
// Returns string which selects matching row identifiers in order.
func collatedComparison(engine, parameter string, parameterFirst bool) string {
	name := collation(engine)
	shadow := name
	if name == "NOCASE" {
		shadow = `"NOCASE"`
	}
	source := "SELECT id FROM (SELECT id, s, a AS " + shadow + " FROM typed_expr) t WHERE s IN ('abc', 'AbC') AND "
	operand := "t.s COLLATE " + name
	left, right := operand, parameter
	if parameterFirst {
		left, right = right, left
	}
	return source + left + " = " + right + " ORDER BY id"
}

// sortedCollationRows sorts the model's text values and breaks ties on row ID. Every
// chosen collation puts the empty string before abc.
//
// Takes rows ([]exprRow) which holds the model's table.
//
// Returns [][]Value which holds the projected identifier and word.
func sortedCollationRows(rows []exprRow) [][]Value {
	var selected []exprRow
	for _, row := range rows {
		if row.s != nil && (*row.s == "" || *row.s == "abc") {
			selected = append(selected, row)
		}
	}
	slices.SortFunc(selected, func(a, b exprRow) int {
		return cmp.Or(strings.Compare(*a.s, *b.s), cmp.Compare(a.id, b.id))
	})
	result := make([][]Value, len(selected))
	for i, row := range selected {
		result[i] = []Value{Integer(row.id), Text(*row.s)}
	}
	return result
}

// collatedMatchIDs reads matching row identifiers in their original order.
//
// Takes engine (string) which selects the collation.
// Takes rows ([]exprRow) which holds the typed table in identifier order.
// Takes parameter (string) which supplies the bound value.
//
// Returns [][]Value containing the matching identifiers.
func collatedMatchIDs(engine string, rows []exprRow, parameter string) [][]Value {
	var result [][]Value
	for _, row := range rows {
		if collatedTextMatches(engine, row.s, parameter) {
			result = append(result, []Value{Integer(row.id)})
		}
	}
	return result
}

// collatedTextMatches compares the non-NULL ASCII witnesses. The operand can contain only
// abc or AbC once the independent SQL filter is applied.
//
// Takes engine (string) which selects case-sensitive or NOCASE equality.
// Takes source (*string) which is nil for SQL NULL.
// Takes parameter (string) which is the bound text.
//
// Returns bool which indicates a matching row.
func collatedTextMatches(engine string, source *string, parameter string) bool {
	if source == nil || (*source != "abc" && *source != "AbC") {
		return false
	}
	if engine == engineprofile.SQLite || engine == engineprofile.DuckDB {
		return strings.EqualFold(*source, parameter)
	}
	return *source == parameter
}
