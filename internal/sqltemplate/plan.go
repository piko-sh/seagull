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

package sqltemplate

// form is how a query's template reads the statement, chosen from its row shape before
// any template is written.
type form uint8

const (
	// formPlain writes the statement as it is.
	formPlain form = iota

	// formCompound wraps a compound statement in a derived table before the builder orders
	// or limits it, for a dialect that applies an ORDER BY or limit written after a compound
	// statement to its last branch alone.
	formCompound

	// formPickedRows reads the rows of a runtime builder statement that picks its own rows
	// from a derived table, so the builder's conditions, order, limit and count apply to the
	// rows the statement returns.
	formPickedRows
)

// countForm is how a runtime builder query's rows are counted.
type countForm uint8

const (
	// countNone makes no count, as for a query that is no runtime builder query.
	countNone countForm = iota

	// countPlain replaces the select list with COUNT(*), for a query whose rows are the rows
	// it reads.
	countPlain

	// countWrapped wraps the query in SELECT COUNT(*) FROM (...), for a query whose rows are
	// not the rows it reads.
	countWrapped
)

// plan is what Build writes for a query, read from its row shape.
type plan struct {
	// form is how the template reads the statement.
	form form

	// count is how the query's rows are counted, when form does not count them itself.
	count countForm

	// filtersResult reports that a runtime builder's conditions filter the query's result
	// rows, from a derived table, rather than joining its WHERE.
	filtersResult bool
}

// planOf chooses what Build writes for a query from its row shape.
//
// A noncompound runtime builder SELECT whose select list aggregates, holds a window
// function or returns a set has its conditions filter the result rows, since WHERE would
// change their inputs. One that picks its own rows is read from a derived table. A count
// wraps the query when it is compound or its rows are not the rows it reads.
//
// Takes b (*builder) which holds the query.
//
// Returns plan which is the choice.
func planOf(b *builder) plan {
	query, shape := b.input.Query, b.input.Query.RowShape
	selects := b.selectsRows()
	runtimeSelect := query.DynamicRuntime && !shape.Compound && selects
	chosen := plan{form: formPlain, count: countNone, filtersResult: runtimeSelect && (shape.ItemsShapeRows || shape.PicksRows)}
	switch {
	case runtimeSelect && shape.PicksRows:
		chosen.form = formPickedRows
	case (query.IsDynamic || query.DynamicRuntime) && shape.Compound && b.input.Info != nil && b.input.Info.Pagination.CompoundBindsLastBranch:
		chosen.form = formCompound
	}
	switch {
	case !query.DynamicRuntime || !shape.Compound && !selects:
	case shape.Compound || shape.ShapesRows():
		chosen.count = countWrapped
	default:
		chosen.count = countPlain
	}
	return chosen
}
