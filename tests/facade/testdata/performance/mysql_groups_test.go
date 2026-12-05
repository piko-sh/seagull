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
	"fmt"
	"slices"
	"testing"
)

func TestGroupedMySQLParentText(t *testing.T) {
	for _, tc := range []struct {
		name   string
		parent func(int) int
		budget float64
	}{
		{name: "ten consecutive children", parent: func(i int) int { return i / 10 }, budget: 139},
		{name: "unique parents", parent: func(i int) int { return i }, budget: 324},
		{name: "interleaved parents", parent: func(i int) int { return i % 10 }, budget: 265},
		{name: "interleaved then adjacent parents", parent: func(i int) int {
			keys := [...]int{0, 1, 0, 0, 0, 2, 1}
			return keys[i%len(keys)]
		}, budget: 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			table := newMockTable(mockForms{text: textValue, integer: wideInteger, nullable: presentValue})
			var parents []int64
			children := map[int64][]int64{}
			for i, row := range table.rows[mockGrouped] {
				id := 1000 + int64(tc.parent(i))
				row[0], row[1] = id, []byte(fmt.Sprintf("customer-%04d", id))
				row[2], row[3], row[4], row[5] = int64(3), int64(i), []byte(fmt.Sprintf("product-%03d", i)), int64(7)
				if _, seen := children[id]; !seen {
					parents = append(parents, id)
				}
				children[id] = append(children[id], int64(i))
			}
			db := sql.OpenDB(mockConnector{table: table})
			t.Cleanup(func() { _ = db.Close() })
			queries := New(db)
			mockRowCount = 100
			got, err := queries.ListOrdersWithItems(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != len(parents) {
				t.Fatalf("got %d groups, want %d", len(got), len(parents))
			}
			if !raceDetector && tc.budget > 0 {
				count := testing.AllocsPerRun(runtimeAllocationRuns, func() {
					if _, err := queries.ListOrdersWithItems(context.Background()); err != nil {
						t.Fatal(err)
					}
				})
				t.Logf("allocations %.0f", count)
				if count > tc.budget {
					t.Fatalf("got %.0f allocations, budget %.0f", count, tc.budget)
				}
			}
			for _, row := range table.rows[mockGrouped] {
				clear(row[1].([]byte))
				clear(row[4].([]byte))
			}
			for i, group := range got {
				id := parents[i]
				if group.Orders.ID != id || group.Orders.Customer != fmt.Sprintf("customer-%04d", id) || group.Orders.Total != 3 {
					t.Fatalf("group %d: %+v", i, group.Orders)
				}
				var gotIDs []int64
				for _, child := range group.OrderItems {
					if !child.ID.Valid || !child.Product.Valid || child.Product.V != fmt.Sprintf("product-%03d", child.ID.V) || !child.Quantity.Valid || child.Quantity.V != 7 {
						t.Fatalf("group %d child: %+v", i, child)
					}
					gotIDs = append(gotIDs, child.ID.V)
				}
				if !slices.Equal(gotIDs, children[id]) {
					t.Fatalf("group %d children: got %v, want %v", id, gotIDs, children[id])
				}
			}
		})
	}
}

func TestGroupedMySQLReturnsTheStringScanErrorForNullParentText(t *testing.T) {
	for _, tc := range []struct {
		name string
		keys []int64
	}{
		{name: "consecutive", keys: []int64{0, 0, 0, 0}},
		{name: "distinct", keys: []int64{0, 1, 2, 3}},
		{name: "distinct then consecutive", keys: []int64{0, 1, 1, 1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			table := newMockTable(mockForms{text: textValue, integer: wideInteger, nullable: presentValue})
			for i, key := range tc.keys {
				table.rows[mockGrouped][i][0] = key
			}
			table.rows[mockGrouped][len(tc.keys)-1][1] = nil
			db := sql.OpenDB(mockConnector{table: table})
			t.Cleanup(func() { _ = db.Close() })
			mockRowCount = len(tc.keys)
			_, err := New(db).ListOrdersWithItems(t.Context())
			const want = "sql: Scan error on column index 1, name \"customer\": converting NULL to string is unsupported"
			if err == nil || err.Error() != want {
				t.Fatalf("got %v, want %s", err, want)
			}
		})
	}
}
