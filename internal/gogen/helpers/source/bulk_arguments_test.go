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

package source

import (
	"database/sql/driver"
	"math"
	"reflect"
	"strings"
	"testing"
	"unsafe"

	"github.com/stretchr/testify/require"
)

func TestBulkColumnsRetainTheExactConcreteValue(t *testing.T) {
	t.Parallel()
	type measurement float64
	rows := make([]measurement, 19)
	for i := range rows {
		rows[i] = measurement(math.Float64frombits(0x7ff8000000000000 + uint64(i)))
	}
	rows[0] = measurement(math.Copysign(0, -1))
	expected := append([]measurement(nil), rows...)
	args := make([]any, len(rows)*2)
	sglBulkColumn(args, rows, 1, 2, func(v measurement) measurement { return v })
	clear(rows)
	for i, want := range expected {
		require.Nil(t, args[2*i])
		value, ok := args[2*i+1].(measurement)
		require.True(t, ok)
		require.Equal(t, math.Float64bits(float64(want)), math.Float64bits(float64(value)))
		converted, err := driver.DefaultParameterConverter.ConvertValue(value)
		require.NoError(t, err)
		number, ok := converted.(float64)
		require.True(t, ok)
		require.Equal(t, math.Float64bits(float64(want)), math.Float64bits(number))
	}
}

func TestBulkStaticValues(t *testing.T) {
	t.Parallel()
	require.True(t, sglBulkStaticValues([]*int{nil, new(int)}))
	require.True(t, sglBulkStaticValues([]bool{false, true}))
	require.True(t, sglBulkStaticValues([]int8{-1, 127}))
	require.True(t, sglBulkStaticValues([]uint8{0, 255}))
	require.True(t, sglBulkStaticValues([]int64{0, 255}))
	require.False(t, sglBulkStaticValues([]int32{-1, 255}))
	require.False(t, sglBulkStaticValues([]int32{255, 256}))
	require.True(t, sglBulkStaticValues([]uint64{255}))
	require.False(t, sglBulkStaticValues([]uint64{256}))
	require.True(t, sglBulkStaticValues([]string{"", ""}))
	require.False(t, sglBulkStaticValues([]string{"", "a"}))
	require.True(t, sglBulkStaticValues([]float32{0, math.Float32frombits(255)}))
	require.False(t, sglBulkStaticValues([]float32{math.Float32frombits(256)}))
	require.True(t, sglBulkStaticValues([]float64{0, math.Float64frombits(255)}))
	require.False(t, sglBulkStaticValues([]float64{math.Copysign(0, -1)}))
	require.False(t, sglBulkStaticValues([]struct{}{{}}))
}

func TestBulkIntegerReaderVisitsEachRowOnce(t *testing.T) {
	t.Parallel()
	const count = 3*32 + 9
	rows := make([]int64, count)
	for i := range rows {
		rows[i] = int64(i) + 256
	}
	rows[0], rows[31], rows[32], rows[63] = 255, 0, -1, math.MinInt64
	want := append([]int64(nil), rows...)
	args := make([]any, 2*len(rows))
	next := 0
	sglBulkColumn(args, rows, 1, 2, func(value int64) int64 {
		require.Equal(t, want[next], value)
		next++
		return value
	})
	require.Equal(t, len(rows), next)
	clear(rows)
	for i, value := range want {
		require.Nil(t, args[2*i])
		require.Equal(t, value, args[2*i+1])
	}
}

func TestBulkPairPreservesConcreteTypesAndUnrelatedSlots(t *testing.T) {
	t.Parallel()
	type metres int64
	args := []any{"first", nil, nil, "last"}
	args[2], args[1] = sglBulkPair(metres(-1000), "copied")
	require.Equal(t, []any{"first", "copied", metres(-1000), "last"}, args)
	args[1], args[2] = sglBulkPair(metres(0), "copied")
	require.Equal(t, []any{"first", metres(0), "copied", "last"}, args)
}

func TestPreparedIntegerTextKeepsItsOriginalStorage(t *testing.T) {
	t.Parallel()
	type identifier int16
	type label string
	var memo sglBulkText
	for i, text := range []label{"alpha", "alpha", label(strings.Clone("alpha")), "", "beta"} {
		id := identifier(-1000 + i)
		number, boxed := sglBulkIntegerText(&memo, id, text)
		require.Equal(t, id, number)
		got, ok := boxed.(label)
		require.True(t, ok)
		require.Equal(t, text, got)
		require.True(t, unsafe.StringData(string(text)) == unsafe.StringData(string(got)))
	}
}

func TestPreparedIntegerTextRetainsChangedPairs(t *testing.T) {
	t.Parallel()
	type key int16
	type label string
	text := label(strings.Clone("replacement"))
	clone := label(strings.Clone("replacement"))
	inputs := []struct {
		id   key
		text label
	}{{-2, text}, {-1, text}, {256, clone}, {255, "cheap"}, {256, ""}, {256, text}}
	var memo sglBulkText
	var retained [6][2]any
	for index, input := range inputs {
		retained[index][0], retained[index][1] = sglBulkIntegerText(&memo, input.id, input.text)
	}
	for index, input := range inputs {
		require.Equal(t, input.id, retained[index][0])
		got, ok := retained[index][1].(label)
		require.True(t, ok)
		require.Equal(t, input.text, got)
		require.True(t, unsafe.StringData(string(input.text)) == unsafe.StringData(string(got)))
	}
}

func TestBulkInt64PageRetainsOnlyNumbersAndPreservesStringBacking(t *testing.T) {
	t.Parallel()
	page := sglBulkInt64Page{total: sglBulkPageWidth, deadline: sglBulkPageObservation}
	var memo sglBulkText
	var retained [sglBulkPageWarm + 2][2]any
	var inputs [len(retained)]string
	for i := range retained {
		inputs[i] = strings.Clone("same text, distinct storage")
		retained[i][0], retained[i][1] = sglBulkBindPage(&page, &memo, i, -int64(1000+i), inputs[i])
	}
	require.True(t, page.owned.IsValid())
	require.Equal(t, reflect.Array, page.owned.Kind())
	require.Equal(t, reflect.TypeFor[int64](), page.owned.Type().Elem())
	for i, values := range retained {
		require.Equal(t, -int64(1000+i), values[0])
		text, ok := values[1].(string)
		require.True(t, ok)
		require.True(t, unsafe.StringData(text) == unsafe.StringData(inputs[i]))
	}
}

func TestBulkInt64PageRetainsExtremesAcrossTheSignedBoundary(t *testing.T) {
	t.Parallel()
	for _, test := range []struct{ start, step int64 }{
		{math.MaxInt64 - sglBulkPageWarm - 4, 1},
		{math.MinInt64 + sglBulkPageWarm + 4, -1},
	} {
		page := sglBulkInt64Page{total: sglBulkPageWidth, deadline: sglBulkPageObservation}
		var memo sglBulkText
		var kept [2 * sglBulkPageWarm]any
		id := test.start
		for i := range kept {
			kept[i], _ = sglBulkBindPage(&page, &memo, i, id, "name")
			id += test.step
		}
		require.True(t, page.owned.IsValid())
		id = test.start
		for _, number := range kept {
			require.Equal(t, id, number)
			id += test.step
		}
	}
}
