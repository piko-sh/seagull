---
title: Dialect API
description: "sdk/dialect names the SQL dialect the generator works with. It covers the built-in engines, the registry, the ports a dialect written outside Seagull implements, the facts generated code reads, and the schema model."
section: Reference
subsection: Extensions
order: 1050
---

# Dialect API

A dialect is everything Seagull knows about one database engine. That covers how it splits and parses
SQL, which types and built-in functions it has, and how it writes identifiers, parameters
and the clauses the generated code adds. The dialect area of the `sdk` kit,
`seagull.sh/seagull/sdk/dialect`, names the dialect a program hands the generator. A
`dialect.Dialect` comes from a built-in provider, `dialect_registry.New` or
`dialect_kit.Wrap` for your own dialect. Read its `Facts` through `Info()` and resolve
SQL type names through `NormaliseTypeName`.

The same package holds the schema and type model a catalogue is built in, listed in
[SQL model](sql-model.md), and the placeholder forms and statement kinds `Facts` reports.

## Providers

The built-in engines, and the registry that builds one by name, are provider packages
under `sdk/dialect`, each imported as `seagull.sh/seagull/sdk/dialect/<sub-package>`.

| Sub-package | What it provides | Used for |
|---|---|---|
| `dialect_engine_postgres` | The PostgreSQL engine, with `New`, `WithSearchPath` and the options every engine takes | PostgreSQL |
| `dialect_engine_cockroachdb` | CockroachDB, built on the PostgreSQL engine, with `WithSearchPath` | CockroachDB |
| `dialect_engine_timescaledb` | TimescaleDB, the PostgreSQL engine with TimescaleDB's statements and functions, with `WithSearchPath` | TimescaleDB |
| `dialect_engine_mysql` | The MySQL engine, with `New`, `WithANSIQuotes` and `WithReturning` | MySQL |
| `dialect_engine_mariadb` | MariaDB, built on the MySQL engine, with the same options | MariaDB |
| `dialect_engine_sqlite` | The SQLite engine | SQLite |
| `dialect_engine_duckdb` | The DuckDB engine | DuckDB |
| `dialect_engine_clickhouse` | The ClickHouse engine, with `New`, `WithJoinUseNulls`, `WithGroupByUseNulls` and `WithMaxTypeParseDepth` | ClickHouse |
| `dialect_registry` | `New(name, Options)`, `Names`, the parser limits, and the errors for an unknown name or an unusable option | A dialect chosen by name from configuration, as `sgl` chooses one |

Every engine's `New` returns a `dialect.Dialect`, and every engine also takes `WithName`,
`WithServerVersion`, `WithMaxParseDepth` and `WithMaxTokensPerStatement`.
[Configure a built-in dialect](../how-to/configure-a-dialect.md) uses them, and the
[dialect reference](dialects/index.md) describes each engine and lists its declarations.

The facade and catalogue model are declared in [`sdk/dialect`](../../sdk/dialect).

## Exported package inventory

These declarations are the `go doc -short` output of each package. Most are type
aliases. `go doc` on a name shows its doc comment, and the
[key declarations](#key-declarations) give the fields and methods of the handle and its
facts.

### sdk/dialect

[Package source](../../sdk/dialect) - [Go package reference](https://pkg.go.dev/seagull.sh/seagull/sdk/dialect)

The constant group headed by `PlaceholderNumbered` also exports the statement kinds,
SQL type categories, temporal kinds and `MaxTypeDepth`. `GeneratedKindEngine` marks a
column supplied by the engine, such as a ClickHouse table engine's virtual column. The
group headed by `IdentifierFoldingNone` holds the values of the rest of the model's
enumerations, such as the constraint kinds, the function nullability rules and the
parameter contexts a dialect records.

```go
const PlaceholderNumbered = dialect.PlaceholderNumbered ...
const IdentifierFoldingNone = sqlmodel.IdentifierFoldingNone ...
func HoldsJSON(sqlType *SQLType) bool
func ServerVersionPattern() string
func TypeTooDeep(sqlType *SQLType) bool
type ArgumentReading = sqlmodel.ArgumentReading
type Catalogue = sqlmodel.Catalogue
type Column = sqlmodel.Column
    func NewColumn(name string, sqlType SQLType, nullable bool) Column
type ColumnOrigin = sqlmodel.ColumnOrigin
type ColumnOverride = sqlmodel.ColumnOverride
type CompositeType = sqlmodel.CompositeType
type Constraint = sqlmodel.Constraint
type ConstraintKind = sqlmodel.ConstraintKind
type DataChange = ast.DataChange
type Dialect = dialect.Dialect
type Domain = sqlmodel.Domain
type Enum = sqlmodel.Enum
type Facts = dialect.Facts
type FieldDeclaration = sqlmodel.FieldDeclaration
type Function = sqlmodel.Function
    func NewFunction(arguments []FunctionArgument, returnType SQLType, ...) *Function
type FunctionArgument = sqlmodel.FunctionArgument
type FunctionDataAccess = sqlmodel.FunctionDataAccess
type FunctionNullableBehaviour = sqlmodel.FunctionNullableBehaviour
type FunctionOption = sqlmodel.FunctionOption
    func WithAggregate() FunctionOption
    func WithFunctionName(name string) FunctionOption
    func WithMinArguments(minArguments int) FunctionOption
    func WithNullingArgument(position int) FunctionOption
    func WithReturnTypeFromArgument(position int) FunctionOption
    func WithReturnsSet() FunctionOption
    func WithVariadic(minArguments int) FunctionOption
type GeneratedKind = sqlmodel.GeneratedKind
type IdentifierCase = sqlmodel.IdentifierCase
type IdentifierFolding = sqlmodel.IdentifierFolding
type Index = sqlmodel.Index
type MigrationOrigin = sqlmodel.MigrationOrigin
type NetworkKind = sqlmodel.NetworkKind
type ParameterContext = sqlmodel.ParameterContext
type PlaceholderKind = dialect.PlaceholderKind
type PlaceholderSigil = dialect.PlaceholderSigil
type Placeholders = dialect.Placeholders
type RangeType = sqlmodel.RangeType
type RowTypeRelations = sqlmodel.RowTypeRelations
type SQLType = sqlmodel.SQLType
    func NewFloatType(engineName string, width int) SQLType
    func NewIntegerType(engineName string, width int, unsigned bool) SQLType
    func NewNetworkType(engineName string, kind NetworkKind) SQLType
    func NewSQLType(category SQLTypeCategory, engineName string) SQLType
    func NewTemporalType(engineName string, kind TemporalKind, timeZone bool) SQLType
type SQLTypeCategory = sqlmodel.SQLTypeCategory
type Schema = sqlmodel.Schema
type Sequence = sqlmodel.Sequence
type StarColumn = sqlmodel.StarColumn
type StructField = sqlmodel.StructField
type Table = sqlmodel.Table
type TableName = sqlmodel.TableName
type TemporalKind = sqlmodel.TemporalKind
type TypeArray = sqlmodel.TypeArray
type TypeDeclaration = sqlmodel.TypeDeclaration
type UnionMember = sqlmodel.UnionMember
type View = sqlmodel.View
type ViewKind = sqlmodel.ViewKind
```

### dialect_registry

[Package source](../../sdk/dialect/dialect_registry) - [Go package reference](https://pkg.go.dev/seagull.sh/seagull/sdk/dialect/dialect_registry)

The limits group holds `DefaultMaxParseDepth`, `DefaultMaxTokensPerStatement`,
`MaxParseDepthCeiling` and `MaxTokensPerStatementCeiling`, and the error group
`ErrUnknownDialect` and `ErrInvalidOption`.

```go
const DefaultMaxParseDepth = dialectkit.DefaultMaxParseDepth ...
var ErrUnknownDialect = dialects.ErrUnknownDialect ...
func Names() []string
func New(name string, options Options) (dialect.Dialect, error)
type OptionError = dialects.OptionError
    func OptionErrors(err error) []*OptionError
type Options = dialects.Options
```

### dialect_kit

[Package source](../../sdk/dialect/dialect_kit) - [Go package reference](https://pkg.go.dev/seagull.sh/seagull/sdk/dialect/dialect_kit)

Implement `DialectPort` to describe your dialect's syntax, parser, types and built-ins.
Pass your implementation to `Wrap`. Use `InfoProblems` to check your metadata. See the
[external engine guide](../how-to/external-engine.md) for the setup steps.

### dialect_ast

[Package source](../../sdk/dialect/dialect_ast) - [Go package reference](https://pkg.go.dev/seagull.sh/seagull/sdk/dialect/dialect_ast)

Use `ParsedStatement`, `SchemaChange` and `RawQueryAnalysis` for parser results. Use
the expression types and `StatementSpans` to report query structure and byte ranges.

## Key declarations

`go doc` shows each as an alias. The second block of each is the declaration it aliases,
written with the names `sdk/dialect` exports. A type the package does not export, such as
`ListSyntax` or `PaginationSyntax`, keeps its own name, because a program reads its value where
`Facts` gives it and never names it.

### Dialect

```go
package dialect // import "seagull.sh/seagull/sdk/dialect"

type Dialect = dialect.Dialect
    Dialect is a SQL dialect as the generator and the tools around it hold one:
    the facts generated code reads about it, and how it names its types.
    Each dialect_engine_* provider's New returns one, and dialect_registry.New
    builds one by name.

    The zero Dialect holds no dialect: the generator refuses it, its Info is the
    zero Facts, and every type it names is of the unknown category.
```

The declaration `Dialect` aliases, written with the names `sdk/dialect` exports:

```go
type Dialect struct {
	// Has unexported fields.
}

func (handle Dialect) Info() Facts
func (handle Dialect) NormaliseTypeName(name string, modifiers ...int) SQLType
```

A `Dialect` satisfies `schema.TypeNormaliserPort`, so the dialect a program passes to
`seagull.New` is also the type normaliser a schema source takes.

### Facts

```go
package dialect // import "seagull.sh/seagull/sdk/dialect"

type Facts = dialect.Facts
    Facts describes a dialect for generated code and the tools that run the
    generator.

    It records the dialect's name and family, how it writes parameters,
    identifiers, lists, row limits and the predicates a runtime filter appends,
    the drivers it runs on, the lexical rules its scripts split under and the
    statements that return rows.

    A Dialect's Info returns one, and an emitter reads one from its request.
    Facts belong to the caller, which may keep or change them.
```

The declaration `Facts` aliases, written with the names `sdk/dialect` exports:

```go
type Facts struct {
	// OperatorFeatures maps operator spellings to the expression features they need. The
	// JSONOperators method lists those that read a path from a JSON value.
	OperatorFeatures map[string]ast.ExpressionFeature

	// Placeholders describes how the dialect writes query parameters: the forms a query or a
	// directive line may write one in, and the form the generated code executes.
	Placeholders Placeholders

	// IdentifierQuote is how the dialect delimits an identifier, which the generated code
	// writes when it names a column itself. Quoting adds the escape rule Lexical gives it.
	IdentifierQuote IdentifierQuote

	// Name identifies the dialect, such as postgres or cockroachdb. A dialect built with a
	// custom name reports that name here.
	Name string

	// Family names the base dialect whose syntax this dialect shares, such as postgres.
	// Tools use it to select shared behaviour.
	Family string

	// Comments is the comment syntax of the dialect's query files. LinePrefix opens the line
	// comments directives are written in, and the generated code writes it before a comment
	// it adds to a query.
	Comments ast.CommentStyle

	// TextType names the SQL type used to cast otherwise unreadable values to text. Empty
	// means the dialect provides no such type.
	TextType string

	// ToJSON names a function used to convert otherwise unreadable column values to JSON for
	// decoding. It is empty when the dialect provides none.
	ToJSON string

	// FloatBits describes how the dialect rebuilds a floating-point parameter from its exact
	// bits. The zero value means it needs no such transport.
	FloatBits FloatBitsSyntax

	// Filters describes what the generated runtime query builder may write into a predicate
	// it appends: the dialect's extra comparison operators, the functions that read a path
	// from a JSON column, and the conversions a filtered column may take.
	Filters FilterSyntax

	// Lists describes membership tests for caller-supplied lists, including empty IN and NOT
	// IN tests and optional array forms.
	Lists ListSyntax

	// Pagination describes how the dialect writes the row limit and offset the generated
	// runtime query builder appends.
	Pagination PaginationSyntax

	// Drivers lists supported Go driver module paths in preference order. Emitters use the
	// first recognised driver unless one is explicitly selected.
	Drivers []string

	// Lexical defines the dialect's SQL quoting, comments, placeholders and statement
	// boundaries. The zero value uses standard SQL rules.
	Lexical migrate.Rules

	// MaxParameters is the most parameters one statement may bind, which the generated code
	// respects when it expands a slice or batches rows. Zero means the engine sets no limit,
	// and the generated code keeps to a conservative default.
	MaxParameters int

	// Identifiers is how the dialect treats the letter case of identifiers, which a schema
	// catalogue built for it records.
	Identifiers sqlmodel.IdentifierCase

	// Returning lists statement kinds that support RETURNING. An empty set means none are
	// supported.
	Returning DataChange

	// Ordering describes where the dialect sorts NULL and how it writes a NULL placement the
	// generated runtime query builder asks for.
	Ordering OrderingSyntax
}

func (facts *Facts) Clone() Facts
func (facts *Facts) JSONOperators() []string
func (facts *Facts) Quoting() IdentifierQuote
```

`Clone` copies the facts so that the copy shares no slice or map with them. `Quoting`
gives `IdentifierQuote` with the escape rule `Lexical` gives the identifiers it delimits.
The closing quote is doubled, or follows a backslash where the rules take only a
backslash, and a backslash is itself escaped where the rules read one as an escape. The
facts a `Dialect`'s `Info` returns, and those an emitter reads from its request, are
copies whose `IdentifierQuote` already escapes this way.

The tools around the generator read the facts to choose what goes with a dialect. `sgl`
picks a migration backend by `Name` or `Family` and a `database/sql` driver from
`Drivers`, and a custom migration backend splits its files under `Lexical`, as
[migration backends](../how-to/migration-backend.md) shows.

## Limits and errors

Each engine bounds how deep a statement may nest and how many tokens it may hold. The bounds are
`dialect_registry.DefaultMaxParseDepth` (256) and
`dialect_registry.DefaultMaxTokensPerStatement` (100,000) unless set, and never more than
`dialect_registry.MaxParseDepthCeiling` (4,096) and
`dialect_registry.MaxTokensPerStatementCeiling` (1,000,000). An engine's own
`WithMaxParseDepth` and `WithMaxTokensPerStatement` ignore a value below 1 and hold one
above its ceiling. A statement past either limit is refused, reported as
[Q010](diagnostics.md#q010) with an error matching `seagull.ErrLimit`.

`dialect_registry.New`, which `sgl.yaml` goes through, refuses instead a negative limit,
a limit above its ceiling (`MaxTypeParseDepth` may be at most `dialect.MaxTypeDepth`, 64),
a blank `Name` or the built-in name of another family, a server version the dialect does
not support, and an option the named dialect does not take. Each is a `*dialect_registry.OptionError` wrapping
`dialect_registry.ErrInvalidOption`, and `dialect_registry.OptionErrors` lists them. A
name `Names` does not list is `dialect_registry.ErrUnknownDialect`. Both errors wrap
`seagull.ErrInvalidConfig`.

A panic inside a dialect never crashes the run. Seagull recovers it wherever it calls the
dialect and logs its stack once at warning level. A panic while one statement is handled
is reported as [Q070](diagnostics.md#q070) on that statement, and any other is returned
as an error matching `seagull.ErrPanic`. A method that takes a context stops once the
context is done and returns its cause, as `context.Cause` reports it.
