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

package clickhouse

import (
	"go/ast"
	"slices"

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/emit"
	"seagull.sh/seagull/internal/emit/emitkit"
	"seagull.sh/seagull/internal/emit/internal/chvalues"
	"seagull.sh/seagull/internal/emit/internal/multirow"
	"seagull.sh/seagull/internal/emit/internal/valuereading"
	"seagull.sh/seagull/internal/gogen"
	"seagull.sh/seagull/internal/gogen/goast"
	"seagull.sh/seagull/internal/gomodel"
	"seagull.sh/seagull/internal/sqlmodel"
)

const (
	// nativeDriverName names the native driver in the problems it has with a request.
	nativeDriverName = "the native ClickHouse driver"

	// nativeLists is how the generated code writes a slice's list for the native driver,
	// which is one placeholder per element, except in ClickHouse's own form, which binds by
	// name.
	nativeLists = emitkit.ListExpand
)

var (
	// nativeConnection says how the generated code calls a native ClickHouse connection. Its
	// Exec returns only an error, and its count() comes back as a UInt64.
	nativeConnection = gogen.Connection{
		ExecResult:         nil,
		Query:              "Query",
		QueryRow:           "QueryRow",
		Exec:               "Exec",
		Reader:             goast.IdentDB,
		Writer:             goast.IdentDB,
		CountScan:          "uint64",
		NoRows:             gomodel.GoType{Composite: nil, Package: "database/sql", Name: "ErrNoRows"},
		RowsAffectedErrors: false,
		ScansNarrowNumbers: false,
		NilSlicesAsNull:    false,
		NativeValues:       true,
		RowIsInterface:     true,
		DirectRowStore:     true,
		NullMethods:        nil,
	}

	// contextParameter is the context every DBTX method takes first.
	contextParameter = emitkit.DBTXParameter{
		Name:     goast.IdentCtx,
		Type:     gomodel.GoType{Composite: nil, Package: "context", Name: "Context"},
		Variadic: false,
	}

	// queryParameter is the SQL every DBTX method takes after the context.
	queryParameter = emitkit.DBTXParameter{
		Name:     goast.IdentQuery,
		Type:     gomodel.GoType{Composite: nil, Package: "", Name: "string"},
		Variadic: false,
	}

	// statementParameters are the parameters every DBTX method running a statement takes.
	statementParameters = []emitkit.DBTXParameter{
		contextParameter,
		queryParameter,
		{Name: goast.IdentArgs, Type: gomodel.GoType{Composite: nil, Package: "", Name: "any"}, Variadic: true},
	}

	// nativeQuerier describes the querier of a native ClickHouse package, which has one
	// connection and no transactions.
	nativeQuerier = emitkit.QuerierSpec{
		Transactions: nil,
		Connections:  emitkit.Connections{Reader: goast.IdentDB, Writer: goast.IdentDB},
		DBTX: []emitkit.DBTXMethod{
			{Name: "Query", Parameters: statementParameters, Results: []gomodel.GoType{driverType("Rows"), errorType}},
			{Name: "QueryRow", Parameters: statementParameters, Results: []gomodel.GoType{driverType("Row")}},
			{Name: "Exec", Parameters: statementParameters, Results: []gomodel.GoType{errorType}},
			{Name: "PrepareBatch", Parameters: []emitkit.DBTXParameter{
				contextParameter,
				queryParameter,
				{Name: "opts", Type: driverType("PrepareBatchOption"), Variadic: true},
			}, Results: []gomodel.GoType{driverType("Batch"), errorType}},
		},
		Replica:     false,
		PackageNote: "",
		WrapDBTX:    false,
	}

	// errorType is the built-in error type.
	errorType = gomodel.GoType{Composite: nil, Package: "", Name: "error"}
)

var (
	// nativeEnums describes where the native driver requires enum conversion to plain
	// strings.
	//
	// Enum parameters bind without conversion. Scanning may need plain strings, and
	// unsupported nested enum Maps are refused.
	nativeEnums = gogen.EnumStrings{Scan: gogen.EnumValue | gogen.EnumMap | gogen.EnumNestedInMap, Bind: 0}

	// nativeBatchEnums says how a columnar batch appends the enum types a package declares.
	// Its columns take a value, a pointer, a slice, a slice of pointers or a map's values
	// only as Go's own strings, so an enum held deeper cannot be appended.
	nativeBatchEnums = gogen.EnumStrings{
		Scan: 0,
		Bind: gogen.EnumValue | gogen.EnumSlice | gogen.EnumMap | gogen.EnumNested | gogen.EnumNestedInMap,
	}
)

// nativeDriver is what the native ClickHouse emitter adds to one request's generation,
// which is how a dialect that binds by name binds parameters, the helpers that binding
// needs, and the batch methods.
type nativeDriver struct {
	// structs supplies the declared field names for writing named driver tuples.
	structs map[string][]gomodel.GoField

	// floats sends a float parameter as its bits and rebuilds it in SQL.
	floats chvalues.FloatTransport

	// dialect describes the dialect the queries were analysed with.
	dialect *dialect.Facts

	// types maps the request's SQL types, and says which Go types an override chose.
	types gomodel.GoTypeResolver

	// vocabulary names the generated helpers of the request.
	vocabulary gogen.Vocabulary

	// bindsParameters is true when a query binds a parameter through clickhouse.Named, so
	// the package needs the generated value helper.
	bindsParameters bool

	// bindsDocuments is true when a query binds a JSON parameter as the document its value
	// encodes to, so the value helper's file holds sglClickHouseEncoded.
	bindsDocuments bool

	// bindsNullablesPositionally is true when a runtime builder binds a nullable parameter
	// held through a pointer through sglClickHouseNullable, so the value helper's file holds
	// it.
	bindsNullablesPositionally bool
}

var (
	_ gogen.HelperProvider = (*nativeDriver)(nil)
)

// newNativeDriver works out what one request needs of the native driver.
//
// Takes request (*emit.Request) which supplies the dialect, the queries and the
// vocabulary.
//
// Returns *nativeDriver which binds and batches for the request.
func newNativeDriver(request *emit.Request) *nativeDriver {
	bindsByName := request.Dialect.Placeholders.BindsByName()
	return &nativeDriver{
		structs:                    emitkit.PackageStructFields(request),
		vocabulary:                 gogen.NewVocabulary(request),
		dialect:                    &request.Dialect,
		types:                      request.Types,
		bindsParameters:            bindsByName && bindsParameters(request.Queries),
		bindsDocuments:             bindsByName && chvalues.BindsDocuments(request.Queries, request.Types),
		bindsNullablesPositionally: bindsByName && chvalues.BindsNullablesPositionally(request.Queries, request.Types),
		floats:                     chvalues.NewFloatTransport(&request.Dialect, request.Style.HelperPrefix)}
}

// Helpers returns the value, scan, document and append helpers needed by a package.
//
// Takes emission (*gogen.PackagePlan) which holds the planned query reads and binds.
// Takes tables (*gogen.LookupTables) which holds descriptors referenced by query files.
//
// Returns []gomodel.GeneratedFile which holds the helper files, or none.
// Returns error when a query or a helper cannot be rendered.
func (n *nativeDriver) Helpers(emission *gogen.PackagePlan, tables *gogen.LookupTables, _ map[string]struct{}) ([]gomodel.GeneratedFile, error) {
	driver := *n
	driver.vocabulary = emission.Vocabulary
	request := emission.Request
	var files []gomodel.GeneratedFile
	appends := appendsThroughConversion(request.Queries, request.Types)
	if driver.bindsParameters || appends {
		values, err := chvalues.Values(driver.vocabulary, request.Package,
			chvalues.ValueParts{
				Writers:   tables.Keys(driver.vocabulary.Helper("ClickHouseWriters")),
				Shapes:    tables.Keys(driver.vocabulary.Helper("ClickHouseShapes")),
				Documents: driver.bindsDocuments,
				Nullables: driver.bindsNullablesPositionally,
				Durations: chvalues.BindsDurations(request.Queries),
			})
		if err != nil {
			return nil, err
		}
		files = append(files, values)
	}
	adapts, err := emission.ReadsAny(gogen.ReadRaw, gogen.ReadConverting, gogen.ReadOverride)
	if err != nil {
		return nil, err
	}
	parts, err := documentParts(emission)
	if err != nil {
		return nil, err
	}
	if adapts {
		reading, err := driver.readingFiles(request.Package, parts)
		if err != nil {
			return nil, err
		}
		files = append(files, reading...)
	}
	if parts.documents || chvalues.DocumentMarshal(request) != "" {
		documents, err := chvalues.Documents(driver.vocabulary, request.Package, chvalues.JSONType(request.Types))
		if err != nil {
			return nil, err
		}
		files = append(files, documents)
	}
	return driver.appendHelpers(request, files, appends)
}

// preparesNativeBatch reports whether a query's method appends its values to a columnar
// batch. It does for a copyfrom, and for a batch whose VALUES row is lone placeholders.
//
// Takes query (*gogen.Query) which is the query.
//
// Returns bool which is true when the values are appended column by column.
func preparesNativeBatch(query *gogen.Query) bool {
	return appendsColumns(query.Analysed)
}

// CopyFrom returns a copyfrom method that appends each row to a prepared native batch,
// its values in the order of the items of the query's VALUES row.
//
// Takes query (*gogen.Query) which is the query being generated.
//
// Returns ast.Decl which is the method declaration.
// Returns error when the query's VALUES row is not one placeholder per column.
func (n *nativeDriver) CopyFrom(query *gogen.Query) (ast.Decl, error) {
	method, err := buildClickHouseBatchMethod(query, n.vocabulary)
	if err != nil {
		return nil, err
	}
	return method, nil
}

// appendHelpers adds the row and column codecs selected by the package's native batches.
//
// Takes request (*emit.Request) which supplies the package settings and analysed queries.
// Takes files ([]gomodel.GeneratedFile) which contains the files already generated.
// Takes appends (bool) which reports whether the package needs native append helpers.
//
// Returns []gomodel.GeneratedFile which includes the required codecs.
// Returns error when a codec cannot be rendered.
func (n *nativeDriver) appendHelpers(request *emit.Request, files []gomodel.GeneratedFile, appends bool) ([]gomodel.GeneratedFile, error) {
	if appends {
		appending, err := chvalues.Appending(n.vocabulary, request.Package)
		if err != nil {
			return nil, err
		}
		files = append(files, appending)
	}
	if slices.ContainsFunc(request.Queries, func(query *sqlmodel.AnalysedQuery) bool { return nativeColumnBatch(query, request.Types) }) {
		columns, err := chvalues.Columns(n.vocabulary, request.Package)
		if err != nil {
			return nil, err
		}
		files = append(files, columns)
	}
	return files, nil
}

// rules returns the native driver's binding table. A dialect that binds by name binds
// every value as a clickhouse-go named value, and a runtime builder's positional values
// keep a float's bits and a nullable pointer's NULL.
//
// Returns gogen.BindRules which holds the table.
func (n *nativeDriver) rules() gogen.BindRules {
	var rules gogen.BindRules
	if n.dialect.Placeholders.BindsByName() {
		rules = append(rules, chvalues.NamedRule(n.vocabulary, n.types, n.dialect.Placeholders, n.structs))
	}
	return append(rules, chvalues.PositionalRules(n.vocabulary, n.types)...)
}

// bulk selects a columnar batch for a VALUES row of lone placeholders.
//
// Other batch queries repeat the VALUES row with distinct bindings.
//
// Returns gogen.BulkStrategy which holds the paths.
func (n *nativeDriver) bulk() gogen.BulkStrategy {
	return gogen.BulkStrategy{
		{
			Name:      "columnar batch",
			Commands:  []sqlmodel.QueryCommand{sqlmodel.QueryCommandBatch, sqlmodel.QueryCommandCopyFrom},
			Eligible:  preparesNativeBatch,
			Statement: gogen.BulkStatementAsIs,
			Method:    n.CopyFrom,
		},
		{
			Name:      "multi-row insert",
			Commands:  []sqlmodel.QueryCommand{sqlmodel.QueryCommandBatch},
			Eligible:  nil,
			Statement: gogen.BulkStatementRepeatsRow,
			Method:    n.multiRow,
		},
	}
}

// multiRow builds a batch method that repeats the query's VALUES row with distinct
// bindings in multi-row INSERT statements.
//
// Takes query (*gogen.Query) which is the query being generated.
//
// Returns ast.Decl which is the method declaration.
// Returns error when the query's VALUES row cannot be repeated.
func (n *nativeDriver) multiRow(query *gogen.Query) (ast.Decl, error) {
	spec := &multirow.Spec{
		Columns: nil,
		Bind: func(access ast.Expr, parameter *sqlmodel.QueryParameter, name ast.Expr) ast.Expr {
			return query.Bind(query.Binding(parameter, gogen.BindValue), access, name)
		},
		Vocabulary: n.vocabulary,
		Connection: nativeConnection,
		Limit:      batchLimit(n.dialect),
		Counted:    false,
		Static:     false,
		PerRow:     false,
		Lead:       nil,
	}
	method, err := multirow.Method(query, spec)
	if err != nil {
		return nil, err
	}
	return method, nil
}

// readingFiles renders the scan adapter and its shared list, map and scalar readers.
//
// Takes packageName (string) which is the generated package's name.
// Takes parts (compositeParts) which says which parts of the adapter the package uses.
//
// Returns []gomodel.GeneratedFile which holds the two files.
// Returns error when either cannot be rendered.
func (n *nativeDriver) readingFiles(packageName string, parts compositeParts) ([]gomodel.GeneratedFile, error) {
	composites, err := renderComposites(n.vocabulary, packageName, parts)
	if err != nil {
		return nil, err
	}
	reading, err := valuereading.Render(n.vocabulary, packageName)
	if err != nil {
		return nil, err
	}
	return []gomodel.GeneratedFile{composites, reading}, nil
}

// driver returns the gogen.Driver of the request.
//
// Returns *gogen.Driver which describes the native driver and carries this driver's
// behaviour. A slice's list is expanded to one placeholder per element, except in a form
// that binds by name, ClickHouse's own, where the slice is bound whole, as one array. An
// enum value is scanned through Go's own strings, and a column holding a Map of named
// tuples is read through the converting scan adapter.
func (n *nativeDriver) driver() *gogen.Driver {
	converter := n.vocabulary.Helper(suffixScanNativeComposite)
	return &gogen.Driver{
		ConcurrentFiles: true,
		Binds:           n.rules(),
		ParameterWrap:   chvalues.NativeFloatWrap(n.floats),
		Capabilities: gogen.Capabilities{
			NativeJSONSettings: true,
			Reading:            columnReading,
			DocumentMarshal:    chvalues.DocumentMarshal,
			ReadsArrayText:     nil,
			ListsAsArrayText:   nil,
			ListsAsJSON:        false,
			Override: &gogen.OverrideReading{
				Reads:   readsOverride,
				Adapter: func(sqlmodel.SQLType) string { return converter },
			},
			Raw:                    &gogen.RawReading{Type: n.rawType, Converter: n.vocabulary.Helper(suffixReadNativeColumn)},
			ConvertingScan:         gogen.NamedScan(converter),
			RuntimeArguments:       nil,
			ReadsTextProtocolBytes: false,
			CastsRuntimeFloats:     n.dialect.Placeholders.BindsByName(),
		},
		Helpers:    n,
		Bulk:       n.bulk(),
		Querier:    nativeQuerier,
		Connection: nativeConnection,
		Lists:      nativeLists,
		Enums:      nativeEnums,
	}
}

// driverType returns a type of the clickhouse-go driver package.
//
// Takes name (string) which is the type's name.
//
// Returns gomodel.GoType which is the type.
func driverType(name string) gomodel.GoType {
	return gomodel.GoType{Composite: nil, Package: importDriver, Name: name}
}

// batchLimit returns the most named values one multi-row batch statement binds. That is
// the dialect's limit, lowered to the number the server handles quickly.
//
// Takes info (*dialect.Facts) which describes the dialect.
//
// Returns int which is the limit.
func batchLimit(info *dialect.Facts) int {
	limit := info.MaxParameters
	if limit <= 0 {
		limit = goast.DefaultMaxBindVariablesFallback
	}
	return min(limit, chvalues.BatchParameters)
}
