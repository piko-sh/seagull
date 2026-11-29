---
title: Embed the generator
description: Build a Go tool that vets the first tutorial project, generates its code
  and publishes it into a temporary directory.
section: Tutorials
subsection: Go further
order: 80
---

# Embed the generator

In this lesson we will build a Go tool that checks the practice application's SQL and generates its code into a temporary directory.

## Starting point

We start after the first six lessons. Move to the supplied tool:

```sh
cd /tmp/seagull-practice/08_embedding
```

It reads the neighbouring `01_first_query` application and needs no database connection. The supplied `main.go` has the imports and entry point ready.

## Step 1: Construct the generator

The tool builds a generator for SQLite, checks the practice application's SQL and writes the generated code. Put this code inside `run`, before its final `return nil`:

```go
	generator, err := seagull.New(dialect_engine_sqlite.New())
	if err != nil {
		return err
	}
	input := seagull.Input{
		AnalysisInput: seagull.AnalysisInput{
			Migrations: os.DirFS("../01_first_query"),
			MigrationDir: "db/migrations",
			QueryDir: "db/queries",
		},
		Package: "store",
	}
	report, err := generator.Analyser().Analyse(ctx, input.AnalysisInput)
	if err != nil {
		return err
	}
	if err := report.Err(); err != nil {
		return err
	}
	result, err := generator.Generate(ctx, input)
	if err != nil {
		return err
	}
	if err := result.Err(); err != nil {
		return err
	}
	directory, err := os.MkdirTemp("", "seagull-generated-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(directory)
	if err := seagull.WriteFiles(directory, result); err != nil {
		return err
	}
	fmt.Printf("generated %d queries\n", result.QueryCount)
```

`Analyse` and `Generate` return an operational error separately from the SQL diagnostics, so the code checks `report.Err()` and `result.Err()` as well before it writes the output.

`WriteFiles` replaces the files that the result names and removes stale files that carry Seagull's generated header. Writing to a temporary directory keeps this lesson's output apart from the application.

## Step 2: Run it

Run the tool from its directory:

```sh
go run .
```

```text
generated 8 queries
```

The tool generated the eight queries we wrote in the first six lessons. Its supplied test runs the same steps:

```sh
go test . -count=1
```

## Step 3: Observe a diagnostic

The tool should refuse to generate code from broken SQL, so we will break a query and watch it stop. In `../01_first_query/db/queries/tasks.sql`, change the first word of the
`ListTasks` query from `SELECT` to `SELEC`. Then run the tool again:

```sh
go run .
```

This time the tool stops at the SQL diagnostic, and its output includes the code:

```text
Q010
```

Change `SELEC` back to `SELECT` in the query file, then run the tool once more:

```sh
go run .
```

```text
generated 8 queries
```

We have built a tool that vets and generates a project from Go. To build one for your own application, see [generate from Go](../how-to/generate-from-go.md), [custom schema sources](../how-to/custom-schema-source.md) and the [generator API](../reference/generator-api.md).
