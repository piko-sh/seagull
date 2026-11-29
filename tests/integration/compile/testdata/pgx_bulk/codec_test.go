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

package generated

import (
	"bytes"
	"context"
	"math"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

type bulkRecorder struct {
	DBTX
	queue func(*pgx.Batch)
	row   func(int, []any)
}

type bulkResults struct{ pgx.BatchResults }

func (bulkResults) Exec() (pgconn.CommandTag, error) { return pgconn.NewCommandTag("INSERT 0 1"), nil }
func (bulkResults) Close() error                     { return nil }

func (r *bulkRecorder) SendBatch(_ context.Context, batch *pgx.Batch) pgx.BatchResults {
	r.queue(batch)
	return bulkResults{}
}

func (r *bulkRecorder) CopyFrom(_ context.Context, _ pgx.Identifier, _ []string, source pgx.CopyFromSource) (int64, error) {
	var count int
	for source.Next() {
		args, err := source.Values()
		if err != nil {
			return int64(count), err
		}
		r.row(count, args)
		count++
	}
	return int64(count), source.Err()
}

func counter(i int) AddCountersParams {
	return AddCountersParams{ID: int64(i + 512), Label: "O'Brien\\☃", Small: math.MinInt16, Tally: math.MaxInt32, Ratio: math.Copysign(0, -1), Single: 0.1, Large: math.MaxInt64}
}

func checkBulkValues(t *testing.T, original AddCountersParams, got []any) {
	t.Helper()
	values := []any{original.ID, original.Label, original.Small, original.Tally, original.Ratio, original.Single, original.Large}
	oids := []uint32{pgtype.Int8OID, pgtype.TextOID, pgtype.Int2OID, pgtype.Int4OID, pgtype.Float8OID, pgtype.Float4OID, pgtype.Int8OID}
	if len(got) != len(values) {
		t.Fatalf("argument count %d", len(got))
	}
	if _, ok := got[0].(*pgtype.Int8); !ok {
		t.Fatalf("int8 backing %T", got[0])
	}
	if _, ok := got[1].(*pgtype.Text); !ok {
		t.Fatalf("text backing %T", got[1])
	}
	if _, ok := got[2].(*pgtype.Int2); !ok {
		t.Fatalf("int2 backing %T", got[2])
	}
	if _, ok := got[3].(*pgtype.Int4); !ok {
		t.Fatalf("int4 backing %T", got[3])
	}
	if _, ok := got[4].(*pgtype.Float8); !ok {
		t.Fatalf("float8 backing %T", got[4])
	}
	if got[5] != original.Single || got[6] != original.Large {
		t.Fatalf("fallbacks %#v", got[5:])
	}
	m := pgtype.NewMap()
	for i, value := range values {
		for _, encoding := range []struct {
			oid    uint32
			format int16
		}{{oids[i], pgtype.BinaryFormatCode}, {oids[i], pgtype.TextFormatCode}, {0, pgtype.TextFormatCode}} {
			want, err := m.Encode(encoding.oid, encoding.format, value, []byte{})
			if err != nil {
				t.Fatalf("control %v %T: %v", encoding, value, err)
			}
			actual, err := m.Encode(encoding.oid, encoding.format, got[i], []byte{})
			if err != nil || (actual == nil) != (want == nil) || !bytes.Equal(actual, want) {
				t.Fatalf("%v %T %q want %q: %v", encoding, got[i], actual, want, err)
			}
		}
	}
	var want, actual pgx.ExtendedQueryBuilder
	desc := &pgconn.StatementDescription{ParamOIDs: oids}
	if err := want.Build(m, desc, values); err != nil {
		t.Fatal(err)
	}
	if err := actual.Build(m, desc, got); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(want.ParamFormats, actual.ParamFormats) || !slices.EqualFunc(want.ParamValues, actual.ParamValues, bytes.Equal) {
		t.Fatal("prepared statement wire parameters changed")
	}
}

func TestBulkValuesSurviveEveryQueueAndUseThePinnedCodecs(t *testing.T) {
	recorder := &bulkRecorder{}
	q := New(recorder)
	const columns = 7
	const width = 65535 / columns
	input := make([]AddCountersParams, width+1)
	for i := range input {
		input[i] = counter(i)
	}
	recorder.queue = func(batch *pgx.Batch) {
		clear(input)
		if len(batch.QueuedQueries) != 2 {
			t.Fatalf("queued %d chunks", len(batch.QueuedQueries))
		}
		first, last := batch.QueuedQueries[0], batch.QueuedQueries[1]
		if len(first.Arguments) != width*columns || len(last.Arguments) != columns {
			t.Fatalf("chunk widths %d %d", len(first.Arguments), len(last.Arguments))
		}
		checkBulkValues(t, counter(0), first.Arguments[:columns])
		checkBulkValues(t, counter(width-1), first.Arguments[(width-1)*columns:])
		checkBulkValues(t, counter(width), last.Arguments)
	}
	if err := q.AddCounters(t.Context(), input); err != nil {
		t.Fatal(err)
	}
	upsert := []UpsertCountersParams{UpsertCountersParams(counter(0)), UpsertCountersParams(counter(1))}
	recorder.queue = func(batch *pgx.Batch) {
		clear(upsert)
		if len(batch.QueuedQueries) != 2 {
			t.Fatalf("queued %d upserts", len(batch.QueuedQueries))
		}
		for i, query := range batch.QueuedQueries {
			checkBulkValues(t, counter(i), query.Arguments)
		}
	}
	if err := q.UpsertCounters(t.Context(), upsert); err != nil {
		t.Fatal(err)
	}
	copyRows := []CopyCountersParams{CopyCountersParams(counter(0)), CopyCountersParams(counter(1))}
	var first *pgtype.Int8
	recorder.row = func(i int, args []any) {
		checkBulkValues(t, counter(i), args)
		slot := args[0].(*pgtype.Int8)
		if first != nil && slot != first {
			t.Fatal("COPY allocated another row of codecs")
		}
		first = slot
	}
	count, err := q.CopyCounters(t.Context(), copyRows)
	if err != nil || count != 2 {
		t.Fatalf("copy count %d: %v", count, err)
	}
}

func TestUnsignedFallbackKeepsSizeAndFloat4KeepsSimpleText(t *testing.T) {
	recorder := &bulkRecorder{}
	row := counter(0)
	row.Large = math.MaxUint64
	recorder.queue = func(batch *pgx.Batch) {
		args := batch.QueuedQueries[0].Arguments
		if args[6] != uint64(math.MaxUint64) {
			t.Fatalf("high bit lost in %T", args[6])
		}
		m := pgtype.NewMap()
		_, overflow := m.Encode(pgtype.Int8OID, pgtype.BinaryFormatCode, args[6], nil)
		if overflow == nil {
			t.Fatal("out-of-range bigint was accepted")
		}
		value, err := m.Encode(0, pgtype.TextFormatCode, args[6], nil)
		if err != nil || string(value) != "18446744073709551615" {
			t.Fatalf("unsigned simple form %q: %v", value, err)
		}
		value, err = m.Encode(0, pgtype.TextFormatCode, args[5], nil)
		if err != nil || string(value) != "0.1" {
			t.Fatalf("float4 simple form %q: %v", value, err)
		}
	}
	if err := New(recorder).AddCounters(t.Context(), []AddCountersParams{row}); err != nil {
		t.Fatal(err)
	}
}
