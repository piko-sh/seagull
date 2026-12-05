---
title: Schema API
description: "sdk/schema lets the generator read its schema catalogue from a live database or another source instead of replaying the migrations."
section: Reference
subsection: Extensions
order: 1085
---

# Schema API

By default Seagull builds its schema catalogue, its model of the tables, views and types
that queries are checked against, by replaying the DDL in the migration files. The schema
area of the `sdk` kit, `seagull.sh/seagull/sdk/schema`, lets the generator read the
catalogue from somewhere else instead, such as a live database, because a
`SchemaSourcePort` takes the place of migration replay. Beside the port, the package names
the other types a source works with. `SourceError`, with the severities `SeverityError` and
`SeverityWarning`, carries the diagnostics a source reports alongside its catalogue.
`TypeNormaliserPort` is the part of a dialect that turns the database's type names into SQL
types, and a `dialect.Dialect` satisfies it. The catalogue a source returns is the
`dialect.Catalogue` of [`sdk/dialect`](dialect-api.md), built from that package's model
types.

## Providers

Seagull ships sources that read declared SQL files and live database connections. Each is
a provider package under `sdk/schema`, imported as
`seagull.sh/seagull/sdk/schema/<sub-package>`:

| Sub-package | What it provides | When to use it |
|---|---|---|
| `schema_source_files` | `New(filesystem, path, dialect)` accepts an `fs.FS` and replays one SQL file or the immediate `.sql` files of a directory in lexical filename order | A declared SQL schema on any dialect |
| `schema_source_postgres` | `New(database, typeNormaliser)`, a `schema.SchemaSourcePort` reading `pg_catalog` | A live PostgreSQL, CockroachDB or TimescaleDB database is the schema authority |
| `schema_source_sqlite` | `New(database, dialect)`, a `schema.SchemaSourcePort` replaying the `CREATE` statements SQLite keeps in `sqlite_master` | A live SQLite database is the schema authority |

Any other schema authority, such as a schema registry or a cached catalogue, implements
`SchemaSourcePort` itself, and [custom sources](../how-to/custom-schema-source.md) builds
one. The package is declared in [`sdk/schema/facade.go`](../../sdk/schema/facade.go).

## Source contract

The port's doc comment sets out what a source must do and what the generator does with the
result:

```go
package schema // import "seagull.sh/seagull/sdk/schema"

type SchemaSourcePort = schema.SchemaSourcePort
    SchemaSourcePort is the port to implement to give the generator
    its schema catalogue from somewhere other than the migration files.
    schema_source_postgres and schema_source_sqlite implement it for a live
    database; pass any implementation to seagull.WithSchemaSource.

    Its one method, BuildCatalogue(ctx), returns the catalogue,
    the Catalogue of sdk/dialect, the diagnostics found while building it
    as SourceError values, and an error when it cannot be built: a schema
    problem belongs in the diagnostics, an operational failure in the error.
    The generator calls it on every run; honour the context's cancellation
    during slow reads. A nil catalogue without an error fails the run with an
    error matching seagull.ErrNoSource, and a panic fails it with one matching
    seagull.ErrPanic, its stack logged once at warning level.

    A view the source cannot type precisely may carry its definition, the SELECT
    text, in its Definition field: the generator analyses it to type the view's
    columns.

    The source keeps ownership of the catalogue it returns. The generator
    copies it before adding custom functions and column type overrides and
    never changes the original, so a source may cache one catalogue and return
    it from every call, and concurrent runs, of one generator or of several,
    may share it. The source must not change a catalogue it has returned while a
    run may still be reading it.

    A source needs no kit beyond the model types sdk/dialect names;
    docs/how-to/custom-schema-source.md walks through a complete one.
```

`SchemaSourcePort` aliases this declaration, shown here with the names `sdk/schema`
exports:

```go
type SchemaSourcePort interface {
	// BuildCatalogue builds the schema catalogue.
	//
	// Returns *dialect.Catalogue which holds the schema; the source keeps ownership, and
	// the generator works on a copy.
	// Returns []SourceError which holds any diagnostics found while building it.
	// Returns error when the catalogue cannot be built.
	BuildCatalogue(ctx context.Context) (*dialect.Catalogue, []SourceError, error)
}
```

The method returns a catalogue, schema diagnostics and an operational error, and the
caller supplies the dialect that interprets the catalogue's SQL types and identifier rules.
With a source, `Input.Migrations` may be nil, although queries still need a file system.
The generator passes over nil entries in the catalogue, such as a nil schema, table or
view.

The database sources take a caller-owned `*sql.DB` and the dialect passed to `seagull.New`.
`schema_source_postgres` uses the dialect as its type normaliser, while
`schema_source_sqlite` replays the database's DDL with it. Neither closes the connection.
[Live schemas](../how-to/live-schema.md) sets one up, and
[custom sources](../how-to/custom-schema-source.md) implements a source from scratch.

## Exported declarations

These declarations are the current `go doc -short` output of each package.

### sdk/schema

[Package source](../../sdk/schema) - [Go package reference](https://pkg.go.dev/seagull.sh/seagull/sdk/schema)

```go
const SeverityError = diag.SeverityError ...
type SchemaSourcePort = schema.SchemaSourcePort
type SourceError = diag.SourceError
type TypeNormaliserPort = dialect.TypeNormaliserPort
```

### schema_source_postgres

[Package source](../../sdk/schema/schema_source_postgres) - [Go package reference](https://pkg.go.dev/seagull.sh/seagull/sdk/schema/schema_source_postgres)

```go
func New(database *sql.DB, typeNormaliser schema.TypeNormaliserPort) schema.SchemaSourcePort
```

### schema_source_files

[Package source](../../sdk/schema/schema_source_files) - [Go package reference](https://pkg.go.dev/seagull.sh/seagull/sdk/schema/schema_source_files)

```go
func New(filesystem fs.FS, path string, engine dialect.Dialect) schema.SchemaSourcePort
```

### schema_source_sqlite

[Package source](../../sdk/schema/schema_source_sqlite) - [Go package reference](https://pkg.go.dev/seagull.sh/seagull/sdk/schema/schema_source_sqlite)

```go
func New(database *sql.DB, engine dialect.Dialect) schema.SchemaSourcePort
```

## What introspection reads

Introspection, reading the schema from a running database, aims to describe the same
schema that replaying the migrations builds, so the two database sources read only the
objects replay would create.

`schema_source_postgres` reads `pg_catalog`. It leaves out the system schemas, TimescaleDB's
internal schemas, and every schema or relation an extension created, so hypertable chunks
and extension tables never appear. Foreign tables read as tables, materialised views as
views, and standalone composite types as composite types. Array columns read as their
element type with their dimensions, enum columns carry their enum, and a domain reads as
the type it is declared over, with its `NOT NULL`. A chain of domains declared over
domains is followed 16 deep, and a column whose chain goes deeper takes the type reached
there and gets a [Q054](diagnostics.md#q054) warning naming the column and the domain
where reading stopped. Each catalogue query runs once for every schema together, so the
number of round trips does not grow with the number of schemas.

On PostgreSQL and TimescaleDB, declared ranges and multiranges carry their qualified
companion names, even when the two types belong to different schemas. Each member and
its array retain their own comments. For an enum, `Array` records an exceptional array
name or a comment on the array. Stored table and view row types keep their qualified
names, so analysis can look up a projected field on the relation that defines it.

`schema_source_sqlite` reads the `CREATE` statements SQLite keeps in `sqlite_master` for
the main schema's tables, virtual tables, indexes and views, and replays them as the
migrations that made them are replayed. The catalogue is therefore the one replay builds
for the same DDL. For example, a `STRICT` table's `INT` columns read as 64-bit integers, a
unique constraint reads as a constraint rather than as the index SQLite makes for it, and
a view's columns are typed from its query. SQLite's own `sqlite_` objects and the shadow tables an FTS5 or R*Tree
table keeps its data in are left out, as replay leaves them out, and so are triggers,
which change no row type. No object of the catalogue carries a migration origin.

When the generator reads this source, it replays the statements itself with the custom
functions and column overrides in place, just as it replays migrations. A statement the dialect
cannot read is reported as a diagnostic on the `sqlite_master` script, as a migration's
would be.

## What the generator does with a source's catalogue

The generator never analyses queries against the source's catalogue directly. Instead it
prepares a copy, adding custom functions and column overrides, filtering out runtime tables
and analysing the view definitions it has. It also files the copy's tables and functions
under the dialect's keys for their names, so a source that keys `Schema.Functions` by a
lower-cased name still resolves. A source that builds a catalogue by hand should key them
with `Catalogue.Key(name)`.

### Runtime tables

The tables Seagull's own migrator and seeder keep are left out of the catalogue, so no
query is typed against them. History, seed and lock tables are excluded by name in every
schema, without regard to case. The default names are `sgl_migrations`, `sgl_seeds`, `sgl_migration_lock` and
`sgl_seed_lock`. For a custom namespace or history table, pass the backend's `Names`
values to `WithRuntimeTables`. The CLI uses the names selected by its `migrate` section.

### Views

The generator analyses view definitions because analysis can supply more precise types
and nullability than a database's introspection metadata. Definitions are analysed after
overrides, so a projection of an unchanged table column carries its override. Views over
views are revisited until they settle, for at most one round more than there are views,
and views that still change each other after that keep what they have, with a
[Q071](diagnostics.md#q071) warning.

When a definition cannot be analysed or yields a different number of columns, the view
keeps the source's columns, and where analysis has no better type information the
source's declaration remains the fallback. A definition whose parsing or analysis panics
in the dialect is reported as a [Q070](diagnostics.md#q070) error, and one whose analysis
the dialect leaves with a gap as [Q030](diagnostics.md#q030). In both cases the view keeps
the source's columns.

### Partitions

A partition is a table a query can read, as it is in the database. It holds its parent's
columns, primary key and constraints, and the catalogue records which table it partitions
(`dialect.Table.PartitionOf`). Generated code models only the parent, because a model per
partition would repeat it, so a query reading a partition gets a row type of its own.

Replay and PostgreSQL introspection both preserve the link between a partition and its
parent. Changes to the parent's columns and column overrides reach every descendant, while
a change made on one partition stays local to it. Detaching a partition keeps its current
schema but makes it an independent table, and dropping a partitioned table also drops its
descendants.

The CockroachDB dialect rejects `PARTITION OF`, `ATTACH PARTITION` and `DETACH PARTITION`
as CockroachDB does, since it partitions a table with the `PARTITION BY` clause of the
table itself, which creates no table per partition. MySQL and MariaDB partitions are
likewise part of their table, so their partition clauses and `ALTER TABLE ... PARTITION`
actions leave the catalogue unchanged.
