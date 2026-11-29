---
title: Stream rows and stop early
description: Choose the stream command and range over the generated iterator. Check
  each yielded error and return or break when enough rows have been processed. Pass
  a cancellable context from the caller.
section: How-to guides
subsection: Results
order: 470
---

# Stream rows and stop early

When a query can return more rows than you want to hold in memory, or the caller may stop early, declare it `stream` so the caller processes rows as they arrive instead of buffering the complete result. Pass a cancellable context and check every yielded error.

## Generate a streaming method

Declare a row-returning query with the `stream` command:

```sql
-- sgl.query(StreamReadings, stream)
SELECT taken_at, level_cm FROM readings ORDER BY taken_at;
```

Run `sgl vet` and `sgl generate`, and the generated method returns a range-over-func iterator instead of a slice.

## Process each row and stop when ready

Range over the iterator, checking the error before using its row. This example stops as soon as the level reaches the flood-warning threshold:

```go
	read := 0
	for reading, err := range queries.StreamReadings(ctx) {
		if err != nil {
			return fmt.Errorf("streaming readings: %w", err)
		}
		read++
		if reading.LevelCm >= floodWarningCm {
			fmt.Fprintf(output, "flood warning at %s, %dcm, after reading %d of %d rows\n", reading.TakenAt, reading.LevelCm, read, count)
			break
		}
	}
```

Breaking or returning from the loop closes the rows, and cancelling the context stops the query when the surrounding request no longer needs it.

Because rows arrive one at a time, a database or scan error can come after earlier rows have been consumed. If the loop yields an error, report a failed or partial operation rather than treating the rows seen so far as the complete result.

See the [query commands reference](../reference/query-commands.md) for the generated signature. The [working example](../../examples/sqlite/017_streaming) also scans every reading to compute the high-water mark, and its test checks both the complete and the early-stop paths. It includes connection setup too. From the repository root, run:

```sh
cd examples/sqlite/017_streaming
go test .
```
