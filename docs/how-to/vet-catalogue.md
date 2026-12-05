---
title: Vet and inspect a catalogue from Go
description: Use Analyser.Analyse when a tool needs diagnostics and analysed queries but no generated
  files. Use Catalogue when it only needs the schema. Supply the same dialect, source
  and limits used for generation.
section: How-to guides
subsection: Embedding
order: 770
---

# Vet and inspect a catalogue from Go

A tool such as a linter or an editor plugin may need Seagull's view of the SQL without any generated files. Use `Analyser.Analyse` to inspect query analysis, or `Analyser.Catalogue` when the tool only needs the schema. Both take the same input filesystems and dialect as generation, so give them the inputs you generate from.

## Analyse the project

The following command analyses a project, prints its diagnostics and then its query shapes and tables. Save it as `cmd/inspect/main.go` in a project that keeps SQLite migrations and annotated queries under `db/migrations` and `db/queries`.

<!-- example: vet-catalogue -->
```go
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"

	"seagull.sh/seagull"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_sqlite"
)

func main() {
	project := flag.String("project", ".", "project directory")
	flag.Parse()
	if err := inspect(context.Background(), *project); err != nil {
		log.Fatal(err)
	}
}

func inspect(ctx context.Context, directory string) error {
	analyser, err := seagull.NewAnalyser(dialect_engine_sqlite.New())
	if err != nil {
		return err
	}
	input := seagull.AnalysisInput{Migrations: os.DirFS(directory),
		MigrationDir: "db/migrations", QueryDir: "db/queries"}
	report, err := analyser.Analyse(ctx, input)
	if err != nil {
		return fmt.Errorf("vetting: %w", err)
	}
	for _, diagnostic := range report.Diagnostics {
		fmt.Fprintf(os.Stderr, "%s:%d: [%s] %s\n", diagnostic.Filename,
			diagnostic.Line, diagnostic.Code, diagnostic.Message)
	}
	if err := report.Err(); err != nil {
		return err
	}
	for _, query := range report.Queries {
		fmt.Printf("query %s: %d parameters, %d output columns\n",
			query.Name, len(query.Parameters), len(query.OutputColumns))
	}
	catalogue, diagnostics, err := analyser.Catalogue(ctx, input)
	if err != nil {
		return fmt.Errorf("reading catalogue: %w", err)
	}
	schemaReport := seagull.Report{Diagnostics: diagnostics}
	if err := schemaReport.Err(); err != nil {
		return err
	}
	for _, schema := range catalogue.Schemas {
		fmt.Printf("schema %q: %d tables\n", schema.Name, len(schema.Tables))
	}
	return nil
}
```

The analyser checks the SQL only, so for the naming and emitter checks that would also prevent code generation, call `Generator.Check` with an `Input` naming the package you would generate.

`Catalogue` returns diagnostics separately from its operational error, which is why the command wraps them in a `seagull.Report` to get the same `Err()` check as `Analyse`'s result.

## Run your checks

Run the command against your project:

```sh
go run ./cmd/inspect -project .
```

It prints query shapes and schema table counts. Add your own checks against `report.Queries` or `catalogue`, which is safe because neither call publishes files. For stable output, sort map keys before displaying catalogue objects.

The [working example](../../examples/embedding/047_library_vet_and_catalogue/example.go) inspects parameter types, nullability and column origins. See the [generator API](../reference/generator-api.md#check-without-generating) and [SQL model](../reference/sql-model.md) for their contracts.
