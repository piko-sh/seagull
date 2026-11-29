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
	"bytes"
	"context"
	"encoding/json"
	"math"
	"strings"
	"testing"

	"github.com/ClickHouse/clickhouse-go/v2/lib/chcol"
)

func clickHouseForms() mockForms {
	document := chcol.NewJSON()
	document.SetValueAtPath("name", "Alice")
	document.SetValueAtPath("score", int64(42))
	return mockForms{
		text:    textValue,
		integer: func(integer int64) any { return int32(integer) },
		nullable: func(value any) any {
			switch present := value.(type) {
			case string:
				return &present
			case int32:
				return &present
			default:
				return value
			}
		},
		document:   document,
		count:      uint64(runtimeOlderUsers),
		tags:       []string{"a", "b", "c"},
		attributes: map[string]int32{"x": 1, "y": 2},
	}
}

func clickHouseCases(queries *Queries) []runtimeCase {
	return append(standardCases(queries), runtimeCase{name: "Collections100", rows: runtimeUserCount, run: func(ctx context.Context) error {
		rows, err := queries.ListCollections(ctx)
		return expectRows("ListCollections", len(rows), runtimeUserCount, err)
	}})
}

func TestClickHouseDocumentBytes(t *testing.T) {
	cases := []map[string]any{
		{}, {"name": "Alice", "score": int64(42)},
		{"a.x": true, "a-.y": uint64(99), "a.z.n": float32(1.25), "a_.a": nil, "x": chcol.NewVariant("text")},
		{"a.b": chcol.NewVariant(nil), "a.c": nil, "a.d": chcol.NewVariantWithType(uint16(5), "UInt16")},
		{"": "empty", ".a": 3, "a.b": 5, "a": "conflicting leaf", "a.b.x": 1},
		{"unicode": "«<&>\u2028\u2029", "bad\xff": string([]byte{0xfe, 0x10, 0x7f}), "quote": "a\"b"},
		{"exponent": float64(1e-30), "infinity": math.Inf(1)}, {"raw": json.RawMessage(`{"value":"<"}`)},
		{strings.Repeat("deep.", 40) + "key": "ok"}, {"unsupported": make(chan int)},
	}
	for _, paths := range cases {
		document := chcol.NewJSON()
		for path, leaf := range paths {
			document.SetValueAtPath(path, leaf)
		}
		want, expectedErr := json.Marshal(document)
		got, err := sglClickHouseMarshal(document)
		if expectedErr != nil {
			if err == nil || err.Error() != expectedErr.Error() {
				t.Fatalf("expected %v, got %v", expectedErr, err)
			}
			continue
		}
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("encoded %v as %s, want %s, error %v", paths, got, want, err)
		}
		var scanned JSON
		if err := scanned.Scan(document); err != nil || !bytes.Equal(scanned, want) {
			t.Fatalf("scanned %s, want %s, error %v", scanned, want, err)
		}
	}
}

type clickHouseDocumentCodec struct{ source any }

func (codec *clickHouseDocumentCodec) Marshal(value any) ([]byte, error) {
	codec.source = value
	return []byte(`{"custom":true}`), nil
}

func (*clickHouseDocumentCodec) Unmarshal(data []byte, value any) error {
	return json.Unmarshal(data, value)
}

func TestClickHouseDocumentCodecPrecedence(t *testing.T) {
	document := chcol.NewJSON()
	document.SetValueAtPath("item", "hello")
	codec := &clickHouseDocumentCodec{}
	SetJSONCodec(codec)
	t.Cleanup(func() { SetJSONCodec(nil) })
	var scanned JSON
	if err := scanned.Scan(document); err != nil || codec.source != document || string(scanned) != `{"custom":true}` {
		t.Fatalf("configured codec received %T and returned %s, error %v", codec.source, scanned, err)
	}
}
