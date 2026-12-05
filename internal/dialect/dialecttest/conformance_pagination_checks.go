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

package dialecttest

import (
	"context"
	"fmt"

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/ast"
)

// checkPaginationSetsRowLimited checks the IR for each row-bounding form the dialect
// advertises, with and without an existing ORDER BY.
//
// Takes fixture (*Fixture) which supplies the dialect.
//
// Returns checkOutcome which holds every problem found.
func checkPaginationSetsRowLimited(ctx context.Context, _ checkEnvironment, fixture *Fixture) checkOutcome {
	const selection = "SELECT id FROM items"
	engine := fixture.NewDialect()
	info := engine.Info()
	var problems []string
	for _, query := range []string{selection, selection + " ORDER BY id"} {
		for _, counts := range []struct{ limit, offset string }{{"", ""}, {"2", ""}, {"", "1"}, {"2", "1"}} {
			clause := paginationClause(&info.Pagination, counts.limit, counts.offset)
			if found := paginationIRProblems(ctx, engine, query, clause, len(selection)); len(found) != 0 {
				problems = append(problems, found...)
			}
		}
	}
	return outcomeOf(problems)
}

// paginationIRProblems compares the parser's actual result against the SQL supplied to
// it.
//
// Takes engine (dialect.DialectPort) which parses the query.
// Takes query (string) which is the SELECT without a pagination clause.
// Takes clause (string) which is the pagination clause to append, or empty.
// Takes orderPlace (int) which is the byte offset where ORDER BY would be inserted.
//
// Returns []string which describes each mismatch between the analysis and the SQL.
func paginationIRProblems(ctx context.Context, engine dialect.DialectPort, query, clause string, orderPlace int) []string {
	var wantSpan ast.Span
	if clause != "" {
		wantSpan = ast.Span{Start: len(query) + 1, End: len(query) + 1 + len(clause)}
		query += " " + clause
	}
	analysis, err := analyseOneStatement(ctx, engine, query)
	if err != nil || analysis == nil {
		return []string{fmt.Sprintf("%q must return a query analysis, got error %v", query, err)}
	}
	var problems []string
	if want := clause != ""; analysis.RowLimited != want {
		problems = append(problems, fmt.Sprintf("%q has RowLimited=%t, want %t", query, analysis.RowLimited, want))
	}
	if analysis.Spans.Pagination != wantSpan {
		problems = append(problems, fmt.Sprintf("%q has Pagination span %+v, want %+v", query, analysis.Spans.Pagination, wantSpan))
	}
	if want := (ast.Span{Start: orderPlace, End: orderPlace}); analysis.Spans.OrderByPlace != want {
		problems = append(problems, fmt.Sprintf("%q has OrderByPlace %+v, want %+v", query, analysis.Spans.OrderByPlace, want))
	}
	return problems
}
