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

package emitkit

import (
	"slices"
	"sync"

	"seagull.sh/seagull/internal/emit"
	"seagull.sh/seagull/internal/gogen/helpers"
)

// ClickHouseCompositesFile names the generated native scan adapter.
const ClickHouseCompositesFile = "clickhouse_composites.go"

var (
	// DatabaseSQLSources prepares the DatabaseSQL helper templates for naming and rendering.
	DatabaseSQLSources = helpers.NewSources(emit.DriverHelperFiles, "databasesql/internal/source")

	// PGXSources prepares the PGX helper templates for naming and rendering.
	PGXSources = helpers.NewSources(emit.DriverHelperFiles, "pgx/internal/source")

	// ClickHouseSources prepares the ClickHouse helper templates for naming and rendering.
	ClickHouseSources = helpers.NewSources(emit.DriverHelperFiles, "clickhouse/internal/source")

	// ClickHouseValuesSources prepares the shared ClickHouse value helpers.
	ClickHouseValuesSources = helpers.NewSources(emit.DriverHelperFiles, "internal/chvalues/source")

	// ValueReadingSources prepares the ValueReading helper templates for naming and
	// rendering.
	ValueReadingSources = helpers.NewSources(emit.DriverHelperFiles, "internal/valuereading/source")

	// helperSources supplies both filename and declaration reservations.
	helperSources = []*helpers.Sources{helpers.SharedSources, DatabaseSQLSources, PGXSources, ClickHouseSources, ClickHouseValuesSources, ValueReadingSources}
)

// helperDeclarations lists every possible package declaration in the embedded templates.
// A failed parse is a defect in a compiled-in resource and has no caller-supplied input.
var helperDeclarations = sync.OnceValue(func() []string {
	var names []string
	for _, sources := range helperSources {
		declared, err := sources.Declarations()
		if err != nil {
			panic(err)
		}
		names = append(names, declared...)
	}
	slices.Sort(names)
	return slices.Compact(names)
})

// fixedHelperFiles lists the outputs whose names do not depend on the package style.
var fixedHelperFiles = sync.OnceValue(func() []string {
	names := []string{"models.go", "querier.go", interfaceFile}
	for _, sources := range helperSources {
		files, err := sources.Filenames()
		if err != nil {
			panic(err)
		}
		for _, name := range files {
			switch name {
			case "query_names.go", "json.go", "null.go", "null_pgx.go", "json_codec.go":
				// The query-name file is configured separately. The others use the helper prefix.
				continue
			case "native_composites.go":
				name = ClickHouseCompositesFile
			}
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
})
