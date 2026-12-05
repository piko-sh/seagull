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
	"math"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPositionalFloatPreservesExactTextAndNulls(t *testing.T) {
	t.Parallel()
	scalar, list := testShape(t, "f"), testShape(t, "[f]")
	minimum := math.SmallestNonzeroFloat64
	require.Equal(t, "1", sglClickHouseFloatValue(minimum, scalar, false))
	require.Equal(t, "1", sglClickHouseFloatValue(&minimum, scalar, false))
	require.Equal(t, "NULL", sglClickHouseFloatValue((*float64)(nil), scalar, false))
	require.Equal(t, "[1,9223372036854775809]", sglClickHouseFloatValue([]float64{minimum, -minimum}, list, false))
	require.Equal(t, "[NULL,1]", sglClickHouseFloatValue([]*float64{nil, &minimum}, list, false))
	require.Equal(t, "[]", sglClickHouseFloatValue([]float64(nil), list, false))
}

func TestFloatWireEncodingPreservesAllIEEEBits(t *testing.T) {
	t.Parallel()
	scalar := testShape(t, "f")
	for _, bits := range []uint64{0, 1, 1 << 63, 1<<63 | 1, 0x7fefffffffffffff, 0x7ff0000000000000, 0xfff0000000000000, 0x7ff8000000000001} {
		value := math.Float64frombits(bits)
		require.Equal(t, strconv.FormatUint(bits, 10), sglClickHouseFloatValue(value, scalar, false))
		require.Equal(t, sglClickHouseVerbatim(strconv.FormatUint(bits, 10)), sglClickHouseFloatValue(value, scalar, true))
	}
	require.Equal(t, "NULL", sglClickHouseFloatValue((*float64)(nil), scalar, true))
}

func TestFloat32WirePreservesSignallingNaNPayloads(t *testing.T) {
	t.Parallel()
	type temperature float32
	scalar, list := testShape(t, "F"), testShape(t, "[F]")
	for _, bits := range []uint32{0, 1, 1 << 31, 0x7f800001, 0x7fa12345, 0xff800123, 0x7fc00123, 0x7f800000, 0xff800000} {
		value := math.Float32frombits(bits)
		want := strconv.FormatUint(uint64(bits), 10)
		require.Equal(t, want, sglClickHouseFloatValue(value, scalar, false))
		require.Equal(t, sglClickHouseVerbatim(want), sglClickHouseFloatValue(temperature(value), scalar, true))
		require.Equal(t, "["+want+",NULL]", sglClickHouseFloatValue([]*float32{&value, nil}, list, false))
	}
}
