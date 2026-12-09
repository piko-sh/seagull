---
title: Plug in an external database engine
description: Add a SQL dialect and generate Go for its client. Run migrations and seeds
  through your own executor when the client does not use database/sql.
section: How-to guides
subsection: Extensions
order: 960
---

# Plug in an external database engine

Add a dialect when your database speaks SQL that Seagull's built-in dialects cannot
parse. If the database already speaks a supported dialect, [configure the built-in
dialect](configure-a-dialect.md) and reuse it. Choose an emitter for the API your
application calls to run queries.

The [external engine example](../../tests/externalengine) uses `minibq`, a small dialect
inspired by GoogleSQL, and generates Go against a client interface. Its tests cover
library generation, `sgl` generation and migration execution with an in-memory history.

## Implement the dialect

Implement `DialectPort` from `seagull.sh/seagull/sdk/dialect/dialect_kit`. Start with one
`CREATE TABLE` migration and one annotated query that uses a parameter. Use those inputs
to exercise the three parser methods before adding more SQL forms.

1. In `Info`, describe the engine's SQL. Set its name and family, lexical rules,
   identifier quoting and parameter forms. Declare only the features the parser
   supports. Test the metadata with `dialect_kit.InfoProblems`.
2. In `ParseStatements`, return a `dialect_ast.ParsedStatement` for each statement.
   Keep the native node in `Raw` and implement its `IsParsedStatement` marker method.
   Record the statement's byte offset and length in the script.
   `dialect_kit.LexStatements` can split and tokenise the script for a handwritten parser.
3. In `ApplyDDL`, return a `dialect_ast.SchemaChange` for statements that change the
   catalogue. Return nil without an error for a query. In `AnalyseQuery`, return a
   `dialect_ast.RawQueryAnalysis` with the query's tables, columns, parameters and
   expressions. Record clause and placeholder spans relative to the statement so
   diagnostics and generated SQL use the right text.
4. Implement `TypeSystemPort` and `BuiltinsPort` so the analyser can resolve the types,
   operators and functions used by the query. Add optional ports as you encounter an
   engine rule the analyser's defaults do not cover.

Wrap the implementation with `dialect_kit.Wrap` to get the `dialect.Dialect` accepted
by the generator and analyser. Review the [dialect API](../reference/dialect-api.md)
for the required ports and the [minibq implementation](../../tests/externalengine/minibq)
for a working parser and type system. If your schema comes from a live engine, implement
[a custom schema source](custom-schema-source.md) to supply the catalogue.

## Generate Go code

If your client needs a new emitter, [write an emitter](write-an-emitter.md) that renders
the analysed query and binds parameters in the form your client expects. Follow
`Request.Naming` for method, parameter and result names. The
[example emitter](../../tests/externalengine/minibqemit) keeps `@name` placeholders and
passes named arguments to a `Runner` that the application supplies.

Pass your dialect and emitter to `seagull.New`. With the example implementations, the
same call looks like this.

```go
generator, err := seagull.New(minibq.New(), seagull.WithEmitter(minibqemit.New()))
if err != nil {
    return err
}
```

Follow [Generate SQL wrappers from Go](generate-from-go.md) to pass your project files
to `Generate`, check `result.Err()` and write the result. Compile the generated package
and test that a query binds and decodes values through your client.

## Register the engine with sgl

To select your engine in `sgl.yaml`, [build a custom sgl binary](custom-cli.md). Put
these registrations in its `cli.Main` call, using the names you want in the configuration.

```go
os.Exit(cli.Main(os.Args[1:],
    cli.WithDialect("minibq", func(dialect_registry.Options) (dialect.Dialect, error) {
        return minibq.New(), nil
    }),
    cli.WithEmitter("minibq", func(*cli.EmitterRequest) (emit.EmitterPort, error) {
        return minibqemit.New(), nil
    }),
))
```

Select the registered dialect and emitter in `sgl.yaml`.

```yaml
version: 1

databases:
  - name: analytics
    dialect: minibq
    migrations: db/migrations
    queries: db/queries
    go:
      package: store
      driver: minibq
      out: store
```

With the example implementation, save a migration such as the following in
`db/migrations/001_users.up.sql`.

```sql
CREATE TABLE users (id INT64 NOT NULL, name STRING NOT NULL);
```

Save the query in `db/queries/users.sql`.

```sql
-- sgl.query(ListUsers, many)
SELECT id, name FROM users WHERE id = @id;
```

Run `go run ./cmd/custom-sgl generate` from the project root. The example emitter
writes `store/queries.go` with a `ListUsers` method that binds the `id` parameter.

## Run migrations and seeds

If your client uses `database/sql`, you can configure a migration backend and register
it with `cli.WithMigrationBackend`. The `sgl migrate`, `sgl seed` and `sgl schema diff`
commands open a `database/sql` connection.

For other clients, use a Go program that owns the connection. Implement
`migrate.ExecutorPort` and pass the executor to `migrate.NewMigratorFor`. Implement
`migrate.SeedExecutorPort` and use `migrate.NewSeederFor` to run seeds.

```go
migrator, err := migrate.NewMigratorFor(executor, files, "db/migrations")
if err != nil {
    return err
}
_, err = migrator.Up(ctx)
return err
```

See [Implement a migration backend or executor](migration-backend.md) for history,
locking and interrupted migrations. The [in-memory executor](../../tests/externalengine/memorymigrate)
shows how to connect the interfaces. Its history lasts only as long as the store.

## Use the engine from Piko

Pass the wrapped dialect to `db_provider_seagull.NewEngine` and install the emitter with
`WithEmitter`. For a client outside `database/sql`, give the engine executor factories
through `WithMigrationExecutor` and `WithSeedExecutor`. Call Piko's `db.NewMigrator` and
`db.NewSeeder` with the configured engine and a nil `*sql.DB`.
