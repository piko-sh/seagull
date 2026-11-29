---
title: Validate sorting and pagination
description: Declare sortable columns in sgl.sortable and accept only the generated
  choices at your application boundary. Add LIMIT and OFFSET parameters, with default
  and max on LIMIT when appropriate.
section: How-to guides
subsection: Queries
order: 420
---

# Validate sorting and pagination

When callers should choose a sort column from a fixed set, declare that set with `sgl.sortable`. Seagull generates a constant for each choice, so your application maps request values onto those constants rather than concatenating request text into SQL.

## Declare the allowed sort columns

List the columns callers may use in the query's sortable directive:

```sql
-- sgl.query(ListEntries, many)
-- sgl.sortable(order_by, [boat, crew, finish_seconds])
SELECT id, boat, crew, finish_seconds FROM entries
```

Run `sgl vet` and `sgl generate`, and the method takes a Params struct with an ordering choice and direction, and the generated package supplies constants such as `ListEntriesOrderByCrew` and `OrderDesc`.

## Map request values to generated choices

Translate the values your API accepts into those constants, then call the method. For example, to list the largest crews first:

```go
rows, err := queries.ListEntries(ctx, store.ListEntriesParams{
    OrderBy: store.ListEntriesOrderByCrew,
    OrderByDirection: store.OrderDesc,
})
```

Check `err` before using `rows`. The [example caller](../../examples/sqlite/012_sortable/example.go) exercises these constants and shows each resulting order.

If the application should reject an unknown request value, validate it yourself, because the sortable helper omits an invalid column without returning an error, and it drops an invalid direction but keeps the column. A [runtime builder](runtime-queries.md) reports invalid ordering input instead.

## Add pagination without losing a stable order

To page through sorted results, add named LIMIT and OFFSET parameters as the [pagination guide](pagination.md) shows, and choose a deterministic ordering, because a size cap does not resolve ties.

The caller's choice replaces the query's top-level ORDER BY, so do not put a SQL parameter inside that original ordering, because it would lose its bind when replaced (Q057). The [directive reference](../reference/directives.md) gives the complete sortable contract.

The [working example](../../examples/sqlite/012_sortable) includes connection setup and tests. From the repository root, run:

```sh
cd examples/sqlite/012_sortable
go test .
```
