---
title: Test your data layer
description: Prove that the task application rolls back a failed transaction, with a
  test that asserts both the returned error and the surviving data.
section: Tutorials
subsection: Build a task application
order: 50
---

# Test your data layer

In this lesson we will prove that a failed transaction leaves the task table unchanged. Our test will check both the error and the data that survives.

## Starting point

We continue in the practice application after [evolving the database](04-migrations.md).

## Step 1: Define the failure

We will start a transaction, insert a task inside it and then return an error, which should undo the insert. Add `"errors"` to the imports in `main.go`:

```go
"errors"
```

Append this code before the final `return nil` in `run`:

```go
	stop := errors.New("roll back this transaction")
	err = queries.RunInTx(ctx, db, func(tx *store.Queries) error {
		if _, err := tx.CreateTask(ctx, "Do not keep this task"); err != nil {
			return err
		}
		return stop
	})
	if !errors.Is(err, stop) {
		return fmt.Errorf("expected rollback error, got %v", err)
	}
	tasks, err := queries.ListTasks(ctx)
	if err != nil {
		return err
	}
	fmt.Fprintln(out, "tasks after rollback:", len(tasks))
```

The callback inserts a second task, then returns `stop`, so `RunInTx` rolls the transaction back. The caller checks for that error and counts the tasks through the outer connection. Run the application:

```sh
go run .
```

```text
1 Feed the seagulls
Bring chips
missing: true
Feed the seagulls in Harbour
priority: 1
tasks after rollback: 1
```

Notice that only the original task remains.

## Step 2: Check it in a test

A Go test can run the same code against its own temporary database. Create `main_test.go`:

```go
package main

import (
    "bytes"
    "path/filepath"
    "strings"
    "testing"

    "seagull.sh/seagull/tests/tutorials/internal/support"
)

func TestRollback(t *testing.T) {
    db, err := support.Open(t.Context(), migrations, filepath.Join(t.TempDir(), "tasks.db"))
    if err != nil {
        t.Fatal(err)
    }
    defer db.Close()
    var output bytes.Buffer
    if err := run(t.Context(), db, &output); err != nil {
        t.Fatal(err)
    }
    if !strings.HasSuffix(output.String(), "tasks after rollback: 1\n") {
        t.Fatalf("unexpected surviving tasks:\n%s", output.String())
    }
}
```

The temporary database keeps each test independent. If the callback returns the wrong error, `run` fails. If the inserted task survives, the final assertion fails. Run the test, which should pass:

```sh
go test . -count=1
```

## Step 3: See the test fail

To be sure the test can catch a real mistake, we will break the rollback on purpose. Inside the callback, replace `return stop` with `return nil`:

```go
return nil // commit for this experiment
```

Run the test again:

```sh
go test . -count=1
```

This time the test fails, and its output includes this line:

```text
expected rollback error
```

A callback that succeeds commits the transaction instead of rolling it back. Restore the original return:

```go
return stop
```

Run the test once more, and it passes again:

```sh
go test . -count=1
```

We have a test that catches a broken rollback, and the following lesson adds the checks that [keep SQL and Go in step](06-ci.md). When behaviour differs between engines, the same kind of test can run against the engine you use in production.
