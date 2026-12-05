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
	"case_runner/db"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"time"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	connection, err := sql.Open(databaseDriver, "")
	if err != nil {
		return err
	}
	defer connection.Close()
	connection.SetMaxOpenConns(1)
	ctx := context.Background()
	for _, statement := range append(append([]string{`SET TimeZone = 'UTC'`}, caseMigrations...),
		`INSERT INTO events VALUES (1, '2024-05-06 07:08:09'), (2, '2024-05-07 01:00:00')`,
	) {
		if _, err := connection.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	queries := db.New(connection)
	moment := time.Date(2024, time.May, 6, 18, 30, 0, 0, time.UTC)
	var truncate func(context.Context, time.Time) (db.TruncateParameterRow, error) = queries.TruncateParameter
	truncated, err := truncate(ctx, moment)
	if err != nil {
		return fmt.Errorf("TruncateParameter: %w", err)
	}
	var sameDay func(context.Context, time.Time) ([]db.SameDayRow, error) = queries.SameDay
	rows, err := sameDay(ctx, moment)
	if err != nil {
		return fmt.Errorf("SameDay: %w", err)
	}
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	return encoder.Encode(map[string]any{"TruncateParameter": truncated, "SameDay": rows})
}
