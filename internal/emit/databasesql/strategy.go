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

package databasesql

import (
	"slices"
	"strings"

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/emit"
	"seagull.sh/seagull/internal/emit/emitkit"
	"seagull.sh/seagull/internal/emit/internal/chvalues"
	"seagull.sh/seagull/internal/emit/internal/valuereading"
	"seagull.sh/seagull/internal/gogen"
	"seagull.sh/seagull/internal/gogen/goast"
	"seagull.sh/seagull/internal/gogen/helpers"
	"seagull.sh/seagull/internal/gomodel"
	"seagull.sh/seagull/internal/sqlmodel"
)

const (
	// importSQL is the import path of database/sql.
	importSQL = "database/sql"

	// importContext is the import path of context.
	importContext = "context"

	// sqlLists is how the generated code writes a slice's list for database/sql, with one
	// placeholder per element, except in a form that binds by name.
	sqlLists = emitkit.ListExpand
)

var (
	// convertedOverrides lists SQL categories whose driver values can require Go override
	// conversion.
	convertedOverrides = []sqlmodel.SQLTypeCategory{
		sqlmodel.TypeCategoryText, sqlmodel.TypeCategoryJSON, sqlmodel.TypeCategoryBinary, sqlmodel.TypeCategoryBoolean,
		sqlmodel.TypeCategoryNetwork, sqlmodel.TypeCategoryArray, sqlmodel.TypeCategoryMap, sqlmodel.TypeCategoryStruct,
	}

	// sqlConnection says how the generated code calls a database/sql connection.
	sqlConnection = gogen.Connection{
		ExecResult:         &gomodel.GoType{Composite: nil, Package: importSQL, Name: "Result"},
		Query:              "QueryContext",
		QueryRow:           "QueryRowContext",
		Exec:               "ExecContext",
		Reader:             goast.IdentReader,
		Writer:             goast.IdentWriter,
		CountScan:          "",
		NoRows:             gomodel.GoType{Composite: nil, Package: importSQL, Name: "ErrNoRows"},
		RowsAffectedErrors: true,
		ScansNarrowNumbers: false,
		NilSlicesAsNull:    false,
		NativeValues:       false,
		RowIsInterface:     false,
		DirectRowStore:     false,
		NullMethods:        nil,
	}

	// sqlStatementParameters are the parameters every DBTX method running a statement takes.
	sqlStatementParameters = []emitkit.DBTXParameter{
		{Name: goast.IdentCtx, Type: gomodel.GoType{Composite: nil, Package: importContext, Name: "Context"}, Variadic: false},
		{Name: goast.IdentQuery, Type: gomodel.GoType{Composite: nil, Package: "", Name: "string"}, Variadic: false},
		{Name: goast.IdentArgs, Type: gomodel.GoType{Composite: nil, Package: "", Name: goast.IdentAny}, Variadic: true},
	}

	// sqlQuerier describes the querier of a database/sql package, which has reader and
	// writer connections, a replica constructor, and transactions a prepared-statement cache
	// can wrap.
	sqlQuerier = emitkit.QuerierSpec{
		Transactions: &emitkit.TransactionSpec{
			Type:      gomodel.GoType{Composite: nil, Package: importSQL, Name: "*Tx"},
			Parameter: goast.IdentTransaction,
			Begin:     "BeginTx",
			Ended:     gomodel.GoType{Composite: nil, Package: importSQL, Name: "ErrTxDone"},
			Source: emitkit.DBTXParameter{
				Name:     goast.IdentDB,
				Type:     gomodel.GoType{Composite: nil, Package: importSQL, Name: "*DB"},
				Variadic: false,
			},
			BeginOptions:    true,
			EndTakesContext: false,
		},
		Connections: emitkit.Connections{Reader: goast.IdentReader, Writer: goast.IdentWriter},
		DBTX: []emitkit.DBTXMethod{
			{Name: "ExecContext", Parameters: sqlStatementParameters, Results: []gomodel.GoType{
				{Composite: nil, Package: importSQL, Name: "Result"},
				{Composite: nil, Package: "", Name: goast.IdentError},
			}},
			{Name: "QueryContext", Parameters: sqlStatementParameters, Results: []gomodel.GoType{
				{Composite: nil, Package: importSQL, Name: "*Rows"},
				{Composite: nil, Package: "", Name: goast.IdentError},
			}},
			{Name: "QueryRowContext", Parameters: sqlStatementParameters, Results: []gomodel.GoType{
				{Composite: nil, Package: importSQL, Name: "*Row"},
			}},
		},
		Replica:     true,
		PackageNote: "",
		WrapDBTX:    true,
	}
)

var (
	_ gogen.HelperProvider = (*sqlDriver)(nil)
)

// sqlDriver is what the database/sql emitter adds to one request's generation. That is
// how its driver binds parameters and reads columns, the helper files the package needs,
// and its batch methods.
type sqlDriver struct {
	// structs maps each generated DuckDB struct to its planned fields and tags.
	structs map[string][]gomodel.GoField

	// floats sends a float parameter as its bits and rebuilds it in SQL, on a driver that
	// binds named values.
	floats chvalues.FloatTransport

	// profile records how the driver behind database/sql binds and scans values.
	profile *driverProfile

	// dialect describes the dialect the queries were analysed with.
	dialect *dialect.Facts

	// types maps the request's SQL types, and says which Go types an override chose.
	types gomodel.GoTypeResolver

	// catalogue is the schema the queries were analysed against, which names the tables a
	// batch appends to as the engine spells them.
	catalogue *sqlmodel.Catalogue

	// vocabulary names the generated helpers of the request.
	vocabulary gogen.Vocabulary

	// prepared reports that the package gets the prepared-statement cache.
	prepared bool

	// appendsDuckDB is true once a batch or copyfrom method appends through DuckDB's
	// appender, so the package needs duckdb_appending.go. Methods are generated before the
	// helpers.
	appendsDuckDB bool

	// batchesClickHouse is true once a batch or copyfrom method writes through
	// clickhouse-go's batch insert, so the package needs clickhouse_batches.go.
	batchesClickHouse bool
}

// newSQLDriver works out what one request needs of its database/sql driver.
//
// Takes request (*emit.Request) which supplies the dialect, the queries and the
// vocabulary.
// Takes profile (*driverProfile) which is the profile of the driver the emitter generates
// for.
// Takes prepared (bool) which gives the package the prepared-statement cache.
//
// Returns *sqlDriver which binds, reads and batches for the request.
func newSQLDriver(request *emit.Request, profile *driverProfile, prepared bool) *sqlDriver {
	var fields map[string][]gomodel.GoField
	if len(profile.readsConverted) != 0 || profile.readsDocuments {
		fields = emitkit.PackageStructFields(request)
	}
	return &sqlDriver{
		vocabulary: gogen.NewVocabulary(request),
		structs:    fields,
		profile:    profile,
		dialect:    &request.Dialect,
		prepared:   prepared,
		types:      request.Types,

		floats:            chvalues.NewFloatTransport(&request.Dialect, request.Style.HelperPrefix),
		catalogue:         request.Catalogue,
		appendsDuckDB:     false,
		batchesClickHouse: false,
	}
}

// Helpers returns the binding, scanning, document and preparation helpers a package
// needs.
//
// Takes emission (*gogen.PackagePlan) which holds the planned query reads and binds.
// Takes tables (*gogen.LookupTables) which holds descriptors referenced by query files.
//
// Returns []gomodel.GeneratedFile which holds the helper files.
// Returns error when a query cannot be rendered or a helper cannot be.
func (s *sqlDriver) Helpers(emission *gogen.PackagePlan, tables *gogen.LookupTables, _ map[string]struct{}) ([]gomodel.GeneratedFile, error) {
	driver := *s
	driver.vocabulary = emission.Vocabulary
	request := emission.Request
	readsComposites, err := emission.ConvertsAnyColumn()
	if err != nil {
		return nil, err
	}
	plainOverrides, documentOverrides, err := driver.overrideReads(emission)
	if err != nil {
		return nil, err
	}
	documents, err := driver.readsDocuments(emission)
	if err != nil {
		return nil, err
	}
	reading := helperReading{
		composites:        readsComposites,
		overrides:         plainOverrides,
		documentOverrides: documentOverrides,
		documents:         documents,
	}
	renderers := driver.helperRenderers(emission, reading, tables)
	if driver.appendsDuckDB {
		renderers = append(renderers, func() (gomodel.GeneratedFile, error) {
			return renderDuckDBAppending(driver.vocabulary, request.Package, emission.UsesBinding(suffixDuckDBFloat32))
		})
	}
	if driver.batchesClickHouse {
		renderers = append(renderers, func() (gomodel.GeneratedFile, error) {
			return renderClickHouseBatches(driver.vocabulary, request.Package)
		})
	}
	files := make([]gomodel.GeneratedFile, 0, len(renderers))
	for _, render := range renderers {
		file, err := render()
		if err != nil {
			return nil, err
		}
		files = append(files, file)
	}
	return files, nil
}

// readsArrayText reports whether the driver reads an array column as text.
//
// It accepts one-dimensional arrays of text, UUIDs, integers, floats, or booleans on
// PostgreSQL-family dialects with array membership. Nested arrays are rejected.
//
// Takes sqlType (sqlmodel.SQLType) which is the column's SQL type.
//
// Returns bool which is true when the column may be read from its text form.
func (s *sqlDriver) readsArrayText(sqlType sqlmodel.SQLType) bool {
	if s.dialect.Lists.ArrayMembership.Before == "" || sqlType.Category != sqlmodel.TypeCategoryArray || sqlType.ElementType == nil ||
		s.profile.reading(sqlType) != gogen.ColumnReadAsJSON {
		return false
	}
	switch sqlType.ElementType.Category {
	case sqlmodel.TypeCategoryText, sqlmodel.TypeCategoryUUID, sqlmodel.TypeCategoryInteger, sqlmodel.TypeCategoryFloat,
		sqlmodel.TypeCategoryBoolean:
		return true
	default:
		return false
	}
}

// bindsListAsArrayText reports whether a slice binds as one text array parameter.
//
// The dialect's array membership or exclusion form preserves expanded IN or NOT IN
// behaviour, including NULL elements. On PostgreSQL-family dialects, it accepts native
// text, UUIDs, integers, and booleans. Other text types retain placeholders because
// CockroachDB compares CHAR array elements without ignoring trailing spaces.
//
// Takes sqlType (sqlmodel.SQLType) which is the SQL type of the slice's elements.
//
// Returns bool which is true when the list is bound as an array's text form.
func (s *sqlDriver) bindsListAsArrayText(sqlType sqlmodel.SQLType) bool {
	if s.dialect.Lists.ArrayMembership.Before == "" {
		return false
	}
	switch sqlType.Category {
	case sqlmodel.TypeCategoryText:
		return sqlType.Length == nil && s.dialect.TextType != "" && strings.EqualFold(sqlType.EngineName, s.dialect.TextType)
	case sqlmodel.TypeCategoryUUID, sqlmodel.TypeCategoryInteger, sqlmodel.TypeCategoryBoolean:
		return true
	default:
		return false
	}
}

// readsOverride reports whether a column's overridden Go type needs a scan adapter.
//
// Predeclared types use database/sql conversion directly, except on a JSON column, whose
// document only Go's own string or bytes hold as database/sql reads it. A slice of
// strings, like any other Go type there, is decoded from the document. A column whose SQL
// type is not known, such as a function's result typed any, is read through the adapter
// too. Numbers, times and UUIDs retain their normal reading path, and so does sql.Null
// over a string or bytes, which reads a text or binary column by itself.
//
// Takes goType (gomodel.GoType) which is the column's Go type.
// Takes sqlType (sqlmodel.SQLType) which is the column's SQL type.
//
// Returns bool which is true when the column is read through the adapter.
func (s *sqlDriver) readsOverride(goType gomodel.GoType, sqlType sqlmodel.SQLType) bool {
	switch {
	case s.decodesJSONOverride(goType, sqlType):
		return true
	case sqlType.Category == sqlmodel.TypeCategoryUnknown:
		return !gogen.PredeclaredGoType(goType)
	case sqlType.Category == sqlmodel.TypeCategoryText || sqlType.Category == sqlmodel.TypeCategoryBinary:
		held, isNull := gogen.StandardNull(goType)
		return !gogen.PredeclaredGoType(goType) && (!isNull || !gogen.HoldsTextOrBytes(held))
	default:
		return slices.Contains(convertedOverrides, sqlType.Category) && !gogen.PredeclaredGoType(goType)
	}
}

// overrideAdapter names the generated override scan adapter, sglScanOverride, or, for a
// JSON column whose document the adapter decodes, sglScanOverrideJSON.
//
// Takes sqlType (sqlmodel.SQLType) which is the column's SQL type.
//
// Returns string which names the adapter.
func (s *sqlDriver) overrideAdapter(sqlType sqlmodel.SQLType) string {
	suffix := suffixScanOverride
	if s.decodesJSONOverride(gomodel.GoType{}, sqlType) {
		suffix = suffixScanOverrideJSON
	}
	return s.vocabulary.Helper(suffix)
}

// decodesJSONOverride reports whether a JSON column is decoded into its overridden Go
// type. Drivers returning document text decode into types other than string or bytes, and
// drivers returning their own document values use the override scan adapter.
//
// Takes goType (gomodel.GoType) which is the column's Go type.
// Takes sqlType (sqlmodel.SQLType) which is the column's SQL type.
//
// Returns bool which is true when the document is decoded.
func (s *sqlDriver) decodesJSONOverride(goType gomodel.GoType, sqlType sqlmodel.SQLType) bool {
	return sqlType.Category == sqlmodel.TypeCategoryJSON && !s.profile.readsDocuments && !gogen.HoldsTextOrBytes(goType)
}

// overrideReads reports how the generated code reads the columns whose Go type an
// override chose, so the package holds the adapters it calls and no other. A column the
// query's SQL wraps as JSON, such as an array, reads through the JSON scan adapter
// instead.
//
// Takes emission (*gogen.PackagePlan) which holds the request.
//
// Returns bool which is true when a column is read through the override scan adapter.
// Returns bool which is true when a JSON column's document is decoded.
// Returns error when a query cannot be rendered.
func (s *sqlDriver) overrideReads(emission *gogen.PackagePlan) (plain, documents bool, err error) {
	for _, analysed := range emission.Request.Queries {
		reads, err := emission.ColumnReads(analysed)
		if err != nil {
			return false, false, err
		}
		for index := range analysed.OutputColumns {
			if reads[index].Kind != gogen.ReadOverride {
				continue
			}
			column := &analysed.OutputColumns[index]
			goType := gogen.ChosenGoType(emission.Request.Types, gomodel.OutputOverride(emission.Request.Types, column), column.SQLType, column.Nullable)
			if s.decodesJSONOverride(goType, column.SQLType) {
				documents = true
			} else {
				plain = true
			}
		}
	}
	return plain, documents, nil
}

// capabilities selects the driver's binding and scan adapters.
//
// Returns gogen.Capabilities which holds the driver's facts.
func (s *sqlDriver) capabilities() gogen.Capabilities {
	var documentMarshal func(*emit.Request) string
	if s.profile.readsDocuments {
		documentMarshal = chvalues.DocumentMarshal
	}
	var converting gogen.ScanAdapter
	if len(s.profile.readsConverted) > 0 {
		converting = s.duckDBScan
	} else if s.profile.readsDocuments {
		converting = gogen.NamedScan(s.vocabulary.Helper(suffixScanDriverComposite))
	}
	var runtimeArguments []string
	if s.profile.bindsUnsignedAsText {
		runtimeArguments = append(runtimeArguments, s.vocabulary.Helper(suffixUnsignedArguments))
	}
	if s.profile.bindsNilSlicesAsEmpty {
		runtimeArguments = append(runtimeArguments, s.vocabulary.Helper(suffixBinaryArguments))
	}
	return gogen.Capabilities{
		NativeJSONSettings:     s.profile.readsDocuments,
		Reading:                s.profile.reading,
		DocumentMarshal:        documentMarshal,
		ReadsArrayText:         s.readsArrayText,
		ListsAsArrayText:       s.bindsListAsArrayText,
		ListsAsJSON:            s.profile.listsAsJSON,
		Override:               &gogen.OverrideReading{Reads: s.readsOverride, Adapter: s.overrideAdapter},
		Raw:                    nil,
		ConvertingScan:         converting,
		RuntimeArguments:       runtimeArguments,
		ReadsTextProtocolBytes: s.profile.readsTextProtocolBytes,
		CastsRuntimeFloats:     bindsNamedValues(s.profile, s.dialect.Placeholders),
	}
}

// readsDocuments reports whether the generated code reads a JSON document the driver
// returns as its own through the driver-composite or the override scan adapter, so the
// package needs clickhouse_documents.go. That holds for a column holding one read through
// either, on a driver whose profile reads documents.
//
// Takes emission (*gogen.PackagePlan) which is the package's generation.
//
// Returns bool which is true when a column holding a document is read so.
// Returns error when a query cannot be rendered.
func (s *sqlDriver) readsDocuments(emission *gogen.PackagePlan) (bool, error) {
	if !s.profile.readsDocuments {
		return false, nil
	}
	for _, query := range emission.Request.Queries {
		reads, err := emission.ColumnReads(query)
		if err != nil {
			return false, err
		}
		for index := range query.OutputColumns {
			kind := reads[index].Kind
			if chvalues.HoldsJSON(&query.OutputColumns[index].SQLType) && (kind == gogen.ReadConverting || kind == gogen.ReadOverride) {
				return true, nil
			}
		}
	}
	return false, nil
}

// helperRenderers lists the renderers of the helper files a request's package needs, in
// the order the files are written.
//
// Takes plan (*gogen.PackagePlan) which describes the package being generated.
// Takes reading (helperReading) which says which columns are read through the helpers.
// Takes tables (*gogen.LookupTables) which supplies the package's shared lookup tables.
//
// Returns []func() (gomodel.GeneratedFile, error) which holds the renderers.
func (s *sqlDriver) helperRenderers(plan *gogen.PackagePlan, reading helperReading, tables *gogen.LookupTables) []func() (gomodel.GeneratedFile, error) {
	request := plan.Request
	packageName := request.Package
	wrappers, composites := s.bindingWrappers(plan)
	var renderers []func() (gomodel.GeneratedFile, error)
	switch {
	case bindsNamedValues(s.profile, s.dialect.Placeholders):
		documents := chvalues.BindsDocuments(request.Queries, s.types)
		parts := chvalues.ValueParts{
			Writers:   tables.Keys(s.vocabulary.Helper("ClickHouseWriters")),
			Shapes:    tables.Keys(s.vocabulary.Helper("ClickHouseShapes")),
			Documents: documents,
			Nullables: chvalues.BindsNullablesPositionally(request.Queries, s.types),
			Durations: chvalues.BindsDurations(request.Queries),
		}
		renderers = append(renderers, func() (gomodel.GeneratedFile, error) { return chvalues.Values(s.vocabulary, packageName, parts) })
	case wrappers != helpers.DriverValues{}:
		renderers = append(renderers, func() (gomodel.GeneratedFile, error) {
			return wrappers.File(s.vocabulary, packageName)
		})
	}
	if composites.binds || reading.composites || reading.overrides || reading.documentOverrides {
		composites.scans = reading.composites
		composites.overrides = reading.overrides
		composites.documentOverrides = reading.documentOverrides
		composites.documents = reading.documents
		renderers = append(renderers, func() (gomodel.GeneratedFile, error) {
			return renderDriverComposites(s.vocabulary, packageName, composites)
		})
	}
	if reading.composites || reading.overrides || reading.documentOverrides {
		renderers = append(renderers, func() (gomodel.GeneratedFile, error) {
			return valuereading.Render(s.vocabulary, packageName)
		})
	}
	if reading.documents || s.profile.readsDocuments && chvalues.DocumentMarshal(request) != "" {
		renderers = append(renderers, func() (gomodel.GeneratedFile, error) {
			return chvalues.Documents(s.vocabulary, packageName, chvalues.JSONType(request.Types))
		})
	}
	if s.prepared {
		renderers = append(renderers, func() (gomodel.GeneratedFile, error) {
			return renderPrepared(s.vocabulary, request, s.profile.cachesUnboundStatements)
		})
	}
	return renderers
}

// driver returns the gogen.Driver of the request.
//
// Returns *gogen.Driver which describes database/sql and carries this driver's behaviour.
// A slice's list is expanded to one placeholder per element, except in a form that binds
// by name, where the slice is bound whole, as one value, and an enum is read and bound
// through Go's own strings where the profile says.
func (s *sqlDriver) driver() *gogen.Driver {
	connection := sqlConnection
	connection.ScansNarrowNumbers = s.profile.widensNumbers
	connection.NilSlicesAsNull = s.profile.sendsNilSlicesAsNull
	return &gogen.Driver{
		ConcurrentFiles: true,
		Binds:           s.rules(),
		ParameterWrap:   s.parameterWrap(),
		Capabilities:    s.capabilities(),
		Helpers:         s,
		Bulk:            s.bulk(),
		Querier:         sqlQuerier,
		Connection:      connection,
		Lists:           sqlLists,
		Enums:           s.profile.enums,
	}
}

// helperReading says which columns the generated code reads through the helpers.
type helperReading struct {
	// composites reports that a column is read through the driver-composite scan adapter.
	composites bool

	// overrides reports that a column is read through the override scan adapter.
	overrides bool

	// documentOverrides reports that a JSON column's document is decoded into the Go type an
	// override chose.
	documentOverrides bool

	// documents reports that a JSON document the driver returns as its own is read through
	// the composite or override scan adapter.
	documents bool
}
