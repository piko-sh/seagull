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
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

var pgxBudgets = map[string]float64{
	"One":          3,
	"Many100":      9,
	"ManyLimit10":  6,
	"Slice10":      8,
	"Slice100":     11,
	"BuilderPage":  15,
	"BuilderIn100": 115,
	"BuilderCount": 6,
	"Batch1000":    4002,
	"Nullable100":  10,
	"JSON100":      307,
	"Grouped100":   658,
	"Copy1000":     2006,
}

var errMockPgxUnsupported = errors.New("the mock pgx connection does not support this call")

type pgxTextScanner interface {
	ScanText(value pgtype.Text) error
}

type pgxIntegerScanner interface {
	ScanInt64(value pgtype.Int8) error
}

type mockPgxConn struct {
	table *mockTable

	rows mockPgxRows

	row mockPgxRow
}

func (conn *mockPgxConn) Query(_ context.Context, query string, _ ...any) (pgx.Rows, error) {
	_, rows := conn.table.result(query)
	conn.rows = mockPgxRows{rows: rows}
	return &conn.rows, nil
}

func (conn *mockPgxConn) QueryRow(_ context.Context, query string, _ ...any) pgx.Row {
	_, rows := conn.table.result(query)
	conn.rows = mockPgxRows{rows: rows}
	conn.row = mockPgxRow{rows: &conn.rows}
	return &conn.row
}

func (*mockPgxConn) Exec(_ context.Context, query string, arguments ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}

func (*mockPgxConn) SendBatch(_ context.Context, batch *pgx.Batch) pgx.BatchResults {
	return mockPgxBatchResults{}
}

func (*mockPgxConn) CopyFrom(_ context.Context, _ pgx.Identifier, _ []string, source pgx.CopyFromSource) (int64, error) {
	var count int64
	for source.Next() {
		if _, err := source.Values(); err != nil {
			return count, err
		}
		count++
	}
	return count, source.Err()
}

func (*mockPgxConn) Begin(context.Context) (pgx.Tx, error) {
	return nil, errMockPgxUnsupported
}

type mockPgxRows struct {
	pgx.Rows

	rows [][]any

	current []any
}

func (rows *mockPgxRows) Next() bool {
	if len(rows.rows) == 0 {
		return false
	}
	rows.current, rows.rows = rows.rows[0], rows.rows[1:]
	return true
}

func (rows *mockPgxRows) Scan(dest ...any) error {
	for index, target := range dest {
		if err := assignPgxValue(target, rows.current[index]); err != nil {
			return fmt.Errorf("column %d: %w", index, err)
		}
	}
	return nil
}

func (rows *mockPgxRows) Close() {
	rows.rows = nil
}

func (*mockPgxRows) Err() error {
	return nil
}

type mockPgxRow struct {
	rows *mockPgxRows
}

func (row *mockPgxRow) Scan(dest ...any) error {
	if !row.rows.Next() {
		return pgx.ErrNoRows
	}
	return row.rows.Scan(dest...)
}

type mockPgxBatchResults struct {
	pgx.BatchResults
}

func (mockPgxBatchResults) Exec() (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}

func (mockPgxBatchResults) Close() error {
	return nil
}

func assignPgxValue(target, value any) error {
	switch destination := target.(type) {
	case *int64:
		*destination, _ = value.(int64)
		return nil
	case *int32:
		*destination, _ = value.(int32)
		return nil
	case *string:
		*destination, _ = value.(string)
		return nil
	}
	return assignPgxNullable(target, value)
}

func assignPgxNullable(target, value any) error {
	switch present := value.(type) {
	case nil:
		if scanner, ok := target.(pgxTextScanner); ok {
			return scanner.ScanText(pgtype.Text{})
		}
	case string:
		if scanner, ok := target.(pgxTextScanner); ok {
			return scanner.ScanText(pgtype.Text{String: present, Valid: true})
		}
	case int64:
		if scanner, ok := target.(pgxIntegerScanner); ok {
			return scanner.ScanInt64(pgtype.Int8{Int64: present, Valid: true})
		}
	case int32:
		if scanner, ok := target.(pgxIntegerScanner); ok {
			return scanner.ScanInt64(pgtype.Int8{Int64: int64(present), Valid: true})
		}
	}
	if scanner, ok := target.(sql.Scanner); ok {
		return scanner.Scan(value)
	}
	return fmt.Errorf("the mock cannot scan %T into %T", value, target)
}

func pgxCases() []runtimeCase {
	queries := New(&mockPgxConn{table: newMockTable(mockForms{
		text: textValue, integer: func(integer int64) any { return int32(integer) }, nullable: presentValue,
		document: []byte(runtimeDocument), count: int64(runtimeOlderUsers),
	})})
	copied := make([]CopyUsersParams, runtimeBatchSize)
	for index := range copied {
		copied[index] = CopyUsersParams{ID: int64(runtimeFirstID + index), Name: "Alice", Age: 42}
	}
	return append(standardCases(queries), runtimeCase{name: "Copy1000", rows: 0, run: func(ctx context.Context) error {
		count, err := queries.CopyUsers(ctx, copied)
		return expectRows("CopyUsers", int(count), runtimeBatchSize, err)
	}})
}

func BenchmarkPgx(b *testing.B) {
	benchmarkRuntimeCases(b, arrangeMock, pgxCases())
}

func TestPgxAllocationBudgets(t *testing.T) {
	checkAllocationBudgets(t, arrangeMock, pgxCases(), pgxBudgets)
}
