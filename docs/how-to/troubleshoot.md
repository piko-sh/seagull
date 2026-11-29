---
title: Troubleshoot generation and execution
description: "Run vet, read the first source-located diagnostic, and ask explain for its Q-code."
section: How-to guides
subsection: Tooling
order: 710
---

# Troubleshoot generation and execution

Most problems show up as diagnostics before any code runs, so start with `sgl vet` and the first diagnostic's source location. Fix the SQL or configuration it points to before investigating errors from executing generated code.

## Read a diagnostic

Run vet, then ask `sgl explain` about the code it reports:

```sh
sgl vet --strict
sgl explain Q027
```

Replace `Q027` with the code that vet reports. A misspelt directive keyword, for example, gives a location and a suggested correction:

```text
broken/db/queries/tasks.sql:2:31: error[Q027]: unknown keyword argument "optinal" on sgl.param
   |
 2 | -- :title as sgl.param(title, optinal: true)
   |                               ^^^^^^^
help: did you mean "optional"?
```

Correct `optinal` to `optional` and run vet again. Errors exit 1 and warnings exit 0 unless `--strict` is set, while hints never fail vet.

If your tool embeds the generator, read the same explanation from the root package, `seagull.sh/seagull`, where `seagull.LookupCode("Q027")` returns what `sgl explain` prints and `seagull.Codes()` lists every code.

## Find a missing generated method

If a method you expected is missing, check the generation command's exit status and diagnostics. When a query has an error, the CLI leaves that query out, writes the rest of the package and exits 1. A migration, schema or package-name error stops output for the whole database.

Fix the reported problem, then regenerate and compile the caller:

```sh
sgl vet --strict
sgl generate
go test ./...
```

The [diagnostics example](../../examples/tooling/041_vet_and_diagnostics/transcript.txt) shows both a warning and partial generation, and the [diagnostics reference](../reference/diagnostics.md) explains every code.

## Investigate a runtime failure

If analysis passes but a query fails when called, check the actual driver, connection and applied schema, then verify the parameter values and inspect the returned driver error. Analysis cannot catch everything, because the database checks constraints, permissions and cancellation only at execution time.

Some failures have a guide of their own. If the database schema has drifted, use [schema inspection](inspect-schema.md). If a row or value is missing, check [NULL and missing rows](null-and-missing-rows.md), and if a custom value will not scan or bind, check [type overrides](override-types.md).
