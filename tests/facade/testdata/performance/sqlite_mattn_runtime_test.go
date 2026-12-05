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
	"testing"

	_ "github.com/mattn/go-sqlite3"
)

var sqliteMattnBudgets = map[string]float64{
	"One":          29,
	"Many100":      328,
	"ManyLimit10":  55,
	"Slice10":      71,
	"Slice100":     434,
	"BuilderPage":  96,
	"BuilderIn100": 436,
	"BuilderCount": 20,
	"Batch1000":    2036,
	"Nullable100":  279,
	"JSON100":      524,
	"Grouped100":   1187,
}

func sqliteMattnCases(tb testing.TB) []runtimeCase {
	return standardCases(New(openInProcess(tb, "sqlite3", ":memory:")))
}

func BenchmarkSQLiteMattn(b *testing.B) {
	benchmarkRuntimeCases(b, arrangeInProcess, sqliteMattnCases(b))
}

func TestSQLiteMattnAllocationBudgets(t *testing.T) {
	checkAllocationBudgets(t, arrangeInProcess, sqliteMattnCases(t), sqliteMattnBudgets)
}
