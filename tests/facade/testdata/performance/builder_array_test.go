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
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestBuilderArrayArguments(t *testing.T) {
	q := new(Queries)
	ids := []int64{1, 3}
	builder := q.SearchUsers().Where("id", "IN", ids).Where("age", ">", int32(2)).Where("id", "NOT IN", []int32{4, 5})
	ids[0] = 99
	for range 2 {
		sql, args, err := builder.buildQuery()
		if err != nil || !strings.Contains(sql, "= ANY($1)") || !strings.Contains(sql, "> $2") || !strings.Contains(sql, "<> ALL($3)") || len(args) != 3 {
			t.Fatalf("typed conditions: %s, %#v, %v", sql, args, err)
		}
		switch arg := args[0].(type) {
		case []int64:
			if !reflect.DeepEqual(arg, []int64{1, 3}) || !reflect.DeepEqual(args[2], []int32{4, 5}) {
				t.Fatal(args)
			}
			arg[0] = -1
		case string:
			if arg != "{1,3}" || args[2] != "{4,5}" {
				t.Fatal(args)
			}
		default:
			t.Fatalf("array type %T", arg)
		}
	}
	for _, test := range []struct {
		column string
		value  any
		count  int
	}{
		{"name", []string{"x", "y"}, 2}, {"id", []any{1, nil}, 2}, {"id", []bool{true, false}, 2},
		{"id", []byte("ab"), 1}, {"id", []int64(nil), 0}, {"id", []int64{}, 0},
		{"(id)::TEXT", []int64{1, 2}, 2},
	} {
		sql, args, err := q.SearchUsers().Where(test.column, "NOT IN", test.value).buildQuery()
		if err != nil || len(args) != test.count || (test.count > 0 && strings.Contains(sql, "<> ALL")) {
			t.Fatalf("%s %#v: %s, %#v, %v", test.column, test.value, sql, args, err)
		}
	}
	_, _, err := q.SearchUsers().Where("unknown", "IN", []int64{1, 2}).buildQuery()
	if !errors.Is(err, ErrSglUnknownColumn) {
		t.Fatal(err)
	}
}

func TestBuilderReadsCurrentBoxedListElements(t *testing.T) {
	queries := new(Queries)
	ids := []any{int64(1), int64(3)}
	first := queries.SearchUsers().Where("id", "IN", ids)
	second := queries.SearchUsers().Where("id", "NOT IN", ids)
	for _, value := range []int64{5, 7} {
		ids[0] = value
		for _, builder := range []func() (string, []any, error){first.buildQuery, second.buildQuery} {
			_, args, err := builder()
			want := []any{value, int64(3)}
			if err != nil || !reflect.DeepEqual(args, want) {
				t.Fatalf("Where bound %v after caller set ids[0] to %d, want %v (error %v)", args, value, want, err)
			}
		}
	}
}
