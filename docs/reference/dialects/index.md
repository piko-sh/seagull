---
title: Dialect reference
description: Supported SQL, drivers and runtime behaviour for each dialect.
section: Reference
subsection: Dialects
order: 0
---

# Dialect reference

Each page covers one member of a database family. SQL recognition, inferred types, emitter support, migration execution and live introspection are separate capabilities.

- [PostgreSQL](postgres.md)
- [CockroachDB](cockroachdb.md)
- [TimescaleDB](timescaledb.md)
- [MySQL](mysql.md)
- [MariaDB](mariadb.md)
- [SQLite](sqlite.md)
- [DuckDB](duckdb.md)
- [ClickHouse](clickhouse.md)

The [driver matrix](../driver-matrix.md) compares generated APIs. All eight dialects generate without a running server. Built-in live introspection covers the PostgreSQL family (PostgreSQL, CockroachDB and TimescaleDB) and SQLite. Adding a runtime driver does not add introspection. Connecting to DuckDB (`migrate`, `seed`, `schema diff`) needs a [custom `sgl` binary](../cli.md#custom-binaries) that links its cgo driver.

The [known limitations](../limitations.md) record the places where a dialect reads SQL less precisely than its engine.

Spanner, BigQuery (GoogleSQL) and SQL Server have no built-in dialect. To supply your
own SQL rules, [plug in an external database engine](../../how-to/external-engine.md).

A dialect either reads a query in full or reports [Q010](../diagnostics.md#q010).
Malformed or unsupported syntax is rejected at its source location, rather than
analysing a partial statement.
