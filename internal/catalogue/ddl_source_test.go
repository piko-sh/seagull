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

package catalogue

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/diag"
	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/cockroachdb"
	"seagull.sh/seagull/internal/dialect/postgres"
	"seagull.sh/seagull/internal/dialect/sqlite"
	"seagull.sh/seagull/internal/dialect/timescaledb"
	"seagull.sh/seagull/internal/namespace"
	"seagull.sh/seagull/internal/schema"
	"seagull.sh/seagull/internal/sqlmodel"
)

type fixedDDL struct {
	err     error
	scripts []schema.DDLScript
}

func (reader fixedDDL) ReadDDL(context.Context, schema.OpenFiles) ([]schema.DDLScript, error) {
	return reader.scripts, reader.err
}

func (fixedDDL) SchemaDescription() string { return "the schema source" }

func TestPlainDDLRetainsTheDeclaredEnumArrayThroughRename(t *testing.T) {
	t.Parallel()
	for _, engine := range []dialect.DialectPort{postgres.New(), timescaledb.New()} {
		for _, test := range []struct{ first, second, baseArray, underscoreArray string }{
			{"mood", "_mood", "__mood", "__mood_1"},
			{"_mood", "mood", "_mood_1", "__mood"},
		} {
			t.Run(engine.Info().Name+"/"+test.first, func(t *testing.T) {
				t.Parallel()
				const ddl = `CREATE SCHEMA names;
CREATE TYPE names.%s AS ENUM ('first');
CREATE TYPE names.%s AS ENUM ('second');
COMMENT ON TYPE names.%s IS 'base array marker';
COMMENT ON TYPE names.%s IS 'underscore array marker';
ALTER TYPE names.mood RENAME TO renamed;`
				script := schema.DDLScript{Name: "types.sql", Text: fmt.Sprintf(ddl, test.first, test.second, test.baseArray, test.underscoreArray)}
				catalogue, diagnostics, err := NewDDLSource(engine, fixedDDL{err: nil, scripts: []schema.DDLScript{script}}).BuildCatalogue(t.Context())
				require.NoError(t, err)
				require.Empty(t, diagnostics)
				enums := catalogue.Schemas["names"].Enums
				require.Equal(t, sqlmodel.MigrationOrigin{}, enums["renamed"].Origin)
				require.Equal(t, &sqlmodel.TypeArray{Name: "_renamed", Comment: "base array marker"}, enums["renamed"].Array)
				require.Equal(t, &sqlmodel.TypeArray{Name: test.underscoreArray, Comment: "underscore array marker"}, enums["_mood"].Array)
			})
		}
	}
}

func TestStoredEnumIdentifierMatchesColumnsCommentsAndRename(t *testing.T) {
	t.Parallel()
	const ddl = `CREATE TYPE public.%[1]sa AS ENUM ('one');
COMMENT ON TYPE public.%[1]s IS 'short';
CREATE TABLE public.samples (reading public.%[1]sa);
CREATE TYPE public.%[1]sb AS ENUM ('two');
ALTER TYPE public.%[1]sa RENAME TO "%[2]sé";
COMMENT ON TYPE public."%[2]s" IS 'renamed';`
	ascii := strings.Repeat("a", 63)
	mixed := "Mixed" + strings.Repeat("z", 57)
	script := schema.DDLScript{Name: "enums.sql", Text: fmt.Sprintf(ddl, ascii, mixed)}
	for _, engine := range []dialect.DialectPort{postgres.New(), timescaledb.New(), cockroachdb.New()} {
		t.Run(engine.Info().Name, func(t *testing.T) {
			t.Parallel()
			catalogue, findings, err := NewDDLSource(engine, fixedDDL{err: nil, scripts: []schema.DDLScript{script}}).BuildCatalogue(t.Context())
			require.NoError(t, err)
			enums := catalogue.Schemas["public"].Enums
			column := catalogue.LookupTable("public", "samples").Columns[0].SQLType
			require.Equal(t, sqlmodel.TypeCategoryEnum, column.Category)
			if engine.Info().Name == "cockroachdb" {
				require.Empty(t, findings)
				require.Len(t, enums, 2)
				require.Equal(t, mixed+"é", column.EngineName)
				require.Empty(t, enums[column.EngineName].Comment)
				require.Equal(t, []string{"two"}, enums[ascii+"b"].Values)
				return
			}
			require.Len(t, findings, 1)
			require.Equal(t, diag.CodeDuplicateObject, findings[0].Code)
			require.Equal(t, 4, findings[0].Line)
			require.Len(t, enums, 1)
			require.Equal(t, mixed, column.EngineName)
			require.Equal(t, "renamed", enums[column.EngineName].Comment)
			require.Equal(t, []string{"one"}, enums[column.EngineName].Values)
		})
	}
}

func TestSuppliedEnumWithoutAnArrayOrMigrationDoesNotClaimAnArrayName(t *testing.T) {
	t.Parallel()
	b := newCatalogueBuilder(postgres.New(), namespace.Default())
	owner := b.resolveSchema("public")
	owner.Enums["mood"] = &sqlmodel.Enum{Name: "mood", Schema: "public", Values: []string{"ready"}, Array: nil, Origin: sqlmodel.MigrationOrigin{}, Comment: ""}
	diagnostics := applyMigration(t, b, "001_create.up.sql", "CREATE TYPE _mood AS ENUM ('explicit');", 0)
	require.Empty(t, diagnostics)
	require.Nil(t, owner.Enums["mood"].Array)
	require.Equal(t, []string{"explicit"}, owner.Enums["_mood"].Values)
}

func TestADDLSourceRecordsWhatItsDDLStates(t *testing.T) {
	t.Parallel()

	script := schema.DDLScript{Name: "sqlite_master", Text: `CREATE TABLE counters (id INTEGER PRIMARY KEY, hits INT NOT NULL, label TEXT) STRICT
;
CREATE TABLE kv (k TEXT PRIMARY KEY, v BLOB) WITHOUT ROWID
;
CREATE VIRTUAL TABLE docs USING fts5(title, body)
;
CREATE INDEX counters_hits ON counters (hits)
;
CREATE VIEW busy AS SELECT label, hits FROM counters WHERE hits > 10
;
`}
	catalogue, diagnostics, err := NewDDLSource(sqlite.New(), fixedDDL{err: nil, scripts: []schema.DDLScript{script}}).BuildCatalogue(t.Context())
	require.NoError(t, err)
	require.Empty(t, diagnostics)

	counters := catalogue.LookupTable("", "counters")
	require.NotNil(t, counters)
	require.Equal(t, "bigint", counters.Columns[1].SQLType.EngineName, "a STRICT table's INT holds any 64-bit integer")
	require.Equal(t, []string{"counters_hits"}, []string{counters.Indexes[0].Name})
	require.Equal(t, sqlmodel.MigrationOrigin{}, counters.Origin, "a schema not read from migrations has no migration origin")
	require.Equal(t, sqlmodel.MigrationOrigin{}, counters.Columns[0].Origin)

	kv := catalogue.LookupTable("", "kv")
	require.NotNil(t, kv)
	require.True(t, kv.IsWithoutRowID)

	docs := catalogue.LookupTable("", "docs")
	require.NotNil(t, docs)
	require.True(t, docs.IsVirtual)
	require.Equal(t, "fts5", docs.VirtualModuleName)

	busy := catalogue.LookupView("", "busy")
	require.NotNil(t, busy)
	require.Equal(t, []string{"label", "hits"}, columnNamesOf(busy.Columns))
	require.False(t, busy.Columns[1].Nullable)
}

func TestADDLSourceReportsWhatFailed(t *testing.T) {
	t.Parallel()

	unreadable := errors.New("the database is locked")
	testCases := []struct {
		name   string
		source *DDLSource
		want   error
	}{
		{name: "no dialect", source: NewDDLSource(nil, fixedDDL{err: nil, scripts: nil}), want: ErrNoDialect},
		{name: "DDL that cannot be read", source: NewDDLSource(sqlite.New(), fixedDDL{err: unreadable, scripts: nil}), want: unreadable},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			_, _, err := testCase.source.BuildCatalogue(t.Context())
			require.ErrorIs(t, err, testCase.want)
		})
	}
}

func TestADDLSourceStopsWithTheContext(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancelCause(t.Context())
	cause := errors.New("the run was stopped")
	cancel(cause)
	scripts := []schema.DDLScript{{Name: "sqlite_master", Text: "CREATE TABLE a (id INTEGER)"}}

	_, _, err := ReplayDDL(ctx, dialect.ForAnalysis(sqlite.New()), scripts, namespace.Default(), Seed{CustomFunctions: nil, ColumnOverrides: nil})
	require.ErrorIs(t, err, cause)
}
