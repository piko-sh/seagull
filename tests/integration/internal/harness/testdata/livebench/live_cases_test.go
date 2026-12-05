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

const (
	liveFirstID = 1001

	liveUserCount = 100

	liveBatchSize = 1000

	livePageSize = 20

	liveAgeFloor = 25
)

type liveCase struct {
	run func(context.Context) error

	name string
}

func expectLiveRows(call string, got, want int, err error) error {
	if err != nil {
		return fmt.Errorf("%s: %w", call, err)
	}
	if got != want {
		return fmt.Errorf("%s returned %d rows, want %d", call, got, want)
	}
	return nil
}

func liveCases(queries *Queries) []liveCase {
	identifiers := make([]int64, liveUserCount)
	for index := range identifiers {
		identifiers[index] = int64(liveFirstID + index)
	}
	batch := make([]BatchUsersParams, liveBatchSize)
	for index := range batch {
		batch[index] = BatchUsersParams{ID: int64(liveFirstID + index), Name: "Alice", Age: 42}
	}
	return []liveCase{
		{name: "One", run: func(ctx context.Context) error {
			_, err := queries.GetUser(ctx, liveFirstID+41)
			return expectLiveRows("GetUser", 1, 1, err)
		}},
		{name: "Many100", run: func(ctx context.Context) error {
			rows, err := queries.ListUsers(ctx)
			return expectLiveRows("ListUsers", len(rows), liveUserCount, err)
		}},
		{name: "Slice100", run: func(ctx context.Context) error {
			count, err := listUsersByIDs(ctx, queries, identifiers)
			return expectLiveRows("ListUsersByIDs", count, liveUserCount, err)
		}},
		{name: "BuilderPage", run: func(ctx context.Context) error {
			rows, err := queries.SearchUsers().Where("age", ">", liveAgeFloor).OrderBy("name", "ASC").Limit(livePageSize).All(ctx)
			return expectLiveRows("SearchUsers page", len(rows), livePageSize, err)
		}},
		{name: "Batch1000", run: func(ctx context.Context) error {
			return expectLiveRows("BatchUsers", 0, 0, queries.BatchUsers(ctx, batch))
		}},
	}
}

func BenchmarkLive(b *testing.B) {
	queries := openLive(b)
	ctx := context.Background()
	b.Run(liveName, func(b *testing.B) {
		for _, live := range liveCases(queries) {
			b.Run(live.name, func(b *testing.B) {
				if err := live.run(ctx); err != nil {
					b.Fatal(err)
				}
				b.ReportAllocs()
				for b.Loop() {
					if err := live.run(ctx); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	})
}
