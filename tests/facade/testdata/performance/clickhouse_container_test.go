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

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
)

type capturedContainer struct {
	DBTX
	arguments []any
}

func (c *capturedContainer) Exec(_ context.Context, _ string, args ...any) error {
	c.arguments = args
	return nil
}

func TestContainerArguments(t *testing.T) {
	number := int32(-9)
	conn := &capturedContainer{}
	args := StoreRecordParams{Tags: map[string][]*int32{"z": {}, "a'": {nil, &number}}, Payload: RecordsPayload{Label: "a\nb", Total: 5}}
	if err := New(conn).StoreRecord(t.Context(), args); err != nil {
		t.Fatal(err)
	}
	expected := []struct{ name, text string }{{"p_tags", `{'a\'':[NULL,-9],'z':[]}`}, {"p_payload", `('a\nb', 5)`}}
	if len(conn.arguments) != len(expected) {
		t.Fatalf("got %d arguments", len(conn.arguments))
	}
	for i, want := range expected {
		named, ok := conn.arguments[i].(driver.NamedValue)
		if !ok || named.Name != want.name {
			t.Fatalf("argument %d was %#v", i, conn.arguments[i])
		}
		text, ok := named.Value.(fmt.Stringer)
		if !ok || text.String() != want.text {
			t.Fatalf("%s was %T %v; want %s", want.name, named.Value, named.Value, want.text)
		}
	}
}
