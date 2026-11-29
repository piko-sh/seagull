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
	"slices"
	"strconv"
	"strings"
	"testing"
)

type listRecorder struct {
	DBTX
	sql  string
	args []any
	stop error
}

func (rec *listRecorder) QueryContext(_ context.Context, query string, args ...any) (*sql.Rows, error) {
	rec.sql, rec.args = query, args
	return nil, rec.stop
}

func TestExpandedIDsOwnTheirValues(t *testing.T) {
	for _, n := range []int{0, 1, 7, 8, 9, 31, 32, 33, 100, 65535} {
		t.Run(strconv.Itoa(n), func(t *testing.T) {
			rec := &listRecorder{stop: errors.New("recorded")}
			q := New(rec)
			ids := runtimeIDs(n)
			want := slices.Clone(ids)
			direct := "SELECT id, name, age FROM users WHERE id " + mysqlListPredicate("IN", n, ",") + " ORDER BY id;"
			_, err := q.ListUsersByIDs(t.Context(), ListUsersByIDsParams{IDs: ids})
			if !errors.Is(err, rec.stop) || rec.sql != direct {
				t.Fatalf("unexpected direct query %q, error %v", rec.sql, err)
			}
			retained := rec.args
			for _, op := range []string{"IN", "NOT IN"} {
				copy(ids, want)
				builder := q.SearchUsers().Where("id", op, ids)
				for i := range ids {
					ids[i] = -75
				}
				query := "SELECT id, name, age FROM users WHERE " + "`users`.`id` " + mysqlListPredicate(op, n, ", ") + ";"
				for range 2 {
					_, err = builder.All(t.Context())
					if !errors.Is(err, rec.stop) || rec.sql != query {
						t.Fatalf("unexpected builder query %q, error %v", rec.sql, err)
					}
					checkIDs(t, rec.args, want)
				}
			}
			checkIDs(t, retained, want)
		})
	}
}

func mysqlListPredicate(op string, n int, separator string) string {
	if n == 0 {
		return op + " (SELECT NULL FROM DUAL WHERE FALSE)"
	}
	return op + " (?" + strings.Repeat(separator+"?", n-1) + ")"
}

func checkIDs(t *testing.T, args []any, ids []int64) {
	t.Helper()
	if len(args) != len(ids) {
		t.Fatalf("got %d arguments, want %d", len(args), len(ids))
	}
	for i, id := range ids {
		if args[i] != id {
			t.Fatalf("argument %d is %T(%v), want int64(%d)", i, args[i], args[i], id)
		}
	}
}

func TestExpandedListsKeepBorrowedArgumentsAndRefuseOversizedInputs(t *testing.T) {
	rec := &listRecorder{stop: errors.New("recorded")}
	q := New(rec)
	ids := runtimeIDs(65536)
	_, err := q.ListUsersByIDs(t.Context(), ListUsersByIDsParams{IDs: ids})
	if !errors.Is(err, ErrSglTooManyBindVariables) || rec.sql != "" {
		t.Fatalf("direct bind limit: %v", err)
	}
	_, err = q.SearchUsers().Where("id", "NOT IN", ids).All(t.Context())
	if !errors.Is(err, ErrSglTooManyBindVariables) || rec.sql != "" {
		t.Fatalf("builder bind limit: %v", err)
	}
	borrowed := []any{int64(1001), int64(1002)}
	builder := q.SearchUsers().Where("id", "IN", borrowed)
	for _, id := range []int64{1001, -777} {
		borrowed[0] = id
		_, err = builder.All(t.Context())
		if !errors.Is(err, rec.stop) {
			t.Fatal(err)
		}
		checkIDs(t, rec.args, []int64{id, 1002})
	}
}
