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
	"encoding/json"
	"math/big"
	"net"
	"net/netip"
	"reflect"
	"testing"
	"time"

	"seagull.sh/seagull/internal/testkit/nullcheck"
)

func requireNullReadsAsPointer[T any](t *testing.T, source any) {
	t.Helper()
	nullcheck.RequireReadsLikeAPointer[T](t, func(target reflect.Value) error {
		return sglReadNativeValue(target, source)
	})
}

func TestScanNativeCompositeReadsANullValueAsItReadsAPointer(t *testing.T) {
	t.Parallel()

	moment := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)
	testCases := []struct {
		name string
		read func(t *testing.T)
	}{
		{name: "NULL", read: func(t *testing.T) { requireNullReadsAsPointer[netip.Addr](t, nil) }},
		{name: "a string into a named string", read: func(t *testing.T) { requireNullReadsAsPointer[overrideLabel](t, "gull") }},
		{name: "a string into a named byte slice", read: func(t *testing.T) { requireNullReadsAsPointer[overrideBlob](t, "gull") }},
		{name: "a string into json.RawMessage", read: func(t *testing.T) { requireNullReadsAsPointer[json.RawMessage](t, `{"n":1}`) }},
		{name: "an integer into a narrower integer", read: func(t *testing.T) { requireNullReadsAsPointer[int32](t, int64(7)) }},
		{name: "a float into a named float", read: func(t *testing.T) { requireNullReadsAsPointer[overrideRatio](t, 2.5) }},
		{name: "a boolean into a named boolean", read: func(t *testing.T) { requireNullReadsAsPointer[overrideFlag](t, true) }},
		{name: "an address into netip.Addr", read: func(t *testing.T) { requireNullReadsAsPointer[netip.Addr](t, net.IP{10, 0, 0, 1}) }},
		{name: "an address into a named string", read: func(t *testing.T) { requireNullReadsAsPointer[json.Number](t, net.IP{10, 0, 0, 1}) }},
		{name: "text into a type that reads text", read: func(t *testing.T) { requireNullReadsAsPointer[netip.Addr](t, "10.0.0.1") }},
		{name: "a time", read: func(t *testing.T) { requireNullReadsAsPointer[time.Time](t, moment) }},
		{name: "a big integer", read: func(t *testing.T) { requireNullReadsAsPointer[*big.Int](t, *big.NewInt(5)) }},
		{name: "a map into a named tuple", read: func(t *testing.T) {
			requireNullReadsAsPointer[compositesPair](t, map[string]any{"a": uint8(1), "b": "x"})
		}},
		{name: "a list of strings into a list of named strings", read: func(t *testing.T) {
			requireNullReadsAsPointer[[]overrideLabel](t, []string{"a", "b"})
		}},
		{name: "a pointer the driver fills", read: func(t *testing.T) { requireNullReadsAsPointer[string](t, new("x")) }},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			testCase.read(t)
		})
	}
}
