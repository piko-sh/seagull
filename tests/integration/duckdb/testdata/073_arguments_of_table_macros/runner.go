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
	"fmt"
	"os"
	"time"

	_ "github.com/duckdb/duckdb-go/v2"

	"case_runner/db"
)

type results map[string]any

func (r results) record(name string, read func() (any, error)) {
	value, err := read()
	if err != nil {
		r[name] = "error: " + err.Error()
		return
	}
	r[name] = value
}

func main() {
	conn, err := sql.Open("duckdb", "")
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

	queries := db.New(conn)
	output := results{}
	output.record("visits_since", func() (any, error) {
		return queries.VisitsSince(ctx, time.Date(2025, time.January, 1, 0, 0, 0, 0, time.UTC))
	})
	output.record("visits_by", func() (any, error) {
		return queries.VisitsBy(ctx, db.VisitsByParams{Who: "gannet", Most: 1})
	})
	output.record("visits_of", func() (any, error) {
		return queries.VisitsOf(ctx, db.VisitsOfParams{Visitor: "gannet", Limit: 5})
	})
	output.record("visits_matching_null", func() (any, error) {
		return queries.VisitsMatching(ctx, db.Null[string]{})
	})
	output.record("visits_matching_value", func() (any, error) {
		return queries.VisitsMatching(ctx, db.NullOf("puffin"))
	})
	output.record("visits_and_bookings", func() (any, error) {
		return queries.VisitsAndBookings(ctx, "gannet")
	})

	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(output); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
