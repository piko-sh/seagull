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
package store

import (
	"context"
	"database/sql"
	"testing"
)

type inProcessSeed struct {
	row func(identifier int) []any

	statement string

	rows int
}

var inProcessSeeds = []inProcessSeed{
	{statement: "INSERT INTO users (id, name, age) VALUES (?, ?, ?)", rows: runtimeUserCount, row: func(identifier int) []any {
		return []any{identifier, "Alice", runtimeAge(identifier)}
	}},
	{statement: "INSERT INTO profiles (id, nickname, score) VALUES (?, ?, ?)", rows: runtimeUserCount, row: func(identifier int) []any {
		if identifier%2 == 0 {
			return []any{identifier, nil, nil}
		}
		return []any{identifier, "Ally", identifier}
	}},
	{statement: "INSERT INTO documents (id, body) VALUES (?, ?)", rows: runtimeUserCount, row: func(identifier int) []any {
		return []any{identifier, runtimeDocument}
	}},
	{statement: "INSERT INTO orders (id, customer, total) VALUES (?, ?, ?)", rows: runtimeOrderCount, row: func(identifier int) []any {
		return []any{identifier, "Alice", 100}
	}},
	{statement: "INSERT INTO order_items (id, order_id, product, quantity) VALUES (?, ?, ?, ?)", rows: runtimeOrderCount * runtimeItemsPerOrder,
		row: func(identifier int) []any {
			return []any{identifier, runtimeFirstID + (identifier-runtimeFirstID)/runtimeItemsPerOrder, "widget", 2}
		}},
}

func openInProcess(tb testing.TB, driverName, source string) *sql.DB {
	tb.Helper()

	database, err := sql.Open(driverName, source)
	if err != nil {
		tb.Fatal(err)
	}
	database.SetMaxOpenConns(1)
	tb.Cleanup(func() {
		if err := database.Close(); err != nil {
			tb.Error(err)
		}
	})
	ctx := context.Background()
	if _, err := database.ExecContext(ctx, runtimeSchema); err != nil {
		tb.Fatal(err)
	}
	for _, seed := range inProcessSeeds {
		for identifier := runtimeFirstID; identifier < runtimeFirstID+seed.rows; identifier++ {
			if _, err := database.ExecContext(ctx, seed.statement, seed.row(identifier)...); err != nil {
				tb.Fatalf("%s: %v", seed.statement, err)
			}
		}
	}
	return database
}

func arrangeInProcess(runtime runtimeCase) {}
