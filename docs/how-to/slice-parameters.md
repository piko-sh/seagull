---
title: Pass a slice to a query
description: "Write an IN predicate and mark its placeholder as a slice parameter."
section: How-to guides
subsection: Queries
order: 400
---

# Pass a slice to a query

To filter on a list whose length is known only at run time, such as a set of selected IDs, mark the placeholder in an `IN` predicate with `kind: slice`. The generated code then binds each value and handles an empty list correctly.

## Declare the list input

In a configured SQLite project, mark the placeholder as a slice:

```sql
-- sgl.query(HutsOnBeaches, many)
-- ?1 as sgl.param(beaches, kind: slice)
SELECT number, beach, colour, booked
FROM huts
WHERE beach IN (?1)
ORDER BY number;
```

Keep the placeholder as the only item inside the parentheses. When the query also takes ordinary values, give each input its own binding:

```sql
-- sgl.query(FreeHutsInColours, many)
-- ?1 as sgl.param(beach)
-- ?2 as sgl.param(colours, kind: slice)
SELECT number, colour
FROM huts
WHERE beach = ?1 AND colour IN (?2) AND booked = 0
ORDER BY number;
```

The [schema](../../examples/sqlite/010_slices/db/migrations/0001_huts.up.sql) gives the compared columns their types. A slice parameter describes a list of inputs and has nothing to do with reading an array column.

## Pass populated and empty lists

Run `sgl generate` and construct `store.New(database)`, then pass the list as an ordinary Go slice in the generated params struct:

```go
	free, err := queries.FreeHutsInColours(ctx, store.FreeHutsInColoursParams{
		Beach:   "Polzeath",
		Colours: []string{"blue", "yellow"},
	})
	if err != nil {
		return fmt.Errorf("finding free huts: %w", err)
	}
```

An empty slice matches no row for `IN` and excludes no row for `NOT IN`, so include that case in the caller’s tests, as the example does by exercising an empty beach list as well as populated ones.

## Check expanded and empty lists

From the Seagull repository root, run the slice example:

```sh
cd examples/sqlite/010_slices
go test .
```

The test supplies its own inputs, so it needs no setup. The example's [caller](../../examples/sqlite/010_slices/example.go) shows the exact Go API, and its [test](../../examples/sqlite/010_slices/main_test.go) holds the assertions and failure handling.

The complete example produces:

```text
huts on [Polzeath Fistral]: [1 2 3 6]
huts on [Watergate]: [4 5]
huts on []: []
booking huts [1 3 4] booked 3
booking huts [3 5] booked 1
hut 2 at Polzeath is yellow and free
```

## Let the emitter bind the list

How the list reaches the database depends on the driver, and the generated code handles it for you. With database/sql, values expand into bound placeholders at call time, except on the PostgreSQL family, where a slice of text, integers or booleans is bound as one array parameter to `= ANY($1)` or `<> ALL($1)`. pgx uses an array with `ANY` or `ALL` instead. ClickHouse takes an `Array` parameter directly and needs no `kind: slice`. Whatever the driver, a list exceeding the engine’s bind-variable limit returns `ErrSglTooManyBindVariables` before reaching the database.

See the [directives reference](../reference/directives.md) for the complete contract. The [example browser](https://seagull.sh/examples/) has variants of this example for other engines, so copy their SQL rather than only changing the dialect name.
