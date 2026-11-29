---
title: Build a useful data layer
description: Add nullable notes and an optional lookup to the task application, and
  tell a NULL column apart from a row that does not exist.
section: Tutorials
subsection: Build a task application
order: 20
---

# Build a useful data layer

In this lesson we will add notes to our tasks and look up a task that may not exist. Along the way we will see the difference between a NULL column and a missing row.

## Starting point

We continue in the practice application's `01_first_query` directory, where [your first query](01-first-query.md) left off.

## Step 1: Add notes

A new column needs a new migration, which runs after the first. Create `db/migrations/0002_notes.up.sql`:

```sql
ALTER TABLE tasks ADD COLUMN notes TEXT;
```

There is no `NOT NULL` constraint, so a task can have no note. Seagull represents this value as a `store.Null[string]`. Its `Valid` field is false when the note is NULL, and otherwise its `V` field holds the note.

Append these queries to `db/queries/tasks.sql`:

```sql
-- sgl.query(SetNotes, exec)
UPDATE tasks SET notes = ? WHERE id = ?;

-- sgl.query(FindTask, one, optional: true)
SELECT id, title, notes FROM tasks WHERE id = ?;
```

`SetNotes` has two inputs, so it receives a parameter struct. `FindTask` uses `optional: true`, so it returns a boolean that says whether the row exists, along with the row and the error. Generate the code again:

```sh
../sgl generate
```

## Step 2: Set and read a note

We will set a note on the task we created, read it back, and then ask for a task that does not exist. Append this code inside `run`, before its final `return nil`:

```go
	if err := queries.SetNotes(ctx, store.SetNotesParams{Notes: store.NullOf("Bring chips"), ID: task.ID}); err != nil {
		return err
	}
	found, ok, err := queries.FindTask(ctx, task.ID)
	if err != nil {
		return err
	}
	if !ok || !found.Notes.Valid {
		return fmt.Errorf("task or notes missing")
	}
	fmt.Fprintln(out, found.Notes.V)
	_, ok, err = queries.FindTask(ctx, 999)
	if err != nil {
		return err
	}
	fmt.Fprintln(out, "missing:", !ok)
```

The first lookup checks that both the task and its note exist before it reads the note. The second asks for ID 999, which our application has never created. Run the application again:

```sh
go run .
```

```text
1 Feed the seagulls
Bring chips
missing: true
```

Notice that the note is present but the second row is missing. A task that exists with NULL notes would instead have `ok == true` and `found.Notes.Valid == false`. Our application can tell an empty column from a missing row.

The next lesson joins tasks to projects to [search and shape results](03-search-results.md). [Null and missing rows](../how-to/null-and-missing-rows.md) shows how to choose between these contracts for your own queries.
