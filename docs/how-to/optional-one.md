---
title: Handle an optional single row
description: Use command one with the optional option. Check err first, then the returned
  presence boolean, and only use the row when it is present.
section: How-to guides
subsection: Results
order: 480
---

# Handle an optional single row

When a lookup can legitimately find nothing, declare the query `one, optional: true` so that a missing row is an ordinary result rather than an error. The method then returns a row, a presence boolean and an error, and you check the error before the flag.

## Declare the expected absence

Add `optional: true` to a static `one` query. The same option also covers an insert that `ON CONFLICT DO NOTHING` can skip:

```sql
-- sgl.query(RingGull, one, optional: true)
INSERT INTO gulls (ring, species) VALUES (?, ?)
ON CONFLICT (ring) DO NOTHING
RETURNING id, ring;

-- sgl.query(FindGull, one, optional: true)
SELECT id, ring, species FROM gulls WHERE ring = ?;
```

The [migration](../../examples/sqlite/018_optional_one/db/migrations/0001_gulls.up.sql) makes each ring unique, so a second insert of the same ring is skipped. A miss or a skipped insert returns `(zero, false, nil)` rather than the driver’s no-rows sentinel.

## Check the error before the presence flag

Run `sgl generate`, construct `store.New(database)`, and keep the row access after both checks:

```go
	for _, ring := range []string{"GB1002", "GB9999"} {
		gull, ok, err := queries.FindGull(ctx, ring)
		if err != nil {
			return fmt.Errorf("finding %s: %w", ring, err)
		}
		if !ok {
			fmt.Fprintf(output, "no gull wears ring %s\n", ring)
			continue
		}
		fmt.Fprintf(output, "ring %s is on gull %d, a %s\n", ring, gull.ID, gull.Species)
	}
```

An unexpected database failure still returns an error, so do not treat every error as an ordinary missing row.

## Check a found row and a miss

From the Seagull repository root, run the optional-row example:

```sh
cd examples/sqlite/018_optional_one
go test .
```

The test supplies its own inputs, so it needs no setup. The example's [caller](../../examples/sqlite/018_optional_one/example.go) shows the exact Go API, and its [test](../../examples/sqlite/018_optional_one/main_test.go) holds the assertions and failure handling.

The complete example produces:

```text
ringed a herring gull as GB1001, gull 1
ringed a kittiwake as GB1002, gull 2
ring GB1001 is already taken, so the black-headed gull was not ringed
ring GB1002 is on gull 2, a kittiwake
no gull wears ring GB9999
```

## Use presence for the whole row

The presence flag describes the whole row, so it does not change nullable fields within a row that was found. The option applies only to a static `one` query and is unavailable on runtime builders.

See the [query commands reference](../reference/query-commands.md) for the complete contract. The [example browser](https://seagull.sh/examples/) has variants of this example for other engines, so copy their SQL rather than only changing the dialect name.
