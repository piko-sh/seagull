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

package gogen

import (
	"slices"

	"seagull.sh/seagull/internal/emit/emitkit"
)

// sqlTexts holds the texts the query-names lookup names queries by, as it gathers them.
type sqlTexts struct {
	// exact holds the SQL of the constants named so far.
	exact map[string]bool

	// stems holds the text before the first run-time edit of the constants edited so far.
	stems map[string]bool
}

// claim records the texts a query's SQL is named by and reports whether an earlier
// query's SQL holds one of them already.
//
// Takes driver (*Driver) which is the driver the package is generated for.
// Takes query (*Query) which is the query, rendered without a prefix.
//
// Returns bool which is true when an earlier query runs SQL written alike.
func (texts sqlTexts) claim(driver *Driver, query *Query) bool {
	runsSQL, repeatsRow := StatementRun(driver, query)
	if !runsSQL {
		return false
	}
	shared := texts.claimRendered(&query.Rendered, FirstEdit(query, &query.Rendered, repeatsRow))
	for _, rendered := range RuntimeForms(query) {
		shared = texts.claimRendered(rendered, FirstEdit(query, rendered, repeatsRow)) || shared
	}
	return shared
}

// claimRendered records the texts one rendering is named by and reports whether either
// was recorded before.
//
// Takes rendered (*emitkit.Rendered) which is the rendering.
// Takes edit (int) which is the offset of its first run-time edit, or -1 for none.
//
// Returns bool which is true when its SQL, or its text before the edit, was recorded
// before.
func (texts sqlTexts) claimRendered(rendered *emitkit.Rendered, edit int) bool {
	shared := texts.exact[rendered.SQL]
	texts.exact[rendered.SQL] = true
	if edit > 0 {
		stem := rendered.SQL[:edit]
		shared = shared || texts.stems[stem]
		texts.stems[stem] = true
	}
	return shared
}

// prefixSQL names a query whose executable text is shared. The offsets belong to the
// renderings that were just built and no file has observed them yet.
//
// Takes prefix (string) which is the identifying SQL comment and its newline.
func (q *Query) prefixSQL(prefix string) {
	q.Renderer.Prefix = prefix
	prependSQL(&q.Rendered, prefix)
	for _, form := range RuntimeForms(q) {
		prependSQL(form, prefix)
	}
}

// prependSQL writes a prefix before the SQL and moves the runtime edits by its byte
// length. It is used while building a fresh rendering, before its marks are shared.
//
// Takes r (*emitkit.Rendered) which holds the rendered SQL and source offsets.
// Takes prefix (string) which is the text to prepend.
func prependSQL(r *emitkit.Rendered, prefix string) {
	r.SQL = prefix + r.SQL
	shift := func(area *emitkit.Range) {
		if area != nil {
			area.Start += len(prefix)
			area.End += len(prefix)
		}
	}
	shift(r.Marks.OrderBy)
	shift(r.Marks.Pagination)
	shift(r.Marks.Values)
	if filter := r.Marks.Filter; filter != nil {
		shift(&filter.Condition)
		filter.InsertAt += len(prefix)
	}
	for i := range r.Marks.Lists {
		shift(&r.Marks.Lists[i].Range)
		shift(&r.Marks.Lists[i].Operator)
	}
	for i := range r.Marks.ListNulls {
		shift(&r.Marks.ListNulls[i].Range)
	}
}

// StatementRun reports whether a query runs SQL and repeats its VALUES row.
//
// Copy protocols run no SQL text. A query no bulk path takes runs as a plain statement.
//
// Takes driver (*Driver) which is the driver the package is generated for.
// Takes query (*Query) which is the query.
//
// Returns bool which is false for a method that runs no SQL text.
// Returns bool which is true when the method edits the SQL from the VALUES row on.
func StatementRun(driver *Driver, query *Query) (runsSQL bool, repeatsRow bool) {
	path := driver.Bulk.Path(query)
	if path == nil {
		return true, false
	}
	return path.Statement != BulkStatementNone, path.Statement == BulkStatementRepeatsRow
}

// RuntimeForms lists the renderings a runtime builder query runs besides its own. These
// are its count, its filtered form and that form's count, each when it has one.
//
// Takes query (*Query) which is the query.
//
// Returns []*emitkit.Rendered which holds the renderings in that order.
func RuntimeForms(query *Query) []*emitkit.Rendered {
	forms := []*emitkit.Rendered{query.Count, query.Filtered, query.FilteredCount}
	return slices.DeleteFunc(forms, func(rendered *emitkit.Rendered) bool { return rendered == nil })
}

// FirstEdit locates the first run-time edit to a query rendering.
//
// Takes query (*Query) which controls which edits apply.
// Takes rendered (*emitkit.Rendered) which supplies the SQL and edit marks.
// Takes repeatsRow (bool) which is true when the query's method repeats its VALUES row.
//
// Returns int which is the first edit's byte offset, or -1 when the SQL runs unchanged.
func FirstEdit(query *Query, rendered *emitkit.Rendered, repeatsRow bool) int {
	marks := &rendered.Marks
	var offsets []int
	if query.Renderer.ListMode == emitkit.ListExpand {
		for _, list := range marks.Lists {
			offsets = append(offsets, list.Operator.Start)
		}
	}
	for _, nullTest := range marks.ListNulls {
		offsets = append(offsets, nullTest.Range.Start)
	}
	offsets = append(offsets, dynamicEditOffsets(query, marks)...)
	if marks.Values != nil && repeatsRow {
		offsets = append(offsets, marks.Values.Start)
	}
	if len(offsets) == 0 {
		return -1
	}
	return slices.Min(offsets)
}

// dynamicEditOffsets locates the clauses a generated method can change at run time.
//
// Takes query (*Query) which controls which clause edits apply.
// Takes marks (*emitkit.Marks) which locates the rendered clauses.
//
// Returns []int which holds byte offsets for the edits, or nil when none apply.
func dynamicEditOffsets(query *Query, marks *emitkit.Marks) []int {
	var offsets []int
	if marks.OrderBy != nil && (query.Analysed.DynamicRuntime || query.Analysed.IsDynamic && query.Renderer.Omit != 0) {
		offsets = append(offsets, marks.OrderBy.Start)
	}
	if query.Analysed.DynamicRuntime {
		if marks.Filter != nil {
			offsets = append(offsets, marks.Filter.Condition.Start)
		}
		if marks.Pagination != nil {
			offsets = append(offsets, marks.Pagination.Start)
		}
	}
	return offsets
}
