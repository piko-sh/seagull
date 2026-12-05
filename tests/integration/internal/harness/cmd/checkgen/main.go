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

// Command checkgen writes integration suite adapters and the local campaign manifest from
// the live check registry.
package main

import (
	"bytes"
	"cmp"
	"flag"
	"fmt"
	"go/format"
	"os"
	"slices"
	"strconv"
	"strings"

	"seagull.sh/seagull/internal/testkit/engineprofile"
	"seagull.sh/seagull/tests/integration/internal/harness"
)

// sourceHeader contains the license header for generated Go files.
const sourceHeader = `// Copyright 2026 PolitePixels Limited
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

`

const (
	// goTool names the Go toolchain prerequisite.
	goTool = "go"

	// fastLane names the short-running campaign lane.
	fastLane = "fast"

	// outputPermissions restricts generated files to their owner.
	outputPermissions = 0o600
)

// execution selects the suite, tags and resources of a campaign target.
type execution struct {
	// engine, tags and prerequisites select the database, build tags and required tools.
	engine, tags, prerequisites string

	// workers sets the campaign worker count.
	workers int
}

// suite identifies a driver configuration and the engine profile it exercises.
type suite struct {
	// name, engine and prerequisites identify the suite, its profile and its required tools.
	name, engine, prerequisites string
}

// suites lists the integration configurations with generated adapters.
var suites = []suite{
	{"sqlite", engineprofile.SQLite, goTool}, {"postgres", engineprofile.Postgres, "go,embedded-postgres"},
	{"duckdb", engineprofile.DuckDB, "go,cgo"}, {"clickhouse", engineprofile.ClickHouse, "go,docker"},
	{"mysql", engineprofile.MySQL, "go,docker"}, {"mariadb", engineprofile.MariaDB, "go,docker"},
	{"cockroachdb", engineprofile.CockroachDB, "go,docker"}, {"timescaledb", engineprofile.TimescaleDB, "go,docker"},
	{"sqlite_cgo", engineprofile.SQLite, "go,cgo"}, {"mysql84", engineprofile.MySQL, "go,docker"},
}

// main generates or validates the live check adapters and campaign manifest.
func main() {
	root := flag.String("root", ".", "repository root")
	check := flag.Bool("validate", false, "verify that the generated files are current")
	flag.Parse()
	if err := generate(*root, *check); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// generate writes or verifies the suite adapters and campaign manifest.
//
// Takes root (string) which names the repository root.
// Takes check (bool) which requests validation of existing files.
//
// Returns error when an engine profile is missing or a file cannot be generated, written
// or verified.
func generate(root string, check bool) error {
	directory, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer directory.Close()
	checks := harness.LiveChecks()
	manifest := baseTargets()
	for _, s := range suites {
		profile, ok := engineprofile.Of(s.engine)
		if !ok {
			return fmt.Errorf("no profile for %s", s.engine)
		}
		entries, campaigns := applicableChecks(s, profile, checks)
		manifest = append(manifest, campaigns...)
		content, err := adapters(s.name, entries)
		if err != nil {
			return err
		}
		if err := write(directory, "tests/integration/"+s.name+"/checks_generated_test.go", content, check); err != nil {
			return err
		}
	}
	manifest = append(manifest, row("cli/workflow", "cmd/sgl", "./cli", "FuzzCLIWorkflow", "workflow", execution{"", "", goTool, 1}),
		row("cli/migrate", "cmd/sgl", "./cli", "FuzzCLIMigrate", "workflow", execution{"", "", goTool, 1}),
		row("generated/compile", "tests/integration/compile", ".", "FuzzGeneratedCompile", "compile", execution{"", "integration", "go,cgo,cached-modules", 1}),
		row("generated/runtime", "tests/integration/compile", ".", "FuzzGeneratedRuntime", "runtime", execution{"", "integration", "go,cgo,cached-modules", 1}))
	return write(directory, "hack/lib/fuzz-targets.txt", []byte(strings.Join(manifest, "\n")+"\n"), check)
}

// applicableChecks selects Go entry points and scheduled targets from the same checks.
//
// Takes s (suite) which supplies the suite configuration.
// Takes profile (engineprofile.Profile) which describes the engine's capabilities.
// Takes checks ([]harness.Check) which lists the registered checks.
//
// Returns []harness.Check which lists the generated test entry points.
// Returns []string which lists the scheduled campaign rows.
func applicableChecks(s suite, profile engineprofile.Profile, checks []harness.Check) ([]harness.Check, []string) {
	var campaigns []string
	var entries []harness.Check
	for _, c := range checks {
		applies, _ := c.Applies(profile)
		if applies || c.ExposeSkip {
			entries = append(entries, c)
		}
		if applies && c.Campaign != "" {
			campaigns = append(campaigns, row(s.name+"/"+c.Campaign, "tests/integration/"+s.name, ".", c.Name, c.Lane, execution{s.name, "integration", s.prerequisites, c.Workers}))
		}
	}
	return entries, campaigns
}

// baseTargets lists campaigns shared by dialects and emitters.
//
// Returns []string which holds the shared campaign rows.
func baseTargets() []string {
	engines := []string{engineprofile.Postgres, engineprofile.SQLite, engineprofile.MySQL, engineprofile.MariaDB,
		engineprofile.DuckDB, engineprofile.ClickHouse, engineprofile.CockroachDB, engineprofile.TimescaleDB}
	targets := [][2]string{{"generate", "FuzzGenerate"}, {"files", "FuzzGenerateFiles"}, {"structured", "FuzzStructuredQuery"}, {"lexical", "FuzzLexicalProfile"}}
	emitters := []string{"databasesql", "pgx", "clickhouse"}
	const individualTargets = 5
	rows := make([]string, 0, len(engines)*len(targets)+len(emitters)+individualTargets)
	rows = append(rows,
		row("sqllex/split", ".", "./internal/sqllex", "FuzzSplit", fastLane, execution{"", "", goTool, 2}),
		row("directive/syntax", ".", "./internal/directive/syntax", "FuzzDirective", fastLane, execution{"", "", goTool, 2}),
		row("directive/format", ".", "./internal/directive/syntax", "FuzzFormatIsIdempotent", fastLane, execution{"", "", goTool, 2}),
	)
	for _, engine := range engines {
		for _, target := range targets {
			rows = append(rows, row(engine+"/"+target[0], ".", "./internal/dialect/"+engine, target[1], fastLane, execution{engine, "", goTool, 2}))
		}
	}
	rows = append(rows, row("dialecttest/golden-seeds", ".", "./internal/dialect/dialecttest", "FuzzGenerateSeedsFromGoldenCases", fastLane, execution{"", "", goTool, 2}),
		row("dialecttest/entry-points", ".", "./internal/dialect/dialecttest", "TestEntryPointsStopOnAnUnusableArgumentBeforeRunningAnything", "gate", execution{"", "", goTool, 1}))
	for _, emitter := range emitters {
		rows = append(rows, row(emitter+"/emit", ".", "./internal/emit/"+emitter, "FuzzEmit", fastLane, execution{"", "", goTool, 2}))
	}
	return rows
}

// row formats one target for the campaign manifest.
//
// Takes id (string) which identifies the campaign target.
// Takes module (string) which names the module directory.
// Takes pkg (string) which names the package to run.
// Takes function (string) which names the test or fuzz target.
// Takes lane (string) which selects the execution lane.
// Takes run (execution) which supplies the engine, build tags, prerequisites and workers.
//
// Returns string which holds a pipe-delimited manifest entry.
func row(id, module, pkg, function, lane string, run execution) string {
	return strings.Join([]string{id, module, pkg, function, lane, run.engine, run.tags, strconv.Itoa(run.workers), run.prerequisites}, "|")
}

// adapters generates the test and fuzz entry points for a suite.
//
// Takes name (string) which names the suite package.
// Takes checks ([]harness.Check) which lists the registered checks.
//
// Returns []byte which contains the formatted Go source.
// Returns error when the source cannot be formatted.
func adapters(name string, checks []harness.Check) ([]byte, error) {
	slices.SortFunc(checks, func(a, b harness.Check) int { return cmp.Compare(a.Name, b.Name) })
	var out strings.Builder
	out.WriteString(sourceHeader)
	fmt.Fprintf(&out, "// Code generated by checkgen. DO NOT EDIT.\n\n//go:build integration\n\npackage %s_test\n\n", name)
	out.WriteString("import (\n \"testing\"\n\n \"seagull.sh/seagull/tests/integration/internal/harness\"\n)\n\n")
	for _, c := range checks {
		kind, run, arg := "T", "RunCheck", "t"
		if c.Fuzz != nil {
			kind, run, arg = "F", "RunFuzzCheck", "f"
		}
		fmt.Fprintf(&out, "func %s(%s *testing.%s) { harness.%s(%s, checkSuite()) }\n", c.Name, arg, kind, run, arg)
	}
	return format.Source([]byte(out.String()))
}

// write writes one generated file or verifies its contents.
//
// Takes root (*os.Root) which confines file access to the repository.
// Takes name (string) which gives the generated file's relative path.
// Takes content ([]byte) which contains the generated bytes.
// Takes check (bool) which requests a comparison with the existing file.
//
// Returns error when the file cannot be read or written, or its contents differ during
// validation.
func write(root *os.Root, name string, content []byte, check bool) error {
	if check {
		current, err := root.ReadFile(name)
		if err != nil {
			return err
		}
		if !bytes.Equal(current, content) {
			return fmt.Errorf("%s: rerun checkgen", name)
		}
		return nil
	}
	return root.WriteFile(name, content, outputPermissions)
}
