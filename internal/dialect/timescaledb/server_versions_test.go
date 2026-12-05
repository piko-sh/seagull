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

package timescaledb_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/postgres"
	"seagull.sh/seagull/internal/dialect/timescaledb"
)

func TestTimescaleDBServerVersionDefaultsToTheNewestRelease(t *testing.T) {
	t.Parallel()

	assert.Equal(t, dialect.ServerVersion{Major: 18, Minor: 0, Patch: 0}, timescaledb.New().Info().ServerVersion)
}

func TestTimescaleDBServerVersionAcceptsItsReleasesAndRefusesOthers(t *testing.T) {
	t.Parallel()

	for _, version := range []string{"15", "17.2", "18.6"} {
		t.Run("accepts "+version, func(t *testing.T) {
			t.Parallel()

			engine := timescaledb.New(postgres.Options.WithServerVersion(version))
			want, err := dialect.ParseServerVersion(version)
			require.NoError(t, err)
			assert.Equal(t, want, engine.Info().ServerVersion)
			statements, err := engine.ParseStatements(t.Context(), "SELECT 1;")
			require.NoError(t, err)
			_, err = engine.AnalyseQuery(t.Context(), nil, statements[0])
			require.NoError(t, err)
		})
	}
	for _, version := range []string{"14", "19", "2.32"} {
		t.Run("refuses "+version, func(t *testing.T) {
			t.Parallel()

			engine := timescaledb.New(postgres.Options.WithServerVersion(version))
			statements, err := engine.ParseStatements(t.Context(), "SELECT 1;")
			require.NoError(t, err)
			_, err = engine.AnalyseQuery(t.Context(), nil, statements[0])
			require.ErrorIs(t, err, dialect.ErrUnsupportedServerVersion)
			assert.ErrorContains(t, err, "timescaledb: unsupported server version")
			assert.ErrorContains(t, err, "supported versions are 15.0 to 18.x")
		})
	}
}
