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
	"runtime"
	"runtime/debug"
	"slices"
	"testing"
)

const (
	runtimeFirstID = 1001

	runtimeUserCount = 100

	runtimeBatchSize = 1000

	runtimeOrderCount = 10

	runtimeItemsPerOrder = 10

	runtimePageSize = 20

	runtimeAgeFloor = 25

	runtimeOlderUsers = 88

	runtimeAllocationRuns = 20

	runtimeDocument = `{"name":"Alice","score":42,"tags":["a","b"]}`
)

type runtimeCase struct {
	run func(context.Context) error

	name string

	rows int
}

func runtimeIDs(count int) []int64 {
	identifiers := make([]int64, count)
	for index := range identifiers {
		identifiers[index] = int64(runtimeFirstID + index)
	}
	return identifiers
}

func runtimeAge(identifier int) int {
	return 20 + identifier%50
}

func expectRows(call string, got, want int, err error) error {
	if err != nil {
		return fmt.Errorf("%s: %w", call, err)
	}
	if got != want {
		return fmt.Errorf("%s returned %d rows, want %d", call, got, want)
	}
	return nil
}

func standardCases(queries *Queries) []runtimeCase {
	tenIDs, hundredIDs := runtimeIDs(10), runtimeIDs(runtimeUserCount)
	batch := make([]BatchUsersParams, runtimeBatchSize)
	for index := range batch {
		batch[index] = BatchUsersParams{ID: int64(runtimeFirstID + index), Name: "Alice", Age: 42}
	}
	return []runtimeCase{
		{name: "One", rows: 1, run: func(ctx context.Context) error {
			_, err := queries.GetUser(ctx, runtimeFirstID+41)
			return expectRows("GetUser", 1, 1, err)
		}},
		{name: "Many100", rows: runtimeUserCount, run: func(ctx context.Context) error {
			rows, err := queries.ListUsers(ctx)
			return expectRows("ListUsers", len(rows), runtimeUserCount, err)
		}},
		{name: "ManyLimit10", rows: 10, run: func(ctx context.Context) error {
			rows, err := queries.ListFirstUsers(ctx)
			return expectRows("ListFirstUsers", len(rows), 10, err)
		}},
		{name: "Slice10", rows: 10, run: func(ctx context.Context) error {
			count, err := listUsersByIDs(ctx, queries, tenIDs)
			return expectRows("ListUsersByIDs", count, 10, err)
		}},
		{name: "Slice100", rows: runtimeUserCount, run: func(ctx context.Context) error {
			count, err := listUsersByIDs(ctx, queries, hundredIDs)
			return expectRows("ListUsersByIDs", count, runtimeUserCount, err)
		}},
		{name: "BuilderPage", rows: runtimePageSize, run: func(ctx context.Context) error {
			rows, err := queries.SearchUsers().Where("age", ">", runtimeAgeFloor).OrderBy("name", "ASC").Limit(runtimePageSize).All(ctx)
			return expectRows("SearchUsers page", len(rows), runtimePageSize, err)
		}},
		{name: "BuilderIn100", rows: runtimeUserCount, run: func(ctx context.Context) error {
			rows, err := queries.SearchUsers().Where("id", "IN", hundredIDs).All(ctx)
			return expectRows("SearchUsers IN", len(rows), runtimeUserCount, err)
		}},
		{name: "BuilderCount", rows: 1, run: func(ctx context.Context) error {
			count, err := queries.SearchUsers().Where("age", ">", runtimeAgeFloor).Count(ctx)
			return expectRows("SearchUsers count", int(count), runtimeOlderUsers, err)
		}},
		{name: "Batch1000", rows: 0, run: func(ctx context.Context) error {
			return expectRows("BatchUsers", 0, 0, queries.BatchUsers(ctx, batch))
		}},
		{name: "Nullable100", rows: runtimeUserCount, run: func(ctx context.Context) error {
			rows, err := queries.ListProfiles(ctx)
			return expectRows("ListProfiles", len(rows), runtimeUserCount, err)
		}},
		{name: "JSON100", rows: runtimeUserCount, run: func(ctx context.Context) error {
			rows, err := queries.ListDocuments(ctx)
			return expectRows("ListDocuments", len(rows), runtimeUserCount, err)
		}},
		{name: "Grouped100", rows: runtimeOrderCount * runtimeItemsPerOrder, run: func(ctx context.Context) error {
			rows, err := queries.ListOrdersWithItems(ctx)
			return expectRows("ListOrdersWithItems", len(rows), runtimeOrderCount, err)
		}},
	}
}

func benchmarkRuntimeCases(b *testing.B, arrange func(runtimeCase), cases []runtimeCase) {
	ctx := context.Background()
	for _, runtime := range cases {
		b.Run(runtime.name, func(b *testing.B) {
			arrange(runtime)
			if err := runtime.run(ctx); err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			for b.Loop() {
				if err := runtime.run(ctx); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func checkAllocationBudgets(t *testing.T, arrange func(runtimeCase), cases []runtimeCase, budgets map[string]float64) {
	if raceDetector {
		t.Skip("the race detector changes allocation counts")
	}
	ctx := context.Background()
	runtime.GC()
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	names := make([]string, 0, len(cases))
	for _, runtime := range cases {
		names = append(names, runtime.name)
		budget, found := budgets[runtime.name]
		if !found {
			t.Errorf("%s has no allocation budget", runtime.name)
			continue
		}
		arrange(runtime)
		var failure error
		count := testing.AllocsPerRun(runtimeAllocationRuns, func() {
			if err := runtime.run(ctx); err != nil {
				failure = err
			}
		})
		if failure != nil {
			t.Errorf("%s: %v", runtime.name, failure)
			continue
		}
		t.Logf("allocations %s %.0f budget %.0f", runtime.name, count, budget)
		if count > budget {
			t.Errorf("%s: %.0f allocations, budget %.0f", runtime.name, count, budget)
		}
	}
	for name := range budgets {
		if !slices.Contains(names, name) {
			t.Errorf("budget %s has no case", name)
		}
	}
}
