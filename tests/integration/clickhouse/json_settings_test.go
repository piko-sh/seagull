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

//go:build integration

package clickhouse_test

import (
	"testing"

	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/tests/integration/internal/harness"
)

func TestNativeJSONOutputSettingPrecedence(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	_, dsn := harness.IsolatedDatabase(t, "clickhouse", testConnectionString)
	options, err := clickhouse.ParseDSN(dsn)
	require.NoError(t, err)
	native, err := clickhouse.Open(options)
	require.NoError(t, err)
	t.Cleanup(func() { _ = native.Close() })

	const setting = "output_format_native_use_flattened_dynamic_and_json_serialization"
	const query = "SELECT toUInt8(getSetting('" + setting + "')), toUInt64(getSetting('max_threads'))"
	const threads = uint64(3)
	ctx := clickhouse.Context(t.Context(), clickhouse.WithSettings(clickhouse.Settings{"max_threads": threads, setting: 0}))
	for _, tc := range []struct {
		name, tail string
		enabled    uint8
	}{
		{"context only", "", 0},
		{"setting before format", " SETTINGS " + setting + " = 1 FORMAT Native", 1},
		{"setting after format", " FORMAT Native SETTINGS " + setting + " = 1", 1},
		{"settings on both sides", " SETTINGS max_block_size = 4 FORMAT Native SETTINGS " + setting + " = 1", 1},
		{"quoted boolean", " SETTINGS `" + setting + "` = 'TrUe'", 1},
		{"last assignment enables", " SETTINGS " + setting + " = 0, " + setting + " = 1", 1},
		{"last assignment disables", " SETTINGS " + setting + " = 1, " + setting + " = 0", 0},
		{"disabled before format", " SETTINGS " + setting + " = 0 FORMAT Native SETTINGS " + setting + " = 1", 0},
		{"enabled before format", " SETTINGS " + setting + " = 1 FORMAT Native SETTINGS " + setting + " = 0", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var enabled uint8
			var maxThreads uint64
			require.NoError(t, native.QueryRow(ctx, query+tc.tail).Scan(&enabled, &maxThreads))
			require.Equal(t, tc.enabled, enabled)
			require.Equal(t, threads, maxThreads)
		})
	}
}
