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

	_ "github.com/go-sql-driver/mysql"

	"case_runner/db"
)

func mustParseTime(layout string, value string) time.Time {
	parsed, err := time.Parse(layout, value)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	return parsed
}

func main() {
	connectionString := os.Getenv("DATABASE_URL")

	conn, err := sql.Open("mysql", connectionString)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer conn.Close()

	ctx := context.Background()

	queries := db.New(conn)

	err = queries.InsertEvent(ctx, db.InsertEventParams{
		Title:     "Conference",
		EventDate: mustParseTime("2006-01-02", "2025-06-15"),
		StartTime: "09:00:00",
		CreatedAt: mustParseTime("2006-01-02 15:04:05", "2025-01-10 08:00:00"),
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "InsertEvent 1:", err)
		os.Exit(1)
	}

	err = queries.InsertEvent(ctx, db.InsertEventParams{
		Title:     "Workshop",
		EventDate: mustParseTime("2006-01-02", "2025-06-20"),
		StartTime: "14:30:00",
		CreatedAt: mustParseTime("2006-01-02 15:04:05", "2025-01-10 12:00:00"),
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "InsertEvent 2:", err)
		os.Exit(1)
	}

	err = queries.InsertEvent(ctx, db.InsertEventParams{
		Title:     "Meetup",
		EventDate: mustParseTime("2006-01-02", "2025-03-01"),
		StartTime: "18:00:00",
		CreatedAt: mustParseTime("2006-01-02 15:04:05", "2025-01-05 10:00:00"),
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "InsertEvent 3:", err)
		os.Exit(1)
	}

	event, err := queries.GetEvent(ctx, int32(1))
	if err != nil {
		fmt.Fprintln(os.Stderr, "GetEvent:", err)
		os.Exit(1)
	}

	formatted, err := queries.GetFormattedDate(ctx, int32(1))
	if err != nil {
		fmt.Fprintln(os.Stderr, "GetFormattedDate:", err)
		os.Exit(1)
	}

	daysBetween, err := queries.GetDaysBetween(ctx, db.GetDaysBetweenParams{
		ID:  int32(1),
		ID2: int32(2),
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "GetDaysBetween:", err)
		os.Exit(1)
	}

	hoursBetween, err := queries.GetHoursBetween(ctx, db.GetHoursBetweenParams{
		ID:  int32(1),
		ID2: int32(2),
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "GetHoursBetween:", err)
		os.Exit(1)
	}

	byDate, err := queries.ListByDate(ctx)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ListByDate:", err)
		os.Exit(1)
	}

	prepared, err := db.Prepare(ctx, conn)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer prepared.Close()

	var sums []any
	for _, current := range []*db.Queries{queries, db.New(prepared)} {
		for _, value := range []any{int64(2), float64(2.5)} {
			row, addErr := current.AddBoundDateNumber(ctx, value)
			if addErr != nil {
				fmt.Fprintln(os.Stderr, addErr)
				os.Exit(1)
			}
			sums = append(sums, row.Value)
		}
	}

	result := map[string]any{
		"bound_date":    sums,
		"event":         event,
		"formatted":     formatted,
		"days_between":  daysBetween,
		"hours_between": hoursBetween,
		"by_date":       byDate,
	}

	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(result); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
