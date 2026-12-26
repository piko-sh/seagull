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

package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"case_runner/db"
)

type results map[string]any

type recorder struct {
	*sql.DB
	statements []string
}

func (r *recorder) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	r.statements = append(r.statements, query)
	return r.DB.ExecContext(ctx, query, args...)
}

func (r *recorder) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	r.statements = append(r.statements, query)
	return r.DB.QueryContext(ctx, query, args...)
}

func (r *recorder) sent() []string {
	sent := r.statements
	r.statements = nil
	return sent
}

func (r results) record(name string, value any, err error) {
	if err != nil {
		r[name] = map[string]any{"error": err.Error(), "incomplete": errors.Is(err, db.ErrSglIncompleteBatch)}
		return
	}
	r[name] = value
}

func main() {
	conn, err := sql.Open(databaseDriver, ":memory:")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer conn.Close()
	conn.SetMaxOpenConns(1)

	ctx := context.Background()
	if err := applyCaseMigrations(ctx, conn); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	recorded := &recorder{DB: conn}
	queries := db.New(recorded)
	output := results{}

	err = queries.UpsertSteps(ctx, []db.UpsertStepsParams{
		{ID: 1, Name: "draft", CreatedAt: 10, UpdatedAt: 10},
		{ID: 2, Name: "build", CreatedAt: 11, UpdatedAt: 11},
		{ID: 1, Name: "plan", CreatedAt: 12, UpdatedAt: 12},
	})
	output.record("upsert_three_rows", recorded.sent(), err)
	err = queries.UpsertSteps(ctx, []db.UpsertStepsParams{{ID: 3, Name: "test", CreatedAt: 13, UpdatedAt: 13}})
	output.record("upsert_one_row", recorded.sent(), err)
	err = queries.StampSteps(ctx, []db.StampStepsParams{{ID: 4, Name: "ship", At: 14}, {ID: 2, Name: "compile", At: 15}})
	output.record("repeated_parameter", recorded.sent(), err)
	err = queries.AddSteps(ctx, []db.AddStepsParams{{ID: 4, Name: "again"}, {ID: 5, Name: "rest", CreatedAt: 16, UpdatedAt: 16}})
	output.record("skipped_row", recorded.sent(), err)
	err = queries.CopySteps(ctx, []db.CopyStepsParams{{ID: 6, Name: "first", CreatedAt: 17}, {ID: 7, Name: "second", CreatedAt: 18}})
	output.record("subquery_runs_for_each_row", len(recorded.sent()), err)
	steps, err := queries.ListSteps(ctx)
	output.record("steps", steps, err)
	recorded.sent()
	found, err := queries.FindSteps(ctx, db.FindStepsParams{Names: []string{"plan", "compile", "test"}, IDs: []int64{1, 2, 3, 4}, After: 10})
	output.record("found", found, err)
	output.record("found_sql", recorded.sent(), nil)

	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(output); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
