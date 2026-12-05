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

	"case_runner/db"
)

func main() {
	conn, err := sql.Open(databaseDriver, ":memory:")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer conn.Close()

	ctx := context.Background()

	err = applyCaseMigrations(ctx, conn)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	_, err = conn.ExecContext(ctx, `INSERT INTO tasks (id, status, priority, title) VALUES
		('t1', 'PENDING', 1, 'Low pending'),
		('t2', 'PENDING', 3, 'High pending'),
		('t3', 'PROCESSING', 2, 'Mid processing'),
		('t4', 'COMPLETE', 1, 'Done task'),
		('t5', 'FAILED', 3, 'High failed'),
		('t6', 'RETRYING', 2, 'Mid retrying')`)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	queries := db.New(conn)
	fetched, err := queries.FetchByIDs(ctx, db.FetchByIDsParams{
		IDs: []string{},
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "FetchByIDs:", err)
		os.Exit(1)
	}
	counted, err := queries.CountByIDs(ctx, db.CountByIDsParams{
		IDs: []string{},
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "CountByIDs:", err)
		os.Exit(1)
	}

	cases := map[string][]string{"nil": nil, "empty": {}, "populated": {"t1", "t2"}}
	counts := make(map[string]map[string]int, len(cases))
	for name, ids := range cases {
		inFirst, err := queries.InThenNotIn(ctx, db.InThenNotInParams{IDs: ids})
		if err != nil {
			fmt.Fprintln(os.Stderr, "InThenNotIn:", err)
			os.Exit(1)
		}
		notInFirst, err := queries.NotInThenIn(ctx, db.NotInThenInParams{IDs: ids})
		if err != nil {
			fmt.Fprintln(os.Stderr, "NotInThenIn:", err)
			os.Exit(1)
		}
		counts[name] = map[string]int{"in_then_not_in": len(inFirst), "not_in_then_in": len(notInFirst)}
	}
	result := map[string]any{
		"repeated_slice_counts": counts,
		"fetch_by_ids":          fetched,
		"count_by_ids":          counted,
	}

	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(result); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
