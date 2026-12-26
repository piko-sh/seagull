---
title: Use prepared statements
description: Enable go.prepared, regenerate, call store.Prepare and construct Queries
  from the returned PreparedDBTX. Close the prepared wrapper when its owner shuts
  down.
section: How-to guides
subsection: Connections
order: 550
---

# Use prepared statements

If your application runs the same static queries many times through database/sql, you can have Seagull generate a wrapper that prepares them once and reuses them. Whoever creates the wrapper also closes it when those statements are no longer needed.

## Enable prepared-file generation

Set `prepared: true` inside the database's `go` configuration, then run `sgl generate`:

```yaml
go:
  package: store
  out: internal/store
  prepared: true
```

This emits `prepared.go` but does not prepare any statement at generation time. The CLI leaves the setting off unless you set it, but if you generate from Go, use the database/sql emitter, `emit_driver_databasesql` from `seagull.sh/seagull/sdk/emit/emit_driver_databasesql`, which is also the default when `seagull.New` is given no emitter. That emitter writes the file by default unless you build it with `emit_driver_databasesql.New(emit_driver_databasesql.WithPrepared(false))`.

## Prepare and use the wrapper

At start-up, call `store.Prepare` with the application's database, and arrange to close the returned wrapper when the application shuts down:

```go
	prepared, err := store.Prepare(ctx, database)
	if err != nil {
		return fmt.Errorf("preparing queries: %w", err)
	}
	defer func() { _ = prepared.Close() }()
```

Then build the queries on the wrapper rather than on the database, so that static methods use the prepared statements:

```go
	queries := store.New(prepared)
```

If preparation fails, setup stops before the wrapper is used. `Prepare` has already closed the statements it prepared before the failing one, and joins any error closing them to the one it returns, so there is no wrapper to close. Only static methods use prepared statements, so queries whose SQL changes at runtime, including batches and runtime builders, go directly to the underlying connection.

## Prepare statements as queries need them

Use `store.PrepareLazy` when some tables may be missing at start-up, for example when
your application migrates optional tables separately.

```go
	prepared := store.PrepareLazy(database)
	defer func() { _ = prepared.Close() }()
	queries := store.New(prepared)
```

Each static query is prepared when first used and cached once preparation succeeds. If
preparation fails because a table is missing, apply its migration and call the query again.

In a transaction, a query without a cached statement runs directly on the transaction.
Preparation runs in the background so the transaction can finish even when it holds the
only connection. The default background timeout is 30 seconds. Pass a positive duration
to `WithWarmTimeout` to change it.

```go
	prepared := store.PrepareLazy(database, store.WithWarmTimeout(5*time.Second))
```

See the [generated Go reference](../reference/generated-go.md#preparedgo) for error
handling and concurrent use.

## Keep preparation inside transactions

Transactions keep the benefit of preparation when you start them from this `Queries` value with `WithTx` or `RunInTx`, because the wrapper binds its statements to the transaction. `RunInTx` needs the underlying `*sql.DB`, which the wrapper exposes:

```go
	err = queries.RunInTx(ctx, prepared.UnderlyingDB(), func(inTransaction *store.Queries) error {
		return loadTideTimes(ctx, inTransaction)
	})
	if err != nil {
		return fmt.Errorf("loading tide times: %w", err)
	}
```

The callback uses the transaction-bound value as in the [transaction guide](transactions.md). Closing the prepared wrapper releases the statements but does not close or take ownership of the application's database. Queries on the wrapper fail after that with an error matching `store.ErrSglPreparedClosed`, so close it once the application has stopped using it.

`go.prepared` is available only for database/sql on engines whose driver can prepare the generated statements, so setting it with pgx, native ClickHouse or ClickHouse through database/sql is a configuration error. See [prepared.go](../reference/generated-go.md#preparedgo) for exclusions and signatures.

The [working example](../../examples/sqlite/025_prepared_statements) includes connection setup and tests. From the repository root, run:

```sh
cd examples/sqlite/025_prepared_statements
go test .
```
