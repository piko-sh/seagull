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
	"fmt"
	"testing"
)

var postgresSQLBudgets = map[string]float64{
	"One":          10,
	"Many100":      13,
	"ManyLimit10":  10,
	"Slice10":      14,
	"Slice100":     17,
	"BuilderPage":  20,
	"BuilderIn100": 120,
	"BuilderCount": 12,
	"Batch1000":    161,
	"Nullable100":  14,
	"JSON100":      212,
	"Grouped100":   563,
	"Copy1000":     161,
}

func postgresSQLCases() []runtimeCase {
	queries := New(openMockDatabase(mockForms{
		text: textValue, integer: wideInteger, nullable: presentValue,
		document: []byte(runtimeDocument), count: int64(runtimeOlderUsers),
	}))
	copied := make([]CopyUsersParams, runtimeBatchSize)
	for index := range copied {
		copied[index] = CopyUsersParams{ID: int64(runtimeFirstID + index), Name: "Alice", Age: 42}
	}
	return append(standardCases(queries), runtimeCase{name: "Copy1000", rows: 0, run: func(ctx context.Context) error {
		return expectRows("CopyUsers", 0, 0, queries.CopyUsers(ctx, copied))
	}})
}

func BenchmarkPostgresSQL(b *testing.B) {
	benchmarkRuntimeCases(b, arrangeMock, postgresSQLCases())
}

func TestPostgresSQLAllocationBudgets(t *testing.T) {
	checkAllocationBudgets(t, arrangeMock, postgresSQLCases(), postgresSQLBudgets)
}

func TestPostgresSQLRetainedBatchArguments(t *testing.T) {
	checkRetainedBatch(t, func(row BatchUsersParams) any { return row.Age })
}

func TestPostgresSQLBatchStatementText(t *testing.T) {
	checkBatchSQL(t, "INSERT INTO users(id, name, age) VALUES ", func(i int) string {
		return fmt.Sprintf("($%d, $%d, $%d)", 3*i+1, 3*i+2, 3*i+3)
	})
}
