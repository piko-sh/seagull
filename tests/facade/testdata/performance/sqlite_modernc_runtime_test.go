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

	_ "modernc.org/sqlite"
)

var sqliteModerncBudgets = map[string]float64{
	"One":          26,
	"Many100":      325,
	"ManyLimit10":  52,
	"Slice10":      77,
	"Slice100":     530,
	"BuilderPage":  94,
	"BuilderIn100": 532,
	"BuilderCount": 20,
	"Batch1000":    5059,
	"Nullable100":  276,
	"JSON100":      522,
	"Grouped100":   1181,
}

func sqliteModerncCases(tb testing.TB) []runtimeCase {
	return standardCases(New(openInProcess(tb, "sqlite", ":memory:")))
}

func BenchmarkSQLiteModernc(b *testing.B) {
	benchmarkRuntimeCases(b, arrangeInProcess, sqliteModerncCases(b))
}

func TestSQLiteModerncAllocationBudgets(t *testing.T) {
	checkAllocationBudgets(t, arrangeInProcess, sqliteModerncCases(t), sqliteModerncBudgets)
}
