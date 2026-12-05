---
title: Implement a migration backend or executor
description: "Describe an engine's migration SQL for migrate.CustomBackend, or implement migrate.ExecutorPort for another store, and verify its contracts."
section: How-to guides
subsection: Extensions
order: 950
---

# Implement a migration backend or executor

Use `migrate.CustomBackend` with a `migrate.BackendSpec` when the driver uses database/sql but its engine has no built-in migration backend. Implement `migrate.ExecutorPort` instead when a native driver or another history store needs different database operations.

## What you import

A backend is written against the migrate area of the `sdk` kit, `seagull.sh/seagull/sdk/migrate`, which holds `BackendSpec`, `CustomBackend`, the lock and executor ports, the lexical `Rules` and the errors. The area never links the analyser, a dialect or the code generator, so a service that only migrates stays small. If your database writes SQL text the way a built-in dialect does, you can also import that `dialect_engine_*` package to reuse its lexical rules. Errors for an unusable spec or a panic match `ErrInvalidConfig` and `ErrPanic` from the root package `seagull.sh/seagull`.

Before writing your own, check whether a built-in provider already fits. They are `migrate_backend_postgres` (and its `NewPgBouncer`), `migrate_backend_timescaledb`, `migrate_backend_cockroachdb`, `migrate_backend_mysql` (for MariaDB too), `migrate_backend_sqlite`, `migrate_backend_clickhouse` and `migrate_backend_duckdb`. Each one's `New` returns a `migrate.Backend`. Built-in providers describe their engines with the same `migrate.BackendSpec` fields available to a custom backend.

## Describe the engine's SQL

Define a `BackendSpec` with its placeholder renderer, history and seed DDL, idempotent seed-history insert and table-existence query. These are required fields. This spec is for HarbourDB, the database that [configure a built-in dialect](configure-a-dialect.md) gives a PostgreSQL dialect of its own, because its server runs PostgreSQL's SQL.

```go
package harbourmigrate

import (
	"strconv"

	"seagull.sh/seagull/sdk/dialect/dialect_engine_postgres"
	"seagull.sh/seagull/sdk/migrate"
)

var harbourSpec = migrate.BackendSpec{
	Name:        "HarbourDB",
	Placeholder: func(index int) string { return "$" + strconv.Itoa(index) },
	CreateHistoryTable: func(table string) string {
		return "CREATE TABLE IF NOT EXISTS " + table + ` (
    version          BIGINT      NOT NULL PRIMARY KEY,
    name             TEXT        NOT NULL,
    checksum         TEXT        NOT NULL,
    applied_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    duration_ms      BIGINT      NOT NULL,
    down_checksum    TEXT,
    last_statement   INTEGER,
    dirty            BOOLEAN     NOT NULL DEFAULT FALSE,
    splitter_version INTEGER,
    statements_hash  VARCHAR(64),
    rolling_back     BOOLEAN
)`
	},
	CreateSeedTable: func(table string) string {
		return "CREATE TABLE IF NOT EXISTS " + table + ` (
    version     BIGINT      NOT NULL PRIMARY KEY,
    name        TEXT        NOT NULL,
    checksum    TEXT        NOT NULL,
    applied_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    duration_ms BIGINT      NOT NULL
)`
	},
	InsertSeed: func(table, versionPlaceholder, namePlaceholder, checksumPlaceholder, durationPlaceholder string) string {
		return "INSERT INTO " + table + " (version, name, checksum, duration_ms) VALUES (" +
			versionPlaceholder + ", " + namePlaceholder + ", " + checksumPlaceholder + ", " +
			durationPlaceholder + ") ON CONFLICT (version) DO NOTHING"
	},
	TableExists: func(tablePlaceholder string) string {
		return "SELECT count(*) FROM information_schema.tables " +
			"WHERE table_schema = current_schema() AND table_name = " + tablePlaceholder
	},
	TableLock: &migrate.TableLockSQL{
		Create: func(table, constraint string) string {
			return "CREATE TABLE IF NOT EXISTS " + table + " (lock_id INTEGER NOT NULL PRIMARY KEY DEFAULT 1, " +
				"CONSTRAINT " + constraint + " CHECK (lock_id = 1))"
		},
		InsertRow: func(table string) string {
			return "INSERT INTO " + table + " (lock_id) VALUES (1) ON CONFLICT DO NOTHING"
		},
		Lock:    func(table string) string { return "SELECT lock_id FROM " + table + " FOR UPDATE" },
		TryLock: func(table string) string { return "SELECT lock_id FROM " + table + " FOR UPDATE NOWAIT" },
	},
	DefaultLock:        migrate.LockTable,
	Rules:              dialect_engine_postgres.New().Info().Lexical,
	TransactionalDDL:   true,
	TransactionalSeeds: true,
}
```

Table names reach the renderers after the same safe-identifier check the built-in backends use, so a renderer can interpolate them directly, while bind values arrive as the placeholders `Placeholder` renders. The history table needs the columns shown. The last three are nullable. `splitter_version` and `statements_hash` record resumable progress, and `rolling_back` marks a rollback running outside a transaction and is written with `TRUE` and `FALSE`. The executor creates the table only when it cannot read it, and takes an existing table to have every column.

Set `Rules` to the engine's SQL lexical rules. These govern statement splitting and
identify statements that must run outside a transaction. You can reuse a built-in
dialect's rules, such as `dialect_engine_postgres.New().Info().Lexical`, or supply
your own `migrate.Rules`.

Set `TransactionalDDL` when migrations and their history can commit together.
`TransactionalSeeds` controls seeds independently. For engines that cannot update
history rows in place, set `AppendOnlyHistory` and supply `CreateProgressTable` so an
interrupted migration resumes after its last recorded statement.

Choose an advisory or table lock if the engine supports one, or set `LeaseLock` for a lease in a lock table on an engine with neither. A spec with none of them must use `LockNone`, which leaves cross-process coordination to the application. The [migrate API reference](../reference/migrate-api.md) lists renderer and lock signatures, and each kind of lock has its own requirements.

- An advisory lock's `Wait` query should wait a bounded time on the server for the lock, as MySQL's `GET_LOCK(name, 5)` does. When it returns without the lock, the runner tries again, starting each try at least half a second after the one before.
- A table lock's transaction must accept `SELECT 1`, because the executor runs it there before each migration and seed and stops the run with `migrate.ErrLockLost` when the transaction has ended.
- A lease is renewed every 20 seconds and lasts two minutes. A run whose renewal finds the lease taken over cancels the migration or seed in progress and stops with `migrate.ErrLockLost`. A run whose lease expired renews it before the next migration or seed, and stops with the same error when it cannot.
- A table lock's `TryLock` must report a held lock as SQLSTATE `55P03`, through a `SQLState` method or as `SQLSTATE 55P03` in the error message, or with a message containing `could not obtain lock`.

## Construct and exercise the backend

Pass the completed spec to `migrate.CustomBackend`, then construct the migrator.

```go
backend := migrate.CustomBackend(harbourSpec, migrate.WithNamespace("app"))
migrator, err := migrate.NewMigrator(database, backend, files, "db/migrations")
if err != nil {
    return err
}
_, err = migrator.Up(ctx)
```

`CustomBackend` returns a backend value. The migrator, seeder or executor constructor reports an incomplete spec with an error wrapping `seagull.ErrInvalidConfig`, while invalid names and lock modes report `migrate.ErrInvalidIdentifier` and `migrate.ErrUnsupportedLock`. Verify the SQL against the actual engine before using it on a shared database.

`CustomBackend` renders bookkeeping SQL for the validated names at construction. A renderer that panics there makes the constructor report both `seagull.ErrInvalidConfig` and `seagull.ErrPanic`. An engine with a mutable current schema can set `SchemaSession.Query` and `SchemaSession.Qualify`. Each acquisition then reads its starting schema and renders its bookkeeping SQL once for those qualified names. `Qualify` must quote schema names as identifiers under the engine’s rules. A callback that fails during acquisition releases the lock and any dedicated work connection.

`SessionSetting` describes a session setting the engine cannot change inside a transaction. `Matches` recognises a statement that changes it, its `Read` query returns the original alphanumeric value and `Restore` supplies one `%s` placeholder for that value.

`Split` and the `Rules` callbacks run on each file. A panic in `Split` returns an error matching `seagull.ErrPanic`. A panic in a lexical callback produces an error naming the callback and the panic value before the file runs. The warning log contains the stack trace.

To run the backend from `sgl migrate`, register it in a [custom CLI](custom-cli.md) with `cli.WithMigrationBackend`. Its factory has the shape of a provider's `New`, so a function that returns `migrate.CustomBackend(harbourSpec, options...)` is one, and the CLI passes it the namespace, history table and lock that `sgl.yaml` sets.

## Implement the executor when SQL configuration is insufficient

Implement `migrate.ExecutorPort` and pass it to `migrate.NewMigratorFor(executor, files, directory, options...)`. Implement `migrate.SeedExecutorPort` and pass it to `migrate.NewSeederFor` when seeds are needed.

Return an empty history when its table is absent, because `Status` and `Validate` must work without creating tables. `EnsureMigrationTable` is called during the acquired run, while statement execution must apply both the `no_transaction` directive and the engine's own restrictions.

For resumable non-transactional work, record the completed statement index, splitter version and digest. Verify that prefix before skipping statements on retry. Add `migrate.HistoryEditorPort` if the executor supports force and repair, and `migrate.SeedLockTrierPort` if it supports non-blocking seed locks. See [executor contracts](../reference/migration-runtime.md#other-databases-and-drivers), including the acquisition-context lifetime rule for transaction locks.

## Verify failure paths

Test concurrent acquisition through separate executors, cancellation, interrupted SQL, checkpoint failures, checksum validation and seed history. For a table lock, also end its transaction from the server part-way through a run, and check that the run stops with `migrate.ErrLockLost` before the next migration. Check that acquisition errors run no migration SQL and that release does not leave a held database lock in a pooled connection.

Keep persisted names and lock keys stable across deployments.
