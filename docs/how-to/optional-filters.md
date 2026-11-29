---
title: Add optional filters
description: Make the parameter optional and write a predicate that explicitly disables
  the filter when the value is NULL. Pass nil to omit it and a pointer to apply it.
section: How-to guides
subsection: Queries
order: 410
---

# Add optional filters

A search form often lets the user leave fields blank. To let a caller omit individual filters by passing nil, declare each Go parameter optional and write SQL that disables the condition when its parameter is NULL.

## Declare each optional predicate

In a configured project, add the optional bindings and their NULL tests to the query header and predicate:

```sql
-- sgl.query(SearchTrips, many)
-- ?1 as sgl.param(destination, optional: true)
-- ?2 as sgl.param(max_price, optional: true)
-- ?3 as sgl.param(dogs_welcome, optional: true)
SELECT id, name, destination, price_pence, dogs_welcome
FROM trips
WHERE (?1 IS NULL OR destination = ?1)
  AND (?2 IS NULL OR price_pence <= ?2)
  AND (?3 IS NULL OR dogs_welcome = ?3)
ORDER BY price_pence, id;
```

The pointer controls whether a value is present, and the `IS NULL OR` expression controls whether the SQL filter applies, so keep both parts when you adapt this pattern to another column.

## Pass nil or a pointer to the desired value

Run `sgl generate` and construct `store.New(database)`. An empty `SearchTripsParams` applies no filters, and each non-nil field applies its filter. The [caller](../../examples/sqlite/011_optional_filters/example.go) exercises each choice:

```go
	searches := []struct {
		label      string
		parameters store.SearchTripsParams
	}{
		{label: "no filters", parameters: store.SearchTripsParams{}},
		{label: "to Gull Rock", parameters: store.SearchTripsParams{Destination: new("Gull Rock")}},
		{label: "£15 or less", parameters: store.SearchTripsParams{MaxPrice: new(int64(1500))}},
		{label: "to Gull Rock with a dog", parameters: store.SearchTripsParams{Destination: new("Gull Rock"), DogsWelcome: new(true)}},
	}
```

Pass the chosen params to `queries.SearchTrips(ctx, params)`, and handle its error before reading the returned rows.

## Check omitted and combined filters

From the Seagull repository root, run the optional-filter example:

```sh
cd examples/sqlite/011_optional_filters
go test .
```

The test supplies its own inputs, so it needs no setup. The example's [caller](../../examples/sqlite/011_optional_filters/example.go) shows the exact Go API, and its [test](../../examples/sqlite/011_optional_filters/main_test.go) holds the assertions and failure handling.

The complete example produces:

```text
no filters:              Sunset sail, Seal spotting, Mackerel fishing, Puffin cruise
to Gull Rock:            Seal spotting, Mackerel fishing
£15 or less:             Sunset sail, Seal spotting
to Gull Rock with a dog: Seal spotting
```

## Keep the SQL NULL test explicit

Some engines need help to type a parameter that appears only in a NULL test. On PostgreSQL, cast a parameter first encountered in `IS NULL`, for example `$1::text IS NULL`, so the server can type it. On ClickHouse use a nullable placeholder type, such as `{destination:Nullable(String)}`. Whatever the engine, `optional: true` only shapes the Go input and never removes or rewrites the SQL predicate, and it cannot be combined with `default:`.

See the [directives reference](../reference/directives.md) for the complete contract. The [example browser](https://seagull.sh/examples/) has variants of this example for other engines, so copy their SQL rather than only changing the dialect name.
