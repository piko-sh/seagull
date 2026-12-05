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
	"math/big"
	"reflect"
	"testing"
	"time"

	"seagull.sh/seagull/internal/testkit/nullcheck"
)

func requireNullReadsAsPointer[T any](t *testing.T, source any) {
	t.Helper()
	nullcheck.RequireReadsLikeAPointer[T](t, func(target reflect.Value) error {
		return sglReadDriverValue(target, source)
	})
}

func TestScanDriverCompositeReadsANullValueAsItReadsAPointer(t *testing.T) {
	t.Parallel()

	moment := time.Date(2024, 3, 5, 10, 11, 12, 500, time.UTC)
	testCases := []struct {
		name string
		read func(t *testing.T)
	}{
		{name: "NULL", read: func(t *testing.T) { requireNullReadsAsPointer[scannedExact](t, nil) }},
		{name: "a decimal into a text unmarshaler", read: func(t *testing.T) { requireNullReadsAsPointer[scannedExact](t, decimal(150, 2)) }},
		{name: "a decimal into a scanner", read: func(t *testing.T) { requireNullReadsAsPointer[scannedAmount](t, decimal(150, 2)) }},
		{name: "a decimal into a string", read: func(t *testing.T) { requireNullReadsAsPointer[string](t, decimal(-5, 2)) }},
		{name: "a decimal into a float", read: func(t *testing.T) { requireNullReadsAsPointer[float64](t, decimal(25, 1)) }},
		{name: "an interval into a string", read: func(t *testing.T) {
			requireNullReadsAsPointer[string](t, sglDriverInterval{Days: 1, Months: 0, Micros: 5_400_000_000})
		}},
		{name: "a narrower integer", read: func(t *testing.T) { requireNullReadsAsPointer[int64](t, int32(3)) }},
		{name: "a narrower float", read: func(t *testing.T) { requireNullReadsAsPointer[float64](t, float32(0.5)) }},
		{name: "a string into a named string", read: func(t *testing.T) { requireNullReadsAsPointer[scannedMood](t, "calm") }},
		{name: "a time", read: func(t *testing.T) { requireNullReadsAsPointer[time.Time](t, moment) }},
		{name: "a big integer", read: func(t *testing.T) { requireNullReadsAsPointer[*big.Int](t, big.NewInt(7)) }},
		{name: "bytes into a scanner", read: func(t *testing.T) { requireNullReadsAsPointer[scannedIdentifier](t, []byte{1, 2, 3, 4}) }},
		{name: "a map into a JSON document", read: func(t *testing.T) { requireNullReadsAsPointer[scannedDocument](t, map[string]any{"a": 1.0}) }},
		{name: "a map into a struct", read: func(t *testing.T) {
			requireNullReadsAsPointer[scannedStop](t, map[string]any{"upper": int32(1), "at": moment})
		}},
		{name: "a list", read: func(t *testing.T) { requireNullReadsAsPointer[[]int32](t, []any{int32(1), int32(2)}) }},
		{name: "a value the target cannot hold", read: func(t *testing.T) { requireNullReadsAsPointer[int32](t, "not a number") }},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			testCase.read(t)
		})
	}
}
