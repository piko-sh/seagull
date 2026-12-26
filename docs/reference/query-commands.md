---
title: Query commands
description: A query command determines how the generated method executes and what
  it returns, provided the dialect supports the SQL and the emitter supports the command.
section: Reference
subsection: Core
order: 190
---

# Query commands

The command in `sgl.query(Name, command)` determines how the generated method executes
and what it returns, provided the dialect supports the SQL and the emitter supports the
command. A static method takes `ctx`, followed by the query's parameters when it has any.
Each command gives its method a return value:

| Kind | Return value | Behaviour |
|---|---|---|
| `one` | `(<Name>Row, error)` | One row, or the driver's no-rows error when nothing matches. |
| `many` | `([]<Name>Row, error)` | All matching rows. |
| `exec` | `error` | Executes without reading result rows. |
| `asyncexec` | `error` | Executes a ClickHouse mutation that completes asynchronously. |
| `execrows` | `(int64, error)` | Affected-row count. Refused on ClickHouse. |
| `execresult` | `(sql.Result, error)` or `(pgconn.CommandTag, error)` | Driver result. Refused on ClickHouse. |
| `stream` | `iter.Seq2[<Name>Row, error]` | A range-over-func iterator that scans one row at a time. |
| `batch` | `error` | Executes once for each item of a slice of `<Name>Params`, as [batch execution](query-commands.md#batch-execution) describes. |
| `copyfrom` | `(int64, error)` with pgx, `error` otherwise | Bulk insertion, as [copying rows](query-commands.md#copying-rows) describes. |

With the preset's `WrapErrors` set, every error a method returns is labelled with the
error prefix and the method's name, such as `sgl: GetUser: ...`, and still matches the
error beneath with `errors.Is`. [Labelled errors](generated-go.md#labelled-errors-wraperrors)
describes the labels.

## Reading and writing rows

The single-row, streaming and ClickHouse-specific commands each have details beyond the
table. A `one` method returns `sql.ErrNoRows`, or `pgx.ErrNoRows` with pgx, when nothing
matches. With `optional: true` it returns `(<Name>Row, bool, error)` instead, and a miss
is `(zero, false, nil)`, as [optional single rows](../how-to/optional-one.md) shows.

A `stream` method can be called as `for row, err := range queries.Name(ctx, params)`.
It scans one row at a time without buffering the result set, and breaking out of the loop
closes the rows. Its return type is `iter.Seq2[<Name>Row, error]` under the default preset,
while a preset with `ModernIdioms` off returns `func(func(<Name>Row, error) bool)`, which
has the same underlying type. [Streaming rows](../how-to/stream-rows.md) shows it in use.

`execrows` and `execresult` are refused on both ClickHouse emitters
([Q059](diagnostics.md#q059)), because the ClickHouse driver provides neither affected-row
counts nor an insert result. `asyncexec` is accepted only for asynchronous ClickHouse
mutations ([Q041](diagnostics.md#q041)). Its method returns once the server accepts the
mutation, which does not mean the mutation has completed.
[Asynchronous mutations](../how-to/async-mutations.md) covers their use.

## Batch execution

A `batch` method takes `items []<Name>Params` and returns only `error`. An empty slice
sends nothing, and result rows, including those from `RETURNING`, are discarded, which is
why [Q009](diagnostics.md#q009) warns when the query returns rows. How the items reach the
database depends on the emitter:

| Emitter | Execution |
|---|---|
| pgx | Queues all statements in one `pgx.Batch`. A plain `INSERT` with one row of distinct placeholders groups rows up to the bind limit. A statement-level trigger fires once per chunk. Other statements, including upserts, run once per item. Returns the first failing statement's error, or else the error closing the batch reports, such as a deferred constraint failing at commit. |
| database/sql | Sends chunked multi-row `INSERT`s, or one statement per item for some clauses after `VALUES`, as described below. On DuckDB, a plain `INSERT` whose values the appender stores as the `INSERT` would appends its rows through duckdb-go's appender instead, and on ClickHouse one whose values clickhouse-go appends as they are goes through its batch insert, when the writer is a `*sql.DB`. |
| Native ClickHouse | Appends rows through `PrepareBatch` when the row contains only placeholders, and otherwise sends chunked multi-row `INSERT`s. |

For database/sql and native ClickHouse, the statement must be an `INSERT` into a named
table, with exactly one `VALUES` row containing every parameter. Other shapes are
[Q060](diagnostics.md#q060). A trailing clause can reference inserted values through
the engine's own form, such as `EXCLUDED.name` or `VALUES(name)`.

On PostgreSQL, CockroachDB, TimescaleDB and DuckDB, the database/sql emitter sends an
upsert once per item, because a PostgreSQL statement cannot change the same row twice.
SQLite, MySQL and MariaDB apply the rows of one statement in turn, so an upsert shares a
statement there unless it holds a subquery or a function reporting on the statement before
it, and a single row runs the query's own SQL.

With `complete: true` the method returns an error matching `ErrSglIncompleteBatch` when the
database wrote a different number of rows from the number it was given. Generation refuses it
with [Q059](diagnostics.md#q059) where that number proves nothing:

- on ClickHouse, which does not report the number of rows;
- for an upsert or a `REPLACE` on MySQL and MariaDB, which count an updated row twice;
- for a statement with `RETURNING`;
- for an `UPDATE`, a `DELETE` or an `INSERT ... SELECT`, where one input can write any number
  of rows.

Multi-row statements are chunked under the engine's
bind-variable limit, and on ClickHouse they use typed placeholders and at most 1024 bound
values per statement. A `VALUES` row that on its own binds more variables than one
statement allows could not be sent at all, so it is refused when the code is generated
([Q060](diagnostics.md#q060)). Such a query needs fewer columns per statement, or the
values every row shares moved into the SQL. Separate statements can commit separately
unless the caller supplies a transaction, and with `WrapErrors` a failed statement's error
names the row it starts at, counted from zero. [Bulk writes](../how-to/bulk-writes.md)
shows the patterns in use.

Two engines have a faster path for a plain `INSERT`. On DuckDB, database/sql uses duckdb-go's appender for a plain `INSERT INTO` with one
`VALUES` row of distinct placeholders in column order, when every value can be stored
as the equivalent `INSERT` would store it. Supported values include integers, floats,
booleans, strings, bytes, dates, timestamps and non-null lists of them. Each chunk is
written atomically through a connection from the supplied `*sql.DB`. Inside `WithTx`, or
with a `*sql.Conn` or wrapper, the method sends SQL statements instead.

On ClickHouse, database/sql uses clickhouse-go's batch insert for a plain `INSERT INTO`
with one `VALUES` row of distinct placeholders when the driver can append every value
unchanged. Supported values include integers up to 64 bits, strings, UUIDs, dates,
times, and arrays or maps of them. Floats, decimals, addresses, tuples, enums and
override types keep the SQL statements. Each chunk is sent in one transaction. Inside
`WithTx`, or behind a wrapper, the method sends SQL statements instead.

## Copying rows

A `copyfrom` method also takes `items []<Name>Params`, but its return value and the SQL
it accepts depend on the emitter:

| Emitter | Execution | Return value |
|---|---|---|
| pgx | PostgreSQL `COPY FROM STDIN` | `(int64, error)`, including the copied-row count |
| database/sql | Chunked multi-row `INSERT`s | `error` |
| Native ClickHouse | `PrepareBatch` | `error` |

pgx requires an `INSERT` into a named table with an explicit column list and one
`VALUES` row containing only placeholders. No clause may follow it, including
`ON CONFLICT` or `RETURNING` ([Q060](diagnostics.md#q060)). Because COPY writes values in
binary, types that need registering on each connection, such as `ltree`, composites and
enum arrays, are refused ([Q059](diagnostics.md#q059)), and `batch` handles those cases
instead.

Native ClickHouse requires the same single-row `INSERT` shape, with only placeholders in
its `VALUES` row (Q060). database/sql uses the multi-row shape of `batch`, but it keeps
multi-row chunks even when a clause follows `VALUES`, and the engines treat a repeated key
in one chunk differently. MySQL, MariaDB and SQLite apply each row of a multi-row upsert in
turn, so a repeated key updates the row an earlier item wrote, as `batch` would.
PostgreSQL, CockroachDB and TimescaleDB refuse a statement that updates one row twice, and
DuckDB keeps the first row. On those engines, database/sql therefore refuses with Q060 a
`copyfrom` that updates or replaces a conflicting row (`ON CONFLICT ... DO UPDATE`,
`INSERT OR REPLACE`), because whether it worked would depend on where the chunks fall.
`batch` sends each item separately and has no such limit, and `ON CONFLICT ... DO NOTHING`
is accepted. An empty slice sends nothing on any emitter.
