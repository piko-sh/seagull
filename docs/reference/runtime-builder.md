---
title: Runtime query builder
description: A query marked dynamic runtime generates a fluent builder over its
  analysed SELECT projection, whose methods and errors belong to the generated package.
section: Reference
subsection: Core
order: 200
---

# Runtime query builder

A `dynamic: runtime` query generates a fluent builder over its analysed SELECT projection, and the builder's methods and errors are part of the generated package.

The builder takes the place of a fixed query method. The caller adds filters, ordering
and pagination to it and then runs a terminal operation:

```sql
-- sgl.query(SearchPosts, many, dynamic: runtime)
SELECT id, title, category, views, published FROM posts;
```

```go
rows, err := queries.SearchPosts().
    Where("category", "=", "tech").
    Where("views", ">=", 100).
    OrderBy("published", "DESC").
    Limit(20).
    Offset(40).
    All(ctx) // also .One(ctx) and .Count(ctx)
```

## Methods

The query's method takes the query's own parameters, as a static method does, but no
context, and returns its builder, `<Name>Builder`. The context goes instead to the
terminal that runs the query. Each builder call returns the same builder, so these calls
chain:

| Method | What it does |
|---|---|
| `Where(column, operator, value)` | Adds a condition on a column the query selects. |
| `OrderBy(column, direction)` | Adds an ordering by a column the query selects. The direction is `ASC` or `DESC`, optionally followed by `NULLS FIRST` or `NULLS LAST`, in any case. |
| `Limit(n)`, `Offset(n)` | Set the pagination. Zero leaves it out. |
| `All(ctx)` | Runs the query and returns every row. When none matches it returns `nil`, or an empty slice with `go.empty_slices: true`. |
| `One(ctx)` | Runs the query and returns its first row, or the driver's no-rows error. With any error the row is the zero value. |
| `Count(ctx)` | Counts the query's result rows with the same conditions, omitting builder-added ordering and pagination. With any error the count is 0. |

Each method depends on the shape of the query, so a builder has only the methods its
query can take. It gets `Where` only when its query has a place for a condition,
`OrderBy` only when it has a place for an ordering, and `Limit` and `Offset` only when it
has a place for pagination. A compound statement that writes its own pagination therefore
has none on a dialect that applies that pagination to the whole statement. `Count` is
present only when analysis can produce a count rewrite, and Q024 warns when it cannot. The
rewrite keeps the query's own ordering or pagination when it shapes the counted rows, such
as an `ORDER BY` that returns a set or pagination within compound branches.

With database/sql, read-only queries run on the reader of a `Queries` built with
`NewWithReplica`, while row-locking reads and queries that may write use the writer.

## How the SQL is built

The builder writes what the caller adds at the places the query's analysis marked, and never
finds those places by searching the SQL text. Conditions are joined with `AND`, each in parentheses, and when the
query has a `WHERE` of its own, that condition is wrapped in parentheses too, so an `OR` in
either can never widen the other. Orderings follow the query's own `ORDER BY` keys, and a limit
and an offset come before any locking or trailing clause. An offset without a limit is written
alone where the dialect accepts that, and after the dialect's unbounded limit where it needs
one (`LIMIT 18446744073709551615` on MySQL and MariaDB, `LIMIT -1` on SQLite).

When a query aggregates, uses a window function or returns a set, `Where` filters the
result rows so that it does not change what the query computes. The builder places the
query in a derived table and applies filters, ordering and pagination to its named output
columns, and `Count` counts the filtered rows. Without an added condition the query runs
unchanged, and a query with duplicate output names gets no `Where`.

### A query that picks its own rows

A query with its own `LIMIT`, `OFFSET`, `FETCH`, `DISTINCT ON`, DuckDB `QUALIFY` or
ClickHouse `LIMIT n BY` picks rows before the builder filters or pages them, so the builder
reads the query through a derived table and addresses its output columns by name. For a
query ending `ORDER BY score DESC LIMIT 10`:

- `Where` keeps the matching rows among those ten.
- `OrderBy` sorts those ten rows.
- `Limit(20)` returns at most the ten rows, and `Offset(10)` returns none.
- `Count` counts the rows the query returns, so it is at most ten.

On a `DISTINCT ON` query, `Where` filters the rows the query kept. A derived table need
not preserve the query's order, so a caller that depends on order must add `OrderBy`.
Every output column must have a distinct name, and [Q075](diagnostics.md#q075) reports
ambiguous ones.

`Where` compares a column with a value using a fixed set of operators. The comparison operators are `=`, `<>`, `!=`, `<`, `<=`, `>`, `>=`, `LIKE`, `IN`, `NOT IN`,
`IS NULL` and `IS NOT NULL`, plus those the dialect adds, such as `ILIKE` and the `jsonb` key
operators `?`, `?|` and `?&` on PostgreSQL, each written exactly so, in upper case. `IS NULL`
and `IS NOT NULL` ignore the value. An `IN` or `NOT IN` value is a slice, and a single
value counts as a list of one. As with an empty slice parameter, an empty `IN` list matches
no row and an empty `NOT IN` list excludes none. A call whose values would bind more variables than
the engine accepts returns `ErrSglTooManyBindVariables` without reaching the database.

## Errors

The builder checks every dynamic input against a closed allow-list. It never interpolates a
column name, operator, or ORDER BY direction outside its allow-list into SQL. Instead of panicking, the call that
supplied an invalid input records an error, and the terminal (`All`, `One` or `Count`)
returns it. When several inputs are invalid, the terminal returns the first one's error.
Seagull always sends bound values as driver parameters, so a value can never alter the
statement's structure.

The generated package exports these errors, so callers can match them with `errors.Is`.

| Error value | Returned when | Error text |
|---|---|---|
| `ErrSglUnknownColumn` | `Where` or `OrderBy` names a column the query does not select, or a column expression of an unsupported shape or holding a backslash or a NUL. | `sgl: unknown column in runtime query filter` |
| `ErrSglUnknownOperator` | `Where` uses an operator outside the allow-list. | `sgl: unknown operator in runtime query filter` |
| `ErrSglUnknownDirection` | `OrderBy` uses a direction outside the allow-list. | `sgl: unknown sort direction in runtime query order` |

```go
rows, err := queries.SearchPosts().Where(column, "=", value).All(ctx)
if errors.Is(err, db.ErrSglUnknownColumn) {
    return fmt.Errorf("cannot filter on %q: %w", column, err)
}
```

Each name is `Err`, then the preset's error prefix in Go casing, then the cause. A preset
whose error prefix is `acme` therefore generates `ErrAcmeUnknownColumn`, which carries the
text `acme: unknown column in runtime query filter`. With the preset's `WrapErrors` set,
each terminal labels the error it returns, as in
`sgl: SearchPosts.All: sgl: unknown column in runtime query filter`, and `errors.Is` still
matches.

## Filterable columns

The column allow-list is the query's SELECT projection, so a column becomes filterable and
orderable only when it appears in the SELECT list, whether directly, through `*` or through
a CTE that projects it. A column that exists on a FROM or JOIN table but is absent from the
projection falls outside the allow-list. For example, the builder rejects
`.Where("password_hash", "LIKE", "a%")` and `.OrderBy("password_hash", "ASC")` on a query
that does not select `password_hash`. Computed expressions and aggregates have no
underlying source column, so they cannot be filtered or ordered on as bare identifiers
either.

A column may also be written as an expression over a selected column, in the forms the
dialect allows. The column can be followed by the dialect's JSON path operators, each with
a quoted key or an index, such as `doc->'name'` on PostgreSQL. It can be the argument of
the dialect's JSON path function with a quoted path, such as `json_extract(doc, '$.name')`
on MySQL, MariaDB, SQLite and DuckDB, or it can be converted by one of the dialect's
casts. A quoted key or path may hold neither a quote nor a backslash, and an
expression holding a backslash or a NUL anywhere is refused with `ErrSglUnknownColumn`.
An expression may be at most 256 bytes long.
