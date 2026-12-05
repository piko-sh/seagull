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

package cockroachdb

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/postgres"
	"seagull.sh/seagull/internal/sqlmodel"
)

func TestCockroachDBServerVersionDefaultsToTheNewestRelease(t *testing.T) {
	t.Parallel()

	assert.Equal(t, dialect.ServerVersion{Major: 26, Minor: 4, Patch: 0}, New().Info().ServerVersion)
}

func TestCockroachDBServerVersionAcceptsItsReleasesAndRefusesOthers(t *testing.T) {
	t.Parallel()

	for _, version := range []string{"26.1", "26.4.0", "27.1"} {
		t.Run("accepts "+version, func(t *testing.T) {
			t.Parallel()

			engine := New(postgres.Options.WithServerVersion(version))
			want, err := dialect.ParseServerVersion(version)
			require.NoError(t, err)
			assert.Equal(t, want, engine.Info().ServerVersion)
			statements, err := engine.ParseStatements(t.Context(), "SELECT 1;")
			require.NoError(t, err)
			_, err = engine.AnalyseQuery(t.Context(), nil, statements[0])
			require.NoError(t, err)
		})
	}
	for _, version := range []string{"25.4", "18", "v26.4"} {
		t.Run("refuses "+version, func(t *testing.T) {
			t.Parallel()

			engine := New(postgres.Options.WithServerVersion(version))
			statements, err := engine.ParseStatements(t.Context(), "SELECT 1;")
			require.NoError(t, err)
			_, err = engine.AnalyseQuery(t.Context(), nil, statements[0])
			require.ErrorIs(t, err, dialect.ErrUnsupportedServerVersion)
			assert.ErrorContains(t, err, "cockroachdb: unsupported server version")
			assert.ErrorContains(t, err, "supported versions are 26.0 or later")
		})
	}
}

func TestQualifiedTypeCommentKindsOnTheObservedCockroachDBRelease(t *testing.T) {
	t.Parallel()

	require.True(t, New().Info().DDL.CheckQualifiedTypeCommentKind)
	for _, testCase := range []struct {
		version string
		checked bool
	}{
		{"26.0", false}, {"26.3", false}, {"26.4", true}, {"26.4.0", true},
		{"26.4.1", false}, {"26.5", false}, {"27.1", false},
	} {
		t.Run(testCase.version, func(t *testing.T) {
			t.Parallel()

			info := New(postgres.Options.WithServerVersion(testCase.version)).Info()
			assert.Equal(t, testCase.checked, info.DDL.CheckQualifiedTypeCommentKind)
			assert.Equal(t, testCase.checked, info.DDL.ProtectsEnumArrayNames)
			if testCase.checked {
				assert.Equal(t, "integer", info.DDL.EnumCommentIdentifierAlias)
				assert.Equal(t, sqlmodel.TableName{Schema: "pg_catalog", Name: "integer"}, info.DDL.RequiredStoredType)
				assert.Equal(t, "pg_catalog", info.DDL.ReadOnlyEnumSchema)
				assert.Equal(t, "_int4", info.DDL.ProtectedCatalogTypeArray)
			} else {
				assert.Empty(t, info.DDL.EnumCommentIdentifierAlias)
				assert.Empty(t, info.DDL.RequiredStoredType)
				assert.Empty(t, info.DDL.ReadOnlyEnumSchema)
				assert.Empty(t, info.DDL.ProtectedCatalogTypeArray)
			}
			assert.Equal(t, testCase.checked, info.DDL.TypeCommentsUseSessionPath)
			assert.Equal(t, testCase.checked, info.DDL.RefusesRecordColumns)
			var owners dialect.RowTypeRelations
			if testCase.checked {
				owners = dialect.TableRowType | dialect.ViewRowType | dialect.MaterializedViewRowType
			}
			assert.Equal(t, owners, info.DDL.RelationRowTypes)
		})
	}
}
