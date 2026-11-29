---
title: Your first query
description: Build and run a small SQLite task application. We write a table and two
  queries, generate their Go API and call it against a real local database.
section: Tutorials
subsection: Build a task application
order: 10
---

# Your first query

In this tutorial we will build a small task application with SQLite. We will create its table, name two queries and call the generated Go code.

## Step 1: Prepare the practice workspace

We need Go 1.27 and a [Seagull checkout](../get-started/install.md#work-from-a-checkout). From the repository root, prepare a new directory outside the checkout:

```sh
go run ./tests/tutorials/cmd/prepare /tmp/seagull-practice
cd /tmp/seagull-practice/01_first_query
```

If `/tmp/seagull-practice` already exists, use a new directory name in both commands. The helper builds `sgl` and supplies the module, imports and connection setup, and the first six lessons all use this application directory. We always run `../sgl` so that the generator matches the checkout.

Open `main.go`, where the `run` function is still empty. The supplied setup opens a fresh SQLite file, applies the migrations we are about to write and closes the connection afterwards, so each run of the application starts with an empty database.

## Step 2: Describe the project

Seagull reads its settings from a configuration file in the application directory. Create `sgl.yaml`:

```yaml
version: 1
databases:
  - name: tasks
    dialect: sqlite
    migrations: db/migrations
    queries: db/queries
    seeds: db/seeds
    go:
      package: store
      out: internal/store
```

This tells Seagull where to read SQL and where to write the `store` package. The dialect describes the SQL, and the generated code will use `database/sql`.

## Step 3: Create the table

The schema comes from migration files, so our first table goes in a migration. Create `db/migrations/0001_tasks.up.sql`:

```sql
CREATE TABLE tasks (id INTEGER PRIMARY KEY, title TEXT NOT NULL, completed INTEGER NOT NULL DEFAULT 0);
```

The table has an ID, a title and a completion value that starts at zero. Generation reads this migration to learn the schema, but it does not create a database yet.

## Step 4: Name the queries

Each query lives in a SQL file, with a comment that names it and says how many rows it returns. Create `db/queries/tasks.sql`:

```sql
-- sgl.query(CreateTask, one)
INSERT INTO tasks (title) VALUES (?) RETURNING id, title, completed;

-- sgl.query(ListTasks, many)
SELECT id, title, completed FROM tasks ORDER BY id;
```

`CreateTask` inserts a title and returns one row. `ListTasks` returns all the tasks in ID order. The question mark is a parameter that the Go caller supplies.

With the schema and queries in place, generate the package:

```sh
../sgl generate
```

Open `internal/store/tasks.sql.go` and find `CreateTask`. Notice that it accepts a title and returns a row with the three selected columns.

## Step 5: Call the generated method

With the code generated, we can call it from the application. In `main.go`, put this code inside `run`, before its final `return nil`:

```go
	queries := store.New(db)
	task, err := queries.CreateTask(ctx, "Feed the seagulls")
	if err != nil {
		return err
	}
	fmt.Fprintln(out, task.ID, task.Title)
```

`store.New(db)` uses the connection that the setup supplies. Run the application:

```sh
go run .
```

The output should look like this:

```text
1 Feed the seagulls
```

The migration created the table before the call. SQLite assigned the first ID, and the generated method read back the returned title. We have generated a typed Go API from plain SQL and called it against a real database.

In the next lesson we [build a useful data layer](02-data-layer.md) on top of this table. To compare your work with ours, open the [complete checkpoint](../../tests/tutorials/01_first_query/main.go).
