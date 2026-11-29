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
	"reflect"
	"testing"

	"github.com/duckdb/duckdb-go/v2"
)

type capturedContainer struct {
	DBTX
	arguments []any
}

func (c *capturedContainer) ExecContext(_ context.Context, _ string, args ...any) (sql.Result, error) {
	c.arguments = args
	return driver.RowsAffected(1), nil
}

func TestContainerArguments(t *testing.T) {
	name := "first"
	conn := &capturedContainer{}
	input := StoreRecordParams{Tags: map[string][]int32{"values": {5, -4}, "empty": {}, "unset": nil}, Payload: &RecordsPayload{Label: &name}}
	if err := New(conn).StoreRecord(t.Context(), input); err != nil {
		t.Fatal(err)
	}
	want := []any{duckdb.Map{"values": []any{int32(5), int32(-4)}, "empty": []any{}, "unset": nil}, map[string]any{"label": "first", "total": nil}}
	input.Tags["values"][0] = 99
	if !reflect.DeepEqual(want, conn.arguments) {
		t.Fatalf("got %#v, want %#v", conn.arguments, want)
	}
	if err := New(conn).StoreRecord(t.Context(), StoreRecordParams{}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual([]any{nil, nil}, conn.arguments) {
		t.Fatalf("SQL NULL became %#v", conn.arguments)
	}
}
