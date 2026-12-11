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

package facade_test

import (
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_postgres"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_sqlite"
)

func generatedFileContent(t *testing.T, result *seagull.Result, name string) string {
	t.Helper()
	for _, file := range result.Files {
		if file.Name == name {
			return string(file.Content)
		}
	}
	t.Fatalf("generated file %q not found", name)
	return ""
}

func TestExternalSchemasPostgres(t *testing.T) {
	t.Parallel()

	project := fstest.MapFS{
		"db/migrations/0001_users.up.sql": {Data: []byte(`CREATE TABLE users (
	id bigint PRIMARY KEY,
	email text NOT NULL
);`)},
		"db/external/01_pg_tables.sql": {Data: []byte(`CREATE TABLE pg_catalog.pg_tables (
	schemaname name NOT NULL,
	tablename name NOT NULL,
	tableowner name NOT NULL,
	tablespace name,
	hasindexes boolean NOT NULL,
	hasrules boolean NOT NULL,
	hastriggers boolean NOT NULL,
	rowsecurity boolean NOT NULL
);`)},
		"db/external/02_pg_index.sql": {Data: []byte(`CREATE TABLE pg_catalog.pg_index (
	indexrelid oid NOT NULL,
	indrelid oid NOT NULL,
	indisunique boolean NOT NULL,
	indisprimary boolean NOT NULL
);`)},
		"db/external/03_enums.sql": {Data: []byte(`CREATE TYPE pg_catalog.unused_ext_enum AS ENUM ('a', 'b');
CREATE TYPE pg_catalog.used_ext_enum AS ENUM ('ok', 'warn');
CREATE TABLE pg_catalog.ext_status (
	label text NOT NULL,
	state pg_catalog.used_ext_enum NOT NULL
);`)},
		"db/queries/catalog.sql": {Data: []byte(`-- sgl.query(ListPublicTables, many)
SELECT schemaname, tablename, tablespace, hasindexes
FROM pg_catalog.pg_tables
WHERE schemaname = $1;

-- sgl.query(ListUniqueIndexes, many)
SELECT indexrelid, indrelid, indisprimary
FROM pg_catalog.pg_index
WHERE indisunique = $1;

-- sgl.query(ListExternalStatus, many)
SELECT label, state
FROM pg_catalog.ext_status;
`)},
	}

	preset := seagull.DefaultPreset()
	preset.ReuseModels = true
	generator, err := seagull.New(dialect_engine_postgres.New(), seagull.WithPreset(preset))
	require.NoError(t, err)

	result, err := generator.Generate(t.Context(), seagull.Input{
		AnalysisInput: seagull.AnalysisInput{
			Migrations:        project,
			MigrationDir:      "db/migrations",
			QueryDir:          "db/queries",
			ExternalSchemaDir: "db/external",
		},
		Package: "store",
	})
	require.NoError(t, err)
	require.NoError(t, result.Err())
	require.Empty(t, result.Diagnostics)
	require.Equal(t, 3, result.QueryCount)

	models := generatedFileContent(t, result, "models.go")
	assert.Contains(t, models, "type Users struct")
	assert.Contains(t, models, "type PgCatalogUsedExtEnum string")
	assert.NotContains(t, models, "PgTables")
	assert.NotContains(t, models, "PgIndex")
	assert.NotContains(t, models, "ExtStatus")
	assert.NotContains(t, models, "UnusedExtEnum")

	catalogCode := generatedFileContent(t, result, "catalog.sql.go")
	assert.Contains(t, catalogCode, "func (queries *Queries) ListPublicTables(ctx context.Context, schemaname string) ([]ListPublicTablesRow, error)")
	assert.Regexp(t, `Tablespace\s+Null\[string\]`, catalogCode)
	assert.Regexp(t, `Hasindexes\s+bool`, catalogCode)
	assert.Contains(t, catalogCode, "func (queries *Queries) ListUniqueIndexes(ctx context.Context, indisunique bool) ([]ListUniqueIndexesRow, error)")
	assert.Regexp(t, `Indexrelid\s+uint32`, catalogCode)
	assert.Regexp(t, `Indisprimary\s+bool`, catalogCode)
	assert.Regexp(t, `State\s+PgCatalogUsedExtEnum`, catalogCode)

	separateExternal := fstest.MapFS{
		"01_pg_tables.sql": project["db/external/01_pg_tables.sql"],
		"02_pg_index.sql":  project["db/external/02_pg_index.sql"],
		"03_enums.sql":     project["db/external/03_enums.sql"],
	}
	separateResult, err := generator.Generate(t.Context(), seagull.Input{
		AnalysisInput: seagull.AnalysisInput{
			Migrations:      project,
			MigrationDir:    "db/migrations",
			QueryDir:        "db/queries",
			ExternalSchemas: separateExternal,
		},
		Package: "store",
	})
	require.NoError(t, err)
	require.NoError(t, separateResult.Err())
	require.Empty(t, separateResult.Diagnostics)
	assert.Equal(t, models, generatedFileContent(t, separateResult, "models.go"))
}

func TestExternalSchemasPostgresWithSchemaSource(t *testing.T) {
	t.Parallel()

	baseFiles := fstest.MapFS{
		"migrations/0001_items.up.sql": {Data: []byte("CREATE TABLE items (id bigint PRIMARY KEY, name text NOT NULL);")},
		"queries/q.sql": {Data: []byte(`-- sgl.query(ListItemsAndTables, many)
SELECT i.id, t.tablename
FROM items i
JOIN pg_catalog.pg_tables t ON t.tablename = i.name;
`)},
	}
	externalFS := fstest.MapFS{
		"pg_tables.sql": {Data: []byte("CREATE TABLE pg_catalog.pg_tables (schemaname name NOT NULL, tablename name NOT NULL);")},
	}

	baseAnalyser, err := seagull.NewAnalyser(dialect_engine_postgres.New())
	require.NoError(t, err)
	baseCatalogue, diagnostics, err := baseAnalyser.Catalogue(t.Context(), seagull.AnalysisInput{
		Migrations:   baseFiles,
		MigrationDir: "migrations",
	})
	require.NoError(t, err)
	require.Empty(t, diagnostics)

	generator, err := seagull.New(
		dialect_engine_postgres.New(),
		seagull.WithSchemaSource(&sharedSchema{catalogue: baseCatalogue}),
	)
	require.NoError(t, err)

	result, err := generator.Generate(t.Context(), seagull.Input{
		AnalysisInput: seagull.AnalysisInput{
			Queries:         baseFiles,
			QueryDir:        "queries",
			ExternalSchemas: externalFS,
		},
		Package: "store",
	})
	require.NoError(t, err)
	require.NoError(t, result.Err())
	require.Empty(t, result.Diagnostics)

	models := generatedFileContent(t, result, "models.go")
	assert.Contains(t, models, "type Items struct")
	assert.NotContains(t, models, "PgTables")
}

func TestExternalSchemasSQLite(t *testing.T) {
	t.Parallel()

	project := fstest.MapFS{
		"db/migrations/0001_notes.up.sql": {Data: []byte(`CREATE TABLE notes (
	id INTEGER PRIMARY KEY,
	title TEXT NOT NULL
);`)},
		"db/external/01_sqlite_master.sql": {Data: []byte(`CREATE TABLE sqlite_master (
	type TEXT NOT NULL,
	name TEXT NOT NULL,
	tbl_name TEXT NOT NULL,
	rootpage INTEGER NOT NULL,
	sql TEXT
);`)},
		"db/external/02_audit.sql": {Data: []byte(`CREATE TABLE external_audit (
	event_id INTEGER NOT NULL,
	actor TEXT NOT NULL,
	detail TEXT
);`)},
		"db/queries/inspect.sql": {Data: []byte(`-- sgl.query(ListSchemaObjects, many)
SELECT type, name, tbl_name, sql
FROM sqlite_master
WHERE type = ?;

-- sgl.query(ListExternalAudit, many)
SELECT event_id, actor, detail
FROM external_audit
WHERE actor = ?;
`)},
	}

	generator, err := seagull.New(dialect_engine_sqlite.New())
	require.NoError(t, err)

	result, err := generator.Generate(t.Context(), seagull.Input{
		AnalysisInput: seagull.AnalysisInput{
			Migrations:        project,
			MigrationDir:      "db/migrations",
			QueryDir:          "db/queries",
			ExternalSchemaDir: "db/external",
		},
		Package: "store",
	})
	require.NoError(t, err)
	require.NoError(t, result.Err())
	require.Empty(t, result.Diagnostics)
	require.Equal(t, 2, result.QueryCount)

	models := generatedFileContent(t, result, "models.go")
	assert.Contains(t, models, "type Notes struct")
	assert.NotContains(t, models, "SqliteMaster")
	assert.NotContains(t, models, "ExternalAudit")

	inspectCode := generatedFileContent(t, result, "inspect.sql.go")
	assert.Contains(t, inspectCode, "func (queries *Queries) ListSchemaObjects(ctx context.Context, type_ string) ([]ListSchemaObjectsRow, error)")
	assert.Regexp(t, `SQL\s+Null\[string\]`, inspectCode)
	assert.Contains(t, inspectCode, "func (queries *Queries) ListExternalAudit(ctx context.Context, actor string) ([]ListExternalAuditRow, error)")
	assert.Regexp(t, `EventID\s+int64`, inspectCode)
	assert.Regexp(t, `Detail\s+Null\[string\]`, inspectCode)
}

func TestExternalSchemasModelDirectiveRefused(t *testing.T) {
	t.Parallel()

	project := fstest.MapFS{
		"db/migrations/0001_users.up.sql": {Data: []byte("CREATE TABLE users (id bigint PRIMARY KEY);")},
		"db/external/pg_tables.sql":       {Data: []byte("CREATE TABLE pg_catalog.pg_tables (tablename text NOT NULL);")},
		"db/queries/q.sql":                {Data: []byte("-- sgl.query(ListTables, many, model: pg_catalog.pg_tables)\nSELECT tablename FROM pg_catalog.pg_tables;\n")},
	}

	generator, err := seagull.New(dialect_engine_postgres.New())
	require.NoError(t, err)

	report, err := generator.Check(t.Context(), seagull.Input{
		AnalysisInput: seagull.AnalysisInput{
			Migrations:        project,
			MigrationDir:      "db/migrations",
			QueryDir:          "db/queries",
			ExternalSchemaDir: "db/external",
		},
		Package: "store",
	})
	require.NoError(t, err)
	require.ErrorIs(t, report.Err(), seagull.ErrDiagnostics)
	require.Len(t, report.Diagnostics, 1)
	assert.Equal(t, seagull.CodeRowType, report.Diagnostics[0].Code)
	assert.Contains(t, report.Diagnostics[0].Message, "external schema table")
}

func TestExternalSchemasDiagnosticsAndLimits(t *testing.T) {
	t.Parallel()

	t.Run("invalid external schema reports file line column and OriginSchema", func(t *testing.T) {
		t.Parallel()

		project := fstest.MapFS{
			"db/migrations/0001_users.up.sql": {Data: []byte("CREATE TABLE users (id int);")},
			"db/external/broken.sql":          {Data: []byte("CREATE TABLE pg_catalog.bad (\n  id ???\n);")},
			"db/queries/q.sql":                {Data: []byte("-- sgl.query(GetUsers, many)\nSELECT id FROM users;\n")},
		}
		generator, err := seagull.New(dialect_engine_postgres.New())
		require.NoError(t, err)

		result, err := generator.Generate(t.Context(), seagull.Input{
			AnalysisInput: seagull.AnalysisInput{
				Migrations:        project,
				MigrationDir:      "db/migrations",
				QueryDir:          "db/queries",
				ExternalSchemaDir: "db/external",
			},
			Package: "store",
		})
		require.NoError(t, err)
		require.ErrorIs(t, result.Err(), seagull.ErrDiagnostics)
		require.ErrorIs(t, result.Err(), seagull.ErrParse)
		assert.Empty(t, result.Files)
		require.NotEmpty(t, result.Diagnostics)
		d := result.Diagnostics[0]
		assert.Equal(t, seagull.CodeParseError, d.Code)
		assert.Equal(t, seagull.OriginSchema, d.Origin)
		assert.Equal(t, "db/external/broken.sql", d.Filename)
		assert.Equal(t, 2, d.Line)
		assert.Positive(t, d.Column)
	})

	t.Run("DoS file size cap applies to external schemas", func(t *testing.T) {
		t.Parallel()

		project := fstest.MapFS{
			"db/migrations/0001_users.up.sql": {Data: []byte("CREATE TABLE users (id int);")},
			"db/external/large.sql":           {Data: []byte("CREATE TABLE ext (id int, name text, description text);")},
			"db/queries/q.sql":                {Data: []byte("-- sgl.query(GetUsers, many)\nSELECT id FROM users;\n")},
		}
		generator, err := seagull.New(dialect_engine_postgres.New(), seagull.WithMaxFileBytes(32))
		require.NoError(t, err)

		_, err = generator.Generate(t.Context(), seagull.Input{
			AnalysisInput: seagull.AnalysisInput{
				Migrations:        project,
				MigrationDir:      "db/migrations",
				QueryDir:          "db/queries",
				ExternalSchemaDir: "db/external",
			},
			Package: "store",
		})
		require.ErrorIs(t, err, seagull.ErrFileTooLarge)
	})

	t.Run("path traversal in ExternalSchemaDir is rejected", func(t *testing.T) {
		t.Parallel()

		project := fstest.MapFS{
			"db/migrations/0001_users.up.sql": {Data: []byte("CREATE TABLE users (id int);")},
			"db/queries/q.sql":                {Data: []byte("-- sgl.query(GetUsers, many)\nSELECT id FROM users;\n")},
		}
		generator, err := seagull.New(dialect_engine_postgres.New())
		require.NoError(t, err)

		_, err = generator.Generate(t.Context(), seagull.Input{
			AnalysisInput: seagull.AnalysisInput{
				Migrations:        project,
				MigrationDir:      "db/migrations",
				QueryDir:          "db/queries",
				ExternalSchemaDir: "../outside",
			},
			Package: "store",
		})
		require.ErrorIs(t, err, seagull.ErrInvalidConfig)
	})

	t.Run("ExternalSchemaDir without Migrations or ExternalSchemas returns ErrNoSource", func(t *testing.T) {
		t.Parallel()

		queries := fstest.MapFS{
			"q.sql": {Data: []byte("-- sgl.query(One, one)\nSELECT 1;\n")},
		}
		baseAnalyser, err := seagull.NewAnalyser(dialect_engine_postgres.New())
		require.NoError(t, err)
		cat, _, err := baseAnalyser.Catalogue(t.Context(), seagull.AnalysisInput{
			Migrations: fstest.MapFS{"0001_a.up.sql": {Data: []byte("CREATE TABLE a (id int);")}},
		})
		require.NoError(t, err)

		generator, err := seagull.New(dialect_engine_postgres.New(), seagull.WithSchemaSource(&sharedSchema{catalogue: cat}))
		require.NoError(t, err)

		_, err = generator.Generate(t.Context(), seagull.Input{
			AnalysisInput: seagull.AnalysisInput{
				Queries:           queries,
				ExternalSchemaDir: "db/external",
			},
			Package: "store",
		})
		require.ErrorIs(t, err, seagull.ErrNoSource)
	})
}

func TestExternalSchemasMarkAnOverlappingLiveTableExternal(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name          string
		declaration   string
		wantDiagnosis string
	}{
		{name: "matching declaration", declaration: "CREATE TABLE billing_invoices (id bigint PRIMARY KEY, total numeric NOT NULL);", wantDiagnosis: ""},
		{name: "drifted declaration", declaration: "CREATE TABLE billing_invoices (id bigint PRIMARY KEY);", wantDiagnosis: seagull.CodeExternalDeclarationDrift},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			liveFiles := fstest.MapFS{
				"migrations/0001_live.up.sql": {Data: []byte("CREATE TABLE items (id bigint PRIMARY KEY);\n" +
					"CREATE TABLE billing_invoices (id bigint PRIMARY KEY, total numeric NOT NULL);")},
			}
			liveAnalyser, err := seagull.NewAnalyser(dialect_engine_postgres.New())
			require.NoError(t, err)
			liveCatalogue, diagnostics, err := liveAnalyser.Catalogue(t.Context(), seagull.AnalysisInput{Migrations: liveFiles, MigrationDir: "migrations"})
			require.NoError(t, err)
			require.Empty(t, diagnostics)

			generator, err := seagull.New(dialect_engine_postgres.New(), seagull.WithSchemaSource(&sharedSchema{catalogue: liveCatalogue}))
			require.NoError(t, err)
			queries := fstest.MapFS{"queries/q.sql": {Data: []byte("-- sgl.query(ListInvoices, many)\nSELECT id FROM billing_invoices;\n")}}
			result, err := generator.Generate(t.Context(), seagull.Input{
				AnalysisInput: seagull.AnalysisInput{
					Queries:         queries,
					QueryDir:        "queries",
					ExternalSchemas: fstest.MapFS{"billing.sql": {Data: []byte(testCase.declaration)}},
				},
				Package: "store",
			})
			require.NoError(t, err)
			require.NoError(t, result.Err())
			codes := make([]string, 0, len(result.Diagnostics))
			for _, diagnostic := range result.Diagnostics {
				codes = append(codes, diagnostic.Code)
			}
			assert.NotContains(t, codes, seagull.CodeDuplicateObject)
			if testCase.wantDiagnosis == "" {
				assert.Empty(t, codes)
			} else {
				assert.Equal(t, []string{testCase.wantDiagnosis}, codes)
			}

			models := generatedFileContent(t, result, "models.go")
			assert.Contains(t, models, "type Items struct")
			assert.NotContains(t, models, "BillingInvoices")
		})
	}
}
