---
title: Type mapping
description: "How SQL types and nullability map to Go types, including overrides and driver differences."
section: Reference
subsection: Core
order: 30
---

# Type mapping

Every result column and parameter has an inferred SQL type and nullability, and Seagull
maps that pair to a Go type. It uses the "not null" Go type when the value can never be
NULL, and the "nullable" Go type otherwise.

## Defaults

Each dialect describes the structure of its types, such as their width, signedness and
temporal kind. The mapping works from those attributes rather than from type names, so
PostgreSQL `bigint` and ClickHouse `Int64` both become `int64`. Each kind of SQL type
has a default Go type:

| SQL type, by structure | Not null | Nullable |
|---|---|---|
| Signed integer of 8, 16, 32 or 64 bits (24-bit `MEDIUMINT` widens to 32) | `int8`, `int16`, `int32`, `int64` | `Null` of it |
| Unsigned integer of 8, 16, 32 or 64 bits (MySQL `UNSIGNED`, ClickHouse `UInt*`, DuckDB `U*`) | `uint8`, `uint16`, `uint32`, `uint64` | `Null` of it |
| Integer wider than 64 bits (`Int128`, `UInt256`, `HUGEINT`, ...) | `string` (BigInt slot) | `Null[string]` |
| Integer whose width the dialect does not know | `int64` | `Null[int64]` |
| 32-bit float (`real`, MySQL and DuckDB `FLOAT`, MySQL `FLOAT(p)` up to 24 bits and `FLOAT4`, `Float32`) | `float32` | `Null[float32]` |
| 64-bit float (`double precision`, `DOUBLE`, MySQL `FLOAT(p)` of 25 to 53 bits and `FLOAT8`, `Float64`, SQLite `REAL` and `FLOAT`) | `float64` | `Null[float64]` |
| Exact decimal (`numeric`, `decimal`) | `apd.Decimal` (Decimal slot) | `Null[apd.Decimal]` |
| Money (`money`) | `string` (Money slot), holding the text the engine writes, with its currency symbol and group separators, which no decimal type reads | `Null[string]` |
| Boolean, and a comparison on every engine but ClickHouse | `bool` | `Null[bool]` |
| Text of any kind, a bit string (`bit`, `varbit`) included | `string` | `Null[string]` |
| Binary (`bytea`, `blob`) | `[]byte` | `[]byte` |
| Date or timestamp, with or without a time zone | `time.Time` | `Null[time.Time]` |
| Time of day (`time`) | `time.Time` (TimeOfDay slot) | `Null[time.Time]` |
| Time of day with a time zone (`timetz`) | `string` (TimeOfDay slot when it is set) | `Null[string]` |
| Interval | `string` (Interval slot) | `Null[string]` |
| JSON | `JSON` (emitted in `sgl_json.go`, JSON slot) | `JSON` |
| UUID | `uuid.UUID` | `Null[uuid.UUID]` |
| Single IP address (ClickHouse `IPv4`, `IPv6`) | `netip.Addr` (IPAddress slot) | `*netip.Addr` |
| Network with a prefix, hardware address (`inet`, `cidr`, `macaddr`) | `any` | `any` |
| Enum | a string type declared in `models.go`, with a constant per value (Enum slot) | `Null` of it |
| Array | a slice of the element's Go type, a pointer where the element may be NULL (see [elements that may be NULL](#elements-that-may-be-null)) | the same |
| Map (ClickHouse `Map(K, V)`, DuckDB `MAP(K, V)`) | `map[K]V` of the key's and value's Go types, the value a pointer where it may be NULL (Map slot) | the same |
| Struct of named fields (ClickHouse named `Tuple`, DuckDB `STRUCT`) | a struct type declared in `models.go`, with a field of each field's Go type tagged with its SQL name (Struct slot) | a pointer to it |
| PostgreSQL composite type (`CREATE TYPE ... AS (...)`) | `any`, although a field selected from it, as `(address).street`, maps as the field's type | `any` |
| Tuple with positional fields (ClickHouse `Tuple(T, U)`, `tuple(a, b)`, `(a, b)`) | `[]any`, holding the fields in order | the same |
| Union, aggregate state | `JSON` for a union, `[]byte` for an aggregate state | the same |

A nullable value is a `Null[T]`, a struct that the generated package declares in
`sgl_null.go`. Its `V` field holds the value and its `Valid` field is false for NULL, as
[NULL values](#null-values) describes. A type that can already hold nothing, such as a slice, a map,
`any` or `JSON`, stays as it is.

SQLite stores every integer in up to eight bytes, so every SQLite integer spelling
(`INTEGER`, `INT`, `SMALLINT`, a foreign key, a rowid alias) is a signed 64-bit integer and
maps to `int64`. An override of the `integer` type, like the one below, gives ordinary
columns `int32`. SQLite names the rowid alias, the integers of a `STRICT` table, counts and
sums `bigint`, so those stay `int64` under this override:

```yaml
go:
  types:
    overrides:
      - sql: integer
        go: int32
```

SQLite types a column by the type it is declared with, because that is how both of its
drivers read it. `REAL`, `FLOAT` and `DOUBLE` are 64-bit floats. `DATE`, `DATETIME` and
`TIMESTAMP`, declared exactly so, are `time.Time`, which the drivers read them into, but
with a modifier, such as `TIMESTAMP(3)`, the drivers return the value as it is stored, so
the column is a `string`.
A `UUID` column is a `uuid.UUID`, which reads a UUID's text or its 16 bytes. `TIME`,
`TIMETZ`, `TIMESTAMPTZ`, `INTERVAL`, `INET`, `CIDR`, `MACADDR` and `XML` columns hold the
text written into them, so each is a `string`, and `BYTEA`, `BINARY` and `VARBINARY` are
`[]byte`. Any other spelling takes the type of its affinity, so `MEDIUMTEXT` is text and
`LONGBLOB` binary. A `CAST` converts by the affinity of the type it names, so
`CAST(x AS DATETIME)`, `CAST(x AS UUID)` and `CAST(x AS BOOLEAN)` are numbers, typed
`numeric` and so `apd.Decimal`. Only a cast to `TEXT` keeps a value's text.

ClickHouse has no boolean result for a test. A comparison, `BETWEEN`, `IN`, `IS NULL` or
`EXISTS` is a `UInt8` holding 1 or 0, so it reads into a `uint8`, and `AND`, `OR` and
`NOT` give a `Bool` only when an operand is one.

### Decimals and enums

Two of the default types come from outside the standard library. `apd.Decimal` is
[`github.com/cockroachdb/apd/v3`](https://github.com/cockroachdb/apd), an
arbitrary-precision decimal that implements Scanner and Valuer, and `uuid.UUID` comes from
[`github.com/google/uuid`](https://github.com/google/uuid). Generated methods adapt
nullable decimals for drivers that cannot bind them directly, but a runtime builder's
`Where` passes values to the driver as given, so a decimal must be passed to it by value.

Each enum becomes a named string type in `models.go`. The type has a constant for each
value, named as the type's name followed by the value in Pascal case, and a `Valid` method
that reports whether a value is one of them. An enum created with `CREATE TYPE` (PostgreSQL,
DuckDB) is named after the type, so `mood` gives `Mood`, `MoodHappy` and `MoodSad`, with
the schema's name first when the schema is off the search path (`audit.mood` gives
`AuditMood`). One written inline in a column (MySQL and MariaDB `ENUM(...)`, ClickHouse
`Enum8` and `Enum16`) is named after the first table and column that hold it, in the
order the migrations declare the tables, such as `UsersStatus` for `users.status`, or
after the query and the column or parameter when no table does, such as
`ListTicketsPriority`. Every column with the same values shares that type, and a table
that a later migration adds never renames it. A struct of named fields becomes a struct
type in the same way, named after its first owner. Setting the Enum slot to `string`
(`types.enum` in `sgl.yaml`) keeps enums as plain strings, and a `go_type:` column
directive or a column override names a type of your own, as
[changing a type](#changing-a-type) describes.

Generated enums bind and read through their underlying strings, and where a driver
requires plain string values, generated adapters convert them:

| Emitter | Converted enum values |
|---|---|
| pgx | Array parameters, slice parameters and array results use strings, including pointer elements. |
| PostgreSQL database/sql | Array parameters use strings and array results use JSON. Slice inputs expand into individual values. |
| Native ClickHouse | Scalar and map results, plus supported native batch values, use strings. Arrays and tuple fields can scan directly. |
| ClickHouse database/sql | Array and map results use strings before conversion to the generated enum type. |

Deeper combinations, such as maps keyed by enums and some nested ClickHouse enum
values, are not supported and report [Q059](diagnostics.md#q059). A cast on the result, a
different SQL type for the parameter or `types.enum: string` avoids the error. pgx also
refuses COPY into enum arrays and multi-dimensional enum arrays, as
[PostgreSQL drivers](dialects/postgres.md#drivers) describes.

Some drivers scan only into particular types, so each emitter adjusts the defaults for
them through its type slots. These are the Go types that differ between drivers:

| Dialect and driver | Decimals | Wide integers | Intervals | Time of day | IP addresses | Named tuples and structs | Maps |
|---|---|---|---|---|---|---|---|
| PostgreSQL family, `driver: pgx` | `apd.Decimal` | `string` | `time.Duration` | `time.Time`, `string` for `timetz` | `netip.Addr` | struct | `map[K]V` |
| PostgreSQL family, `database/sql` | `apd.Decimal` | `string` | `string` | `string` | `netip.Addr` | struct | `map[K]V` |
| MySQL family, `database/sql` | `apd.Decimal` | `string` | `string` | `string` | `netip.Addr` | struct | `map[K]V` |
| ClickHouse, `driver: clickhouse` | `github.com/shopspring/decimal` `Decimal` | `*big.Int` | `string` | `time.Time` | `netip.Addr` | struct | `map[K]V` |
| ClickHouse, `database/sql` | `github.com/shopspring/decimal` `Decimal` | `*big.Int` | `string` | `time.Time` | `net.IP`, `*net.IP` when nullable | `map[string]any` | `map[K]V` |
| DuckDB (`database/sql`) | `apd.Decimal` | `*big.Int` | `string` | `time.Time`, `TIMETZ` included | `netip.Addr` | struct | `map[K]V` |

The database/sql emitter picks its driver profile from the first recognised module in
`Info.Drivers`, and `emit_driver_databasesql.WithDriver` pins another. Each profile
accounts for its driver's own representations, including ClickHouse's decimal, wide
integer, address and named-tuple types.

DuckDB's driver returns its own values for composites, decimals and intervals, and it
decodes JSON. Generated queries therefore cast plain decimal, interval and JSON results to
VARCHAR for reading, and adapt nested list, struct and map values into the selected Go
types. [DuckDB drivers](dialects/duckdb.md#drivers) lists the paths that must use decoded
values instead.

pgx decodes a value of a type it has a codec for from its binary form, and reads it only
into the types that codec scans. A bit string (`bit`, `varbit`) reads only into pgx's own
`Bits`, and an interval only into a `time.Duration` or pgx's own `Interval`. So a
`driver: pgx` package reads a bit string column, and an interval column whose Go type is a
string (an Interval slot of `string`), through a cast to `text` that the generated query
writes, `CAST(flags AS text)`, just as `database/sql` reads them. A column the query cannot
wrap, such as one of a compound query, is read as it is. A `timetz`, which pgx has no codec
for, arrives as its text, so both emitters read `money`, `timetz`, `bit` and `varbit` into
the same `string`.

### JSON values

The generated `JSON` type in `sgl_json.go` holds a document's bytes. Its `Value` writes nil
as NULL and any other value as text that preserves those bytes, because binding text stops
drivers from treating JSON bytes as binary data. `Scan` accepts text, bytes or a decoded
driver value, and encodes a decoded value again. Each engine receives and stores
documents in its own way:

| Engine, emitter | What reaches the driver | What the engine stores and returns |
|---|---|---|
| PostgreSQL, TimescaleDB, `database/sql` and `driver: pgx` | the text, through `JSON`'s `Value`, which pgx calls for a parameter, an array element and a `copyfrom` row, in every query mode | `json` keeps the text byte for byte, and `jsonb` stores it normalised, with keys sorted, spacing rewritten and numbers as written |
| CockroachDB, `database/sql` and `driver: pgx` | the text | `JSONB`, normalised as PostgreSQL's `jsonb`. CockroachDB has no arrays of JSON |
| MySQL, `database/sql` | the text | a binary document, normalised with keys sorted, spacing rewritten and `2.50` as `2.5` |
| MariaDB, `database/sql` | the text | text (`JSON` is `LONGTEXT` checked by `JSON_VALID`), byte for byte |
| SQLite, `database/sql` (`modernc.org/sqlite`, `mattn/go-sqlite3`) | the text | `TEXT` (`typeof` is `text`), byte for byte |
| DuckDB, `database/sql` | the text, through `sglDriverValue`, and a list of JSON values, whose elements the driver would otherwise panic on, through `sglDriverComposite`, each element as its text | `JSON` text, byte for byte. A `JSON` column is read through a cast to `VARCHAR`, but one inside a `LIST` or `STRUCT` reads back as the driver's decoded value encoded again |
| ClickHouse, `database/sql` and `driver: clickhouse` | the text, written into the statement by `sglClickHouseValue`, while a native batch or `copyfrom` appends the document's bytes, which the driver writes as text | the `JSON` type, normalised with keys sorted, spacing removed and numbers typed, and returned as the document clickhouse-go decodes, which both emitters read as the same text (below). A `JSON` column refuses a nil `JSON`, and a `Nullable(JSON)` column stores it as `NULL` |

A document read back from an engine that normalises it, or encoded again from a decoded
value, is the same JSON but not the same bytes, and one encoded again in Go also escapes
`<`, `>` and `&` as `\u003c`, `\u003e` and `\u0026`. Comparing a JSON column with a
document follows the engine's rules. PostgreSQL's `json` has no equality, so a comparison
needs `jsonb` or a cast to `text`, and MySQL compares a JSON column with a string as a JSON
string, so the document needs `CAST(? AS JSON)`. A type named in the JSON slot or a column
override binds as its own `Value` says, except that on SQLite and DuckDB an override's
`[]byte` type binds as text, as
[what an override type must support](#what-an-override-type-must-support) describes. A JSON
slot type should therefore write its document as a `string` from `Value`, as the generated
type does.

Both ClickHouse emitters convert decoded documents to JSON text, including inside
supported composites, so the bytes can differ from the input. Key order and spacing
change, `2.50` becomes `2.5`, date-like paths can become Go time strings, null or
empty-object paths can disappear, and Go's encoding escapes `<`, `>` and `&`. By contrast,
`toJSONString(column)` returns the server's own text, which can quote large integers.
[ClickHouse JSON columns](dialects/clickhouse.md#json-columns) lists the driver's
restrictions.

Arrays reach the `database/sql` emitter as text or JSON. It reads a PostgreSQL,
TimescaleDB or CockroachDB array of text, integers, floats or booleans, or of UUIDs held as
strings, from the text form the driver returns, using the generated `sglScanArray`. Because
there is no conversion to JSON, `NaN` and `Infinity` elements read too, while a slice of
values refuses a `NULL` element and an array of more than one dimension. Any other array
is read through the dialect's to-JSON function, which writes some elements in the engine's
own form rather than the one Go's JSON decoder takes. The generated `sglScanInto` reads
those as well. It reads a timestamp without a zone, as UTC, and a date into a `time.Time`,
a number into a string or into a type that unmarshals itself from text, such as
`apd.Decimal`, and binary data written as `\x` and hex digits into a `[]byte`. As a result,
`timestamp[]`, `date[]`, `numeric[]` and `bytea[]` columns read on every emitter.

Every document the generated code encodes or decodes goes through the package's JSON
codec. The codec is `encoding/json` unless the program installs another with
`SetJSONCodec`, as [choosing the JSON codec](generated-go.md#choosing-the-json-codec-setjsoncodec)
describes.

`apd.Decimal`'s text and JSON marshalling methods have pointer receivers, so a row struct
that holds an `apd.Decimal` by value loses the number when it is passed to `json.Marshal`
by value. Marshalling a pointer to the row (`json.Marshal(&row)`) or overriding the type
keeps the number.

## Changing a type

A project can replace the default Go type of a value at several levels. Seagull applies
the first rule that matches, in this order:

1. **A `go_type:` column directive** on one query, or in a migration for every query that
   passes the column through:

   ```sql
   -- sgl.query(GetSettings, one)
   -- sgl.column(settings, go_type: "example.com/app/settings.Settings")
   SELECT settings FROM users WHERE id = $1;
   ```

   The directive names an exported type, qualified by its import path unless it is
   built-in or belongs to the generated package. Pointer and slice prefixes and generic
   type arguments are accepted, for example `*example.com/app/money.Pence` or
   `github.com/x/opt.Option[uuid.UUID]`, but anonymous composites such as `map[string]int`
   are refused and need a named type instead. An unusable value is
   [Q049](diagnostics.md#q049).

   The import name is inferred from the path, and `go.types.package_names`
   (`seagull.WithPackageNames`) supplies it when the package declaration uses another
   name. A type in the generated package can be named by its bare name or by the
   package's import path, which `sgl generate` reads from the nearest `go.mod` and an
   embedding caller supplies as `Input.PackagePath`.

   On an array column, a type that is not a slice names the elements' type, and the
   column becomes a slice of it that holds pointers where the elements may be NULL, as an
   array's default Go type does. For example, a `uuid[]` column overridden as
   `github.com/google/uuid.UUID` is a `[]*uuid.UUID` in the model, in a query's result and
   in a parameter written to or compared with the column, and it becomes a `[]uuid.UUID`
   once its elements are declared non-null, as
   [elements that may be NULL](#elements-that-may-be-null) describes. A slice type, such
   as `[]*string`, names the whole value. A nullable array stays a slice, nil
   for NULL.

2. **A configured override** for one column (`table.column` or `schema.table.column`),
   then for a SQL type. From Go, pass `seagull.WithTypeOverrides` a `seagull.TypeOverride`
   with `Column` or `SQLTypeName` set. A column override acts like a migration `go_type:`
   directive on that column, so a directive on the same column still wins:

   ```yaml
   go:
     types:
       overrides:
         - sql: uuid
           go: github.com/gofrs/uuid/v5.UUID
         - column: users.settings
           go: example.com/app/settings.Settings
   ```

   A SQL type override names a built-in type such as `uuid` or `text`, or an enum or
   composite type created in a migration. An unqualified name such as `mood` finds the
   type through the schema search path, while a qualified one such as `audit.mood` matches
   only that schema's type. A column of a domain takes the domain's base type, so an override
   for the base type applies to it.

   The `go` value follows the `go_type:` rules above, with two differences. It names the
   value type without `*`, because a nullable column becomes a `Null` of it automatically,
   and it uses `[]` only with built-in element types such as `[]byte`. An unusable value is
   Q049, reported against `sgl.yaml`.

3. **A type slot** in `go.types`, which replaces a whole category:

   ```yaml
   go:
     types:
       decimal: string                       # no dependency, lossless text
   ```

   Slots exist for `decimal`, `money` (whose default is `string`, whatever `decimal`
   says), `bigint` (wide integers), `json`, `interval`, `time_of_day`, `ip_address` and
   `enum`. From Go they are the `Types` field of a `seagull.Preset`, passed with
   `seagull.WithPreset`, which also has `Map` and `Struct` slots for the composite types.

4. **The emitter's defaults**, such as the native ClickHouse decimal type or pgx's
   `time.Duration` intervals. An emitter supplies them by implementing
   `emit.TypeDefaulterPort`, as [writing an emitter](../how-to/write-an-emitter.md) shows.

5. **The structural defaults** above.

A SQL type override is the one rule that keys on an engine's type name, because that is
its purpose, so `sql: integer` changes exactly the types a dialect names `integer`.

`type:` in a column directive works at an earlier stage. It overrides the inferred SQL
type, which then maps to Go through the rules above, so it suits a value whose inferred
type is too loose, such as a derived expression.

### Where each override applies

SQL type overrides and slots apply to models, result rows and parameters. Column
overrides follow the column itself, so they apply to the model field, to results that
project the column through views, CTEs or derived tables, and to parameters compared with
or assigned to that column. For example, an override on `orders.status` affects both
`SELECT status` and `UPDATE orders SET status = $1`.

A cast to the column's own SQL type keeps the override, but a cast to a different type, a
function call or another computation produces a new value that uses its own mapping. A
type with other modifiers counts as a different type, so `code::varchar(4)` of a
`varchar(8)` column, or `CAST(amount AS DECIMAL(12, 4))` of a `DECIMAL(10, 2)` one, drops
the override. A projection can rename the column at each step. A UNION result keeps a
column override when every branch projects the same source column.

A parameter's SQL declaration likewise keeps the override when it restates the column's
type, so `{host:IPv4}` keeps an IPv4 column's override while `{host:String}` does not.
Equivalent SQL spellings count as the same type, and nullability does not affect the
comparison, but length, precision and scale do. `$1::varchar(4)` does not restate a
`varchar(8)` column, nor does `CAST(? AS DECIMAL(12, 4))` restate a `DECIMAL(10, 2)` one,
so neither takes the column's override, while a cast to the type with the column's own
modifiers, or with none, does. On
DuckDB, `CAST(? AS ...)` keeps no modifiers for its parameter, so it restates the column
whatever modifiers it writes.

Pattern parameters, parameters compared with computed expressions, and parameters whose
`sgl.param` declares `type:` use their own mappings rather than the column override.

### What an override type must support

An override names a Go type of your own, which the generated code binds, writes in every
command (`exec`, `batch`, `copyfrom`) and scans. It does so for the type alone, as the
value of a `Null` for a nullable column and as the element of a slice for an array. Every
emitter supports three kinds of type on every one of those paths.

- **A defined type over the column's own kind.** This is a type whose underlying type is
  the kind of the Go type the column maps to by default. Examples are `type Label string`
  or `html/template.HTML` for text, `type Count int64` for an integer (of any width that
  holds the values), `type Ratio float64` for a float and `type Flag bool` for a boolean.
  A `[]byte` type, such as `json.RawMessage`, suits text, JSON and binary columns, and a
  string type, such as `encoding/json.Number`, suits an IP address column, which holds the
  address as its text. This is `database/sql`'s own contract, which converts a driver's
  value into a defined type of the same kind and binds one as its kind.
- **A type the driver reads and writes for the column**, such as `netip.Addr` or `net.IP`
  for an address on pgx and the native ClickHouse driver, `uuid.UUID` where the driver
  knows it, or `time.Duration` for an interval on pgx.
- **A type that reads and writes itself.** This is a type that implements `sql.Scanner`
  and `driver.Valuer`, which `database/sql` and the native ClickHouse driver both consult,
  or, on pgx, one that pgx's type map scans and encodes, which includes those two
  interfaces.

Seagull writes any other Go type into the generated code as named and leaves the driver to
bind and scan it, so making it work is up to the type's author. A defined type of a
different kind from the column's, such as a string type for an integer column, is outside
the contract.

Where a driver cannot handle an overridden value itself, generated adapters fill the gap:

| Driver API | Adaptation |
|---|---|
| database/sql | Converts supported text, boolean, address and composite results into the override's representation. |
| database/sql on DuckDB | Converts defined types inside supported collections to the driver's basic Go kinds. |
| database/sql on SQLite and DuckDB | Binds byte-based text and JSON overrides as text. |
| Native ClickHouse | Converts supported overridden results and native batch values. Tuple results must use a type the driver reads. |
| database/sql and pgx | Prefers BinaryMarshaler bytes for overridden binary parameters, including UUIDs. |

The binary rule keeps a UUID override on BINARY(16), BLOB or bytea as its 16 bytes rather
than its Valuer's 36-character text. Reading the bytes back still needs Scanner or a
compatible byte representation, because BinaryUnmarshaler alone is not used.

A named parameter, which every ClickHouse `exec`, query and multi-row `batch` binds as text
through `sglClickHouseValue`, writes a defined type by its kind on both ClickHouse emitters.
A `Tuple` column's override must be a type the native driver reads, since it reads a tuple
into a struct by its fields without consulting a `sql.Scanner`.

`netip.Addr` is a type the native ClickHouse driver and pgx read for an address, and it
also unmarshals itself from text, so it reads on every emitter. Behind `database/sql` it
reads from the text PostgreSQL returns for `inet` and from the `net.IP` ClickHouse returns
for `IPv4` and `IPv6`, and it binds as its text.

## Nullability

Seagull tracks nullability through expressions, so a value's Go type reflects whether
the query can actually produce NULL. An outer join can make a `NOT NULL` column nullable,
and a scalar subquery is nullable when it may return no row. Most aggregates over no rows
and `CASE` without `ELSE` are nullable too.

Ordinary comparisons are nullable when an operand is. `IS NULL`, `EXISTS`, NULL-safe
comparisons and `count(*)` are non-null, and `COALESCE` is non-null when it has a non-null
alternative. A column directive's `nullable:` overrides the inference, and is correct only
when it states what really happens at execution time.

### NULL values

Most nullable scalar columns, parameters and results use the generated `Null[T]` type,
which each generated package declares:

```go
type Null[T any] struct {
	V     T
	Valid bool
}
```

`Valid` is false for NULL, and `V` is then the zero value of `T`, so the fields match the
standard library's `sql.Null[T]`. `Get` returns both fields, `Ptr` returns a pointer to a
copy or nil for NULL, and `IsZero` reports NULL. `NullOf(value)` and `NullFrom(pointer)`
construct a value. A `Null` scans and binds on every emitter, and its JSON form is its
value or `null`. With `go.json_tags.omitempty`, a `Null` field uses `omitzero` so that
NULL values are left out.

A parameter assigned to a nullable column is nullable. One compared with a nullable column
by an operator NULL never satisfies, such as `=`, `<`, `IN` or `BETWEEN`, is not, since a
NULL there would match no row. Every use of the parameter counts, so it is nullable when the
query also tests it with `IS NULL`, assigns it to a nullable column, or compares it with a
nullable column by an operator that takes NULL as a value, such as `IS NOT DISTINCT FROM`, or
`<=>` on MySQL, MariaDB and ClickHouse. Where a NULL has a meaning Seagull cannot see, such as
in `COALESCE` or in a comparison returned as a column, state it with `nullable: true` in an
[`sgl.param` directive](directives.md#sglparamname-type-nullable-default), which overrides
what Seagull infers.

A binary value stays a plain `[]byte`, which is nil for NULL. Some drivers, such as
modernc.org/sqlite, return nil for an empty value too. To tell the two apart, add
`go_type: "database/sql.Null[[]byte]", nullable: false` in a
[`sgl.column` directive](directives.md#type-override-sglcolumn). Its `Valid` is false only for
NULL.

Some nullable values use pointers instead of `Null`. Nullable elements and map values stay
pointers, as in `[]*int32`, and so do an outer-joined embed, nullable structs, composites,
maps, arrays and network addresses, as well as nullable fields in generated struct types.
A type that is already a pointer, such as DuckDB `HUGEINT` as `*big.Int`, keeps it, and a
nullable type chosen by a `go_type` directive or column override is also a pointer.
`go.nullable_pointers: true` or `Preset.NullablePointers` makes every nullable value a
pointer, and a custom emitter uses pointers unless it implements `NullTypePort`.

### Elements that may be NULL

PostgreSQL-family arrays and DuckDB lists, arrays and map values can hold NULL elements
whatever their declaration says, so results generally use pointers. For example,
`int4[]` becomes `[]*int32`, and `MAP(VARCHAR, INTEGER)` becomes `map[string]*int32`,
although map keys remain non-null. ClickHouse declares element nullability explicitly, so
`Array(Int32)` is `[]int32` and `Array(Nullable(Int32))` is `[]*int32`.

Some expressions prove their elements non-null, such as `array_agg` of a non-null column,
arrays or lists of non-null literals, and `map_keys`, so their results use plain elements
without an override.

PostgreSQL array parameters normally allow NULL elements too, including parameters cast as
arrays, but quantified comparisons (`id = ANY($1)`) and `kind: slice` inputs use plain
elements. A parameter follows the compared or assigned column's element declaration
unless its own `non_null_elements:` overrides it.

DuckDB's driver cannot bind a NULL list element or map value, so its parameters use plain
elements and declaring them nullable is [Q059](diagnostics.md#q059). A NULL element can
still be written in the SQL itself, for example `[1, NULL]`.

When the data never holds a NULL element, the `non_null_elements` quality declares the
elements non-null. It can be set at several levels, from narrowest to widest:

| Level | How | Scope |
|---|---|---|
| Query column | `-- sgl.column(tags, non_null_elements: true)` in the query header | that output column |
| Parameter | `-- $1 as sgl.param(tags, non_null_elements: true)` in the query header | that parameter |
| Table column | `-- sgl.column(posts.tags, non_null_elements: true)` in a migration, or `{ column: posts.tags, non_null_elements: true }` under `go.types.overrides` (no `go` needed) | the column, in the model, in every query that returns it as its own type and in every parameter compared with it or written to it |
| SQL type | `{ sql: "text[]", non_null_elements: true }` under `go.types.overrides` | every value of the type |
| Generator | `go.types.non_null_elements: true` in `sgl.yaml`, or `Preset.NonNullElements` | every array, list and map |

The narrower level wins, and `non_null_elements: false` declares the elements nullable
again under a wider `true`. An element that analysis shows may be NULL, such as one of
`ARRAY['a', NULL]` or of an `array_agg` of a nullable column, stays a pointer whatever is
declared. A NULL that reaches an element declared non-null is an error when the row is
read, never a zero value in its place. pgx refuses it itself, and the `database/sql`
helpers refuse it with `converting NULL to int32 is unsupported`.

### Nil and empty slices

Go distinguishes a nil slice from an empty one, and the generated code keeps that
distinction where the engine can. On PostgreSQL, CockroachDB, TimescaleDB and DuckDB, with
every emitter, a nil Go slice passed for an array or list parameter binds `NULL` and an
empty non-nil slice binds an empty array. For example, `UPDATE posts SET tags = $1` stores
`NULL` for `nil` and `{}` for `[]string{}` when `tags` takes `NULL`. A nil slice, or a nil `[]byte`, written into a column that refuses
`NULL`, by an `INSERT`, an `UPDATE`'s `SET` or a batch, binds the empty value instead, on
every engine, so `nil` stores `{}` or an empty blob rather than failing the column's
`NOT NULL`. A nil value compared in a `WHERE` clause still binds `NULL`.
ClickHouse has no `NULL` array, since an `Array` cannot be `Nullable`, so there a nil
slice binds an empty array. A `kind: slice` list is not an array parameter, because it
expands into the `IN` list, where a nil and an empty slice both write the dialect's
empty-list test, as [slice parameters](../how-to/slice-parameters.md) describes.
