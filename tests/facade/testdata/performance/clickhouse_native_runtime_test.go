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
	"reflect"
	"testing"

	"github.com/ClickHouse/clickhouse-go/v2/lib/chcol"
	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
)

var clickHouseNativeBudgets = map[string]float64{
	"One":            6,
	"Many100":        9,
	"ManyLimit10":    6,
	"Slice10":        12,
	"Slice100":       18,
	"BuilderPage":    15,
	"BuilderIn100":   115,
	"BuilderCount":   6,
	"Batch1000":      3000,
	"Nullable100":    10,
	"JSON100":        1807,
	"Grouped100":     558,
	"Collections100": 208,
}

type clickHouseDocumentReader interface {
	DeserializeClickHouseJSON(document *chcol.JSON) error
}

type mockNativeConn struct {
	table *mockTable

	rows mockNativeRows

	row mockNativeRow

	batch mockNativeBatch
}

func (conn *mockNativeConn) Query(_ context.Context, query string, _ ...any) (driver.Rows, error) {
	_, rows := conn.table.result(query)
	conn.rows = mockNativeRows{rows: rows}
	return &conn.rows, nil
}

func (conn *mockNativeConn) QueryRow(_ context.Context, query string, _ ...any) driver.Row {
	_, rows := conn.table.result(query)
	conn.rows = mockNativeRows{rows: rows}
	conn.row = mockNativeRow{rows: &conn.rows}
	return &conn.row
}

func (*mockNativeConn) Exec(_ context.Context, query string, arguments ...any) error {
	return nil
}

func (conn *mockNativeConn) PrepareBatch(_ context.Context, query string, options ...driver.PrepareBatchOption) (driver.Batch, error) {
	conn.batch = mockNativeBatch{}
	return &conn.batch, nil
}

type mockNativeRows struct {
	driver.Rows

	rows [][]any

	current []any
}

func (rows *mockNativeRows) Next() bool {
	if len(rows.rows) == 0 {
		return false
	}
	rows.current, rows.rows = rows.rows[0], rows.rows[1:]
	return true
}

func (rows *mockNativeRows) Scan(dest ...any) error {
	for index, target := range dest {
		if err := assignNativeValue(target, rows.current[index]); err != nil {
			return fmt.Errorf("column %d: %w", index, err)
		}
	}
	return nil
}

func (rows *mockNativeRows) Close() error {
	rows.rows = nil
	return nil
}

func (*mockNativeRows) Err() error {
	return nil
}

type mockNativeRow struct {
	driver.Row

	rows *mockNativeRows
}

func (row *mockNativeRow) Scan(dest ...any) error {
	if !row.rows.Next() {
		return sql.ErrNoRows
	}
	return row.rows.Scan(dest...)
}

func (*mockNativeRow) Err() error {
	return nil
}

type mockNativeBatch struct {
	driver.Batch

	columns [3]mockNativeColumn

	appended int
}

func (batch *mockNativeBatch) Append(values ...any) error {
	batch.appended++
	return nil
}

func (batch *mockNativeBatch) Column(index int) driver.BatchColumn { return &batch.columns[index] }

type mockNativeColumn struct {
	values any
}

func (column *mockNativeColumn) Append(values any) error {
	column.values = values
	return nil
}

func (*mockNativeColumn) AppendRow(any) error {
	return fmt.Errorf("unexpected single value on column writer")
}

func TestClickHouseNativeColumnBuffers(t *testing.T) {
	conn := &mockNativeConn{}
	rows := []BatchUsersParams{{ID: 19, Name: "second", Age: -8}, {ID: -2, Name: "first", Age: 31}}
	if err := New(conn).BatchUsers(t.Context(), rows); err != nil {
		t.Fatal(err)
	}
	want := []any{[]int64{19, -2}, []string{"second", "first"}, []int32{-8, 31}}
	for index, values := range want {
		if got := conn.batch.columns[index].values; !reflect.DeepEqual(got, values) {
			t.Fatalf("column %d was %T %v, want %T %v", index, got, got, values, values)
		}
	}
	if conn.batch.appended != 0 {
		t.Fatalf("appended %d row-oriented values", conn.batch.appended)
	}
}

func (*mockNativeBatch) Send() error {
	return nil
}

func (*mockNativeBatch) Close() error {
	return nil
}

func assignNativeValue(target, value any) error {
	switch destination := target.(type) {
	case *int64:
		*destination, _ = value.(int64)
	case *int32:
		*destination, _ = value.(int32)
	case *uint64:
		*destination, _ = value.(uint64)
	case *string:
		*destination, _ = value.(string)
	case *[]string:
		*destination, _ = value.([]string)
	case *map[string]int32:
		*destination, _ = value.(map[string]int32)
	case clickHouseDocumentReader:
		document, _ := value.(*chcol.JSON)
		return destination.DeserializeClickHouseJSON(document)
	case sql.Scanner:
		return destination.Scan(value)
	default:
		return fmt.Errorf("the mock cannot scan into %T", target)
	}
	return nil
}

func clickHouseNativeCases() []runtimeCase {
	return clickHouseCases(New(&mockNativeConn{table: newMockTable(clickHouseForms())}))
}

func BenchmarkClickHouseNative(b *testing.B) {
	benchmarkRuntimeCases(b, arrangeMock, clickHouseNativeCases())
}

func TestClickHouseNativeAllocationBudgets(t *testing.T) {
	checkAllocationBudgets(t, arrangeMock, clickHouseNativeCases(), clickHouseNativeBudgets)
}
