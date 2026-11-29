---
title: Why Seagull
description: "Seagull keeps SQL as the description of database work and generates the repetitive Go needed to bind inputs and scan results."
section: Explanation
subsection: Design
order: 1100
---

# Why Seagull

Seagull keeps SQL as the description of database work and generates the repetitive Go needed to bind inputs and scan results. This fits applications whose authors want to review query plans and database-specific SQL without maintaining matching row structs and scan lists by hand.

## SQL remains the source

Seagull's directives live in SQL comments, so tables, joins, projections and writes remain ordinary SQL that database tools can run and explain. A query change can therefore be reviewed alongside the resulting Go API. Adding a nullable projection changes the result type, and renaming a parameter can change its caller-facing name.

Generation moves some mistakes earlier. Unknown tables and columns, invalid directives and incompatible result shapes can be reported before an application connects to a server. It cannot establish whether a query meets a business requirement or whether a deployment has applied the expected migrations.

## A tool and a library

The `sgl` CLI suits application development, and the same analysis is available to editors and frameworks through the root package. Presets let an integrating framework retain its own vocabulary without duplicating the analyser. Piko uses this boundary, but standalone users do not need Piko.

Generated query packages contain their runtime helpers directly, which keeps their behaviour inspectable and means an application never links the generator just to execute queries. Embedding migrations is a separate choice that adds the migration runtime deliberately.

See [the pipeline](from-sql-to-go.md) and [installation](../get-started/install.md).
