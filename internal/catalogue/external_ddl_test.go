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
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/diag"
	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/postgres"
	"seagull.sh/seagull/internal/namespace"
	"seagull.sh/seagull/internal/schema"
	"seagull.sh/seagull/internal/sqlfile"
	"seagull.sh/seagull/internal/sqlmodel"
)

func TestExternalDDLMarksObjectsExternalAndIsolatesSearchPath(t *testing.T) {
	t.Parallel()

	bound := dialect.ForAnalysis(postgres.New())
	migrations := fstest.MapFS{
		"0001_users.up.sql": {Data: []byte(`CREATE TABLE users (
			id bigint PRIMARY KEY,
			email text NOT NULL
		);`)},
	}
	external := []schema.DDLScript{
		{
			Name: "external/01_pg_catalog.sql",
			Text: `CREATE SCHEMA pg_catalog;
SET search_path TO pg_catalog;
CREATE TYPE pg_catalog.ext_kind AS ENUM ('table', 'view');
CREATE TABLE pg_catalog.pg_tables (
	schemaname name NOT NULL,
	tablename name NOT NULL,
	hasindexes boolean NOT NULL
);
CREATE VIEW pg_catalog.v_public_tables AS
SELECT schemaname, tablename FROM pg_catalog.pg_tables;`,
		},
	}

	reader := sqlfile.NewFSReader(migrations, 0, 0)
	provider := NewMigrationCatalogueProvider(bound, reader, ".", namespace.Default(), Seed{
		CustomFunctions: nil,
		ColumnOverrides: nil,
		ExternalDDL:     external,
	})
	built, diagnostics, err := provider.BuildCatalogue(t.Context())
	require.NoError(t, err)
	require.Empty(t, diagnostics)

	pgTables := built.LookupTable("pg_catalog", "pg_tables")
	require.NotNil(t, pgTables)
	assert.True(t, pgTables.IsExternal)
	assert.Equal(t, sqlmodel.MigrationOrigin{}, pgTables.Origin)

	pgView := built.LookupView("pg_catalog", "v_public_tables")
	require.NotNil(t, pgView)
	assert.True(t, pgView.IsExternal)

	pgSchema := built.LookupSchema("pg_catalog")
	require.NotNil(t, pgSchema)
	require.Contains(t, pgSchema.Enums, "ext_kind")
	assert.True(t, pgSchema.Enums["ext_kind"].IsExternal)

	users := built.LookupTable("public", "users")
	require.NotNil(t, users)
	assert.False(t, users.IsExternal)
	assert.Equal(t, "0001_users.up.sql", users.Origin.Filename)
}

func TestExternalDDLDiagnosticsCarryOriginSchemaAndCollisionCode(t *testing.T) {
	t.Parallel()

	bound := dialect.ForAnalysis(postgres.New())
	migrations := fstest.MapFS{
		"0001_users.up.sql": {Data: []byte(`CREATE TABLE users (id int);`)},
	}

	tests := []struct {
		name         string
		external     []schema.DDLScript
		wantCode     string
		wantOrigin   diag.SourceOrigin
		wantFilename string
	}{
		{
			name: "syntax error reports OriginSchema with filename",
			external: []schema.DDLScript{
				{Name: "external/broken.sql", Text: "CREATE TABLE pg_catalog.bad (\n  id ???\n);"},
			},
			wantCode:     diag.CodeParseError,
			wantOrigin:   diag.OriginSchema,
			wantFilename: "external/broken.sql",
		},
		{
			name: "collision with migration reports the external object on the migration",
			external: []schema.DDLScript{
				{Name: "external/users.sql", Text: "CREATE TABLE public.users (id int);"},
			},
			wantCode:     diag.CodeExternalObjectChanged,
			wantOrigin:   diag.OriginUnspecified,
			wantFilename: "0001_users.up.sql",
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			reader := sqlfile.NewFSReader(migrations, 0, 0)
			provider := NewMigrationCatalogueProvider(bound, reader, ".", namespace.Default(), Seed{
				CustomFunctions: nil,
				ColumnOverrides: nil,
				ExternalDDL:     testCase.external,
			})
			_, diagnostics, err := provider.BuildCatalogue(t.Context())
			require.NoError(t, err)
			require.NotEmpty(t, diagnostics)
			assert.Equal(t, testCase.wantCode, diagnostics[0].Code)
			assert.Equal(t, testCase.wantOrigin, diagnostics[0].Origin)
			assert.Equal(t, testCase.wantFilename, diagnostics[0].Filename)
		})
	}
}

func TestApplyExternalDDLToCataloguePreservesExistingTables(t *testing.T) {
	t.Parallel()

	bound := dialect.ForAnalysis(postgres.New())
	base, diagnostics, err := ReplayDDL(t.Context(), bound, []schema.DDLScript{
		{Name: "base.sql", Text: "CREATE TABLE accounts (id bigint PRIMARY KEY);"},
	}, namespace.Default(), Seed{})
	require.NoError(t, err)
	require.Empty(t, diagnostics)

	extDiagnostics, err := ApplyExternalDDLToCatalogue(t.Context(), bound, base, []schema.DDLScript{
		{Name: "pg_catalog.sql", Text: "CREATE TABLE pg_catalog.pg_index (indexrelid oid NOT NULL, indisunique boolean NOT NULL);"},
	}, namespace.Default(), nil)
	require.NoError(t, err)
	require.Empty(t, extDiagnostics)

	accounts := base.LookupTable("public", "accounts")
	require.NotNil(t, accounts)
	assert.False(t, accounts.IsExternal)

	pgIndex := base.LookupTable("pg_catalog", "pg_index")
	require.NotNil(t, pgIndex)
	assert.True(t, pgIndex.IsExternal)
}

func TestApplyExternalDDLHonoursCancellation(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	bound := dialect.ForAnalysis(postgres.New())
	_, _, err := ReplayDDL(ctx, bound, nil, namespace.Default(), Seed{
		ExternalDDL: []schema.DDLScript{{Name: "ext.sql", Text: "CREATE TABLE t (id int);"}},
	})
	require.ErrorIs(t, err, context.Canceled)
}

func TestMigrationChangingAnExternalObjectIsRefused(t *testing.T) {
	t.Parallel()

	external := []schema.DDLScript{{
		Name: "external/01_shared.sql",
		Text: `CREATE TYPE shared_state AS ENUM ('new', 'done');
CREATE TABLE shared_accounts (id bigint PRIMARY KEY, state shared_state NOT NULL);
CREATE VIEW shared_open AS SELECT id FROM shared_accounts;`,
	}}
	testCases := []struct {
		name      string
		migration string
		wantText  string
	}{
		{name: "create table if not exists", migration: "CREATE TABLE IF NOT EXISTS shared_accounts (id bigint);", wantText: "table public.shared_accounts"},
		{name: "create table", migration: "CREATE TABLE shared_accounts (id bigint);", wantText: "table public.shared_accounts"},
		{name: "add column", migration: "ALTER TABLE shared_accounts ADD COLUMN note text;", wantText: "table public.shared_accounts"},
		{name: "rename table", migration: "ALTER TABLE shared_accounts RENAME TO accounts;", wantText: "table public.shared_accounts"},
		{name: "drop table", migration: "DROP TABLE shared_accounts CASCADE;", wantText: "table public.shared_accounts"},
		{name: "create index", migration: "CREATE INDEX shared_accounts_state ON shared_accounts (state);", wantText: "table public.shared_accounts"},
		{name: "comment on table", migration: "COMMENT ON TABLE shared_accounts IS 'owned elsewhere';", wantText: "table public.shared_accounts"},
		{name: "replace view", migration: "CREATE OR REPLACE VIEW shared_open AS SELECT id FROM shared_accounts;", wantText: "view public.shared_open"},
		{name: "drop view", migration: "DROP VIEW shared_open;", wantText: "view public.shared_open"},
		{name: "create enum", migration: "CREATE TYPE shared_state AS ENUM ('a');", wantText: "enum public.shared_state"},
		{name: "add enum value", migration: "ALTER TYPE shared_state ADD VALUE 'archived';", wantText: "enum public.shared_state"},
		{name: "rename enum", migration: "ALTER TYPE shared_state RENAME TO account_state;", wantText: "enum public.shared_state"},
		{name: "drop enum", migration: "DROP TYPE shared_state CASCADE;", wantText: "enum public.shared_state"},
		{name: "drop schema", migration: "DROP SCHEMA public CASCADE;", wantText: "schema public"},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			bound := dialect.ForAnalysis(postgres.New())
			migrations := fstest.MapFS{"0001_adopt.up.sql": {Data: []byte(testCase.migration)}}
			provider := NewMigrationCatalogueProvider(bound, sqlfile.NewFSReader(migrations, 0, 0), ".", namespace.Default(), Seed{
				CustomFunctions: nil,
				ColumnOverrides: nil,
				ExternalDDL:     external,
			})
			built, diagnostics, err := provider.BuildCatalogue(t.Context())
			require.NoError(t, err)

			refusals := diagnosticsWithCode(diagnostics, diag.CodeExternalObjectChanged)
			require.Len(t, refusals, 1, "%v", diagnostics)
			assert.Equal(t, "0001_adopt.up.sql", refusals[0].Filename)
			assert.Equal(t, diag.SeverityError, refusals[0].Severity)
			assert.Contains(t, refusals[0].Message, testCase.wantText)

			accounts := built.LookupTable("public", "shared_accounts")
			require.NotNil(t, accounts)
			assert.True(t, accounts.IsExternal)
		})
	}
}

func TestMigrationCreatingAnUnrelatedObjectBesideAnExternalOneIsAccepted(t *testing.T) {
	t.Parallel()

	bound := dialect.ForAnalysis(postgres.New())
	external := []schema.DDLScript{{
		Name: "external/01_catalogue.sql",
		Text: "CREATE SCHEMA pg_catalog;\nCREATE TABLE pg_catalog.pg_tables (tablename name NOT NULL);",
	}}
	migrations := fstest.MapFS{"0001_tables.up.sql": {Data: []byte("CREATE TABLE pg_tables (id bigint);")}}
	provider := NewMigrationCatalogueProvider(bound, sqlfile.NewFSReader(migrations, 0, 0), ".", namespace.Default(), Seed{
		CustomFunctions: nil,
		ColumnOverrides: nil,
		ExternalDDL:     external,
	})
	built, diagnostics, err := provider.BuildCatalogue(t.Context())
	require.NoError(t, err)
	require.Empty(t, diagnostics)

	owned := built.LookupTable("public", "pg_tables")
	require.NotNil(t, owned)
	assert.False(t, owned.IsExternal)
}

func diagnosticsWithCode(diagnostics []diag.SourceError, code string) []diag.SourceError {
	var matching []diag.SourceError
	for _, diagnostic := range diagnostics {
		if diagnostic.Code == code {
			matching = append(matching, diagnostic)
		}
	}
	return matching
}

func TestExternalDDLOverALiveCatalogueMarksLiveObjectsExternal(t *testing.T) {
	t.Parallel()

	bound := dialect.ForAnalysis(postgres.New())
	live := fstest.MapFS{"0001_live.up.sql": {Data: []byte(`CREATE TYPE invoice_state AS ENUM ('open', 'paid');
CREATE TABLE invoices (id bigint PRIMARY KEY, state invoice_state NOT NULL);
CREATE VIEW open_invoices AS SELECT id FROM invoices;`)}}
	provider := NewMigrationCatalogueProvider(bound, sqlfile.NewFSReader(live, 0, 0), ".", namespace.Default(), Seed{CustomFunctions: nil, ColumnOverrides: nil, ExternalDDL: nil})
	built, diagnostics, err := provider.BuildCatalogue(t.Context())
	require.NoError(t, err)
	require.Empty(t, diagnostics)

	external := []schema.DDLScript{{
		Name: "external/billing.sql",
		Text: `CREATE TYPE invoice_state AS ENUM ('open', 'paid', 'void');
CREATE TABLE invoices (id bigint PRIMARY KEY, state invoice_state NOT NULL);
CREATE VIEW open_invoices AS SELECT id FROM invoices;
CREATE TABLE credit_notes (id bigint PRIMARY KEY);`,
	}}
	applied, err := ApplyExternalDDLToCatalogue(t.Context(), bound, built, external, namespace.Default(), nil)
	require.NoError(t, err)

	require.Len(t, applied, 1, "%v", applied)
	assert.Equal(t, diag.CodeExternalDeclarationDrift, applied[0].Code)
	assert.Equal(t, diag.OriginSchema, applied[0].Origin)
	assert.Contains(t, applied[0].Message, "enum public.invoice_state")

	public := built.LookupSchema("public")
	require.NotNil(t, public)
	assert.True(t, public.Enums["invoice_state"].IsExternal)
	assert.Equal(t, []string{"open", "paid"}, public.Enums["invoice_state"].Values)
	assert.True(t, built.LookupTable("public", "invoices").IsExternal)
	assert.True(t, built.LookupView("public", "open_invoices").IsExternal)
	creditNotes := built.LookupTable("public", "credit_notes")
	require.NotNil(t, creditNotes)
	assert.True(t, creditNotes.IsExternal)
}
