---
title: Use PostgreSQL and pgx
description: Run the first task application against PostgreSQL with code generated
  for pgx, choosing the SQL dialect and the Go driver separately.
section: Tutorials
subsection: Go further
order: 70
---

# Use PostgreSQL and pgx

In this lesson we will run a task query against PostgreSQL with the native pgx driver. We will choose the SQL dialect and the Go driver separately.

## Before you start

We need the practice workspace from [your first query](01-first-query.md) and a disposable PostgreSQL database. Move to the supplied PostgreSQL application and give it the database's address:

```sh
cd /tmp/seagull-practice/07_postgres
export SGL_EXAMPLE_DSN='postgres://USER:PASSWORD@HOST:5432/DATABASE?sslmode=disable'
```

Replace the connection details with your local database's values. The application creates a task table and a migration-history table in the current schema of that database, and leaves them there afterwards. It does not touch the SQLite database from the earlier lessons.

## Step 1: Choose the dialect and emitter

The configuration names the SQL dialect and the Go driver as two separate settings. Create `sgl.yaml`:

```yaml
version: 1
databases:
  - name: tasks
    dialect: postgres
    migrations: db/migrations
    queries: db/queries
    go:
      driver: pgx
      package: store
      out: internal/store
```

`dialect: postgres` selects PostgreSQL SQL. `driver: pgx` selects the native Go API for the generated methods.

## Step 2: Write the PostgreSQL queries

PostgreSQL writes some SQL differently from SQLite, so this application has its own migration and queries. Create `db/migrations/0001_tasks.up.sql`:

```sql
CREATE TABLE tasks (id BIGSERIAL PRIMARY KEY, title TEXT NOT NULL, completed INTEGER NOT NULL DEFAULT 0);
```

Create `db/queries/tasks.sql`:

```sql
-- sgl.query(CreateTask, one)
INSERT INTO tasks (title) VALUES ($1) RETURNING id, title, completed;

-- sgl.query(ListTasks, many)
SELECT id, title, completed FROM tasks ORDER BY id;
```

`BIGSERIAL` supplies the task ID, and `$1` is PostgreSQL's form of parameter. Generate the package:

```sh
../sgl generate
```

## Step 3: Connect and call

The application applies the migration and then calls the generated method. In `main.go`, put this code inside `run`, before its final `return nil`:

```go
	if dsn == "" {
		return fmt.Errorf("set SGL_EXAMPLE_DSN to a disposable PostgreSQL database")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return err
	}
	defer db.Close()
	migrator, err := migrate.NewMigrator(db, migrate_backend_postgres.New(), migrations, "db/migrations")
	if err != nil {
		return err
	}
	if _, err := migrator.Up(ctx); err != nil {
		return err
	}
	connection, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return err
	}
	defer connection.Close(ctx)
	task, err := store.New(connection).CreateTask(ctx, "Feed the seagulls")
	if err != nil {
		return err
	}
	fmt.Fprintln(out, task.Title)
```

The migration backend uses a `database/sql` connection, and the generated query uses the native pgx connection opened after it. Run the application against the disposable database:

```sh
go run .
```

The output should look like this:

```text
Feed the seagulls
```

The lesson also supplies an integration test. Run it:

```sh
go test . -count=1
```

The test creates an isolated schema and removes it afterwards. Without `SGL_EXAMPLE_DSN` the test skips, but generation still works without a server. We have generated and run the same task query against PostgreSQL.

The last lesson shows how to [embed the generator](08-embedding.md) in a Go tool. To move an existing application to PostgreSQL, follow [the PostgreSQL guide](../how-to/postgres.md).
