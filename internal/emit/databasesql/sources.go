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
	"cmp"
	"slices"
	"strconv"
	"strings"

	"seagull.sh/seagull/internal/emit"
	"seagull.sh/seagull/internal/emit/emitkit"
	"seagull.sh/seagull/internal/gogen/helpers"
	"seagull.sh/seagull/internal/gomodel"
	"seagull.sh/seagull/internal/sqlmodel"
)

const (
	// preparedFile is the generated file holding the prepared-statement cache.
	preparedFile = "prepared.go"

	// duckDBModule is the import path of the DuckDB driver, whose map type the
	// driver-composite conversion binds a MAP as.
	duckDBModule = "github.com/duckdb/duckdb-go/v2"
)

// driverComposites says which parts of driver_composites.go a package needs.
type driverComposites struct {
	// binds includes the conversion of parameters into the forms the driver binds.
	binds bool

	// lists includes the list-inference wrapper, which hands the driver a list it binds by
	// the types of its elements. It needs binds too.
	lists bool

	// scans includes the scan adapter reading the forms the driver returns a LIST, STRUCT or
	// MAP column in.
	scans bool

	// overrides includes the scan adapter reading a column whose Go type an override chose.
	overrides bool

	// documentOverrides includes the scan adapter decoding a JSON column's document into the
	// Go type an override chose.
	documentOverrides bool

	// ownTypes includes the reading of the types of its own the driver returns a DECIMAL and
	// an INTERVAL in.
	ownTypes bool

	// documents includes the reading of the JSON documents the driver returns as its own,
	// through clickhouse_documents.go.
	documents bool
}

// renderSource renders one of the emitter's helper sources into a generated file of the
// same name.
//
// Takes name (string) which is the source's file name, which the generated file keeps.
// Takes vocabulary (helpers.Vocabulary) which names the generated package's identifiers.
// Takes data (*helpers.Data) which holds the flags, values and package name.
//
// Returns gomodel.GeneratedFile which is the rendered file.
// Returns error when the source cannot be read or rendered.
func renderSource(name string, vocabulary helpers.Vocabulary, data *helpers.Data) (gomodel.GeneratedFile, error) {
	return emitkit.DatabaseSQLSources.File(name, name, vocabulary, data)
}

// renderDriverComposites renders the parameter conversion and column scan helpers a
// package needs.
//
// Takes vocabulary (helpers.Vocabulary) which names the generated package's identifiers.
// Takes packageName (string) which is the generated package's name.
// Takes parts (driverComposites) which says which parts the package uses.
//
// Returns gomodel.GeneratedFile which is the rendered file.
// Returns error when the source cannot be rendered.
func renderDriverComposites(vocabulary helpers.Vocabulary, packageName string, parts driverComposites) (gomodel.GeneratedFile, error) {
	reads := parts.scans || parts.overrides || parts.documentOverrides
	return renderSource(driverCompositeHelperFile, vocabulary, &helpers.Data{
		Flags: map[string]bool{
			"bind": parts.binds, "lists": parts.lists, "scan": parts.scans, "override": parts.overrides, "overrideJSON": parts.documentOverrides,
			"reads": reads, "ownTypes": parts.ownTypes, "standIns": false,
		},
		Values: map[string]any{
			"orderedMapType": helpers.Code{Text: "duckdb.OrderedMap", Imports: []string{duckDBModule}},
			"mapType":        helpers.Code{Text: "duckdb.Map", Imports: []string{duckDBModule}},
			"intervalType":   helpers.Code{Text: "duckdb.Interval", Imports: []string{duckDBModule}},
			"decimalType":    helpers.Code{Text: "duckdb.Decimal", Imports: []string{duckDBModule}},
			"readsOwnTypes":  parts.ownTypes,
			"readsDocuments": parts.documents,
		},
		Renames: nil,
		Package: packageName,
	})
}

// renderPrepared generates a PreparedDBTX that reuses static statements, including within
// transactions.
//
// Takes vocabulary (helpers.Vocabulary) which names the generated package's identifiers.
// Takes request (*emit.Request) which holds the package name, queries and naming plan.
// Takes cacheUnbound (bool) which permits caching parameterless native statements.
//
// Returns gomodel.GeneratedFile which is the rendered file.
// Returns error when the source cannot be rendered.
func renderPrepared(vocabulary helpers.Vocabulary, request *emit.Request, cacheUnbound bool) (gomodel.GeneratedFile, error) {
	return renderSource(preparedFile, vocabulary, &helpers.Data{
		Flags:   nil,
		Values:  map[string]any{"staticQueries": helpers.Code{Text: staticQueryList(vocabulary, staticQueries(request, cacheUnbound)), Imports: nil}},
		Renames: nil,
		Package: request.Package,
	})
}

// staticQuery is one static query a PreparedDBTX prepares, by name and SQL constant.
type staticQuery struct {
	// name is the query's name.
	name string

	// constant is the query's SQL constant.
	constant string
}

// staticQueryList writes the static queries as the Go literal prepared.go holds.
//
// Takes vocabulary (helpers.Vocabulary) which names the generated helper type.
// Takes queries ([]staticQuery) which are the queries, in order.
//
// Returns string which is the literal.
func staticQueryList(vocabulary helpers.Vocabulary, queries []staticQuery) string {
	typeName := vocabulary.Helper("StaticQuery")
	elements := make([]string, len(queries))
	for index, query := range queries {
		elements[index] = "{name: " + strconv.Quote(query.name) + ", sql: " + query.constant + "}"
	}
	return "[]" + typeName + "{" + strings.Join(elements, ", ") + "}"
}

// staticQueries returns the static queries in naming-plan order. It creates a plan when
// the request has none.
//
// Takes request (*emit.Request) which holds the queries and the naming plan.
// Takes cacheUnbound (bool) which permits parameterless statements in the cache.
//
// Returns []staticQuery which holds the queries.
func staticQueries(request *emit.Request, cacheUnbound bool) []staticQuery {
	naming := request.Naming
	if len(naming.Queries) != len(request.Queries) {
		var style emitkit.NameStyle
		style.SQLConstantSuffix = request.Style.SQLConstantSuffix
		naming, _ = emitkit.PlanPackage(request, emitkit.DefaultReservation(&request.Dialect, &request.Style), style)
	}
	order := make([]int, 0, len(request.Queries))
	for index, query := range request.Queries {
		if isStaticQuery(query) && index < len(naming.Queries) && (cacheUnbound || len(query.Parameters) != 0) {
			order = append(order, index)
		}
	}
	slices.SortStableFunc(order, func(first, second int) int {
		return cmp.Or(
			cmp.Compare(request.Queries[first].Filename, request.Queries[second].Filename),
			cmp.Compare(request.Queries[first].Name, request.Queries[second].Name),
		)
	})
	queries := make([]staticQuery, len(order))
	for position, index := range order {
		queries[position] = staticQuery{name: request.Queries[index].Name, constant: naming.Queries[index].SQLConstant}
	}
	return queries
}

// isStaticQuery reports whether a query has a fixed SQL string that does not change at
// runtime.
//
// Dynamic queries (sortable ORDER BY, runtime builder) produce different SQL strings,
// which run unprepared. Batch and copyfrom queries expand their VALUES tuple per call, so
// their SQL constant runs as written only for a call of one row.
//
// Takes query (*sqlmodel.AnalysedQuery) which is the query to check.
//
// Returns bool which is true when the query SQL is fixed.
func isStaticQuery(query *sqlmodel.AnalysedQuery) bool {
	if query.IsDynamic || query.DynamicRuntime {
		return false
	}

	if query.Command == sqlmodel.QueryCommandBatch || query.Command == sqlmodel.QueryCommandCopyFrom {
		return false
	}
	for i := range query.Parameters {
		if query.Parameters[i].IsSlice {
			return false
		}
	}
	return true
}
