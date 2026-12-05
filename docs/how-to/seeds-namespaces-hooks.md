---
title: Apply seeds, namespaces and hooks
description: "Configure a seed directory and a namespace that belongs to the application."
section: How-to guides
subsection: Migrations
order: 590
---

# Apply seeds, namespaces and hooks

Seed files hold reference data, such as a menu or a list of countries, and Seagull applies them separately from schema migrations. Give the application one namespace for its migration and seed history, and configure the CLI and the embedded runner to agree on it so that both read the same history.

If you run seeds from Go, the seeder, the migrator, their hooks and the backend options are in `seagull.sh/seagull/sdk/migrate`, and the backend for each database is a `migrate_backend_*` provider under it, such as `seagull.sh/seagull/sdk/migrate/migrate_backend_sqlite`. [Run migrations at application start-up](startup-migrations.md#what-you-import) lists the backend for each database.

## Give the application its own history names

A namespace keeps the application's history tables and locks apart from any other user of the database. Construct the backend with the chosen namespace:

```go
backend := migrate_backend_sqlite.New(migrate.WithNamespace("chippy"))
```

Set `migrate.namespace: chippy` in the corresponding CLI database configuration too. Both then use `chippy_migrations`, `chippy_seeds` and namespace-derived lock names. Changing the namespace creates a different history and coordination identity, so follow [configure locks](configure-locks.md) before changing it in a deployment.

## Apply the seed directory

Put numbered seed files such as `001_menu.sql` in a separate `db/seeds` directory, and write their data idempotently if a seed might be retried or deliberately rerun. Then construct a seeder using the same backend as the migrator:

```go
	seeder, err := migrate.NewSeeder(database, backend, files, "db/seeds")
	if err != nil {
		return err
	}
```

Call it once the migrations have run, so the tables it writes to exist:

```go
applied, err := seeder.Apply(ctx)
if err != nil {
    return err
}
```

A successful seed is recorded in its own history, so later calls skip it. A seed and its history normally share a transaction, so a failed seed leaves no changes. ClickHouse has no such transaction, so it records each completed statement and resumes a failed seed without repeating it, and if you edit an interrupted seed, the runner returns `migrate.ErrSeedChangedSinceInterrupted` until you restore the file or reseed. On engines whose DDL commits implicitly, a failed seed with schema changes can leave partial effects, so review them before retrying.

The CLI offers the same operations. To inspect and apply the configured directory, run:

```sh
sgl seed status
sgl seed apply
sgl seed status
```

## Rerun seeds deliberately

`sgl seed reseed`, or `Seeder.Reseed(ctx)`, clears the recorded seed history and applies the files again without first restoring earlier data values, so inspect the writes first and confirm that applying them again is intended.

To observe schema migration boundaries, add hooks to the migrator with `migrate.WithBeforeRun`, `migrate.WithAfterMigration` and the other hook options, as [migration observability](migration-observability.md) shows, although seeders ignore migration-only hooks. [Migration and seed files](../reference/migration-files.md#seed-files) gives the naming rules.

The [working example](../../examples/sqlite/029_seeds_namespaces_hooks) includes connection setup and tests. From the repository root, run:

```sh
cd examples/sqlite/029_seeds_namespaces_hooks
go test .
```
