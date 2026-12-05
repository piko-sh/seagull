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

package clickhouse

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/dialect"
)

func TestClickHouseServerVersionDefaultsToTheNewestRelease(t *testing.T) {
	t.Parallel()

	assert.Equal(t, dialect.ServerVersion{Major: 26, Minor: 8, Patch: 0}, New().Info().ServerVersion)
}

func TestClickHouseServerVersionAcceptsItsReleasesAndRefusesOthers(t *testing.T) {
	t.Parallel()

	for _, version := range []string{"26.3", "26.8.39", "27.1"} {
		t.Run("accepts "+version, func(t *testing.T) {
			t.Parallel()

			engine := New(Options.WithServerVersion(version))
			want, err := dialect.ParseServerVersion(version)
			require.NoError(t, err)
			assert.Equal(t, want, engine.Info().ServerVersion)
			statements, err := engine.ParseStatements(t.Context(), "SELECT 1;")
			require.NoError(t, err)
			_, err = engine.AnalyseQuery(t.Context(), nil, statements[0])
			require.NoError(t, err)
		})
	}
	for _, version := range []string{"25.8", "26.8.39.19", "latest"} {
		t.Run("refuses "+version, func(t *testing.T) {
			t.Parallel()

			engine := New(Options.WithServerVersion(version))
			statements, err := engine.ParseStatements(t.Context(), "SELECT 1;")
			require.NoError(t, err)
			_, err = engine.AnalyseQuery(t.Context(), nil, statements[0])
			require.ErrorIs(t, err, dialect.ErrUnsupportedServerVersion)
			assert.ErrorContains(t, err, "clickhouse: unsupported server version")
			assert.ErrorContains(t, err, "supported versions are 26.0 or later")
		})
	}
}
