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
	"testing"

	_ "github.com/duckdb/duckdb-go/v2"
)

var duckDBBudgets = map[string]float64{
	"One":          59,
	"Many100":      356,
	"ManyLimit10":  83,
	"Slice10":      134,
	"Slice100":     767,
	"BuilderPage":  129,
	"BuilderIn100": 769,
	"BuilderCount": 45,
	"Batch1000":    6023,
	"Nullable100":  307,
	"JSON100":      548,
	"Grouped100":   1224,
	"Nested100":    4915,
}

const duckDBNestedSeed = "INSERT INTO nested SELECT range, ['a', 'b', 'c'], MAP {'x': 1, 'y': 2}, {'x': 1.5, 'y': 2.5} FROM range(1001, 1101)"

func duckDBCases(tb testing.TB) []runtimeCase {
	database := openInProcess(tb, "duckdb", "?threads=1")
	if _, err := database.ExecContext(context.Background(), duckDBNestedSeed); err != nil {
		tb.Fatal(err)
	}
	queries := New(database)
	return append(standardCases(queries), runtimeCase{name: "Nested100", rows: runtimeUserCount, run: func(ctx context.Context) error {
		rows, err := queries.ListNested(ctx)
		return expectRows("ListNested", len(rows), runtimeUserCount, err)
	}})
}

func BenchmarkDuckDB(b *testing.B) {
	benchmarkRuntimeCases(b, arrangeInProcess, duckDBCases(b))
}

func TestDuckDBAllocationBudgets(t *testing.T) {
	checkAllocationBudgets(t, arrangeInProcess, duckDBCases(t), duckDBBudgets)
}
