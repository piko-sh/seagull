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

package facade_test

import (
	"runtime"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull"
	"seagull.sh/seagull/sdk/dialect"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_clickhouse"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_mysql"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_postgres"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_sqlite"
	"seagull.sh/seagull/sdk/emit"
	"seagull.sh/seagull/sdk/emit/emit_driver_clickhouse"
	"seagull.sh/seagull/sdk/emit/emit_driver_databasesql"
	"seagull.sh/seagull/sdk/emit/emit_driver_pgx"
)

func generateAt(t *testing.T, procs int, engine dialect.Dialect, emitter emit.EmitterPort, input seagull.Input) *seagull.Result {
	t.Helper()

	previous := runtime.GOMAXPROCS(procs)
	defer runtime.GOMAXPROCS(previous)

	generator, err := seagull.New(engine, seagull.WithEmitter(emitter))
	require.NoError(t, err)
	result, err := generator.Generate(t.Context(), input)
	require.NoError(t, err)
	require.NoError(t, result.Err())
	return result
}

func TestGenerationIsByteIdenticalAtEveryGOMAXPROCS(t *testing.T) {
	if runtime.GOOS == "js" && runtime.GOARCH == "wasm" {
		t.Skip("the js/wasm runtime uses one thread")
	}
	const many = 8
	for _, testCase := range []struct {
		newEngine  func() dialect.Dialect
		newEmitter func() emit.EmitterPort
		name       string
		marker     string
	}{
		{name: "postgres pgx", newEngine: func() dialect.Dialect { return dialect_engine_postgres.New() }, newEmitter: func() emit.EmitterPort { return emit_driver_pgx.New() }, marker: "$1"},
		{name: "sqlite database/sql", newEngine: func() dialect.Dialect { return dialect_engine_sqlite.New() }, newEmitter: func() emit.EmitterPort { return emit_driver_databasesql.New() }, marker: "?"},
		{name: "mysql database/sql", newEngine: func() dialect.Dialect { return dialect_engine_mysql.New() }, newEmitter: func() emit.EmitterPort { return emit_driver_databasesql.New() }, marker: "?"},
		{name: "clickhouse native", newEngine: func() dialect.Dialect { return dialect_engine_clickhouse.New() }, newEmitter: func() emit.EmitterPort { return emit_driver_clickhouse.New() }, marker: "{id:Int64}"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			input := performanceFixture(60, 7, 4, testCase.marker)
			single := generateAt(t, 1, testCase.newEngine(), testCase.newEmitter(), input)
			parallel := generateAt(t, many, testCase.newEngine(), testCase.newEmitter(), input)

			require.NotEmpty(t, single.Files)
			require.Equal(t, single.Files, parallel.Files)
			require.Equal(t, single.Methods, parallel.Methods)
			require.Equal(t, single.Diagnostics, parallel.Diagnostics)
		})
	}
}

func TestFailedQueryDiagnosticsKeepTheirOrderAtOneAndEightWorkers(t *testing.T) {
	if runtime.GOOS == "js" && runtime.GOARCH == "wasm" {
		t.Skip("the js/wasm runtime uses one thread")
	}
	files := tasksProject()
	for _, name := range []string{"a", "m", "z"} {
		files["db/queries/"+name+".sql"] = &fstest.MapFile{Data: []byte("-- sgl.query(Bad" + name + ", many)\nSELECT missing_" + name + " FROM tasks;")}
	}
	input := seagull.Input{AnalysisInput: seagull.AnalysisInput{Migrations: files, MigrationDir: "db/migrations", QueryDir: "db/queries"}, Package: "tasks"}
	generate := func(workers int) *seagull.Result {
		previous := runtime.GOMAXPROCS(workers)
		defer runtime.GOMAXPROCS(previous)
		generator, err := seagull.New(dialect_engine_sqlite.New(), seagull.WithSkipFailingQueries(), seagull.WithMaxDiagnostics(2))
		require.NoError(t, err)
		result, err := generator.Generate(t.Context(), input)
		require.NoError(t, err)
		return result
	}
	first := generate(1)
	eight := generate(8)
	require.NotEmpty(t, first.Files)
	require.NotEmpty(t, first.Diagnostics)
	require.Equal(t, first, eight)
}
