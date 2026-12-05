// Copyright 2026 PolitePixels Limited
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// This project stands against fascism, authoritarianism, and all forms of
// oppression. We built this to empower people, not to enable those who would
// strip others of their rights and dignity.

package gogen

import (
	"go/ast"
	"slices"

	"seagull.sh/seagull/internal/emit"
	"seagull.sh/seagull/internal/emit/emitkit"
	"seagull.sh/seagull/internal/gogen/goast"
	"seagull.sh/seagull/internal/gogen/helpers"
	"seagull.sh/seagull/internal/gomodel"
	"seagull.sh/seagull/internal/sqlmodel"
)

// Driver supplies the connection API, binding rules and scan strategies used to generate
// a package.
//
// A zero field leaves the generated code with the behaviour every driver shares.
type Driver struct {
	// Binds is the driver's binding table, which chooses the envelope a parameter's value is
	// bound in. A driver without one binds every value as it is.
	Binds BindRules

	// ParameterWrap writes SQL around the placeholders of the parameters the driver binds in
	// a form the server must convert back, or is nil when it wraps none.
	ParameterWrap *ParameterWrapRule

	// Capabilities holds what the driver can do, read once when the driver is built.
	Capabilities Capabilities

	// Helpers adds the driver's helper files to a package, or is nil when it has none.
	Helpers HelperProvider

	// Bulk says how the driver sends the rows of batch and copyfrom queries. A query no path
	// of it takes runs as a plain statement.
	Bulk BulkStrategy

	// Connection says how the generated code calls the connection.
	Connection Connection

	// Querier describes the querier file.
	Querier emitkit.QuerierSpec

	// Lists says how slice lists are written. Only ListExpand expands them at run time.
	Lists emitkit.ListMode

	// Enums says where the driver handles the values of the enum types the package declares
	// only as Go's own string, so the generated code scans and binds them through strings
	// and converts them. Its zero value converts nothing.
	Enums EnumStrings

	// ConcurrentFiles reports that the driver's builder callbacks are safe to run for
	// independent source files at the same time.
	ConcurrentFiles bool
}

// Capabilities holds the facts a driver declares about how it binds and reads values, so
// no builder asks the driver which interfaces it implements. A zero field leaves the
// generated code with the behaviour every driver shares.
type Capabilities struct {
	// DocumentMarshal names the default JSON encoder for native driver documents in a
	// package that reads them. An installed user codec takes precedence.
	DocumentMarshal func(*emit.Request) string

	// Reading says how the generated code reads an output column of a SQL type, or is nil
	// when the driver scans every column as it is.
	Reading func(sqlType sqlmodel.SQLType) ColumnReading

	// ReadsArrayText reports a SQL type the driver returns as the text form of a
	// one-dimensional array of scalars, which the array scanner reads, or is nil when it
	// returns none so.
	ReadsArrayText func(sqlType sqlmodel.SQLType) bool

	// ListsAsArrayText reports the SQL type of the elements of a slice parameter the driver
	// binds as one parameter holding the text form of an array, inside the dialect's array
	// membership or exclusion form, or is nil when it binds none so.
	ListsAsArrayText func(sqlType sqlmodel.SQLType) bool

	// Override reads the columns whose Go type an override chose through a scan adapter, or
	// is nil when the driver scans them as they are.
	Override *OverrideReading

	// Raw reads the columns the driver fills in Go types of its own into a raw local
	// converted after the scan, or is nil when it reads none so.
	Raw *RawReading

	// ConvertingScan constructs the adapter for the planned destination of a converted
	// column.
	ConvertingScan ScanAdapter

	// RuntimeArguments names the helpers a runtime builder's assembled arguments pass
	// through, innermost first, for a driver that needs some of its values converted.
	RuntimeArguments []string

	// ReadsTextProtocolBytes means the driver can return text and numeric columns as
	// text-protocol bytes.
	ReadsTextProtocolBytes bool

	// ListsAsJSON reports that this driver bundles the dialect's JSON table functions.
	ListsAsJSON bool

	// CastsRuntimeFloats reports that a runtime filter binds a float as decimal text and
	// casts it, so its value arrives exactly.
	CastsRuntimeFloats bool

	// NativeJSONSettings enables the dialect's wire-format setting for native JSON reads.
	NativeJSONSettings bool
}

// OverrideReading is how a driver reads a column whose Go type an override chose through
// a scan adapter that converts the driver's value or calls the type's sql.Scanner.
type OverrideReading struct {
	// Reads reports whether a column of a SQL type whose Go type an override chose, a
	// pointer for a nullable column, is read through the adapter.
	Reads func(goType gomodel.GoType, sqlType sqlmodel.SQLType) bool

	// Adapter names the adapter that reads a column of a SQL type, such as one that decodes
	// a JSON document.
	Adapter func(sqlType sqlmodel.SQLType) string
}

// RawReading is how a driver reads a column into a raw local of a Go type of its own and
// converts it after the scan.
type RawReading struct {
	// Type returns the Go type the driver fills for a column of a SQL type, such as
	// map[string]any for a named tuple.
	Type func(sqlType sqlmodel.SQLType) gomodel.GoType

	// Converter names the function that converts the raw local into the column's target
	// after the scan, returning an error when it cannot.
	Converter string
}

// Connection gives the method names the generated code calls on a driver's connection,
// the fields it calls them on, and what they return. The calls themselves, the receiver
// and the imports follow from it.
type Connection struct {
	// ExecResult is the type the Exec method returns besides an error, such as sql.Result,
	// or nil when Exec returns only an error.
	ExecResult *gomodel.GoType

	// NullMethods renders a file of the driver's own methods on the generated Null type,
	// such as the scanner interfaces pgx reads a value through without database/sql's
	// conversion, for a package that uses the type. It is nil for a driver with none.
	NullMethods func(packageName string, vocabulary helpers.Vocabulary) (gomodel.GeneratedFile, error)

	// Query is the method that runs a query returning rows, such as QueryContext.
	Query string

	// QueryRow is the method that runs a query returning one row, such as QueryRowContext.
	QueryRow string

	// Exec is the method that runs a statement returning no rows, such as ExecContext.
	Exec string

	// Reader is the Queries field read-only queries run on.
	Reader string

	// Writer is the Queries field every other query runs on.
	Writer string

	// CountScan is the Go type a runtime builder's Count scans the count into before
	// converting it to the int64 it returns, or empty for int64 itself.
	CountScan string

	// NoRows is the error value the driver returns when a query that must return one row
	// returns none.
	NoRows gomodel.GoType

	// RowsAffectedErrors reports that ExecResult's RowsAffected returns an error as well as
	// the count.
	RowsAffectedErrors bool

	// ScansNarrowNumbers reads a column into an int, a narrower integer or a float32 through
	// the generated number scanner, which database/sql would otherwise fill from the
	// driver's int64 or float64 through text, allocating for every value.
	ScansNarrowNumbers bool

	// NilSlicesAsNull reports a driver that sends a nil slice, a []byte included, as NULL,
	// so a value written into a column refusing NULL is bound through sglNonNil.
	NilSlicesAsNull bool

	// NativeValues makes the generated Null type write its value as it is, for a native
	// driver that converts a value to its column's type, rather than as database/sql writes
	// it.
	NativeValues bool

	// RowIsInterface reports that the driver's Scan methods are interface calls. A reusable
	// row and its scan destinations can share a single allocation.
	RowIsInterface bool

	// DirectRowStore writes a completed pointer-backed scan row directly into spare result
	// capacity so collecting it avoids a temporary copy before append's growth check.
	DirectRowStore bool
}

// Query supplies a driver builder with analysed SQL, planned names, type mappings and
// imports.
//
// Builders use this prepared information when emitting methods.
type Query struct {
	// Tables records the table entries referenced while building this file.
	Tables *TableReferences

	// GroupedProjection supplies the selected native result and its count when grouping
	// aliases must keep their SQL types until after row selection.
	GroupedProjection *sqlmodel.GroupedProjection

	// Analysed is the query.
	Analysed *sqlmodel.AnalysedQuery

	// Naming holds the query's method, SQL and count constants, Params and Row structs,
	// fields and locals, as the package's naming plan names them. It is never nil.
	Naming *emit.QueryNaming

	// Types maps each SQL type to its Go type.
	Types gomodel.GoTypeResolver

	// Imports collects the imports of the file the query is written to.
	Imports *goast.ImportTracker

	// Renderer writes SQL using the driver's placeholders, list forms and column
	// conversions. It is always set.
	Renderer *emitkit.Renderer

	// Count is the query's CountTemplate written with Renderer, wrapping no column, with its
	// own numbering, arguments and filter mark.
	//
	// It is the text of the count constant a runtime builder's Count terminal starts from.
	// It is nil for any query that is not a runtime builder or whose rows cannot be counted.
	Count *emitkit.Rendered

	// Filtered is the query's FilteredTemplate written with Renderer. It is the text of the
	// constant a runtime builder starts from once Where added a condition, and is nil for
	// any query without one.
	Filtered *emitkit.Rendered

	// FilteredCount is the query's FilteredCountTemplate written as Count is. It is nil when
	// Count or Filtered is.
	FilteredCount *emitkit.Rendered

	// binder plans and writes the query's bindings with the emission's driver.
	binder *queryBinder

	// bindings holds the planned conversions shared by every use of a parameter at its site.
	bindings map[bindKey]ParameterBinding

	// Reads holds how each output column is read, planned from the rendering.
	Reads []ColumnRead

	// ParameterWraps is how the query's SQL wraps the placeholders of some parameters, or
	// nil when it wraps none.
	ParameterWraps emitkit.ParameterWraps

	// Rendered is the query's Template written with Renderer.
	//
	// It holds the text of its SQL constant, the arguments the driver binds in binding
	// order, and the marks at which the generated code edits the SQL at run time (slice
	// lists, the filter, the ORDER BY and pagination places, the VALUES row).
	Rendered emitkit.Rendered
}

// HelperProvider is an optional interface a driver implements to add helper files to a
// package, such as the functions its parameter envelopes call.
type HelperProvider interface {
	// Helpers returns the helper files a request's package needs.
	//
	// Takes emission (*PackagePlan) which owns the package's planned query reads and binds.
	// Takes tables (*LookupTables) which supplies the package's shared lookup tables.
	// Takes references (map[string]struct{}) which lists names referenced by generated
	// queries.
	//
	// Returns []gomodel.GeneratedFile which holds the helper files, or none.
	// Returns error when a helper cannot be generated.
	Helpers(emission *PackagePlan, tables *LookupTables, references map[string]struct{}) ([]gomodel.GeneratedFile, error)
}

// BulkPath is one way a driver sends the rows of a batch or copyfrom method, such as a
// multi-row INSERT, a copy protocol or a columnar batch.
type BulkPath struct {
	// Eligible reports whether the path sends a query's rows, or is nil when it sends every
	// query of its commands.
	Eligible func(query *Query) bool

	// Method builds the query's method.
	Method func(query *Query) (ast.Decl, error)

	// Name names the path.
	Name string

	// Commands lists the commands the path serves.
	Commands []sqlmodel.QueryCommand

	// Statement says what SQL text the path's method runs.
	Statement BulkStatement
}

// BulkStrategy is a driver's bulk paths in precedence order. The first path that serves a
// query's command and finds it eligible writes its method.
type BulkStrategy []BulkPath

// BulkStatement says what SQL text a bulk method runs.
type BulkStatement uint8

const (
	// BulkStatementNone is a method that runs no SQL text, such as one that streams its rows
	// through a copy protocol.
	BulkStatementNone BulkStatement = iota

	// BulkStatementAsIs is a method that runs the query's SQL as it is, such as one that
	// queues it once per row or appends each row to a batch it prepares from the SQL.
	BulkStatementAsIs

	// BulkStatementRepeatsRow is a method that runs the query's SQL edited from its VALUES
	// row on, which it writes once per row.
	BulkStatementRepeatsRow
)

// Path returns the path that sends a query's rows.
//
// Takes query (*Query) which is the batch or copyfrom query.
//
// Returns *BulkPath which is the first path serving the query's command that finds it
// eligible, or nil when the query runs as a plain statement.
func (strategy BulkStrategy) Path(query *Query) *BulkPath {
	for index := range strategy {
		path := &strategy[index]
		if slices.Contains(path.Commands, query.Analysed.Command) && (path.Eligible == nil || path.Eligible(query)) {
			return path
		}
	}
	return nil
}
