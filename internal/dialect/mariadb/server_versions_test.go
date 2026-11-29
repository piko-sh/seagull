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

package mariadb

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/mysql"
	"seagull.sh/seagull/internal/sqlmodel"
)

func TestServerVersionDefaultsToTheNewestMariaDBRelease(t *testing.T) {
	t.Parallel()

	assert.Equal(t, dialect.ServerVersion{Major: 12, Minor: 3, Patch: 3}, New().Info().ServerVersion)
	assert.Equal(t, dialect.ServerVersion{Major: 11, Minor: 4, Patch: 0}, New(mysql.Options.WithServerVersion("11.4")).Info().ServerVersion)
	assert.Equal(t, dialect.BuiltinServerInfo("mariadb").Versions, New().Info().ServerVersions)
}

func TestAServerVersionMariaDBDoesNotSupportFailsEveryStatement(t *testing.T) {
	t.Parallel()

	for _, version := range []string{"8.4", "9.7", "11.3", "13.0"} {
		t.Run(version, func(t *testing.T) {
			t.Parallel()

			engine := New(mysql.Options.WithServerVersion(version))
			statements, err := engine.ParseStatements(t.Context(), "CREATE TABLE t (a INT);")
			require.NoError(t, err)
			_, err = engine.ApplyDDL(t.Context(), nil, statements[0])
			require.ErrorIs(t, err, dialect.ErrUnsupportedServerVersion)
			assert.ErrorContains(t, err, "mariadb: unsupported server version")
			assert.ErrorContains(t, err, "supported versions are 11.4 to 12.x")
		})
	}
}

func TestMariaDBKeepsItsOwnBehaviourInEveryRelease(t *testing.T) {
	t.Parallel()

	for _, version := range []string{"11.4", "12.3.3"} {
		t.Run(version, func(t *testing.T) {
			t.Parallel()

			engine := New(mysql.Options.WithServerVersion(version))
			functions := engine.BuiltinFunctions().Functions
			for _, name := range []string{"md5", "sha", "sha1"} {
				assert.NotEmpty(t, functions[name], "MariaDB has %s", name)
			}
			statements, err := engine.ParseStatements(t.Context(),
				"CREATE TABLE boats (id INT PRIMARY KEY, harbour INT REFERENCES harbours (id), external INT, library INT);")
			require.NoError(t, err)
			mutation, err := engine.ApplyDDL(t.Context(), nil, statements[0])
			require.NoError(t, err)
			assert.Empty(t, mutation.Notes)
			foreignKeys := 0
			table := mutation.CreatedTable()
			require.NotNil(t, table)
			for _, constraint := range table.Constraints {
				if constraint.Kind == sqlmodel.ConstraintForeignKey {
					foreignKeys++
				}
			}
			assert.Equal(t, 1, foreignKeys, "MariaDB keeps a column's foreign key")
		})
	}
}

func TestDerivedColumnListsFollowTheRelease(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		version string
		refused bool
	}{
		{version: "11.4", refused: true},
		{version: "11.7.2", refused: true},
		{version: "11.8", refused: false},
		{version: "12.3.3", refused: false},
	}
	for _, testCase := range testCases {
		t.Run(testCase.version, func(t *testing.T) {
			t.Parallel()

			engine := New(mysql.Options.WithServerVersion(testCase.version))
			assert.Equal(t, testCase.refused, engine.Info().ColumnLists.NoDerivedLists)
			statements, err := engine.ParseStatements(t.Context(), "SELECT d.x FROM (SELECT 1) AS d (x);")
			require.NoError(t, err)
			_, err = engine.AnalyseQuery(t.Context(), &sqlmodel.Catalogue{}, statements[0])
			assert.Equal(t, testCase.refused, err != nil, "analysing a derived column list: %v", err)
		})
	}
}
