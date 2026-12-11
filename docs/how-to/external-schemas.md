---
title: Use external schemas for analysis
description: Type-check queries against system catalogues, extension views and tables
  owned by another service.
section: How-to guides
subsection: Queries
order: 610
---

# Use external schemas for analysis

Use `external_schemas` to type-check queries against objects your migrations leave to
the database, an extension or another service.

Seagull uses these files for analysis. `sgl migrate` runs the migrations from their own
directory. `sgl schema diff` compares the migrations with the database without reading
the external files. `sgl schema dump` omits external objects, and `models.go` omits
external tables and views. Seagull generates a Go type for an external enum only when
a query uses it.

## Declare the external DDL

To query the PostgreSQL `pg_catalog.pg_tables` view, describe the columns you read in
`db/external/pg_catalog.sql`. A `CREATE TABLE` declaration gives the analyser those
columns without needing the view's definition.

```sql
CREATE SCHEMA IF NOT EXISTS pg_catalog;

CREATE TABLE pg_catalog.pg_tables (
    schemaname NAME NOT NULL,
    tablename  NAME NOT NULL
);
```

Seagull reads a single `.sql` file or the `.sql` files directly in the configured directory,
in filename order. When building the schema from files, Seagull loads external definitions
first. A migration can create a view over an external table. An external view can refer
only to objects available before the migrations run.

## Point `sgl.yaml` at the external schemas

Add `external_schemas` to your database entry in `sgl.yaml`.

```yaml
version: 1

databases:
  - name: app
    dialect: postgres
    migrations: db/migrations
    queries: db/queries
    external_schemas: db/external
    go:
      package: store
      out: internal/store
      driver: pgx
```

You can use `external_schemas` with `migrations`, `schema_path` or `schema_from`. Keep
the external path separate from `migrations`, `queries` and `schema_path`. None of these
three paths may contain the external path or sit inside it.

## Keep ownership of each object in one place

Seagull reports [Q078](../reference/diagnostics.md#q078) when a migration creates or
modifies an object in the external files. The rule also applies to
`CREATE TABLE IF NOT EXISTS`. Remove the external declaration when your migrations
take over the object. If another system owns it, leave it in the external files and
remove the conflicting migration statement.

With `schema_from`, Seagull uses the database's definition when the object already exists
and marks the object external. If the declared column names or enum values differ from
the live ones in content or order, Seagull reports [Q079](../reference/diagnostics.md#q079).

## Write and check queries against the external tables

Create `db/queries/catalog.sql`.

```sql
-- sgl.query(ListTablesInSchema, many)
SELECT tablename
FROM pg_catalog.pg_tables
WHERE schemaname = $1;
```

On PostgreSQL, CockroachDB and TimescaleDB, qualify the object with its schema as shown,
or add the schema to `dialect_options.search_path` to use an unqualified name.

Validate the configuration, check the SQL and preview the generated Go code.

```sh
sgl config validate
sgl vet --strict
sgl generate --diff
```

Look for `ListTablesInSchema` in `catalog.sql.go`. Seagull generates the query method
without adding a `pg_tables` model to `models.go`.

## Pass external schemas from Go

Set `ExternalSchemaDir` on `seagull.AnalysisInput` to read definitions from the
same file system as the migrations.

```go
project := os.DirFS(".")
result, err := generator.Generate(ctx, seagull.Input{
	AnalysisInput: seagull.AnalysisInput{
		Migrations:        project,
		MigrationDir:      "db/migrations",
		QueryDir:          "db/queries",
		ExternalSchemaDir: "db/external",
	},
	Package: "store",
})
```

For definitions in a separate file system, set `ExternalSchemas` to that file system and
use a path relative to its root. See the [generator API reference](../reference/generator-api.md#generation).
