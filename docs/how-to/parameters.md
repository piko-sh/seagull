---
title: Name and type parameters
description: "Compare each placeholder with a typed column where possible."
section: How-to guides
subsection: Queries
order: 330
---

# Name and type parameters

Seagull turns each placeholder in your SQL into a typed method argument, so values are bound rather than pasted into SQL strings. A placeholder compared directly with a column takes its name from that column, and a `sgl.param` directive gives it a more descriptive name when the caller needs one.

## Write placeholders and name their role

In a configured SQLite project, ordinary `?` placeholders take names and types from the compared columns:

```sql
-- sgl.query(FindSailings, many)
SELECT id, origin, destination, departs, seats_free
FROM sailings
WHERE origin = ? AND destination = ?
ORDER BY departs;
```

When two placeholders compare against the same column, as range bounds do, the column name no longer tells them apart, so name them explicitly:

```sql
-- sgl.query(SailingsDeparting, many)
-- ?1 as sgl.param(earliest)
-- ?2 as sgl.param(latest)
SELECT id, origin, destination, departs, seats_free
FROM sailings
WHERE departs >= ?1 AND departs < ?2
ORDER BY departs;
```

A single parameter normally becomes one typed method argument, while several parameters produce a params struct for the query. The [schema](../../examples/sqlite/003_parameters/db/migrations/0001_sailings.up.sql) declares the columns supplying these types.

## Pass the generated params struct

Run `sgl generate` and construct `store.New(database)`, then fill the fields that Seagull named after the compared columns:

```go
	route, err := queries.FindSailings(ctx, store.FindSailingsParams{
		Origin:      "Penzance",
		Destination: "St Mary's",
	})
	if err != nil {
		return fmt.Errorf("finding sailings: %w", err)
	}
```

For the named range parameters, use the directive’s names:

```go
	midday, err := queries.SailingsDeparting(ctx, store.SailingsDepartingParams{
		Earliest: "10:00",
		Latest:   "15:00",
	})
	if err != nil {
		return fmt.Errorf("finding midday sailings: %w", err)
	}
```

If a placeholder sits in an expression that gives it no useful type, add the parameter's `type:` argument or an SQL cast, rather than building the value into the SQL string.

## Check names and bound values

From the Seagull repository root, run the parameter example:

```sh
cd examples/sqlite/003_parameters
go test .
```

The test supplies its own inputs, so it needs no setup. The example's [caller](../../examples/sqlite/003_parameters/example.go) shows the exact Go API, and its [test](../../examples/sqlite/003_parameters/main_test.go) holds the assertions and failure handling.

The complete example produces:

```text
Penzance to St Mary's:
  sailing 1 at 09:15, 40 seats free
  sailing 3 at 14:30, 4 seats free
Departing between 10:00 and 15:00:
  sailing 2 at 11:00, St Mary's to Tresco
  sailing 3 at 14:30, Penzance to St Mary's
booked 3 seats on sailing 3
sailing 3 has fewer than 3 seats free
```

## Use the dialect’s placeholder forms

Write placeholders in your dialect's spelling, which is `$N` on PostgreSQL, `?` or `?N` on SQLite, `?` on MySQL and typed `{name:Type}` on ClickHouse. A repeated named placeholder is one logical input, and generation rewrites it to the execution form the driver needs. Directives shape only the Go input, so the condition itself always stays in SQL.

See the [directives reference](../reference/directives.md) for the complete contract. The [example browser](https://seagull.sh/examples/) has variants of this example for other engines, so copy their SQL rather than only changing the dialect name.
