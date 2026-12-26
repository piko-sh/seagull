---
title: Known limitations
description: What schema input and static SQL can establish, where drivers constrain generation, and the workarounds for the remaining gaps.
section: Reference
subsection: Core
order: 42
---

# Known limitations

Seagull resolves queries against a snapshot of the schema, built from migrations, a schema file or a live schema source. Executing a query also depends on things that snapshot cannot hold, such as the data, privileges, connection settings, installed extensions and driver build, so this page lists where static analysis and the drivers stop.

## Working around a gap

Most entries below come down to one of a few gaps, each with a standard workaround.

- **A column typed `any`**. Cast it in the SQL (`CAST(x AS bigint)`, `x::bigint`) or pin
  it in the query header with
  [`-- sgl.column(name, type: bigint)`](directives.md#type-override-sglcolumn).
- **A parameter typed `any` or badly named**. Cast the placeholder (`$1::bigint`,
  `CAST(? AS SIGNED)`) or name and type it with
  [`-- $1 as sgl.param(name, type: int8)`](directives.md#sglparamname-type-nullable-default).
- **A `Null` for a value that is never NULL**, or the reverse. Set `nullable:` on the
  same `sgl.column` or `sgl.param` directive.
- **An unknown function** ([Q005](diagnostics.md#q005)). Declare it under
  `custom_functions` in [the database's configuration](configuration.md#database). Each
  dialect's built-in catalogue holds the functions applications commonly call, checked
  against the engine, rather than every function the engine has. Administrative and
  niche families are the usual gaps. Until it is declared, such a call is typed `any` and
  its query goes to the writer.
- **A query Seagull cannot analyse**. `sgl generate` leaves that query out and writes the
  rest of the package ([CLI](cli.md)). Build it at run time with the
  [runtime query builder](runtime-builder.md), or keep it in hand-written Go.

## Generated code and drivers

A driver has to bind each argument and scan each result, but an engine type can be known to analysis even where the chosen driver has no conversion for it. Q059 identifies such unsupported representations, and the query then needs to project a supported scalar, convert in SQL or use a different supported driver. A driver compiled with optional extensions can also require additional build tags, as the [driver matrix](driver-matrix.md) notes.

## Overrides

An override declares a Go destination or a SQL type the user knows, and it follows the column only while analysis can preserve the column's identity. A direct projection, rename or view keeps that identity, while a converting cast or two different origins in a set operation lose it. Nullability changes too, because a column that was non-null in the source can be null on the unmatched side of an outer join. A query-level declaration narrows the contract when the caller can guarantee it, as [type mapping](type-mapping.md) describes.

## Nullability and typing

The analyser describes possible rows without evaluating the query, so some predicates and functions guarantee a result that the type rules cannot prove. When the application requires a narrower type, a declared function signature, a cast or an explicit nullability directive supplies it. [Analysis guarantees](../explanation/analysis-guarantees.md) explains why.

## Parameters

A parameter gets its type from its SQL use, a resolved comparison, an unambiguous assignment or a declaration. Because some overloads accept several input types for the same call, a placeholder with no decisive use needs a cast or an explicit `sgl.param` type.

## Schema replay and DDL

Replay models the schema changes it can read from SQL, so dynamic statements in procedural code and view columns chosen from live data can require an explicit schema declaration. Recursive view derivation and parsing also have bounded depth and work, and where a view’s shape is unavailable, Q069 records the incomplete source. Querying an unmodelled source can produce a diagnostic with reason `not_modelled`, and [schema catalogue](../explanation/schema-catalogue.md) explains how replay builds the schema.

PostgreSQL and TimescaleDB can resolve a `COMMENT ON TYPE` target supplied by an
extension or created implicitly for a table or an array. On the CockroachDB 26.4.0
profile, Seagull diagnoses a schema-qualified table, ordinary view or domain used as
the target. Unqualified names and objects supplied outside the migrations still depend
on the server's catalogue and search path, so those cases need checking on the database
that will apply the migration.

PostgreSQL and TimescaleDB accept a database-qualified type comment only when its
prefix matches the connected database, while CockroachDB and DuckDB can update a type
in another database. Offline schema sources supply no database identity, even when
the prefix matches the configured project label, so on all four dialects replay reports
Q069 at the full target of `COMMENT ON TYPE other_db.inventory.mood` and preserves
the local comment. `COMMENT ON TYPE inventory.mood` updates the local type.

## Migrations at run time

Migration execution takes place on a real connection, where session and transaction lifetime affect the search path, temporary settings and the meaning of `SET LOCAL`. Names need qualifying when different sessions could resolve different objects, as [sessions and the search path](migration-runtime.md#sessions-and-the-search-path) describes.

## Diagnostics

Static diagnostics cover the grammar and semantic checks Seagull models, but a database can still reject a statement at execution. `sgl vet` gives source-located findings, while only application integration tests cover the engine and settings that are deployed. Query discovery reads the configured directory's top level and warns about SQL files in subdirectories with Q077. The [diagnostics reference](diagnostics.md) lists every code.

## PostgreSQL

A three-part relation name such as `database.public.items` resolves as `public.items`. PostgreSQL requires the prefix to equal the connected database, but the supplied catalogue lacks the database identity to verify that condition. General structural Go scanning of composite values also needs a driver-specific representation, so a query selects the fields or converts a whole row with `to_jsonb` instead. PostgreSQL analysis preserves a function's declared named composite, including a single-attribute one.

## CockroachDB

A query can reference distinct databases that both contain `public.items`, but the supplied schema lacks the database identity needed to distinguish them. A three-part reference therefore receives Q003 with reason `not_modelled` at the full name. A migration targeting it leaves local relations intact.

## TimescaleDB

Toolkit extensions expose operators, functions and overloads that depend on the installed versions, so an absent signature and its data access need declaring in `custom_functions`.

## MySQL

Connection character set, row size and SQL modes can change what the server accepts. For example, a multi-byte character set can make an otherwise legal declared string length exceed the row limit. A migration therefore needs checking on the server configuration it will run against.

## MariaDB

MariaDB's native grammar, sequence handling and built-in functions have their own support, which the MariaDB provider supplies. Additional functions the application calls need declaring.

## SQLite

SQLite permits values with a different storage class from a column’s declared type, so a generated Go field relies on the application maintaining the type it declares. Both stock SQLite drivers also require a matching build for optional engine extensions.

## DuckDB

The supplied schema has no identity for an attached catalogue, so a reference to `catalogue.schema.table` receives Q003 with reason `not_modelled`, including in a subquery. A migration targeting it leaves local objects intact. Dotted struct fields still resolve in the query’s own scope.

An argument of a table macro stays `any` when the macro's body gives the same name to an alias without writing `AS`. Write `AS` before the alias, or name the type with [`type:`](directives.md#sglparamname-type-nullable-default).

## ClickHouse

The server can return values for which clickhouse-go has no matching reader, so an opaque aggregate state needs a scalar representation such as `toString` or `finalizeAggregation`. Server settings can also affect tuple naming and JSON output.

## Not supported yet

These features need additional grammar, catalogue coverage, configuration or output contracts. The following alternatives work with the current interfaces.

- **Models in a separate package**, or sharing models across packages. Generate one
  package per database and share types through `go_type` overrides.
- **PostgreSQL composite types read structurally** (records, arrays of rows, `unnest` of
  row arrays). Select the fields you need, or `to_jsonb(x)` and a JSON override.
- **Batch commands returning rows** (`batchone`, `batchmany`). Use `command: batch` and
  read back with a query, or `RETURNING` on a single-row command.
- **Checking queries against a live database** in `sgl vet`. Use the
  [live schema](../how-to/live-schema.md) as the schema source, and the integration tests
  of the application.
- **Other migration layouts** (goose, dbmate, tern, sql-migrate single files,
  directory-per-migration). Seagull reports them ([Q048](diagnostics.md#q048)). Split
  them into `NNN_name.up.sql` and `NNN_name.down.sql`.
- **PostgreSQL 18 `RETURNING old.col` / `new.col`**. Return the columns you need from a
  CTE.
- **`MERGE`** (PostgreSQL 15+, DuckDB 1.4+). Write `INSERT ... ON CONFLICT` or separate
  statements.
- **DuckDB `SELECT * EXCLUDE`/`REPLACE` and `COLUMNS(...)`**. List the columns.
- **DuckDB `from_json`/`json_transform` typed from the structure**. Cast the result or
  pin it with `sgl.column`.
- **Extension types, operators and functions** (pgvector, PostGIS, hstore, ltree). Declare the functions under `custom_functions` and map the types with
  overrides.
- For system catalogues such as `pg_catalog`, `information_schema` and
  `timescaledb_information`, declare the relations and columns your queries read in
  [external schema files](../how-to/external-schemas.md).
- **PostgreSQL 17 `JSON_TABLE`**. Use `jsonb_to_recordset` or `jsonb_array_elements`.
- **Naming controls** (all-capitals runs such as `HTTPID`, configurable initialisms, a
  project-wide rename map). Alias columns and name parameters with `sgl.param`.
- **Column override globs** (`*.id`). List each column, or override the SQL type.
- **Result columns of a MySQL `CALL`** that returns a result set. Run the query the
  procedure runs.
- **MariaDB system-versioned and application-time tables** (`FOR SYSTEM_TIME AS OF`,
  `PERIOD FOR ... WITHOUT OVERLAPS`). Keep these queries in Go.
- **MySQL and MariaDB spatial functions**. Declare the ones you use under
  `custom_functions`.

## Declined

Some requests are out of scope for the built-in engines.

- ClickHouse disables `runningDifference` and `neighbor` by default, so Seagull leaves them out of the built-in catalogue. Use a window function such as `lagInFrame`.
- Spanner, BigQuery and SQL Server have no built-in dialect. A dialect written outside Seagull plugs in through `dialect_kit`. [Plug in an external database engine](../how-to/external-engine.md)
