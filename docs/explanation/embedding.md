---
title: Seagull inside other tools
description: Embedding gives another tool control over input file systems, configuration,
  diagnostics and output publication. The tool can use generation without adopting
  the CLI's user interface.
section: Explanation
subsection: Design
order: 1200
---

# Seagull inside other tools

Embedding gives another tool control over input file systems, configuration, diagnostics and output publication. Editors can request analysis without publishing files, while build tools can decide when a checked result becomes part of a project.

## Adapt at public boundaries

The generator reads the catalogue from a schema source and lets an emitter choose the
output API. A dialect supplies the SQL rules. Configure a built-in dialect through its
options or pass your implementation to `dialect_kit.Wrap`. A preset changes generated
names and type defaults.

Piko uses that boundary to retain its directive vocabulary and generated API. A standalone project can use the default preset. Keeping vocabulary and schema concerns separate avoids making a naming change into a compiler fork.

## Preserve information across the boundary

Source locations, severities and stable diagnostic codes let an editor or CI interface present useful feedback. Collapsing them into a generic error loses that connection to the user's SQL. Operational errors and diagnostic errors also mean different things. An operational error stopped the work, while a diagnostic describes a problem found during it.

The host controls resource policy through cancellation and limits. The generator does not modify a schema source's catalogue, so a source can share one between runs. Output publication is another deliberate boundary, so generation can be reviewed before the writer replaces files or prunes stale output.

See the [generation workflow](../how-to/generate-from-go.md), [generator API](../reference/generator-api.md) and [custom schema sources](../how-to/custom-schema-source.md).
