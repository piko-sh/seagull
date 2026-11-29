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

package resolve

import (
	"fmt"

	"seagull.sh/seagull/internal/diag"
	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/sqlmodel"
)

// unreadableColumns reports select-list columns rejected by the dialect's
// ResultCheckerPort, locating each error at its source item.
//
// Takes projection (*Projection) which holds the resolved columns and their origins.
// Takes itemSpans ([]Span) which holds, parallel to the select list, where each item's
// expression is written, where a missing span leaves the error on the statement.
//
// Returns []*Error which holds an error for each column refused.
func (r *TypeResolver) unreadableColumns(projection *Projection, itemSpans []Span) []*Error {
	checker := r.capabilities.Results
	if checker == nil {
		return nil
	}
	var problems []*Error
	for index := range projection.Columns {
		origin := 0
		if index < len(projection.Origins) {
			origin = projection.Origins[index]
		}
		if problem := unreadableColumn(checker, &projection.Columns[index], itemSpanAt(itemSpans, origin)); problem != nil {
			problems = append(problems, problem)
		}
	}
	return problems
}

// UnreadablePromotedColumns reports the columns a compound's later branches promoted to a
// type the dialect's ResultCheckerPort refuses, as ClickHouse's Variant for an Int64 and
// a Float32 branch. The select list itself was checked when it was resolved.
//
// Takes columns ([]sqlmodel.OutputColumn) which holds the columns after promotion.
// Takes before ([]sqlmodel.SQLType) which holds, parallel to columns, their types before.
//
// Returns []*Error which holds an error for each promoted column refused.
func (r *TypeResolver) UnreadablePromotedColumns(columns []sqlmodel.OutputColumn, before []sqlmodel.SQLType) []*Error {
	checker := r.capabilities.Results
	if checker == nil {
		return nil
	}
	var problems []*Error
	for index := range columns {
		if index < len(before) && columns[index].SQLType.Category == before[index].Category &&
			columns[index].SQLType.EngineName == before[index].EngineName {
			continue
		}
		if problem := unreadableColumn(checker, &columns[index], Span{Start: 0, End: 0}); problem != nil {
			problems = append(problems, problem)
		}
	}
	return problems
}

// unreadableColumn reports a column the dialect refuses to read.
//
// Takes checker (dialect.ResultCheckerPort) which judges the column's type.
// Takes column (*sqlmodel.OutputColumn) which is the column.
// Takes span (Span) which locates the error.
//
// Returns *Error which is the refusal, or nil when the column is read.
func unreadableColumn(checker dialect.ResultCheckerPort, column *sqlmodel.OutputColumn, span Span) *Error {
	problem, unreadable := checker.UnreadableResult(column.SQLType)
	if !unreadable {
		return nil
	}
	return &Error{
		Code:       diag.CodeEmitterUnsupported,
		Message:    fmt.Sprintf("column %q cannot be read: %s", column.Name, problem.Reason),
		Suggestion: problem.Suggestion,
		Span:       span,
		Subject:    diag.Subject{},
		Severity:   diag.SeverityError,
	}
}
