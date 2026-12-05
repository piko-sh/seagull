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

import "testing"

var mysqlBudgets = map[string]float64{
	"One":          11,
	"Many100":      113,
	"ManyLimit10":  20,
	"Slice10":      35,
	"Slice100":     123,
	"BuilderPage":  40,
	"BuilderIn100": 126,
	"BuilderCount": 12,
	"Batch1000":    161,
	"Nullable100":  114,
	"JSON100":      212,
	"Grouped100":   863,
}

func mysqlCases() []runtimeCase {
	return standardCases(New(openMockDatabase(mockForms{
		text: func(text string) any { return []byte(text) }, integer: wideInteger, nullable: presentValue,
		document: []byte(runtimeDocument), count: int64(runtimeOlderUsers),
	})))
}

func BenchmarkMySQL(b *testing.B) {
	benchmarkRuntimeCases(b, arrangeMock, mysqlCases())
}

func TestMySQLAllocationBudgets(t *testing.T) {
	checkAllocationBudgets(t, arrangeMock, mysqlCases(), mysqlBudgets)
}

func TestMySQLRetainedBatchArguments(t *testing.T) {
	checkRetainedBatch(t, func(row BatchUsersParams) any { return int64(row.Age) })
}

func TestMySQLBatchStatementText(t *testing.T) {
	checkBatchSQL(t, "INSERT INTO imported_users (id, name, age) VALUES ", func(int) string {
		return "(?, ?, ?)"
	})
}
