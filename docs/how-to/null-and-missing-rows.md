---
title: Handle NULL and missing rows
description: "Read nullable result fields as Null values and check them before reading the value."
section: How-to guides
subsection: Results
order: 340
---

# Handle NULL and missing rows

A query can come back without a value in two ways, and your code handles each differently. A NULL in a nullable column arrives as a `Null[T]` field whose `Valid` flag says whether it holds a value, while a `one` query that finds no row returns the driver’s no-rows error unless you declare it optional.

## Read nullable columns and optional joined rows

The [migration](../../examples/sqlite/004_nullability/db/migrations/0001_gulls.up.sql) allows a gull’s nickname to be NULL, and a left join makes the sighting columns nullable too, because a gull with no sighting has nothing to join:

```sql
-- sgl.query(ListSightings, many)
SELECT gulls.ring, gulls.nickname, sightings.place
FROM gulls
LEFT JOIN sightings ON sightings.gull_id = gulls.id
ORDER BY gulls.id, sightings.seen_on;
```

When you need a value even where the data has none, supply it in SQL. This summary query falls back to the ring for a missing nickname and counts sightings per gull:

```sql
-- sgl.query(SummariseGulls, many)
SELECT
    gulls.ring,
    COALESCE(gulls.nickname, 'ring ' || gulls.ring) AS known_as,
    COUNT(sightings.id) AS times_seen,
    MAX(sightings.seen_on) AS last_seen
FROM gulls
LEFT JOIN sightings ON sightings.gull_id = gulls.id
GROUP BY gulls.id
ORDER BY gulls.id;
```

Because `COALESCE` supplies a display name and `COUNT` supplies zero, both fields are non-null, but the last-sighting aggregate stays nullable because a gull with no sightings has no latest date.

## Check a field before reading its value

Run `sgl generate` and construct `store.New(database)`. Then read the rows, passing each nullable field through a helper that prints `NULL` when it has no value:

```go
	rows, err := queries.ListSightings(ctx)
	if err != nil {
		return fmt.Errorf("listing sightings: %w", err)
	}
	fmt.Fprintln(output, "ring    nickname  place")
	for _, row := range rows {
		fmt.Fprintf(output, "%-7s %-9s %s\n", row.Ring, orNull(row.Nickname), orNull(row.Place))
	}
```

The helper checks `Valid` before it reads `V`:

```go
func orNull(value store.Null[string]) string {
	if !value.Valid {
		return "NULL"
	}
	return value.V
}
```

If you prefer other shapes, `Get` returns the value and the flag together, and `Ptr` returns a pointer to a copy, or nil for NULL, for code that takes pointers. To set a nullable parameter, write `store.NullOf(value)`, or `store.NullFrom(pointer)` from a pointer, and leave the field zero for NULL.

A missing whole row is a separate case from a row whose fields contain NULL. Either handle `sql.ErrNoRows` or `pgx.ErrNoRows`, or [declare an optional single-row query](optional-one.md).

## Check missing values and aggregate results

From the Seagull repository root, run the nullability example:

```sh
cd examples/sqlite/004_nullability
go test .
```

The test supplies its own inputs, so it needs no setup. The example's [caller](../../examples/sqlite/004_nullability/example.go) shows the exact Go API, and its [test](../../examples/sqlite/004_nullability/main_test.go) holds the assertions and failure handling.

The complete example produces:

```text
ring    nickname  place
GB1001  Steven    the pier
GB1001  Steven    the chip shop
GB1002  NULL      the harbour wall
GB1003  Gwen      NULL

ring    known as     times seen  last seen
GB1001  Steven       2           2026-05-03
GB1002  ring GB1002  1           2026-05-02
GB1003  Gwen         0           NULL
```

## Keep value absence separate from row absence

Use `nullable: false` only when the query can never return NULL for that field. A NOT NULL declaration on the underlying table is not enough, because the nullable side of an outer join can still produce NULL. For optional related objects, [embed the joined result](embed-results.md) and check the nested pointer.

See the [type mapping reference](../reference/type-mapping.md) for the complete contract. The [example browser](https://seagull.sh/examples/) has variants of this example for other engines, so copy their SQL rather than only changing the dialect name.
