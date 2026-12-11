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

package harness

import (
	"bytes"
	"context"
	"database/sql"
	"embed"
	"flag"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"seagull.sh/seagull"
	"seagull.sh/seagull/internal/testkit"
	"seagull.sh/seagull/sdk/dialect"
	"seagull.sh/seagull/sdk/emit"
	"seagull.sh/seagull/sdk/emit/emit_driver_clickhouse"
	"seagull.sh/seagull/sdk/emit/emit_driver_databasesql"
	"seagull.sh/seagull/sdk/emit/emit_driver_pgx"
)

const (
	// LivePostgres is the PostgreSQL family of PostgreSQL, CockroachDB and TimescaleDB, each
	// benchmark isolated in a schema of its own.
	LivePostgres LiveFamily = iota

	// LiveMySQL is the MySQL family of MySQL and MariaDB, each benchmark isolated in a
	// database of its own.
	LiveMySQL

	// LiveClickHouse is ClickHouse, each benchmark isolated in a database of its own.
	LiveClickHouse
)

const (
	// liveConnectionVariable is the variable the live fixtures read their connection string
	// from.
	liveConnectionVariable = "SGL_LIVE_DSN"

	// liveProfileVariable names a directory where each live target keeps its generated
	// package, its test binary and its CPU and memory profiles.
	liveProfileVariable = "SGL_LIVE_PROFILE"

	// liveFixtureDirectory holds the live fixtures, embedded in the harness.
	liveFixtureDirectory = "testdata/livebench"

	// liveCasesFixture is the fixture holding the live cases and their benchmark.
	liveCasesFixture = "live_cases_test.go"

	// liveTargetSource is the file the harness writes with each target's constants.
	liveTargetSource = "live_target_test.go"

	// liveFirstID is the first identifier the harness seeds, as the live fixtures expect.
	liveFirstID = 1001

	// liveSeedUsers is how many users the harness seeds, as the live fixtures expect.
	liveSeedUsers = 100

	// liveAgeBase and liveAgeSpread give each seeded user an age the runtime builder's page
	// can filter on.
	liveAgeBase, liveAgeSpread = 20, 50

	// liveSkipMessage explains why the benchmark that ran the live fixtures reports no
	// result of its own.
	liveSkipMessage = "the generated package's own benchmarks printed the results above"
)

// liveFixtures holds the sources the harness copies beside each target's generated code.
//
//go:embed testdata/livebench/*.go
var liveFixtures embed.FS

// LiveFamily chooses the schema, queries and isolation of a live benchmark, written in a
// family of dialects' placeholders and types.
type LiveFamily int

// LiveTarget is one emitter and driver a live benchmark generates code for and runs.
type LiveTarget struct {
	// Emitter builds the emitter the target generates with.
	Emitter func() emit.EmitterPort

	// Name names the target within its engine, such as sql or pgx.
	Name string

	// Opener is the fixture that opens the engine for the generated code.
	Opener string

	// Import is the package of a database/sql driver, linked for its side effect, or empty.
	Import string

	// Driver is the database/sql driver name the fixture opens, or empty.
	Driver string
}

// LiveBenchmark describes the generated code a suite benchmarks against its own server.
type LiveBenchmark struct {
	// Dialect builds the dialect the code is generated for.
	Dialect func() dialect.Dialect

	// Name names the engine, such as mysql.
	Name string

	// Driver is the database/sql driver name the harness creates and seeds the benchmark's
	// schema or database with.
	Driver string

	// Connection is the connection string of the suite's server.
	Connection string

	// Targets lists the emitters and drivers to benchmark.
	Targets []LiveTarget

	// Family chooses the schema, queries and isolation.
	Family LiveFamily
}

// LiveDatabaseSQL returns the database/sql target for a driver.
//
// Takes importPath (string) which is the driver's package, linked for its side effect.
// Takes driver (string) which is the name the driver registers.
//
// Returns LiveTarget which is the target.
func LiveDatabaseSQL(importPath, driver string) LiveTarget {
	return LiveTarget{
		Emitter: func() emit.EmitterPort { return emit_driver_databasesql.New() },
		Name:    "sql",
		Opener:  "open_sql_test.go",
		Import:  importPath,
		Driver:  driver,
	}
}

// LivePgx returns the pgx target, which runs on a pgx pool.
//
// Returns LiveTarget which is the target.
func LivePgx() LiveTarget {
	return LiveTarget{Emitter: emit_driver_pgx.New, Name: "pgx", Opener: "open_pgx_test.go", Import: "", Driver: ""}
}

// LiveNative returns the native ClickHouse target, which runs on clickhouse-go's own
// connection.
//
// Returns LiveTarget which is the target.
func LiveNative() LiveTarget {
	return LiveTarget{Emitter: emit_driver_clickhouse.New, Name: "native", Opener: "open_native_test.go", Import: "", Driver: ""}
}

// RunLiveBenchmarks generates each target's package, creates and seeds a schema or
// database of the benchmark's own, and runs the generated package's benchmarks against it
// in a go test of their own, whose output goes to standard output unchanged so that
// benchstat can read it.
//
// The outer benchmark forwards its -benchtime, -count and -cpu flags and then skips,
// since its own timing would only measure the build. SGL_LIVE_PROFILE keeps each target's
// package with CPU and memory profiles in a directory of that name.
//
// Takes b (*testing.B) which runs the benchmark.
// Takes benchmark (*LiveBenchmark) which describes the engine and its targets.
func RunLiveBenchmarks(b *testing.B, benchmark *LiveBenchmark) {
	b.Helper()

	connection := isolateLive(b, benchmark)
	seedLive(b, benchmark.Driver, connection, benchmark.Family)
	for index := range benchmark.Targets {
		runLiveTarget(b, benchmark, &benchmark.Targets[index], connection)
	}
	b.Skip(liveSkipMessage)
}

// schema returns the family's tables, the seeded users and the batch's target.
//
// Returns []string which holds one statement per table.
func (family LiveFamily) schema() []string {
	switch family {
	case LiveMySQL:
		return []string{
			"CREATE TABLE users (id BIGINT NOT NULL PRIMARY KEY, name VARCHAR(64) NOT NULL, age INTEGER NOT NULL)",
			"CREATE TABLE imported_users (id BIGINT NOT NULL, name VARCHAR(64) NOT NULL, age INTEGER NOT NULL)",
		}
	case LiveClickHouse:
		return []string{
			"CREATE TABLE users (id Int64, name String, age Int32) ENGINE = MergeTree() ORDER BY id",
			"CREATE TABLE imported_users (id Int64, name String, age Int32) ENGINE = MergeTree() ORDER BY id",
		}
	default:
		return []string{
			"CREATE TABLE users (id BIGINT PRIMARY KEY, name TEXT NOT NULL, age INTEGER NOT NULL)",
			"CREATE TABLE imported_users (id BIGINT NOT NULL, name TEXT NOT NULL, age INTEGER NOT NULL)",
		}
	}
}

// queries returns the family's queries, which every target of the family generates from.
//
// Returns string which is the query file.
func (family LiveFamily) queries() string {
	switch family {
	case LiveMySQL:
		return `-- sgl.query(GetUser, one)
SELECT id, name, age FROM users WHERE id = ?;
-- sgl.query(ListUsers, many)
SELECT id, name, age FROM users ORDER BY id;
-- sgl.query(ListUsersByIDs, many)
-- ?1 as sgl.param(ids, kind: slice)
SELECT id, name, age FROM users WHERE id IN (?1) ORDER BY id;
-- sgl.query(SearchUsers, many, dynamic: runtime)
SELECT id, name, age FROM users;
-- sgl.query(BatchUsers, batch)
INSERT INTO imported_users (id, name, age) VALUES (?, ?, ?);
`
	case LiveClickHouse:
		return `-- sgl.query(GetUser, one)
SELECT id, name, age FROM users WHERE id = {id:Int64};
-- sgl.query(ListUsers, many)
SELECT id, name, age FROM users ORDER BY id;
-- sgl.query(ListUsersByIDs, many)
SELECT id, name, age FROM users WHERE id IN {ids:Array(Int64)} ORDER BY id;
-- sgl.query(SearchUsers, many, dynamic: runtime)
SELECT id, name, age FROM users;
-- sgl.query(BatchUsers, batch)
INSERT INTO imported_users (id, name, age) VALUES ({id:Int64}, {name:String}, {age:Int32});
`
	default:
		return `-- sgl.query(GetUser, one)
SELECT id, name, age FROM users WHERE id = $1;
-- sgl.query(ListUsers, many)
SELECT id, name, age FROM users ORDER BY id;
-- sgl.query(ListUsersByIDs, many)
-- $1 as sgl.param(ids, kind: slice)
SELECT id, name, age FROM users WHERE id IN ($1) ORDER BY id;
-- sgl.query(SearchUsers, many, dynamic: runtime)
SELECT id, name, age FROM users;
-- sgl.query(BatchUsers, batch)
INSERT INTO imported_users (id, name, age) VALUES ($1, $2, $3);
`
	}
}

// parameters returns the fixture adapting the family's slice parameter to the cases,
// which is a parameter struct, or ClickHouse's positional array.
//
// Returns string which is the fixture's name.
func (family LiveFamily) parameters() string {
	if family == LiveClickHouse {
		return "array_parameters_test.go"
	}
	return "slice_parameters_test.go"
}

// isolateLive creates a schema or database of the benchmark's own, dropped when the
// benchmark ends, and returns the connection string that names it.
//
// Takes b (*testing.B) which runs the benchmark.
// Takes benchmark (*LiveBenchmark) which names the server and the family's isolation.
//
// Returns string which is the isolated connection string.
func isolateLive(b *testing.B, benchmark *LiveBenchmark) string {
	b.Helper()

	name := isolatedPrefix + "bench_" + strconv.Itoa(os.Getpid()) + "_" + strconv.FormatUint(isolatedCount.Add(1), 10)
	kind := "DATABASE"
	isolated := WithDatabase(benchmark.Connection, name)
	cascade := ""
	if benchmark.Family == LivePostgres {
		kind, cascade = "SCHEMA", " CASCADE"
		isolated = WithParameter(benchmark.Connection, searchPathParameter, name)
	}
	drop := "DROP " + kind + " IF EXISTS " + name + cascade
	execLive(b, benchmark.Driver, benchmark.Connection, drop, "CREATE "+kind+" "+name)
	b.Cleanup(func() {
		ctx, cancel := withBudget(context.WithoutCancel(b.Context()), BudgetCleanup, errCleanupTimeout)
		defer cancel()
		if err := execLiveContext(ctx, benchmark.Driver, benchmark.Connection, drop); err != nil {
			b.Logf("dropping the live benchmark's %s: %v", strings.ToLower(kind), err)
		}
	})
	return isolated
}

// seedLive creates the family's tables and seeds liveSeedUsers users from liveFirstID,
// each with an age the runtime builder's page filters on.
//
// Takes b (*testing.B) which runs the benchmark.
// Takes driver (string) which is the database/sql driver name.
// Takes connection (string) which names the isolated schema or database.
// Takes family (LiveFamily) which chooses the tables.
func seedLive(b *testing.B, driver, connection string, family LiveFamily) {
	b.Helper()

	var users strings.Builder
	users.WriteString("INSERT INTO users (id, name, age) VALUES ")
	for identifier := liveFirstID; identifier < liveFirstID+liveSeedUsers; identifier++ {
		if identifier > liveFirstID {
			users.WriteString(", ")
		}
		fmt.Fprintf(&users, "(%d, 'Alice', %d)", identifier, liveAgeBase+identifier%liveAgeSpread)
	}
	execLive(b, driver, connection, append(family.schema(), users.String())...)
}

// execLive runs statements, in order, on a connection the harness opens and closes, and
// fails the benchmark when one fails.
//
// Takes b (*testing.B) which runs the benchmark.
// Takes driver (string) which is the database/sql driver name.
// Takes connection (string) which is the connection string.
// Takes statements (...string) which are run.
func execLive(b *testing.B, driver, connection string, statements ...string) {
	b.Helper()

	if err := execLiveContext(b.Context(), driver, connection, statements...); err != nil {
		b.Fatal(err)
	}
}

// execLiveContext runs statements, in order, on a connection it opens and closes.
//
// Takes driver (string) which is the database/sql driver name.
// Takes connection (string) which is the connection string.
// Takes statements (...string) which are run.
//
// Returns error when the connection cannot be opened or a statement fails.
func execLiveContext(ctx context.Context, driver, connection string, statements ...string) (err error) {
	database, err := sql.Open(driver, connection)
	if err != nil {
		return fmt.Errorf("opening the server: %w", err)
	}
	defer func() {
		if closeErr := database.Close(); closeErr != nil && err == nil {
			err = fmt.Errorf("closing the server: %w", closeErr)
		}
	}()
	for _, statement := range statements {
		if _, err := database.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("running %.60s: %w", statement, err)
		}
	}
	return nil
}

// runLiveTarget generates one target's package beside the live fixtures and runs their
// benchmarks against the isolated schema or database.
//
// Takes b (*testing.B) which runs the benchmark.
// Takes benchmark (*LiveBenchmark) which describes the engine.
// Takes target (*LiveTarget) which is the target to run.
// Takes connection (string) which names the isolated schema or database.
func runLiveTarget(b *testing.B, benchmark *LiveBenchmark, target *LiveTarget, connection string) {
	b.Helper()

	name := benchmark.Name + "_" + target.Name
	directory, profile := liveDirectory(b, name)
	names := writeLiveSources(b, benchmark, target, directory, name)
	arguments := []string{"test", "-run=^$", "-bench=.", "-benchmem", "-count=" + testFlag("test.count"), "-benchtime=" + testFlag("test.benchtime")}
	cpu := testFlag("test.cpu")
	if cpu == "" {
		cpu = strconv.Itoa(runtime.GOMAXPROCS(0))
	}
	arguments = append(arguments, "-cpu="+cpu)
	if profile {
		arguments = append(arguments, "-cpuprofile="+filepath.Join(directory, "cpu.pprof"),
			"-memprofile="+filepath.Join(directory, "mem.pprof"), "-o="+filepath.Join(directory, "live.test"))
	}
	arguments = append(arguments, names...)
	command := testkit.GoCommand(b, "", []string{workspaceVariable + "=" + os.Getenv(workspaceVariable), liveConnectionVariable + "=" + connection}, arguments...)
	command.WaitDelay = commandWaitDelay
	var output bytes.Buffer
	command.Stdout, command.Stderr = io.MultiWriter(os.Stdout, &output), &output
	if _, err := fmt.Fprintf(os.Stdout, "target: live_%s\n", name); err != nil {
		b.Fatal(err)
	}
	if err := command.Run(); err != nil {
		b.Fatalf("the live benchmarks of %s failed: %v\n%s", name, err, output.String())
	}
}

// liveDirectory returns the directory a target's package is written to. That is a fresh
// directory of the benchmark's own, or the target's directory under SGL_LIVE_PROFILE,
// emptied first, so that pprof can list the generated sources afterwards.
//
// Takes b (*testing.B) which runs the benchmark.
// Takes name (string) which is the target's name.
//
// Returns string which is the directory.
// Returns bool which is true when the directory keeps profiles.
func liveDirectory(b *testing.B, name string) (string, bool) {
	b.Helper()

	root := os.Getenv(liveProfileVariable)
	if root == "" {
		return b.TempDir(), false
	}
	directory, err := filepath.Abs(filepath.Join(root, name))
	if err == nil {
		err = os.RemoveAll(directory) //nolint:gosec // the directory the person running the benchmark named
	}
	if err == nil {
		err = os.MkdirAll(directory, directoryMode) //nolint:gosec // the directory the person running the benchmark named
	}
	if err != nil {
		b.Fatal(err)
	}
	return directory, true
}

// writeLiveSources generates a target's package into a directory and copies the live
// fixtures and the target's constants beside it.
//
// Takes tb (testing.TB) which reports errors and skips unsupported checks.
// Takes benchmark (*LiveBenchmark) which supplies the dialect and family.
// Takes target (*LiveTarget) which supplies the emitter and opener.
// Takes directory (string) which receives the files.
// Takes name (string) which names the engine and driver in the benchmarks' names.
//
// Returns []string which holds the paths of every file written, for go test.
func writeLiveSources(tb testing.TB, benchmark *LiveBenchmark, target *LiveTarget, directory, name string) []string {
	tb.Helper()

	files := fstest.MapFS{
		"migrations/001_schema.up.sql": {Data: []byte(strings.Join(benchmark.Family.schema(), ";\n") + ";\n")},
		"queries/live.sql":             {Data: []byte(benchmark.Family.queries())},
	}
	generator, err := seagull.New(benchmark.Dialect(), seagull.WithEmitter(target.Emitter()))
	if err != nil {
		tb.Fatal(err)
	}
	result, err := generator.Generate(tb.Context(), seagull.Input{
		AnalysisInput: seagull.AnalysisInput{Queries: files, Migrations: files, MigrationDir: "migrations", QueryDir: "queries", ExternalSchemas: nil, ExternalSchemaDir: ""},
		Package:       "store",
		PackagePath:   "",
	})
	if err == nil {
		err = result.Err()
	}
	if err != nil {
		tb.Fatalf("generating %s: %v", name, err)
	}
	var names []string
	write := func(file string, content []byte) {
		filename := filepath.Join(directory, file)
		if err := os.WriteFile(filename, content, fileMode); err != nil {
			tb.Fatal(err)
		}
		names = append(names, filename)
	}
	for _, file := range result.Files {
		write(file.Name, file.Content)
	}
	for _, fixture := range []string{liveCasesFixture, benchmark.Family.parameters(), target.Opener} {
		content, err := liveFixtures.ReadFile(path.Join(liveFixtureDirectory, fixture))
		if err != nil {
			tb.Fatal(err)
		}
		write(fixture, content)
	}
	write(liveTargetSource, []byte(liveTargetConstants(target, name)))
	return names
}

// liveTargetConstants returns the Go source of what a target's fixtures read. These are
// the benchmarks' name, the database/sql driver and its import, and the variable holding
// the connection string.
//
// Takes target (*LiveTarget) which supplies the driver.
// Takes name (string) which names the engine and driver.
//
// Returns string which is the file's source.
func liveTargetConstants(target *LiveTarget, name string) string {
	var source strings.Builder
	source.WriteString("// Code written by the integration harness. DO NOT EDIT.\n\npackage store\n\n")
	if target.Import != "" {
		fmt.Fprintf(&source, "import _ %q\n\n", target.Import)
	}
	fmt.Fprintf(&source, "// liveName names the engine and driver the benchmarks run on.\nconst liveName = %q\n\n", name)
	fmt.Fprintf(&source, "// liveDriver is the database/sql driver the fixtures open, if any.\nconst liveDriver = %q\n\n", target.Driver)
	fmt.Fprintf(&source, "// liveConnectionVariable holds the engine's connection string.\nconst liveConnectionVariable = %q\n", liveConnectionVariable)
	return source.String()
}

// testFlag returns the value of one of the test binary's flags, such as test.count.
//
// Takes name (string) which is the flag's name.
//
// Returns string which is its value, or empty when there is no such flag.
func testFlag(name string) string {
	found := flag.Lookup(name)
	if found == nil {
		return ""
	}
	return found.Value.String()
}
