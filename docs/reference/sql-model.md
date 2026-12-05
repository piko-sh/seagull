---
title: SQL model
description: "The shared model describes catalogues, SQL types and analysed queries."
section: Reference
subsection: Embedding
order: 1040
---

# SQL model

The shared model describes catalogues, SQL types and analysed queries, and emitters and
schema sources exchange these values through the `sdk` packages. The generator copies a
source's catalogue before analysis, so a schema source can return the same value again
without generation changing it.

The model is split between two areas of the `sdk` kit, and each name has one home. The
schema and type half (`Catalogue`, `Schema`, `Table`, `Column`, `TableName`, `SQLType` and
`SQLTypeCategory`, with `NewColumn` and `NewSQLType` to build them) belongs to
`seagull.sh/seagull/sdk/dialect`, where a schema source fills a catalogue and an emitter
reads the catalogue and the SQL types of its queries. The query and Go-type half
(`AnalysedQuery`, `QueryParameter`, `OutputColumn`, `SQLTemplate`, `GoType`,
`GoTypeResolver`, `TypeSlots` and `GeneratedFile` with their companions) belongs to
`seagull.sh/seagull/sdk/emit`, where emitters read it. The root package names the types
an embedder configures (`CustomFunction`, `CustomDataAccess`, `CustomNullability`,
`GoType`, `TypeOverride`, `TypeSlots` and `Slot`). A value the model reaches but no
facade names, such as a catalogue's views, functions and enums, is read through the field
that holds it.

PostgreSQL ranges have a model of their own. Each entry in `Schema.RangeTypes` describes
one range or multirange. `RangeType.Peer` identifies its companion by schema and name. The range
carries the element `Subtype`. Each member's `Array` names its own array and holds
that array's comment. A custom source can populate these fields with `dialect.RangeType`
and `dialect.TypeArray`.

Nested types have a depth limit. Seagull follows the element, key, field and member
types nested in a SQL type to `dialect.MaxTypeDepth` (64) levels, and the built-in
emitters refuse a type that nests that deep or deeper, through `emit_kit.CheckTypeDepth`,
rather than read it in part. The type
arguments of a `go_type` override may nest at most 16 levels.

[Catalogue design](../explanation/schema-catalogue.md) explains ownership and replay, and
[the generator API](generator-api.md) describes how a program drives the generator. The
model is declared in [`sdk/dialect/facade.go`](../../sdk/dialect/facade.go) and
[`sdk/emit/facade.go`](../../sdk/emit/facade.go).

## Exported package inventory

These declarations are the model's part of the current `go doc -short` output of each
package. Running `go doc` on a name prints its doc comment.

### Schema and types in sdk/dialect

[Package source](../../sdk/dialect) - [Go package reference](https://pkg.go.dev/seagull.sh/seagull/sdk/dialect)

The package also exports the `TypeCategory` and `TemporalKind` constants,
`GeneratedKindEngine` and `MaxTypeDepth`, and the
[dialect API](dialect-api.md#exported-package-inventory) lists the full package inventory.

```go
type Catalogue = sqlmodel.Catalogue
type Column = sqlmodel.Column
    func NewColumn(name string, sqlType SQLType, nullable bool) Column
type ColumnOrigin = sqlmodel.ColumnOrigin
type FieldDeclaration = sqlmodel.FieldDeclaration
type GeneratedKind = sqlmodel.GeneratedKind
type MigrationOrigin = sqlmodel.MigrationOrigin
type RangeType = sqlmodel.RangeType
type SQLType = sqlmodel.SQLType
    func NewSQLType(category SQLTypeCategory, engineName string) SQLType
type SQLTypeCategory = sqlmodel.SQLTypeCategory
type Schema = sqlmodel.Schema
type Table = sqlmodel.Table
type TableName = sqlmodel.TableName
type TemporalKind = sqlmodel.TemporalKind
type TypeArray = sqlmodel.TypeArray
type TypeDeclaration = sqlmodel.TypeDeclaration
```

### Queries and Go types in sdk/emit

[Package source](../../sdk/emit) - [Go package reference](https://pkg.go.dev/seagull.sh/seagull/sdk/emit)

The package also exports the `QueryCommand`, `SQLSegmentKind` and
`ParameterDirectiveKind` constants, such as `QueryCommandOne`, `SegmentText` and
`ParameterDirectiveNone`, which `go doc -short` folds into one line, and the
[emit API](emit-api.md#exported-package-inventory) lists the rest of the package.

```go
type AllowedColumn = sqlmodel.AllowedColumn
type AnalysedQuery = sqlmodel.AnalysedQuery
type ColumnOrigin = sqlmodel.ColumnOrigin
type GeneratedFile = gomodel.GeneratedFile
type GoType = gomodel.GoType
    func ColumnOverride(types GoTypeResolver, column *dialect.Column) *GoType
    func OutputOverride(types GoTypeResolver, column *OutputColumn) *GoType
    func ParameterOverride(types GoTypeResolver, parameter *QueryParameter) *GoType
type GoTypeResolver = gomodel.GoTypeResolver
type GroupedProjection = sqlmodel.GroupedProjection
type OutputColumn = sqlmodel.OutputColumn
type ParameterDirectiveKind = sqlmodel.ParameterDirectiveKind
type QueryCommand = sqlmodel.QueryCommand
type QueryParameter = sqlmodel.QueryParameter
type ResultShape = sqlmodel.ResultShape
type RowQuantifier = sqlmodel.RowQuantifier
type RowShape = sqlmodel.RowShape
type SQLSegment = sqlmodel.SQLSegment
type SQLSegmentKind = sqlmodel.SQLSegmentKind
type SQLTemplate = sqlmodel.SQLTemplate
type TypeSlot = gomodel.TypeSlot
type TypeSlots = gomodel.TypeSlots
```

### In the root package

[Package source](../../types.go) - [Go package reference](https://pkg.go.dev/seagull.sh/seagull)

The root package names the model types that an embedder configures:

```go
type CustomDataAccess = sqlmodel.CustomDataAccess
type CustomFunction = sqlmodel.CustomFunctionConfig
type CustomNullability = sqlmodel.CustomNullability
type GoType = gomodel.GoType
type Slot = gomodel.TypeSlot
type TypeOverride = gotypes.TypeOverride
type TypeSlots = gomodel.TypeSlots
```
