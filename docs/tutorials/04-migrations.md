---
title: Evolve the database
description: Add a default priority and exercise migration status, rollback and seeds
  on a disposable SQLite file.
section: Tutorials
subsection: Build a task application
order: 40
---

# Evolve the database

In this lesson we will add a priority to our tasks, then apply and roll back that change in a local database. We will also record a seed, which is tracked separately from the migrations.

## Starting point

We continue after [search and results](03-search-results.md). The application still creates a fresh database on each run, so for the CLI steps we will use a separate `tasks.db` file in the practice directory.

## Step 1: Add the next version

This time the migration also gets a reverse file, so that we can roll it back later. Create `db/migrations/0004_priority.up.sql`:

```sql
ALTER TABLE tasks ADD COLUMN priority INTEGER NOT NULL DEFAULT 1;
```

Create its reverse operation in `db/migrations/0004_priority.down.sql`:

```sql
ALTER TABLE tasks DROP COLUMN priority;
```

To read the new column, append a query to `db/queries/tasks.sql`:

```sql
-- sgl.query(TaskPriority, one)
SELECT priority FROM tasks WHERE id = ?;
```

Generate the code again:

```sh
../sgl generate
```

Then append this code before the final `return nil` in `run`:

```go
	priority, err := queries.TaskPriority(ctx, task.ID)
	if err != nil {
		return err
	}
	fmt.Fprintln(out, "priority:", priority.Priority)
```

Run the application:

```sh
go run .
```

```text
1 Feed the seagulls
Bring chips
missing: true
Feed the seagulls in Harbour
priority: 1
```

Notice that the task received the default priority of one.

## Step 2: Apply and inspect

Point the CLI at the practice database, then apply the migrations and check its history:

```sh
export SGL_DATABASE_URL="file:$PWD/tasks.db"
../sgl migrate status
../sgl migrate up
../sgl migrate validate
../sgl migrate status
```

The first status lists four pending versions, and the second lists them as applied. `migrate up` created the tables and columns in this database.

## Step 3: Roll back and reapply

Roll back the latest version, check the status and apply it again:

```sh
../sgl migrate down 1
../sgl migrate status
../sgl migrate up
```

After the rollback, the status shows version four as pending. The next `up` adds the priority column again. Dropping a column loses its values, which is fine for our practice database but not for one that holds real data.

## Step 4: Seed this local database

Seeds hold sample data, which Seagull tracks separately from the schema. Create `db/seeds/0001_tasks.sql`:

```sql
INSERT INTO tasks (title) VALUES ('Review the migration');
```

Apply it and check the seed history:

```sh
../sgl seed apply
../sgl seed status
```

The seed is recorded as applied, and running `seed apply` again skips it. Our application still uses its own fresh database, so its output stays the same. We have moved a database forwards, backwards and forwards again, and seeded it.

With the schema settled, we can [test the data layer](05-testing.md). [Migration safety](../explanation/migration-safety.md) explains how this workflow changes for a shared database.
