---
title: Use the playground and open an example
description: "Inspect generated Go and SQL diagnostics in the existing browser playground."
section: How-to guides
subsection: Interactive tools
order: 980
---

# Use the playground and open an example

To see what Seagull makes of a query before you add it to a project, try it in the [playground](https://seagull.sh/playground), which shows its diagnostics and generated Go. Start from a complete project in the [example browser](https://seagull.sh/examples/) so that the query has a schema to analyse.

## Try a query change

Choose the dialect and driver your application uses, then open an example, edit its query and inspect the updated result type beside the SQL. If a diagnostic appears, follow its source location and correct the input.

Keep the migration SQL with the query when you copy an example, because a `SELECT` alone does not describe the column types.

## Try a generation setting

The playground's settings override `sgl.yaml` for that run, so use them to explore a result shape, such as JSON tags, an interface or nullable elements, before saving the equivalent option in your project.

When a generated field differs from what you expected, open the catalogue view to see the schema Seagull inferred. For the available settings, see [configuration](../reference/configuration.md).

## Move the result into your application

Once the query does what you want, copy the SQL and selected settings into the local project, then check and generate it:

```sh
sgl vet --strict
sgl generate
go test ./...
```

The browser generates code without connecting to any database, so test the copied query through your application's driver to check that it also runs.

Because it runs in the browser, the playground accepts a smaller project than the CLI:

| Limit | Maximum |
|---|---|
| Source files | 64 files, 256 KiB per file, 1 MiB total |
| Analysed queries | 1,000 |

If your `sgl.yaml` raises `max_parse_depth`, `max_tokens_per_statement` or `max_type_parse_depth` above the dialect's default, the playground uses the default instead and says so in a configuration warning, so a deeply nested query that generates locally may be refused there.
