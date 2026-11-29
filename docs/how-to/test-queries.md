---
title: Test generated queries
description: Test the generated package through the public methods your application
  uses. A successful generation proves neither database connectivity nor the business
  meaning of a query.
section: How-to guides
subsection: Tooling
order: 970
---

# Test generated queries

A successful `sgl generate` proves the SQL is consistent with the schema, but only a test against a real database shows that a query does what your application needs. Test the public methods your application calls against a database with the expected schema, and assert both the returned values and the effect on stored data.

## Start with a small fixture

Keep each test's data small enough to reason about. Open a temporary SQLite file, or a disposable database for your production dialect, then apply the migrations, create the generated `Queries` value and insert only the rows the test needs.

This test from the [first tutorial](../../tests/tutorials/01_first_query/main_test.go) uses the shared connection setup, calls the application and checks its output:

```go
func TestCheckpoint(t *testing.T) {
	db, err := support.Open(t.Context(), migrations, filepath.Join(t.TempDir(), "tasks.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var output bytes.Buffer
	if err := run(t.Context(), db, &output); err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("output.txt")
	if err != nil {
		t.Fatal(err)
	}
	if output.String() != string(want) {
		t.Fatalf("output = %q, want %q", output.String(), want)
	}
}
```

For a query test, assert its returned fields directly, and give collection queries an explicit `ORDER BY` when the test depends on order.

## Test the failure that matters

The happy path is rarely where a query lets the application down, so add cases for behaviour the caller relies on, such as a missing row, a NULL field or a constraint failure. A transaction test should check that the write was rolled back as well as checking the error. [Tutorial 5](../tutorials/05-testing.md) builds that test and deliberately makes it fail.

Run integration tests again when you change the emitter or driver, because binding and scanning depend on that choice. To fix a failure, change the SQL, the configuration or your handwritten calling code, never the generated files, then regenerate.

Use [the driver examples](run-examples.md) for database-specific setup and [CI checks](ci.md) to keep generation and runtime tests in the build.
