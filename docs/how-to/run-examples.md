---
title: Run an example locally
description: Clone Seagull and run an engine's examples module against the checkout.
  Each numbered directory is a small program with SQL, generated code and tests.
section: How-to guides
subsection: Interactive tools
order: 990
---

# Run an example locally

Every example in the Seagull repository is a small program you can run and test from a [prepared source checkout](../get-started/install.md#work-from-a-checkout). Each engine has a module with its own `go.work`, which builds it against the checkout, and each numbered directory contains SQL, generated Go and a runnable caller.

To run the first SQLite example and its test, enter these commands from the repository root:

```sh
cd examples/sqlite
go run ./001_first_query
go test ./001_first_query
```

SQLite needs nothing more because its driver runs in-process. Server examples accept a `-dsn` argument and their tests read `SGL_EXAMPLE_DSN`, so set it to a disposable database for the chosen engine before running the test, because a server test without it skips rather than verifying anything. DuckDB examples also need its cgo driver and a C toolchain.

Each example's `example.yaml` names its entry query and expected diagnostics. The [examples README](../../examples/README.md) lists the drivers and environment variables each engine needs.
