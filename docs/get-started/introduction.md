---
title: Introduction
description: "Seagull turns schema migrations and SQL queries into a typed Go data layer."
section: Get started
subsection: Overview
order: 280
---

# Introduction

Seagull turns schema migrations and SQL queries into a typed Go data layer. You keep control of the SQL and the database connection. Seagull resolves names, infers result and parameter types, reports diagnostics, and emits Go methods you can read.

```sql
-- sgl.query(GetTask, one)
SELECT id, title FROM tasks WHERE id = ?;
```

A query like this becomes a method taking a context and an ID and returning a typed row and an error. The exact types follow the schema, dialect and emitter.

## Three ways to use Seagull

The same analysis sits behind three entry points, so pick the one that matches where you work.

- Use `sgl` to generate packages, check SQL in CI, inspect schemas and run migrations.
- Call the Go library from a build tool, editor or framework.
- Use the browser playground to inspect SQL and generated Go before adding a tool to a project.

Generating code normally needs no running database, although running that code needs the relevant driver and a database, and live introspection needs a connection too. Generated queries do not require the Seagull generator at runtime, and an application that embeds migrations links only the smaller migration runtime.

## Choose a starting point

Start with [installation](install.md), then [your first query](../tutorials/01-first-query.md). Already using Seagull? Browse [task guides](../how-to/index.md) or the [reference](../reference/index.md). For the design, read [from SQL to Go](../explanation/from-sql-to-go.md).

Standalone projects use `sgl.` directives and `sgl.yaml`. Inside Piko, the framework uses its own `piko.` directives and settings, so start with Piko's database guides. Seagull is in alpha, so pin the tool version.
