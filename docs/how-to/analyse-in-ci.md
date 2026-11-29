---
title: Analyse SQL in CI
description: Save a machine-readable SQL analysis and report findings to GitHub Actions or a SARIF consumer.
section: How-to guides
subsection: Tooling
order: 725
---

# Analyse SQL in CI

From a project with `sgl.yaml` and a pinned `sgl` module tool, capture the SQL facts and their schema in your build artefacts.

```sh
go tool sgl analyse --schema > analysis.schema.json
go tool sgl analyse --format json > analysis.json
```

The document contains each selected database's catalogue, queries and diagnostics. To inspect one database, add `--database` followed by its configured name. The command still writes the document when SQL findings give it exit status 1. Configure the CI artefact step to collect the files on failure and preserve the command's exit status. The [SQL analysis API](../reference/analysis-api.md) describes the document.

For GitHub Actions annotations, run the package checks in a separate step. `--strict` makes warnings fail the check as well as errors.

```sh
go tool sgl vet --strict --format github
```

For a CI service that accepts SARIF, write the findings to a file and collect it even if the check fails.

```sh
go tool sgl vet --strict --format sarif > seagull.sarif
```

`vet` includes Go naming and emitter checks. A query can therefore have sound SQL types and still receive a diagnostic about its requested Go representation. To check that the generated files match the repository, run `go tool sgl generate --check` as described in [check SQL and generated code in CI](ci.md).
