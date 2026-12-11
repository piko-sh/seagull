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

package cli_test

import (
	"database/sql"
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull"
	"seagull.sh/seagull/cmd/sgl/internal/clitest"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_postgres"
	"seagull.sh/seagull/sdk/migrate"
	"seagull.sh/seagull/sdk/migrate/migrate_backend_sqlite"
)

func TestCLIExternalSchemasPostgresVetGenerateCacheAndAnalyse(t *testing.T) {
	t.Parallel()

	project := clitest.NewProject(t)
	project.Write("sgl.yaml", `version: 1
databases:
  - name: app
    dialect: postgres
    migrations: db/migrations
    queries: db/queries
    external_schemas: db/external
    go:
      package: store
      out: internal/store
`)
	project.Write("db/migrations/0001_users.up.sql", "CREATE TABLE users (id bigint PRIMARY KEY, email text NOT NULL);\n")
	project.Write("db/external/01_pg_catalog.sql", `CREATE TABLE pg_catalog.pg_tables (
	schemaname name NOT NULL,
	tablename name NOT NULL,
	hasindexes boolean NOT NULL
);
CREATE TABLE pg_catalog.pg_index (
	indexrelid oid NOT NULL,
	indisunique boolean NOT NULL
);
`)
	project.Write("db/queries/catalog.sql", `-- sgl.query(ListPublicTables, many)
SELECT schemaname, tablename, hasindexes
FROM pg_catalog.pg_tables
WHERE schemaname = $1;

-- sgl.query(ListUniqueIndexes, many)
SELECT indexrelid
FROM pg_catalog.pg_index
WHERE indisunique = $1;
`)

	vet := project.Run("vet", "--strict")
	requireCode(t, vet, 0)
	assert.Contains(t, vet.Stderr, "0 error(s), 0 warning(s), 0 hint(s)")

	gen := project.Run("generate")
	requireCode(t, gen, 0)

	models := project.Read("internal/store/models.go")
	assert.Contains(t, models, "type Users struct")
	assert.NotContains(t, models, "PgTables")
	assert.NotContains(t, models, "PgIndex")

	catalogGo := project.Read("internal/store/catalog.sql.go")
	assert.Contains(t, catalogGo, "ListPublicTables")
	assert.Contains(t, catalogGo, "ListUniqueIndexes")

	requireCode(t, project.Run("generate", "--check"), 0)

	project.Write("db/external/01_pg_catalog.sql", `CREATE TABLE pg_catalog.pg_tables (
	schemaname name NOT NULL,
	tablename name NOT NULL,
	hasindexes boolean
);
CREATE TABLE pg_catalog.pg_index (
	indexrelid oid NOT NULL,
	indisunique boolean NOT NULL
);
`)
	requireCode(t, project.Run("generate", "--check"), 1)
	requireCode(t, project.Run("generate"), 0)
	assert.Regexp(t, `Hasindexes\s+Null\[bool\]`, project.Read("internal/store/catalog.sql.go"))

	analysed := project.Run("analyse")
	requireCode(t, analysed, 0)
	var doc map[string]any
	require.NoError(t, json.Unmarshal([]byte(analysed.Stdout), &doc))
	assert.Contains(t, analysed.Stdout, `"is_external": true`)
}

func TestCLIExternalSchemasSQLiteIgnoredByMigratorAndSchemaDiff(t *testing.T) {
	t.Parallel()

	project := clitest.NewProject(t)
	dbPath := filepath.Join(project.Dir, "app.db")
	project.Write("sgl.yaml", `version: 1
databases:
  - name: app
    dialect: sqlite
    migrations: db/migrations
    queries: db/queries
    external_schemas: db/external.sql
    go:
      package: store
      out: internal/store
    migrate:
      dsn: app.db
`)
	project.Write("db/migrations/0001_notes.up.sql", "CREATE TABLE notes (id INTEGER PRIMARY KEY, title TEXT NOT NULL);\n")
	project.Write("db/external.sql", `CREATE TABLE external_audit (
	event_id INTEGER NOT NULL,
	actor TEXT NOT NULL
);
`)
	project.Write("db/queries/notes.sql", `-- sgl.query(ListAudit, many)
SELECT event_id, actor FROM external_audit;

-- sgl.query(ListTables, many)
SELECT name, sql FROM sqlite_master WHERE type = ?;
`)

	requireCode(t, project.Run("vet", "--strict"), 0)
	requireCode(t, project.Run("generate"), 0)

	models := project.Read("internal/store/models.go")
	assert.Contains(t, models, "type Notes struct")
	assert.NotContains(t, models, "ExternalAudit")
	assert.NotContains(t, models, "SqliteMaster")

	requireCode(t, project.Run("migrate", "up"), 0)

	db, err := sql.Open("sqlite", dbPath)
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	var notesCount int
	require.NoError(t, db.QueryRowContext(t.Context(), "SELECT count(*) FROM sqlite_master WHERE type='table' AND name='notes'").Scan(&notesCount))
	assert.Equal(t, 1, notesCount)

	var externalCount int
	require.NoError(t, db.QueryRowContext(t.Context(), "SELECT count(*) FROM sqlite_master WHERE type='table' AND name='external_audit'").Scan(&externalCount))
	assert.Equal(t, 0, externalCount, "migrator must never create external_schemas tables")

	migrator, err := migrate.NewMigrator(db, migrate_backend_sqlite.New(), os.DirFS(project.Dir), "db/migrations")
	require.NoError(t, err)
	statuses, err := migrator.Status(t.Context())
	require.NoError(t, err)
	require.Len(t, statuses, 1)
	assert.Equal(t, "notes", statuses[0].Name)

	diff := project.Run("schema", "diff")
	requireCode(t, diff, 0)
	assert.Contains(t, diff.Stdout, "the database matches the migrations")
}

func TestCLIExternalSchemasInvalidAndMissingErrors(t *testing.T) {
	t.Parallel()

	t.Run("invalid external schema SQL prints file line column and snippet", func(t *testing.T) {
		t.Parallel()

		project := clitest.NewProject(t)
		project.Write("sgl.yaml", `version: 1
databases:
  - name: app
    dialect: postgres
    migrations: db/migrations
    queries: db/queries
    external_schemas: db/external
`)
		project.Write("db/migrations/0001_users.up.sql", "CREATE TABLE users (id int);\n")
		project.Write("db/external/broken.sql", "CREATE TABLE pg_catalog.bad (\n  id ???\n);\n")
		project.Write("db/queries/users.sql", "-- sgl.query(ListUsers, many)\nSELECT id FROM users;\n")

		result := project.Run("vet")
		requireCode(t, result, 1)
		assert.Contains(t, result.Stdout, "db/external/broken.sql:2:")
		assert.Contains(t, result.Stdout, "error[Q010]")
		assert.Contains(t, result.Stdout, "2 |   id ???")
	})

	t.Run("missing external_schemas path fails with usage error", func(t *testing.T) {
		t.Parallel()

		project := clitest.NewProject(t)
		project.Write("sgl.yaml", `version: 1
databases:
  - name: app
    dialect: postgres
    migrations: db/migrations
    queries: db/queries
    external_schemas: db/does_not_exist
`)
		project.Write("db/migrations/0001_users.up.sql", "CREATE TABLE users (id int);\n")
		project.Write("db/queries/users.sql", "-- sgl.query(ListUsers, many)\nSELECT id FROM users;\n")

		result := project.Run("vet")
		requireCode(t, result, 2)
		assert.Contains(t, result.Stderr, "external_schemas")
	})
}

func TestCLIExternalSchemasLeftOutOfSchemaDump(t *testing.T) {
	t.Parallel()

	project := clitest.NewProject(t)
	project.Write("sgl.yaml", `version: 1
databases:
  - name: app
    dialect: postgres
    migrations: db/migrations
    queries: db/queries
    external_schemas: db/external
    go:
      package: store
      out: internal/store
`)
	project.Write("db/migrations/0001_users.up.sql", "CREATE TABLE users (id bigint PRIMARY KEY);\n"+
		"CREATE VIEW user_tables AS SELECT tablename FROM pg_catalog.pg_tables;\n")
	project.Write("db/external/01_pg_catalog.sql", "CREATE TYPE billing_state AS ENUM ('open', 'paid');\n"+
		"CREATE TABLE pg_catalog.pg_tables (tablename name NOT NULL);\n"+
		"CREATE VIEW pg_catalog.pg_open AS SELECT tablename FROM pg_catalog.pg_tables;\n")
	project.Write("db/queries/users.sql", "-- sgl.query(ListUsers, many)\nSELECT id FROM users;\n")

	dumped := project.Run("schema", "dump", "--format", "sql")
	requireCode(t, dumped, 0)
	assert.Contains(t, dumped.Stdout, "users")
	assert.Contains(t, dumped.Stdout, "user_tables: tablename")
	assert.NotContains(t, dumped.Stdout, "pg_tables (")
	assert.NotContains(t, dumped.Stdout, "pg_open")
	assert.NotContains(t, dumped.Stdout, "billing_state")
}

func TestCLIExternalSchemasRefuseAMigrationAdoptingAnExternalTable(t *testing.T) {
	t.Parallel()

	project := clitest.NewProject(t)
	project.Write("sgl.yaml", `version: 1
databases:
  - name: app
    dialect: postgres
    migrations: db/migrations
    queries: db/queries
    external_schemas: db/external
    go:
      package: store
      out: internal/store
`)
	project.Write("db/external/01_billing.sql", "CREATE TABLE billing_invoices (id bigint PRIMARY KEY);\n")
	project.Write("db/migrations/0001_invoices.up.sql", "CREATE TABLE IF NOT EXISTS billing_invoices (id bigint PRIMARY KEY);\n")
	project.Write("db/queries/invoices.sql", "-- sgl.query(ListInvoices, many)\nSELECT id FROM billing_invoices;\n")

	vet := project.Run("vet")
	requireCode(t, vet, 1)
	assert.Contains(t, vet.Stdout, "Q078")
	assert.Contains(t, vet.Stdout, "0001_invoices.up.sql")
}

func generatedBody(source string) string {
	if index := strings.Index(source, "package "); index >= 0 {
		return source[index:]
	}
	return source
}

func TestExternalSchemasGenerateTheSameModelsThroughTheCLIThePlaygroundAndTheLibrary(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs the playground's native inspector")
	}
	t.Parallel()

	project := clitest.NewProject(t)
	project.Write("sgl.yaml", `version: 1
databases:
  - name: app
    dialect: postgres
    migrations: db/migrations
    queries: db/queries
    external_schemas: db/external
    go:
      package: store
      out: internal/store
`)
	project.Write("db/migrations/0001_items.up.sql", "CREATE TABLE items (id bigint PRIMARY KEY, name text NOT NULL);\n")
	project.Write("db/external/pg.sql", "CREATE TABLE pg_catalog.pg_tables (tablename name NOT NULL);\n")
	project.Write("db/queries/read.sql", "-- sgl.query(ReadTables, many)\n"+
		"SELECT i.id, t.tablename FROM items i JOIN pg_catalog.pg_tables t ON t.tablename = i.name;\n")
	requireCode(t, project.Run("generate"), 0)
	cliModels := project.Read("internal/store/models.go")
	require.NoError(t, os.RemoveAll(project.Path("internal")))
	libraryModels := libraryModels(t, os.DirFS(project.Path("")))

	repository, err := filepath.Abs(filepath.Join("..", "..", ".."))
	require.NoError(t, err)
	out := t.TempDir()
	inspect := exec.CommandContext(t.Context(), "go", "run", "seagull.sh/seagull/cmd/wasm/inspect", "-batch", project.Path(""), "-out", out)
	inspect.Dir = repository
	output, err := inspect.CombinedOutput()
	require.NoError(t, err, string(output))

	data, err := os.ReadFile(filepath.Join(out, "inspect.json"))
	require.NoError(t, err)
	var response struct {
		Files []struct {
			Name    string `json:"name"`
			Content string `json:"content"`
		} `json:"files"`
		OK bool `json:"ok"`
	}
	require.NoError(t, json.Unmarshal(data, &response))
	require.True(t, response.OK, string(data))
	var playgroundModels string
	for _, file := range response.Files {
		if file.Name == "models.go" {
			playgroundModels = file.Content
		}
	}
	require.NotEmpty(t, playgroundModels, string(data))
	assert.Equal(t, generatedBody(cliModels), generatedBody(playgroundModels), "the CLI and the playground generate the same models")
	assert.Equal(t, generatedBody(cliModels), generatedBody(libraryModels), "the CLI and the library generate the same models")
	assert.Equal(t, generatedBody(playgroundModels), generatedBody(libraryModels), "the playground and the library generate the same models")
}

func libraryModels(t *testing.T, files fs.FS) string {
	t.Helper()
	generator, err := seagull.New(dialect_engine_postgres.New())
	require.NoError(t, err)
	result, err := generator.Generate(t.Context(), seagull.Input{
		AnalysisInput: seagull.AnalysisInput{
			Migrations:        files,
			Queries:           files,
			ExternalSchemas:   files,
			MigrationDir:      "db/migrations",
			QueryDir:          "db/queries",
			ExternalSchemaDir: "db/external",
		},
		Package:     "store",
		PackagePath: "",
	})
	require.NoError(t, err)
	require.NoError(t, result.Err())
	for _, file := range result.Files {
		if file.Name == "models.go" {
			return string(file.Content)
		}
	}
	require.Fail(t, "the library generated no models.go")
	return ""
}
