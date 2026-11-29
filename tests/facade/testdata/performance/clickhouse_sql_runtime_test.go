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
	"testing"
)

var clickHouseSQLBudgets = map[string]float64{
	"One":            13,
	"Many100":        13,
	"ManyLimit10":    10,
	"Slice10":        17,
	"Slice100":       23,
	"BuilderPage":    20,
	"BuilderIn100":   120,
	"BuilderCount":   12,
	"Batch1000":      4033,
	"Nullable100":    14,
	"JSON100":        1512,
	"Grouped100":     463,
	"Collections100": 113,
}

func clickHouseSQLCases() []runtimeCase {
	return clickHouseCases(New(openMockDatabase(clickHouseForms())))
}

func BenchmarkClickHouseSQL(b *testing.B) {
	benchmarkRuntimeCases(b, arrangeMock, clickHouseSQLCases())
}

func TestClickHouseSQLAllocationBudgets(t *testing.T) {
	checkAllocationBudgets(t, arrangeMock, clickHouseSQLCases(), clickHouseSQLBudgets)
}

type observedBatchStmt struct {
	mockStatement
	send func([]driver.NamedValue) error
}

func (s observedBatchStmt) ExecContext(_ context.Context, args []driver.NamedValue) (driver.Result, error) {
	return mockResult, s.send(args)
}

type observedBatchConn struct {
	mockSQLConn
	statement observedBatchStmt
}

func (c *observedBatchConn) PrepareContext(context.Context, string) (driver.Stmt, error) {
	return c.statement, nil
}

type observedBatchConnector struct {
	mockConnector
	connection *observedBatchConn
}

func (c observedBatchConnector) Connect(context.Context) (driver.Conn, error) {
	return c.connection, nil
}

func TestPreparedBatchReadsEachRowAtExec(t *testing.T) {
	const firstChunk = 341
	rows := make([]BatchUsersParams, firstChunk+3)
	for i := range rows {
		rows[i] = BatchUsersParams{ID: 1000 + int64(i), Name: "initial", Age: 42}
	}
	var captured [][]any
	sentinel := errors.New("failed second chunk")
	observe := func(args []driver.NamedValue) error {
		i := len(captured)
		row := rows[i]
		if len(args) != 3 || args[0].Value != row.ID || args[1].Value != row.Name || args[2].Value != row.Age {
			t.Fatalf("row %d input %#v: %#v", i, row, args)
		}
		kept := []any{args[0].Value, args[1].Value, args[2].Value}
		captured = append(captured, kept)
		rows[i] = BatchUsersParams{}
		if i == 0 {
			rows[1].Name = "changed within the first chunk"
			rows[1].ID = 3
		}
		if i == firstChunk-1 {
			rows[firstChunk].Name = "changed at chunk boundary"
		}
		if i == firstChunk+1 {
			return sentinel
		}
		return nil
	}
	db := sql.OpenDB(observedBatchConnector{connection: &observedBatchConn{statement: observedBatchStmt{send: observe}}})
	t.Cleanup(func() { _ = db.Close() })
	if err := New(db).BatchUsers(t.Context(), rows); !errors.Is(err, sentinel) {
		t.Fatalf("batch error: %v", err)
	}
	if len(captured) != firstChunk+2 || captured[0][0] != int64(1000) || captured[0][1] != "initial" ||
		captured[1][0] != int64(3) || captured[1][1] != "changed within the first chunk" || captured[firstChunk][1] != "changed at chunk boundary" {
		t.Fatalf("stale captured inputs or failure boundary (%d rows)", len(captured))
	}
}
