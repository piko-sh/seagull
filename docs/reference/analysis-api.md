---
title: SQL analysis API
description: Read a SQL catalogue, typed queries and diagnostics from Go or a versioned JSON document.
section: Reference
subsection: Core
order: 95
---

# SQL analysis API

`seagull.NewAnalyser` takes the dialect that will execute the SQL. Its `Analyse` method returns the catalogue, the queries in input order and the source diagnostics, while `Catalogue` reads the schema alone. Both accept a context and an `AnalysisInput`.

## Read declared schema files

This function reads the SQL files directly inside `db/schema` in lexical filename order. Given a file path instead, `schema_source_files.New` reads that single file. Both paths in the example are relative to the supplied filesystem.

```go
package project

import (
    "context"
    "io/fs"

    "seagull.sh/seagull"
    "seagull.sh/seagull/sdk/analysis"
    "seagull.sh/seagull/sdk/dialect/dialect_engine_sqlite"
    "seagull.sh/seagull/sdk/schema/schema_source_files"
)

func Inspect(ctx context.Context, files fs.FS) (*analysis.Analysis, error) {
    engine := dialect_engine_sqlite.New()
    source := schema_source_files.New(files, "db/schema", engine)
    analyser, err := seagull.NewAnalyser(engine, seagull.WithSchemaSource(source))
    if err != nil {
        return nil, err
    }
    return analyser.Analyse(ctx, seagull.AnalysisInput{
        Queries: files, QueryDir: "db/queries",
    })
}
```

Migration replay reads `Migrations` and `MigrationDir` from `AnalysisInput`, and a nil `Queries` reads queries from the same filesystem as `Migrations`. A live schema comes from the schema source passed to `WithSchemaSource`. `Catalogue(ctx, input)` returns the catalogue, its diagnostics and a run error separately.

## Read the result

The `*analysis.Analysis` that `Analyse` returns has these members:

| Member | Meaning |
| --- | --- |
| `Catalogue` | Schemas, relations, column types and other objects supplied by the schema source. |
| `Queries` | Each query's source, statement span, placeholders, resolved parameters, output columns and row shape. A star can map several output columns to one source projection. |
| `Diagnostics` | SQL findings in source order. Each finding carries its code, severity and source location where available. |
| `Err()` | An error if the analysis contains a finding of error severity. Warnings remain available in `Diagnostics`. |

The diagnostic `origin` identifies the input that owns `filename`, and its values are `migration`, `query` and `schema`. A schema source supplies its own names. Migration and query filenames are relative to their respective input directories, including when those directories belong to separate filesystems. A finding with no file omits `origin`.

A returned Go error reports a failure to finish the run, such as cancellation. When `Analyse` returns a product, its diagnostics remain complete even if `Err()` reports an error. On a configured generator, `Generator.Analyser()` exposes its SQL analyser, `GenerateDetailed` includes the SQL result in `Analysis`, and `Generator.Check` runs the checks that require the Go package and emitter, as the [generator API](generator-api.md) describes.

## JSON and stability

`sgl analyse --format json` writes one document with a `version` and a `databases` array in configuration order. Each database entry has `name`, `dialect` and `analysis`. In Go, `analysis.WriteJSON(w, databases)` writes the same representation. `analysis.JSONSchema()` and `sgl analyse --schema` return the [analysis JSON Schema](analysis.schema.json) shipped with that version.

The Go analysis API and the version 1 document are experimental, so producers and consumers pin the same Seagull version and validate output against the schema from the same binary. The document retains source SQL verbatim, including comments, but leaves out interpreted Go destinations and struct tags because those belong to generation. [Analyse SQL in CI](../how-to/analyse-in-ci.md) shows the document in use.
