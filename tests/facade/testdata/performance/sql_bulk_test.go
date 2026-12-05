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
	"database/sql/driver"
	"errors"
	"strings"
	"testing"
)

type retainedBatch struct {
	DBTX
	args    []any
	observe func(string, []any)
	err     error
}

func (db *retainedBatch) ExecContext(_ context.Context, query string, args ...any) (sql.Result, error) {
	if db.observe != nil {
		db.observe(query, args)
	}
	db.args = args
	return nil, db.err
}

func checkRetainedBatch(t *testing.T, expectedAge func(BatchUsersParams) any) {
	t.Helper()
	input := make([]BatchUsersParams, 33)
	for i := range input {
		input[i] = BatchUsersParams{ID: 1001 + int64(i), Name: "Alice", Age: 1001}
	}
	original := append([]BatchUsersParams(nil), input...)
	db := &retainedBatch{}
	queries := New(db)
	if err := queries.BatchUsers(t.Context(), nil); err != nil || db.args != nil {
		t.Fatalf("empty batch: %v, %v", err, db.args)
	}
	if err := queries.BatchUsers(t.Context(), input); err != nil {
		t.Fatal(err)
	}
	clear(input)
	if len(db.args) != 3*len(original) {
		t.Fatalf("got %d arguments", len(db.args))
	}
	for i, row := range original {
		age := expectedAge(row)
		args := db.args[3*i : 3*i+3]
		if args[0] != row.ID || args[1] != row.Name || args[2] != age {
			t.Fatalf("concrete arguments[%d] = %#v (%T, %T, %T)", i, args, args[0], args[1], args[2])
		}
		for j, want := range []any{row.ID, row.Name, int64(row.Age)} {
			got, err := driver.DefaultParameterConverter.ConvertValue(args[j])
			if err != nil || got != want {
				t.Fatalf("converted argument[%d,%d] = %#v, %v", i, j, got, err)
			}
		}
	}
	db.err = errors.New("writer failed")
	if err := queries.BatchUsers(t.Context(), original); !errors.Is(err, db.err) {
		t.Fatalf("batch error = %v", err)
	}
}

func TestSmallScalarBatchAllocationBudget(t *testing.T) {
	queries := New(openMockDatabase(mockForms{text: textValue, integer: wideInteger, nullable: presentValue}))
	rows := make([]BatchUsersParams, runtimeBatchSize)
	for i := range rows {
		rows[i] = BatchUsersParams{ID: int64(i % 100), Age: 42}
	}
	batch := runtimeCase{name: "SmallScalarBatch", run: func(ctx context.Context) error {
		return queries.BatchUsers(ctx, rows)
	}}
	checkAllocationBudgets(t, arrangeMock, []runtimeCase{batch}, map[string]float64{batch.name: 4})
	for i := 0; i < len(rows); i += 32 {
		rows[i].ID += 1000
		rows[i].Name = "example"
	}
	batch.name = "SparseScalarBatch"
	checkAllocationBudgets(t, arrangeMock, []runtimeCase{batch}, map[string]float64{batch.name: 68})
}

func TestBatchBindsTheNextChunkAfterThePreviousExec(t *testing.T) {
	const chunk = 65535 / 3
	rows := make([]BatchUsersParams, chunk*2+1)
	db := &retainedBatch{}
	sentinel := errors.New("second chunk failed")
	calls := 0
	db.observe = func(_ string, args []any) {
		calls++
		if len(args) != 3*chunk {
			t.Fatalf("chunk %d bound %d parameters", calls, len(args))
		}
		switch calls {
		case 1:
			rows[0].Name = "overwritten"
			rows[chunk].Name = "next chunk"
			if args[1] != "" {
				t.Fatal("first row changed after ExecContext started")
			}
		case 2:
			if args[1] != "next chunk" {
				t.Fatalf("second chunk name = %v", args[1])
			}
			db.err = sentinel
		default:
			t.Fatalf("ran chunk %d after a failure", calls)
		}
	}
	if err := New(db).BatchUsers(t.Context(), rows); !errors.Is(err, sentinel) || calls != 2 {
		t.Fatalf("BatchUsers made %d calls: %v", calls, err)
	}
}

func checkBatchSQL(t *testing.T, prefix string, rowText func(int) string) {
	t.Helper()
	const full = 65535 / 3
	build := func(count int) string {
		var query strings.Builder
		query.WriteString(prefix)
		for i := range count {
			if i > 0 {
				query.WriteString(", ")
			}
			query.WriteString(rowText(i))
		}
		query.WriteByte(';')
		return query.String()
	}
	fullSQL, singleSQL := build(full), build(1)
	for _, test := range []struct {
		size int
		want []string
	}{
		{size: 0}, {size: 1, want: []string{singleSQL}}, {size: full, want: []string{fullSQL}},
		{size: 2 * full, want: []string{fullSQL, fullSQL}},
		{size: 2*full + 1, want: []string{fullSQL, fullSQL, singleSQL}},
	} {
		calls := 0
		db := &retainedBatch{observe: func(query string, _ []any) {
			if calls >= len(test.want) || query != test.want[calls] {
				t.Fatalf("unexpected SQL in chunk %d of %d rows", calls, test.size)
			}
			calls++
		}}
		if err := New(db).BatchUsers(t.Context(), make([]BatchUsersParams, test.size)); err != nil || calls != len(test.want) {
			t.Fatalf("batch of %d ran %d chunks: %v", test.size, calls, err)
		}
	}
}
