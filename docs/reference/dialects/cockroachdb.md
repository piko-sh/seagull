---
title: CockroachDB
description: "CockroachDB query forms, parameters, migrations and drivers, and how they differ from PostgreSQL."
section: Reference
subsection: Dialects
order: 130
---

# CockroachDB

A database uses the CockroachDB dialect when its `sgl.yaml` entry sets `dialect: cockroachdb`, and a Go program selects it with `dialect_registry.New("cockroachdb", ...)`.

## Capability summary

The table below summarises how the dialect parses, generates, introspects and migrates.

| Concern | Contract |
|---|---|
| Parser family | PostgreSQL |
| Generated API | database/sql or pgx |
| Live introspection | Yes, PostgreSQL-family source |
| Runtime migrations | Non-transactional migrations, with a lock table by default. |

[Known limitations](../limitations.md#cockroachdb) records inference gaps and workarounds, and the
[driver matrix](../driver-matrix.md) compares generated APIs.

The [engine guide](../../how-to/cockroachdb.md) and [runnable examples](../../../examples/cockroachdb) cover execution. Parser limits affect analysis, not server execution.

## What Seagull understands

The CockroachDB dialect starts from the PostgreSQL dialect, and the list below describes what it reads and where it follows CockroachDB instead.

- PostgreSQL query and schema forms, with the CockroachDB differences below. Parser
  acceptance can exceed engine support, as [known limitations](../limitations.md#cockroachdb) records.
- CockroachDB types such as `STRING`, `INT8` defaults and `unique_rowid()`.
- CockroachDB-specific functions registered on top of the PostgreSQL catalogue, among them
  `gen_random_ulid`, `unordered_unique_rowid`, `uuid_generate_v4`, `ulid_to_uuid`,
  `follower_read_timestamp`, the fuzzy matching functions `levenshtein`, `soundex`,
  `metaphone` and `difference`, and `array_cat_agg`. The SHA digests return hexadecimal
  `STRING`, `num_nulls` an `INT8` and `pg_sleep` a boolean, as CockroachDB has them.
- PostgreSQL functions CockroachDB 26.4 lacks or has not implemented, such as
  `regexp_count`, `regexp_match`, `pg_advisory_lock`, `pg_notify`, `date_bin`,
  `make_interval`, the interval justifications, the range constructors, `date_add`,
  `date_subtract`, `trim_array`, `word_similarity` and the transaction identifiers
  `txid_current` and `pg_current_xact_id`, are left out of the catalogue, so a call of one
  is an unknown function ([Q005](../diagnostics.md#q005)) rather than a query that fails
  on the server. So are the relation size functions such as `pg_table_size`, which
  CockroachDB has only for a `regclass` and which always return `NULL`. The jsonpath
  queries, `to_date`, `to_number`, `factorial`, `scale`, `min_scale`,
  `trim_scale`, `any_value`, `pg_size_pretty`, `pg_size_bytes`,
  `pg_database_size` and the transaction advisory locks are typed as on PostgreSQL, while
  `gcd` and `lcm` take `INT8` or `DECIMAL` operands, as CockroachDB 26.4 has them.
- Functions are typed as CockroachDB 26.4 returns them on the wire where it differs from
  PostgreSQL.
  - `ln`, `log` and `log10` of an integer are a `DECIMAL`, and `log` of a `FLOAT8` base a
    `FLOAT8`.
  - `bit_and`, `bit_or` and `bit_xor` are an `INT8` over any integer and a `VARBIT` over bits.
  - `sum` of an integer is a `DECIMAL`, and of a `FLOAT4` a `FLOAT8`.
  - `length`, `octet_length`, `strpos`, `position`, `ascii`, `width_bucket`, the array
    positions and `ntile` are an `INT8`.
  - `extract` and `date_part` are a `FLOAT8`.
  - `div` of integers is an `INT8`, and of floats a `FLOAT8`.
- pg_trgm's `%` between strings, `similarity`, a `FLOAT8`, and `show_trgm`, a `STRING`
  array, are built in, so they need no extension. CockroachDB accepts `CREATE EXTENSION pg_trgm` but has none of the
  extension's other operators, such as `<%` or `<->` between strings, so each is
  [Q005](../diagnostics.md#q005) with or without it.

- `UPSERT`, analysed as an `INSERT` (target, columns, `VALUES` or `SELECT`, `RETURNING`
  and the target columns' types for its parameters), and recorded as replacing a
  conflicting row, as `ON CONFLICT DO UPDATE` does. CockroachDB takes no `ON CONFLICT` clause on an `UPSERT`,
  so the dialect reports one as [Q010](../diagnostics.md#q010).
- Partitioning with the table's own `PARTITION BY LIST` or `RANGE` list, which creates no
  table per partition. PostgreSQL's `PARTITION OF`, `ATTACH PARTITION` and
  `DETACH PARTITION` are syntax errors in CockroachDB, and the dialect reports them as
  [Q010](../diagnostics.md#q010).
- Whole-row references as CockroachDB has them. The row of any relation named where a
  value is expected, a table's included, is a `record`, mapped to `any`. It is never
  `NULL`, because CockroachDB gives the outer side of a join that matched nothing a record
  of `NULL`s rather than `NULL`, so `row_to_json(b)` of such a row is a JSON object of `null`s.

- The alias of a table function that returns one column names that column whatever the
  function calls it, as CockroachDB names it. `FROM jsonb_array_elements(doc) AS e` reads
  `e`, and `e.value` or `value` are unknown columns, where PostgreSQL reads `value`. A
  function called without an alias keeps its column's name. The same holds for a function
  with one `OUT` parameter, whose column CockroachDB names after the alias where
  PostgreSQL keeps the parameter's name.
- Functions as FROM items, `CALL` of a procedure with `OUT` parameters, the
  `json_populate_record` family, composite field selections, `ARRAY(SELECT ...)` and
  nested array literals read as on PostgreSQL (CockroachDB 26.4 accepts each), except that
  a function returning one row of a table's type that finds none returns no row on
  CockroachDB, where PostgreSQL returns a row of `NULL`s.
- `ROWS FROM (f(...), g(...))` reads as on PostgreSQL, giving each function's columns in turn,
  every one of them `NULL` where a shorter function is padded, then the ordinality column.
  The alias of a `ROWS FROM` of several functions names none of their columns on
  CockroachDB either. CockroachDB rejects a column definition list on a function inside
  `ROWS FROM`, which Seagull accepts.
- Integer division as CockroachDB does it, where `/` between two integers is a `DECIMAL`, the
  exact quotient, and `//` is integer division. The difference of two dates is an `INT8`, as
  CockroachDB's `INT` is.
- `INDEX`, `UNIQUE INDEX`, `INVERTED INDEX`, `VECTOR INDEX` and `FAMILY` elements inside
  `CREATE TABLE` declare an index or a column family, not a column, and a `UNIQUE INDEX`
  also makes its columns unique. CockroachDB 26.4 lists every unique index as a unique
  constraint, so `ALTER TABLE ... DROP CONSTRAINT` of its name drops it. Its `NOT NULL`
  constraints are listed too, but cannot be named, added or dropped as constraints, so
  `ADD CONSTRAINT name NOT NULL column` is [Q010](../diagnostics.md#q010), and dropping a
  primary key column's `NOT NULL` is refused. A primary key or unique constraint may be hash-sharded
  (`PRIMARY KEY (ts, id) USING HASH`) and store columns (`STORING (...)`). A hash-sharded primary key gets the hidden
  column CockroachDB adds to hold each row's shard, such as `crdb_internal_ts_id_shard_16`
  (the bucket count of `WITH (bucket_count = n)`, 16 by default). That column leads the primary key,
  and `SELECT *` leaves it out. The shard column of a hash-sharded secondary index is not
  modelled.
- Computed columns written `AS (expression) STORED` or `VIRTUAL`, CockroachDB's form of
  `GENERATED ALWAYS AS`, which an `INSERT` leaves out.
- A `NOT VISIBLE` column is left out of `SELECT *` and `t.*`, as CockroachDB leaves it out,
  while a query may still name it.
- A table created without a primary key gets the hidden `rowid` column CockroachDB adds,
  an `INT8` with a default that keys the table, which `SELECT *` leaves out and a query may
  name. A table that declares a `rowid` column of its own gets `rowid_1`, or the next
  free `rowid_n`, as CockroachDB names it. `ALTER TABLE ... ADD PRIMARY KEY` and
  `ALTER TABLE ... ALTER PRIMARY KEY USING COLUMNS (...)` give the table the new key and
  drop the hidden column, as CockroachDB drops it. Introspection reads the same hidden
  column and key.
- A sequence can be read as a relation with the columns `last_value`, `log_cnt` and
  `is_called`, as on PostgreSQL. Names qualified by the database (`app.public.accounts`)
  and `SET search_path` in a migration replay as on PostgreSQL. A two-part name is read as
  `schema.table`, where CockroachDB may read it as `database.table`, and `USE` is not
  followed.
- `AS OF SYSTEM TIME` after a query's FROM clause, the historical and follower reads, as in
  `SELECT id, name FROM accounts AS OF SYSTEM TIME '-10s' WHERE id = $1` or
  `... JOIN owners o ON o.id = a.owner_id AS OF SYSTEM TIME follower_read_timestamp()`.
  The clause changes no type, and the query stays read-only. As CockroachDB requires, it
  stands on the top-level query and takes a constant time or a call of
  `follower_read_timestamp`, `with_min_timestamp` or `with_max_staleness`, so one in a
  subquery or with a parameter is [Q010](../diagnostics.md#q010).
- `ROLLUP`, `CUBE` and `GROUPING SETS`, which CockroachDB does not implement, are analysed
  as on PostgreSQL rather than reported.
- A column read outside every aggregate of a query that aggregates without `GROUP BY` is
  [Q062](../diagnostics.md#q062), an error, since CockroachDB rejects the query.

## Parameters

CockroachDB takes PostgreSQL-style `$1`, `$2`, ... parameters. It types a parameter from what its place wants,
so an argument of `concat` is text and an `OFFSET` value an integer, as PostgreSQL's are
not. Only a parameter met first as the operand of `IS NULL`, which no place types, is
warned of as one the server cannot type ([Q063](../diagnostics.md#q063)). `@name` is a syntax error and `?` the
jsonb key test, as on PostgreSQL, so each is warned of as no parameter. A placeholder passed
to a function whose fitting overloads disagree on its type, such as `abs($1)`, is refused
by CockroachDB, which does not prefer one as PostgreSQL does, so Seagull warns of the call
([Q005](../diagnostics.md#q005)). A cast such as `abs($1::INT8)` chooses the overload.

## Migrations

`migrate_backend_cockroachdb.New()` is the PostgreSQL backend with a lock table, because CockroachDB has
no advisory locks. `sgl migrate` selects it for `dialect: cockroachdb` and rejects
`lock: advisory`.

- The lock is durable. Its transaction turns on `enable_durable_locking_for_serializable`
  before it locks the row, so a range split or move, which a backfilling schema change
  such as `ADD COLUMN ... NOT NULL DEFAULT` causes, cannot drop the lock and let a second
  replica in. This needs CockroachDB v23.2 or later, and an older server fails the lock with
  `migrate.ErrUnsupportedLock`.
- The lock transaction refers to the lock table by its descriptor ID, so it holds no lease
  on the database or schema, and a migration can run `CREATE FUNCTION`, `CREATE SCHEMA`,
  `GRANT ... ON SCHEMA` or `ALTER DEFAULT PRIVILEGES` while the lock is held.
- Migrations do not run in transactions, because CockroachDB does not make a schema change
  atomic with the rest of a transaction. Each statement commits on its own, and a
  migration that fails part-way stays dirty. Once the cause is fixed, the next `Up`
  resumes at the statement that failed.

[Migrations and seeds](../migration-runtime.md#cockroachdb) covers the rest of the runtime behaviour.

## Drivers

The generated code runs on `database/sql` (with `github.com/jackc/pgx/v5/stdlib`) or `pgx`.

## Exported declarations

### dialect_engine_cockroachdb

```go
func New(options ...Option) dialect.Dialect
type Option = postgres.Option
    func WithMaxParseDepth(depth int) Option
    func WithMaxTokensPerStatement(limit int) Option
    func WithName(name string) Option
    func WithSearchPath(schemas ...string) Option
    func WithServerVersion(version string) Option
```
