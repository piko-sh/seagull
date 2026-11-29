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

package mysql

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/sqlmodel"
)

func foreignKeysOf(mutation *ast.SchemaChange) []sqlmodel.Constraint {
	var foreignKeys []sqlmodel.Constraint
	for _, each := range append([]*ast.SchemaChange{mutation}, mutation.AdditionalMutations...) {
		var constraints []sqlmodel.Constraint
		switch op := each.Op.(type) {
		case *ast.CreateTable:
			constraints = op.Constraints
		case *ast.AddConstraint:
			constraints = op.Constraints
		}
		for _, constraint := range constraints {
			if constraint.Kind == sqlmodel.ConstraintForeignKey {
				foreignKeys = append(foreignKeys, constraint)
			}
		}
	}
	return foreignKeys
}

func TestServerVersionDefaultsToTheNewestMySQLRelease(t *testing.T) {
	t.Parallel()

	assert.Equal(t, dialect.ServerVersion{Major: 9, Minor: 7, Patch: 4}, New().Info().ServerVersion)
	assert.Equal(t, dialect.ServerVersion{Major: 9, Minor: 7, Patch: 4}, New(Options.WithServerVersion("")).Info().ServerVersion)
	assert.Equal(t, dialect.ServerVersion{Major: 8, Minor: 4, Patch: 0}, New(Options.WithServerVersion("8.4")).Info().ServerVersion)
	assert.Equal(t, dialect.ServerVersion{Major: 9, Minor: 1, Patch: 0}, New(Options.WithServerVersion("9.1")).Info().ServerVersion)
	assert.Equal(t, dialect.BuiltinServerInfo("mysql").Versions, New().Info().ServerVersions)
}

func TestAServerVersionMySQLDoesNotSupportFailsEveryStatement(t *testing.T) {
	t.Parallel()

	for _, version := range []string{"8.0", "8.3.9", "10.0", "latest", "8.4-log"} {
		t.Run(version, func(t *testing.T) {
			t.Parallel()

			engine := New(Options.WithServerVersion(version))
			assert.Equal(t, engine.Info().ServerVersions.Default, engine.Info().ServerVersion, "Info still reports a release")
			_, applyError := applyWith(t, engine, "CREATE TABLE t (a INT);")
			require.ErrorIs(t, applyError, dialect.ErrUnsupportedServerVersion)
			assert.ErrorContains(t, applyError, "mysql: unsupported server version")
			assert.ErrorContains(t, applyError, "supported versions are 8.4 to 9.x")
			_, analyseError := analyseWith(t, engine, "SELECT 1")
			require.ErrorIs(t, analyseError, dialect.ErrUnsupportedServerVersion)
		})
	}
}

func TestMySQL84IgnoresAColumnsReferencesClauseAndWarns(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name       string
		sql        string
		clause     string
		suggestion string
	}{
		{
			name:       "in CREATE TABLE",
			sql:        "CREATE TABLE boats (id INT PRIMARY KEY, harbour INT REFERENCES harbours (id) ON DELETE CASCADE);",
			clause:     "REFERENCES harbours (id) ON DELETE CASCADE",
			suggestion: "FOREIGN KEY (harbour) REFERENCES harbours (id)",
		},
		{
			name:       "without the referenced columns",
			sql:        "CREATE TABLE boats (id INT PRIMARY KEY, home INT CHECK (home > 0) REFERENCES harbours);",
			clause:     "REFERENCES harbours",
			suggestion: "FOREIGN KEY (home) REFERENCES harbours (...), listing the referenced columns",
		},
		{
			name:       "in ADD COLUMN",
			sql:        "ALTER TABLE boats ADD COLUMN winter INT REFERENCES harbours (id) AFTER id;",
			clause:     "REFERENCES harbours (id)",
			suggestion: "FOREIGN KEY (winter) REFERENCES harbours (id)",
		},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			mutation, err := applyWith(t, New(Options.WithServerVersion("8.4")), testCase.sql)
			require.NoError(t, err)
			assert.Empty(t, foreignKeysOf(mutation), "MySQL 8.4 creates no foreign key")
			require.Len(t, mutation.Notes, 1)
			note := mutation.Notes[0]
			assert.Contains(t, note.Message, "MySQL 8.4 ignores a REFERENCES clause in a column definition")
			assert.Contains(t, note.Message, testCase.suggestion)
			assert.Equal(t, testCase.clause, testCase.sql[note.Span.Start:note.Span.End])

			kept, err := applyWith(t, New(), testCase.sql)
			require.NoError(t, err)
			assert.Len(t, foreignKeysOf(kept), 1, "MySQL 9 keeps the foreign key")
			assert.Empty(t, kept.Notes)
		})
	}
}

func TestMySQL84KeepsAForeignKeyTableConstraintButNeedsItsReferencedColumns(t *testing.T) {
	t.Parallel()

	listed := "CREATE TABLE berths (id INT PRIMARY KEY, harbour INT, FOREIGN KEY (harbour) REFERENCES harbours (id));"
	unlisted := "CREATE TABLE berths (id INT PRIMARY KEY, harbour INT, FOREIGN KEY (harbour) REFERENCES harbours);"
	added := "ALTER TABLE berths ADD CONSTRAINT berth_harbour FOREIGN KEY (harbour) REFERENCES harbours ON DELETE CASCADE;"

	mysql84 := New(Options.WithServerVersion("8.4"))
	mutation, err := applyWith(t, mysql84, listed)
	require.NoError(t, err)
	assert.Len(t, foreignKeysOf(mutation), 1)
	assert.Empty(t, mutation.Notes)
	for sql, token := range map[string]string{unlisted: ")", added: "ON"} {
		_, err = applyWith(t, mysql84, sql)
		requireParseErrorAt(t, err, token)
		assert.ErrorContains(t, err, "MySQL 8.4 needs the referenced columns after REFERENCES harbours in a FOREIGN KEY")
	}

	mysql97 := New()
	for _, sql := range []string{unlisted, added} {
		mutation, err = applyWith(t, mysql97, sql)
		require.NoError(t, err, "MySQL 9 references the primary key")
		assert.Len(t, foreignKeysOf(mutation), 1)
	}
}

func TestFunctionsMySQL9RemovedFollowTheRelease(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		version string
		has     bool
	}{
		{version: "8.4", has: true},
		{version: "8.4.13", has: true},
		{version: "9.0", has: false},
		{version: "9.7.4", has: false},
		{version: "", has: false},
	}
	for _, testCase := range testCases {
		t.Run("release "+testCase.version, func(t *testing.T) {
			t.Parallel()

			functions := New(Options.WithServerVersion(testCase.version)).BuiltinFunctions().Functions
			for _, name := range []string{"md5", "sha", "sha1"} {
				assert.Equal(t, testCase.has, len(functions[name]) > 0, name)
			}
			assert.NotEmpty(t, functions["sha2"], "sha2 is in every release")
		})
	}
}

func TestWordsMySQL9ReservedNameATableAColumnAndAnAliasOnMySQL84(t *testing.T) {
	t.Parallel()

	for _, word := range []string{"external", "library"} {
		t.Run(word, func(t *testing.T) {
			t.Parallel()

			definition := "CREATE TABLE " + word + " (" + word + " INT);"
			alias := "SELECT 1 AS " + word
			bare := "SELECT 1 " + word

			mysql84 := New(Options.WithServerVersion("8.4"))
			_, err := applyWith(t, mysql84, definition)
			require.NoError(t, err)
			for _, sql := range []string{alias, bare} {
				_, err = analyseWith(t, mysql84, sql)
				require.NoError(t, err, sql)
			}

			mysql97 := New()
			_, err = applyWith(t, mysql97, definition)
			require.ErrorContains(t, err, "reserves")
			for _, sql := range []string{alias, bare} {
				_, err = analyseWith(t, mysql97, sql)
				require.ErrorContains(t, err, "reserves", sql)
			}
		})
	}
}

func TestAFlavourWithReleasesOfItsOwnFollowsNoMySQLReleaseRule(t *testing.T) {
	t.Parallel()

	flavourVersions := dialect.ServerVersionRange{
		Oldest:      dialect.ServerVersion{Major: 1, Minor: 0, Patch: 0},
		Default:     dialect.ServerVersion{Major: 1, Minor: 2, Patch: 0},
		NewestMajor: 1,
	}
	engine := New(WithServerVersions(flavourVersions), Options.WithServerVersion("1.1"))
	require.Equal(t, flavourVersions, engine.Info().ServerVersions)

	assert.Equal(t, dialect.ServerVersion{Major: 1, Minor: 1, Patch: 0}, engine.Info().ServerVersion)
	assert.NotEmpty(t, engine.BuiltinFunctions().Functions["md5"], "MySQL's removals do not apply")
	mutation, err := applyWith(t, engine, "CREATE TABLE boats (id INT PRIMARY KEY, harbour INT REFERENCES harbours (id));")
	require.NoError(t, err)
	assert.Len(t, foreignKeysOf(mutation), 1, "MySQL 8.4's rule does not apply")
	assert.Empty(t, mutation.Notes)
	_, err = applyWith(t, New(WithServerVersions(flavourVersions), Options.WithServerVersion("8.4")), "CREATE TABLE t (a INT);")
	require.ErrorContains(t, err, "supported versions are 1.0 to 1.x")
}

func TestGuardedViewReleaseAndReplacement(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		version string
		guarded bool
	}{{"8.4.13", false}, {"9.0", false}, {"9.1", true}, {"9.7.4", true}} {
		t.Run(tc.version, func(t *testing.T) {
			engine := New(Options.WithServerVersion(tc.version))
			mutation, err := applyWith(t, engine, "CREATE VIEW IF NOT EXISTS kept AS SELECT 1 AS n")
			if tc.guarded {
				require.NoError(t, err)
				require.True(t, mutation.Op.(*ast.CreateView).IfNotExists)
			} else {
				requireParseErrorAt(t, err, "IF")
			}
			_, err = applyWith(t, engine, "CREATE OR REPLACE VIEW IF NOT EXISTS kept AS SELECT 1 AS n")
			requireParseErrorAt(t, err, "IF")
			_, err = applyWith(t, engine, "CREATE OR REPLACE INDEX IF NOT EXISTS kept ON items(n)")
			requireParseErrorAt(t, err, "OR")
			mutation, err = applyWith(t, engine, "CREATE OR REPLACE VIEW kept AS SELECT 1 AS n")
			require.NoError(t, err)
			require.True(t, mutation.Op.(*ast.CreateView).Replaces)
		})
	}
}
