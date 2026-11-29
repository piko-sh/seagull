---
title: SQLite
description: "SQLite column types, query forms, primary keys, parameters, migrations and drivers."
section: Reference
subsection: Dialects
order: 110
---

# SQLite

A database uses the SQLite dialect when its `sgl.yaml` entry sets `dialect: sqlite`, and a Go program selects it with `dialect_registry.New("sqlite", ...)`.

## Capability summary

The table below summarises how the dialect parses, generates, introspects and migrates.

| Concern | Contract |
|---|---|
| Parser family | SQLite |
| Generated API | database/sql |
| Live introspection | Yes, SQLite source |
| Runtime migrations | SQLite serialises writers, and DDL migrations run in a transaction except in the recognised no-transaction cases. Connection lifetime matters for in-memory databases. |

[Known limitations](../limitations.md#sqlite) records inference gaps and workarounds, and the
[driver matrix](../driver-matrix.md) compares generated APIs.

The [engine guide](../../how-to/sqlite.md) and [runnable examples](../../../examples/sqlite) cover execution. Parser limits affect analysis, not server execution.

## What Seagull understands

Seagull reads SQLite migrations and queries as SQLite would, and the sections below describe how it types them and what it refuses.

### Column types and casts

SQLite stores values by affinity rather than by declared type, so Seagull maps a column's
declaration to the Go type its driver returns. Every integer spelling maps to signed
`int64`, and identifiers match without regard to case. Most other declarations follow
SQLite's affinity, but some keep a more useful driver representation. UUID reads from text
or 16 bytes, while DATE, DATETIME and TIMESTAMP scan as `time.Time` only when declared
without modifiers. TIME, INTERVAL and network spellings are text, and BYTEA, BINARY and
VARBINARY are bytes, as the [type defaults](../type-mapping.md#defaults) list.

A type's modifiers are numbers, as in `DECIMAL(10, 2)`, and keep their places. A sign is
kept, a modifier too large is held at 1,073,741,824, and a modifier that is not a number,
an empty one or a third one is a syntax error ([Q010](../diagnostics.md#q010)). A type
a directive names, such as `type: 'decimal(10,2)'` or `type: 'varchar(255)'`, resolves as
a column declared with it does, its modifiers included, so `type: 'timestamp(3)'` is text.

JSON and JSONB declarations use Seagull's JSON type, which binds text. SQLite's binary
JSONB bytes need `json(column)` to read as text. A STRING declaration maps to string,
but SQLite's numeric affinity can still change `'012'` into `12`.

CAST uses affinity rather than those column representations, so `CAST(x AS UUID)`,
`CAST(x AS DATETIME)` and `CAST(x AS BOOLEAN)` are numeric. `CAST(x AS TEXT)` gives text,
`json(x)` a document and `x <> 0` a truth value. A placeholder cast as
BOOLEAN accepts a Go bool, bound as 1 or 0. A CAST to a type typed by its own spelling
keeps the modifiers written with it, as a column declared with that type does. For example,
`CAST(x AS VARCHAR(10))` is text of length 10 and `CAST(x AS DECIMAL(10, 2))` has precision
10 and scale 2, and a placeholder cast so takes that type. A CAST typed by its affinity,
such as `CAST(x AS TIMESTAMP(3))`, takes none.

### Queries and schema objects

Unqualified names resolve in `main`, then `temp`. Seagull understands `RETURNING`,
`ON CONFLICT`, `UPDATE ... FROM`, generated columns, STRICT tables, views, triggers,
FTS5 and R*Tree virtual tables, and table-valued functions such as `json_each`. An
unquoted name may hold `$` after its first character, as in `price$usd`. Table options
are a comma-separated list of `STRICT` and `WITHOUT ROWID` in either order, as SQLite
reads them, and any other word after the table body is a syntax error.

DDL is read to the end of the statement, and what SQLite refuses is a syntax error
([Q010](../diagnostics.md#q010)). That covers words left after a complete statement, a
`CREATE TABLE` body or column list without its `)`, a `CREATE VIRTUAL TABLE` without
`USING` or a module, a `CREATE TRIGGER` without a table after `ON`, a `CREATE INDEX`
without its column list, and an incomplete `REFERENCES`, `FOREIGN KEY`, `NOT NULL`,
`PRIMARY KEY`, `DEFAULT`, `CHECK`, `COLLATE`, `ON CONFLICT` or `IF [NOT] EXISTS`.
Creating a table under a name a table already holds, or renaming one onto a name in use,
is [Q067](../diagnostics.md#q067), and altering a table, or dropping a table or view,
that does not exist without `IF EXISTS` is [Q068](../diagnostics.md#q068).

`ALTER TABLE` takes the forms SQLite 3.53 added, which are `ADD [CONSTRAINT name] CHECK (...)`,
`DROP CONSTRAINT name`, and `ALTER [COLUMN] c SET NOT NULL` or `DROP NOT NULL`. Dropping a
NOT NULL a column definition names with `CONSTRAINT` lets the column hold `NULL`, and
dropping a named check or foreign key removes it. Dropping the name a column gives its
`DEFAULT` or `COLLATE` keeps the clause. Dropping a primary key or unique constraint is
refused ([Q010](../diagnostics.md#q010)), and so is a name the table does not have
([Q068](../diagnostics.md#q068)), as SQLite 3.54 refuses them. `ADD CONSTRAINT` of any
other kind is a syntax error, as in SQLite. Both drivers bundle SQLite 3.54 (see
[Drivers](#drivers)).

A view or `CREATE TABLE ... AS` query with a syntax error fails the statement, and so
does `CREATE VIEW v AS (SELECT ...)`, which SQLite refuses. A `VALUES` query is typed. A
query nested past `max_parse_depth` applies with untyped columns and is reported as
[Q069](../diagnostics.md#q069).

Views follow changes to their source tables. A later column added to a table reaches a
view's star projection, including with `keep_stars`. If the view's declared column list
then differs, SQLite rejects the view while Seagull keeps the extra columns under
their own names. After each change, Seagull derives again only the views that read a
changed table or view, round by round while their columns still change. Views that keep
changing each other, as views reading each other in a cycle do, stop at a round limit
with a [Q071](../diagnostics.md#q071) warning.

VALUES can be a statement, set-operation arm, CTE, derived table or subquery. Its columns
are `column1`, `column2` and so on. ORDER BY or LIMIT directly after VALUES is refused
([Q010](../diagnostics.md#q010)). Named windows, FILTER, GLOB, REGEXP and `==` are
understood. Driver builds determine whether extension functions are available.

An `ON CONFLICT` clause must be complete (`DO NOTHING`, or `DO UPDATE SET ...`), the `OR`
of `INSERT OR ...` and `UPDATE OR ...` names `ROLLBACK`, `ABORT`, `FAIL`, `IGNORE` or
`REPLACE`, and several `ON CONFLICT` clauses are read in turn.
`INSERT OR IGNORE ... RETURNING` on a `one` query gets the
[Q046](../diagnostics.md#q046) warning that `ON CONFLICT DO NOTHING` does.

Row comparisons and assignments type their parameters by position. Select-list aliases
are visible in WHERE, GROUP BY, HAVING and ORDER BY, but a table column of the same name
wins. An unresolvable double-quoted name is treated as a string and warned about
([Q063](../diagnostics.md#q063)), because SQLite strings are written in single quotes.

### Expressions and results

Seagull types expressions and decides their nullability as SQLite evaluates them. Date functions accept text and numbers, with nullable results for invalid values.
JSON `->` returns JSON text, while `->>` can return several SQL kinds and is typed `any`.
Division and remainder may be NULL unless the literal divisor cannot become zero, so
`a / 2` is non-null, while `a % 0.5` is nullable because SQLite truncates the divisor.

Comparisons and logical operations propagate operand nullability. IS, IS NOT and IS NULL
are non-null. An ungrouped column beside an aggregate is nullable because SQLite returns
one row even when nothing matches. Parameters compared with expressions take their types,
and inside an assignment they are typed from the expression rather than blindly from the
column.

`INDEXED BY name` after a table, in a query, an `UPDATE` or a `DELETE`, must name an
index of that table, as SQLite otherwise refuses the statement with `no such index`. An
index of another table, a view or a common table expression is
[Q076](../diagnostics.md#q076). The `sqlite_autoindex_` indexes SQLite creates for
`UNIQUE` and `PRIMARY KEY` constraints count. `NOT INDEXED` names no index.

Scalar subqueries keep the selected expression's type and become nullable when they can
return no row. For example, `(SELECT count(*) FROM products)` is non-null, while
`(SELECT max(price) FROM products)` can return NULL.

PRAGMA results use declared metadata, for example `user_version` or `table_info(t)`.
Pragmas with parameters, and deprecated or debugging result forms whose columns are not
known, are Q010. Settings without result rows and unknown pragmas return no columns.
VACUUM and BEGIN are accepted without query analysis, so placeholders in such statements
cannot be bound. Unsupported statements, malformed conditions and `::` casts are Q010.

### Parse limits

`max_parse_depth` (256 by default, at most 4,096) and `max_tokens_per_statement` (100,000
by default, at most 1,000,000) under
[`dialect_options`](../configuration.md#dialect-options-dialect_options), or
`dialect_engine_sqlite.WithMaxParseDepth` and `WithMaxTokensPerStatement` in Go, bound what one statement
may cost, and a statement past either is refused with an error matching `seagull.ErrLimit`.
Seagull keeps no more of a statement than the token budget, and a statement over it fails
when it is analysed, or applied as DDL, while a seed `INSERT` and other statements replay
passes over still apply. Such a statement is still read to its end for a missing
semicolon, so a statement it runs on into is reported ([Q010](../diagnostics.md#q010))
at that statement's first word. The Go options hold a value above the ceiling at the
ceiling, while `sgl.yaml` and `dialect_registry.New` refuse it.

## Primary keys

A single-column `INTEGER PRIMARY KEY` in an ordinary table is an alias for SQLite's signed
64-bit rowid, so it maps to `int64`, and SQLite assigns it when an `INSERT` leaves it out, so
Seagull reports it as having a default. No other primary key gets a value automatically, so
an `INT`, `BIGINT` or `TEXT` key, a composite key and the key of a `WITHOUT ROWID` table
have a default only when they declare one.

Seagull reads a primary-key column as SQLite keeps it. For historical reasons SQLite lets
an ordinary table store NULL in a primary-key column unless the column is the rowid alias
or is declared `NOT NULL`, or the table is `WITHOUT ROWID` or `STRICT`, so such a key,
whether declared on the column or as a table constraint, is nullable and reads into a
`Null` (`Null[string]` for a `TEXT PRIMARY KEY`). An `INTEGER PRIMARY KEY DESC` or `INT
PRIMARY KEY` column is not the rowid alias and is nullable too. A key declared `NOT NULL`,
or one in a `WITHOUT ROWID` or `STRICT` table, reads into a plain field.

## Parameters

SQLite takes `?`, `?NNN`, `:name`, `@name` and `$name` parameters. Every placeholder is sent numbered,
as `?N`, so `WHERE id = ? AND owner = :owner` reaches SQLite as
`WHERE id = ?1 AND owner = ?2`, and a name used twice binds one value. A parameter's name
continues through `$` after its first character, as a column's does, so `:low$usd` is one
parameter, and its Go field drops the `$`. As in SQLite, a sigil followed by a name is a parameter
wherever it is written, even directly after another name, so `$1` names a parameter `1`
rather than the first placeholder. A directive anchored at `$1` that the query does not
write is [Q042](../diagnostics.md#q042) at the directive, which says the first
placeholder is written `?1`. A placeholder in a statement Seagull runs without analysis,
such as `ATTACH DATABASE ? AS archive` or `VACUUM INTO ?`, cannot be bound and is
[Q010](../diagnostics.md#q010).

## Migrations

The SQLite migration backend uses a [lease lock](../migration-runtime.md#lease-locks). DDL is transactional.

## Drivers

The generated code runs on `database/sql` with `modernc.org/sqlite` (pure Go) or `github.com/mattn/go-sqlite3` (cgo).

The two drivers bundle SQLite built with different options, and Seagull accepts what
either build lacks, which then fails at run time. The table below shows which build has
each feature:

| Feature | `modernc.org/sqlite` | `github.com/mattn/go-sqlite3` |
|---|---|---|
| Math functions (`sqrt`, `ceil`, `floor`, `pow`, `ln`, `log`, trigonometric, hyperbolic) | Yes | Only with the `sqlite_math_functions` tag |
| FTS5, with `bm25` and `highlight` | Yes | Only with the `sqlite_fts5` tag |
| FTS3 and FTS4, with `matchinfo` | No | Yes |
| `soundex` | Yes | No |
| R*Tree | Yes | Yes |
| SQLite 3.53 `ALTER TABLE` forms (`ADD CHECK`, `DROP CONSTRAINT`, `ALTER COLUMN ... NOT NULL`) | Yes (SQLite 3.54.1 in v1.62.0) | Yes (SQLite 3.54.1 in v1.14.53) |

Without its tags, a mattn build fails a query calling `sqrt` with `no such function: sqrt`
and a migration creating an FTS5 table with `no such module: fts5`. The driver's build
tags include them:

```sh
go build -tags "sqlite_math_functions sqlite_fts5" ./...
```

A migration creating an FTS3 or FTS4 table fails on `modernc.org/sqlite` with
`no such module: fts4`, so FTS5 is the full-text module that works on both. A function newer than a driver's bundled SQLite, such
as `if` (SQLite 3.48), needs a driver release that bundles that version.

Seagull reads `generate_series(start, stop[, step])` as the table function the SQLite
`series` extension provides, with one `value` column, but neither driver's build includes
that extension (checked on SQLite 3.54.1 in both), so a query reading it fails with
`no such table: generate_series` unless the program loads the extension, and Seagull warns
of it ([Q063](../diagnostics.md#q063)). A recursive common table expression counts without
the extension:

```sql
WITH RECURSIVE series(value) AS (VALUES (1) UNION ALL SELECT value + 1 FROM series WHERE value < 10)
SELECT value FROM series;
```

A `BLOB` column whose Go type an override chose binds the bytes the value marshals itself
to (`encoding.BinaryMarshaler`), so a `github.com/google/uuid.UUID` key stores its 16
bytes (see
[what an override type must support](../type-mapping.md#what-an-override-type-must-support)).

## Exported declarations

### dialect_engine_sqlite

```go
const Family = sqlite.Family
func New(options ...Option) dialect.Dialect
type Option = sqlite.Option
    func WithMaxParseDepth(depth int) Option
    func WithMaxTokensPerStatement(limit int) Option
    func WithName(name string) Option
    func WithServerVersion(version string) Option
```
