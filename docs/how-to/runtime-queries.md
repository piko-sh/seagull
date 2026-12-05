---
title: Build queries at runtime
description: "Mark the SELECT as a runtime query, then call the generated builder with Where, OrderBy, Limit or Offset and finish with All, One or Count."
section: How-to guides
subsection: Queries
order: 440
---

# Build queries at runtime

When callers need to combine filters, ordering and pagination at run time, use a runtime builder rather than assembling SQL fragments. The query fixes the selected columns, and the builder binds values and accepts only the columns and operators it supports.

## Select the columns callers may filter

Mark a SELECT `dynamic: runtime`, and include the columns your application needs to filter or sort. Keep any condition that must always apply in the SQL itself. This query excludes claimed items regardless of the caller's filters:

```sql
-- sgl.query(SearchUnclaimed, many, dynamic: runtime)
SELECT id, item, colour, found_at, days_held
FROM lost_property
WHERE claimed = 0
```

Run `sgl vet` and `sgl generate` after changing the query. The regenerated method returns a builder instead of a slice.

## Compose and run a search

Create `Queries` from your connection, then chain the required operations. In the example, this selects at most two unclaimed items held for 30 days or more:

```go
	longest, err := queries.SearchUnclaimed().
		Where("days_held", ">=", 30).
		OrderBy("days_held", "DESC").
		Limit(2).
		All(ctx)
	if err != nil {
		return fmt.Errorf("finding long-held items: %w", err)
	}
```

`All` runs the search and returns its rows. Use `One` for the first matching row, or `Count` to count matches when the query can be rewritten for counting, which Q024 warns about when it cannot. `SearchUnclaimed()` takes no context, because each of `All`, `One` and `Count` takes the context the query runs with, so a builder can be composed before a request's context exists.

The builder joins added filters to the SQL's own `WHERE` inside parentheses, so an added filter cannot bypass the base condition. Each call modifies the same builder, so start a new one for an independent search.

## Handle invalid input before returning results

Check the error from the call that runs the query, because the builder records an unsupported column, operator or direction and returns it only when `All`, `One` or `Count` runs. The first invalid input wins, and `One` and `Count` then return the zero row or 0 with it. A column expression holding a backslash or a NUL is always refused, so a key cannot escape its quotes, and values always stay bound parameters.

A query with its own `LIMIT`, `OFFSET`, `FETCH` or `DISTINCT ON` picks rows before the builder filters or pages them, so leave out any limit you want callers to control and set it with the builder's `Limit` and `Offset` methods instead. [Queries that pick their own rows](../reference/runtime-builder.md#a-query-that-picks-its-own-rows) gives the details.

A runtime query cannot take a `kind: slice` SQL parameter (Q018), so pass a slice value to an `IN` filter instead. The [runtime builder reference](../reference/runtime-builder.md) lists the available methods, operators and errors.

The [working example](../../examples/sqlite/014_runtime_builder) includes connection setup and tests. From the repository root, run:

```sh
cd examples/sqlite/014_runtime_builder
go test .
```
