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

func mustErr(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func main() {
	conn, err := sql.Open(databaseDriver, ":memory:")
	mustErr(err)
	defer conn.Close()
	conn.SetMaxOpenConns(1)

	ctx := context.Background()
	mustErr(applyCaseMigrations(ctx, conn))
	queries := db.New(conn)

	pointers := []string{}
	pointed, err := queries.ListPointers(ctx)
	mustErr(err)
	for _, row := range pointed {
		if row.Payload == nil {
			pointers = append(pointers, "missing")
			continue
		}
		pointers = append(pointers, fmt.Sprintf("%x", *row.Payload))
	}

	nulls := []string{}
	held, err := queries.ListNulls(ctx)
	mustErr(err)
	for _, row := range held {
		if !row.Payload.Valid {
			nulls = append(nulls, "missing")
			continue
		}
		nulls = append(nulls, fmt.Sprintf("%x", row.Payload.V))
	}

	var kept []db.StreamJobsRow
	for row, err := range queries.StreamJobs(ctx) {
		mustErr(err)
		kept = append(kept, row)
	}
	streamed := []string{}
	for _, row := range kept {
		streamed = append(streamed, fmt.Sprintf("%d %q %v %x", row.ID, row.Note.V, row.Note.Valid, row.Payload))
	}

	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	mustErr(encoder.Encode(map[string]any{"pointers": pointers, "nulls": nulls, "streamed": streamed}))
}
