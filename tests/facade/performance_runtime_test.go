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
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull"
	"seagull.sh/seagull/internal/testkit"
	"seagull.sh/seagull/sdk/dialect"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_clickhouse"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_duckdb"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_mysql"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_postgres"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_sqlite"
	"seagull.sh/seagull/sdk/emit"
	"seagull.sh/seagull/sdk/emit/emit_driver_clickhouse"
	"seagull.sh/seagull/sdk/emit/emit_driver_databasesql"
	"seagull.sh/seagull/sdk/emit/emit_driver_pgx"
)

const (
	workspaceAuto              = "GOWORK=auto"
	performanceBenchVariable   = "SGL_PERFORMANCE_BENCH"
	performanceFlagsVariable   = "SGL_PERFORMANCE_BENCH_FLAGS"
	performanceProfileVariable = "SGL_PERFORMANCE_PROFILE"
	runtimeFixtureDirectory    = "testdata/performance"
	runtimeTargetSource        = "runtime_target_test.go"
	mattnDriver                = "github.com/mattn/go-sqlite3"
	cgoEnabled                 = "CGO_ENABLED=1"
	runtimeFileMode            = 0o600
	runtimeDirectoryMode       = 0o750
)

type runtimeTarget struct {
	newDialect func() dialect.Dialect
	newEmitter func() emit.EmitterPort
	name       string
	schema     string
	queries    string
	fixtures   []string
	options    []seagull.Option
	cgo        bool
}

func runtimeTargets() []runtimeTarget {
	postgres := func() dialect.Dialect { return dialect_engine_postgres.New() }
	mysql := func() dialect.Dialect { return dialect_engine_mysql.New() }
	sqlite := func() dialect.Dialect { return dialect_engine_sqlite.New() }
	clickHouse := func() dialect.Dialect { return dialect_engine_clickhouse.New() }
	duckDB := func() dialect.Dialect { return dialect_engine_duckdb.New() }
	databaseSQL := func() emit.EmitterPort { return emit_driver_databasesql.New() }
	modernc := func() emit.EmitterPort {
		return emit_driver_databasesql.New(emit_driver_databasesql.WithDriver("modernc.org/sqlite"))
	}
	mattn := func() emit.EmitterPort {
		return emit_driver_databasesql.New(emit_driver_databasesql.WithDriver(mattnDriver))
	}
	override := []seagull.Option{seagull.WithTypeOverrides(seagull.TypeOverride{Column: "custom_values.id", GoName: "SelfReferencing"})}
	slices := []string{"runtime_cases_test.go", "slice_parameters_test.go"}
	arrays := []string{"runtime_cases_test.go", "array_parameters_test.go"}
	mocked := []string{"mock_values_test.go", "mock_database_test.go"}
	inProcess := concat(slices, "in_process_test.go")
	return []runtimeTarget{
		{name: "pgx", newDialect: postgres, newEmitter: emit_driver_pgx.New, schema: postgresRuntimeSchema, queries: postgresRuntimeQueries,
			options: override, fixtures: concat(slices, "builder_array_test.go", "pgx_test.go", "mock_values_test.go", "pgx_runtime_test.go")},
		{name: "sql", newDialect: postgres, newEmitter: databaseSQL, schema: postgresRuntimeSchema, queries: postgresRuntimeQueries,
			options: override, fixtures: concat(slices, append(mocked, "builder_array_test.go", "sql_test.go", "sql_bulk_test.go", "postgres_sql_runtime_test.go")...)},
		{name: "mysql", newDialect: mysql, newEmitter: databaseSQL, schema: mysqlRuntimeSchema, queries: questionMarkRuntimeQueries,
			fixtures: concat(slices, append(mocked, "sql_bulk_test.go", "mysql_runtime_test.go", "mysql_lists_test.go", "mysql_groups_test.go")...)},
		{name: "clickhouse_sql", newDialect: clickHouse, newEmitter: databaseSQL, schema: clickHouseRuntimeSchema, queries: clickHouseRuntimeQueries,
			fixtures: concat(arrays, append(mocked, "clickhouse_values_test.go", "clickhouse_sql_runtime_test.go")...)},
		{name: "clickhouse_native", newDialect: clickHouse, newEmitter: emit_driver_clickhouse.New, schema: clickHouseRuntimeSchema, queries: clickHouseRuntimeQueries,
			fixtures: concat(arrays, "mock_values_test.go", "clickhouse_values_test.go", "clickhouse_native_runtime_test.go")},
		{name: "duckdb", newDialect: duckDB, newEmitter: databaseSQL, schema: duckDBRuntimeSchema, queries: duckDBRuntimeQueries, cgo: true,
			fixtures: concat(inProcess, "duckdb_runtime_test.go")},
		{name: "sqlite_modernc", newDialect: sqlite, newEmitter: databaseSQL, schema: sqliteRuntimeSchema, queries: questionMarkRuntimeQueries,
			fixtures: concat(inProcess, "sqlite_modernc_runtime_test.go")},
		{name: "sqlite_modernc_declared", newDialect: sqlite, newEmitter: modernc, schema: sqliteRuntimeSchema, queries: questionMarkRuntimeQueries,
			fixtures: concat(inProcess, "sqlite_modernc_runtime_test.go")},
		{name: "sqlite_mattn", newDialect: sqlite, newEmitter: mattn, schema: sqliteRuntimeSchema, queries: questionMarkRuntimeQueries, cgo: true,
			fixtures: concat(inProcess, "sqlite_mattn_runtime_test.go")},
	}
}

func concat(names []string, more ...string) []string {
	return append(append([]string(nil), names...), more...)
}

func TestGeneratedRuntimePerformance(t *testing.T) {
	if testing.Short() {
		t.Skip("compiles generated runtime fixtures")
	}
	benchmarks := os.Getenv(performanceBenchVariable) != ""
	for _, target := range runtimeTargets() {
		t.Run(target.name, func(t *testing.T) {
			if !benchmarks {
				t.Parallel()
			}
			if target.cgo && !cgoCompilerFound() {
				t.Skip("the driver needs cgo and no C compiler was found")
			}
			runRuntimeTarget(t, &target, benchmarks)
		})
	}
}

func runRuntimeTarget(t *testing.T, target *runtimeTarget, benchmarks bool) {
	t.Helper()

	directory, profile := runtimeDirectory(t, target.name)
	race := raceDetectorEnabled()
	names := writeRuntimeSources(t, target, directory, race)
	arguments := []string{"test", "-count=1"}
	if race {
		arguments = append(arguments, "-race")
	}
	if benchmarks {

		arguments = append(arguments, "-bench=.", "-benchmem", "-benchtime=250ms", "-cpu="+strconv.Itoa(runtime.GOMAXPROCS(0)))
		arguments = append(arguments, strings.Fields(os.Getenv(performanceFlagsVariable))...)
	}
	if profile {
		arguments = append(arguments, "-cpuprofile="+filepath.Join(directory, "cpu.pprof"),
			"-memprofile="+filepath.Join(directory, "mem.pprof"), "-o="+filepath.Join(directory, "runtime.test"))
	}
	arguments = append(arguments, names...)
	environment := []string{workspaceAuto}
	if target.cgo {
		environment = append(environment, cgoEnabled)
	}
	command := testkit.GoCommand(t, "", environment, arguments...)
	var output bytes.Buffer
	command.Stdout, command.Stderr = &output, &output
	if benchmarks {
		_, err := fmt.Fprintf(os.Stdout, "target: %s\n", target.name)
		require.NoError(t, err)
		command.Stdout = io.MultiWriter(os.Stdout, &output)
	}
	require.NoError(t, command.Run(), "%s", output.String())
	if !benchmarks {
		t.Logf("%s", output.String())
	}
}

func runtimeDirectory(t *testing.T, name string) (string, bool) {
	t.Helper()

	root := os.Getenv(performanceProfileVariable)
	if root == "" {
		return t.TempDir(), false
	}
	directory, err := filepath.Abs(filepath.Join(root, name))
	require.NoError(t, err)
	require.NoError(t, os.RemoveAll(directory))
	require.NoError(t, os.MkdirAll(directory, runtimeDirectoryMode))
	return directory, true
}

func writeRuntimeSources(t *testing.T, target *runtimeTarget, directory string, race bool) []string {
	t.Helper()

	files := fstest.MapFS{
		"migrations/001_schema.up.sql": {Data: []byte(target.schema)},
		"queries/runtime.sql":          {Data: []byte(target.queries)},
	}
	options := append([]seagull.Option{seagull.WithEmitter(target.newEmitter())}, target.options...)
	generator, err := seagull.New(target.newDialect(), options...)
	require.NoError(t, err)
	result, err := generator.Generate(t.Context(), seagull.Input{
		AnalysisInput: seagull.AnalysisInput{Migrations: files, Queries: files, MigrationDir: "migrations", QueryDir: "queries"},
		Package:       "store",
	})
	require.NoError(t, err)
	require.NoError(t, result.Err())

	var names []string
	write := func(name string, content []byte) {
		path := filepath.Join(directory, name)
		require.NoError(t, os.WriteFile(path, content, runtimeFileMode))
		names = append(names, path)
	}
	for _, file := range result.Files {
		write(file.Name, file.Content)
	}
	for _, fixture := range target.fixtures {
		content, err := os.ReadFile(filepath.Join(runtimeFixtureDirectory, fixture))
		require.NoError(t, err)
		write(fixture, content)
	}
	write(runtimeTargetSource, []byte(runtimeTargetConstants(target, race)))
	return names
}

func runtimeTargetConstants(target *runtimeTarget, race bool) string {
	return "// Code written by TestGeneratedRuntimePerformance. DO NOT EDIT.\n\npackage store\n\n" +
		"// runtimeSchema is the schema the package was generated from.\nconst runtimeSchema = " + strconv.Quote(target.schema) + "\n\n" +
		"// raceDetector is true when the fixtures run under the race detector.\nconst raceDetector = " + strconv.FormatBool(race) + "\n"
}

func raceDetectorEnabled() bool {
	build, ok := debug.ReadBuildInfo()
	if !ok {
		return false
	}
	for _, setting := range build.Settings {
		if setting.Key == "-race" && setting.Value == "true" {
			return true
		}
	}
	return false
}

func cgoCompilerFound() bool {
	compiler := strings.Fields(os.Getenv("CC"))
	name := "gcc"
	if len(compiler) > 0 {
		name = compiler[0]
	}
	if _, err := exec.LookPath(name); err == nil {
		return true
	}
	_, err := exec.LookPath("cc")
	return err == nil
}
