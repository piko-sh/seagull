---
title: Configure multiple databases
description: Give each database a unique name, dialect, source directories and non-overlapping
  output directory.
section: How-to guides
subsection: Projects
order: 850
---

# Configure multiple databases

When one application talks to more than one database, declare each in `sgl.yaml` with a unique name, its own SQL inputs and its own generated package. The output directories must not share or contain one another, and a configuration may declare up to 256 databases. This configuration pairs a PostgreSQL database with a local SQLite one:

```yaml
version: 1
databases:
  - name: operational
    dialect: postgres
    migrations: db/operational/migrations
    queries: db/operational/queries
    go:
      package: operational
      out: internal/operational
      driver: pgx
  - name: local
    dialect: sqlite
    migrations: db/local/migrations
    queries: db/local/queries
    go:
      package: local
      out: internal/local
```

## Generate one or both packages

While you integrate one database, you can generate its package alone. Validate the complete configuration first, then generate the package you are integrating:

```sh
sgl config validate
sgl --database local generate
```

If several databases share an `out`, validation reports it once and names the databases that write to it. If one `out` sits inside another, validation names the nearest one that holds it.

Without `--database`, generation processes every entry, so to check all committed output, run:

```sh
sgl generate --check
```

In the application, construct each generated package with the connection for its own database.

## Select a database for runtime commands

Migration, seed and schema-diff commands operate on one database, so choose it explicitly:

```sh
sgl --database local migrate status --dsn file:local.db
sgl --database local migrate up --dsn file:local.db
```

Then repeat for the other entry with its own connection string. Each run is separate, so a failure in one does not undo changes in the other.

See [configuration](../reference/configuration.md) for per-database settings and [migration commands](../reference/cli.md#migrate-and-seed) for the runtime options.
