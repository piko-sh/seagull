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
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull"
	"seagull.sh/seagull/internal/testkit/engineprofile"
	"seagull.sh/seagull/internal/testkit/fuzzcase"
	"seagull.sh/seagull/internal/testkit/fuzzruntime"
	"seagull.sh/seagull/sdk/emit"
	"seagull.sh/seagull/sdk/emit/emit_driver_clickhouse"
	"seagull.sh/seagull/sdk/emit/emit_driver_databasesql"
	"seagull.sh/seagull/sdk/emit/emit_driver_pgx"
)

const (
	// modeSQL runs the database/sql emitter with direct statements.
	modeSQL = "sql"

	// modePrepared runs the database/sql emitter with prepared statements.
	modePrepared = "prepared"

	// modeNative runs the pgx or native ClickHouse emitter.
	modeNative = "native"

	// modePointers runs the database/sql emitter with nullable values written as pointers
	// rather than Null[T], so every read and bind of a Null[T] is compared with a pointer's.
	modePointers = "pointers"

	// modeNativePointers runs the native emitter with nullable values written as pointers.
	modeNativePointers = "nativepointers"

	// modeNativeSimple runs the pgx emitter over pgx's simple protocol, which sends every
	// parameter and reads every column as text.
	modeNativeSimple = "nativesimple"

	// modeScanners runs the database/sql emitter with exact numbers read into a decimal type
	// that implements only sql.Scanner, driver.Valuer and fmt.Stringer, as many
	// applications' decimal types do, rather than the emitter's default decimal type.
	modeScanners = "scanners"

	// modeNativeScanners runs the native emitter with that decimal type.
	modeNativeScanners = "nativescanners"

	// scannerDecimalName names the decimal type the scanner modes declare in their package.
	scannerDecimalName = "ScannerDecimal"

	// modePackageSuffix names each mode's generated package.
	modePackageSuffix = "mode"
)

// modePackage holds one mode's generated files.
type modePackage struct {
	// mode names the execution mode.
	mode string

	// files holds the generated package.
	files []emit.GeneratedFile
}

// executionModes lists the modes an engine's suite can run, database/sql first.
//
// Takes engine (string) which selects prepared and native support.
//
// Returns []string which always starts with the direct database/sql mode.
func executionModes(engine string) []string {
	modes := []string{modeSQL}
	if fuzzcase.RuntimePrepared(engine) {
		modes = append(modes, modePrepared)
	}
	if fuzzcase.RuntimeNative(engine) {
		modes = append(modes, modeNative)
	}
	return modes
}

// comparedModes lists the modes the query and DML oracles compare, with database/sql
// first. The execution modes come first, followed by the same emitters with nullable
// values written as pointers and, for pgx, by its simple protocol.
//
// Takes engine (string) which selects prepared and native support.
//
// Returns []string which always starts with the direct database/sql mode.
func comparedModes(engine string) []string {
	modes := append(executionModes(engine), modePointers, modeScanners)
	if fuzzcase.RuntimeNative(engine) {
		modes = append(modes, modeNativePointers, modeNativeScanners)
		if engine != engineprofile.ClickHouse {
			modes = append(modes, modeNativeSimple)
		}
	}
	return modes
}

// nativeMode reports whether a mode runs the pgx or native ClickHouse emitter.
//
// Takes mode (string) which names the execution mode.
//
// Returns bool which is true for a native mode.
func nativeMode(mode string) bool {
	return mode == modeNative || mode == modeNativePointers || mode == modeNativeSimple || mode == modeNativeScanners
}

// scannerMode reports whether a mode reads exact numbers into the scanner-only decimal.
//
// Takes mode (string) which names the execution mode.
//
// Returns bool which is true for a scanner mode.
func scannerMode(mode string) bool {
	return mode == modeScanners || mode == modeNativeScanners
}

// scannerDecimalSource writes the scanner-only decimal type into a mode's package. It
// holds the engine's default decimal type, so it reads and writes exactly what that type
// does and prints the same text, while offering a reader nothing but Scan, Value and
// String.
//
// Takes engine (string) which selects the default decimal type it holds.
// Takes packageName (string) which is the mode's package.
//
// Returns emit.GeneratedFile which declares the type.
func scannerDecimalSource(engine, packageName string) emit.GeneratedFile {
	library, held := "github.com/cockroachdb/apd/v3", "apd.Decimal"
	if engine == engineprofile.ClickHouse {
		library, held = "github.com/shopspring/decimal", "decimal.Decimal"
	}
	source := fmt.Sprintf(`package %[1]s

import (
	"database/sql/driver"

	%[2]q
)

// %[3]s is a decimal that implements only sql.Scanner, driver.Valuer and fmt.Stringer.
type %[3]s struct{ value %[4]s }

// Scan reads the decimal as the default decimal type does.
func (number *%[3]s) Scan(source any) error { return number.value.Scan(source) }

// Value writes the decimal as the default decimal type does.
func (number %[3]s) Value() (driver.Value, error) { return number.value.Value() }

// String prints the decimal as the default decimal type does.
func (number %[3]s) String() string { return number.value.String() }
`, packageName, library, scannerDecimalName, held)
	return emit.GeneratedFile{Name: "scanner_decimal.go", Content: []byte(source)}
}

// pointerMode reports whether a mode writes nullable values as pointers.
//
// Takes mode (string) which names the execution mode.
//
// Returns bool which is true for a pointer mode.
func pointerMode(mode string) bool {
	return mode == modePointers || mode == modeNativePointers
}

// modeEmitter constructs the emitter of one mode.
//
// Takes suite (NativeFuzzSuite) which supplies the engine and driver module.
// Takes mode (string) which names the execution mode.
//
// Returns emit.EmitterPort which generates that mode's package.
func modeEmitter(suite NativeFuzzSuite, mode string) emit.EmitterPort {
	switch {
	case nativeMode(mode) && suite.Engine == engineprofile.ClickHouse:
		return emit_driver_clickhouse.New()
	case nativeMode(mode):
		return emit_driver_pgx.New()
	default:
		return emit_driver_databasesql.New(emit_driver_databasesql.WithDriver(suite.Driver.Module), emit_driver_databasesql.WithPrepared(mode == modePrepared))
	}
}

// generateMode generates one mode's package from migrations and queries.
//
// Takes suite (NativeFuzzSuite) which supplies the dialect and driver.
// Takes mode (string) which names the execution mode.
// Takes migrations ([]string) which holds the schema statements.
// Takes queries (string) which holds the annotated query file.
//
// Returns []emit.GeneratedFile which is the generated package.
// Returns error when Seagull refuses the input or generation fails.
func generateMode(ctx context.Context, suite NativeFuzzSuite, mode string, migrations []string, queries string) ([]emit.GeneratedFile, error) {
	options := []seagull.Option{seagull.WithEmitter(modeEmitter(suite, mode))}
	if pointerMode(mode) || scannerMode(mode) {
		preset := seagull.DefaultPreset()
		preset.NullablePointers = pointerMode(mode)
		if scannerMode(mode) {
			preset.Types.Decimal = seagull.Slot{
				NotNull:  seagull.GoType{Composite: nil, Package: "", Name: scannerDecimalName},
				Nullable: seagull.GoType{Composite: nil, Package: "", Name: "*" + scannerDecimalName},
			}
		}
		options = append(options, seagull.WithPreset(preset))
	}
	generator, err := seagull.New(suite.Dialect(), options...)
	if err != nil {
		return nil, err
	}
	files := fstest.MapFS{
		"migrations/001_modes.up.sql": &fstest.MapFile{Data: []byte(strings.Join(migrations, "\n"))},
		"queries/modes.sql":           &fstest.MapFile{Data: []byte(queries)},
	}
	details, err := generator.GenerateDetailed(ctx, seagull.Input{
		AnalysisInput: seagull.AnalysisInput{Queries: nil, Migrations: files, MigrationDir: "migrations", QueryDir: "queries", ExternalSchemas: nil, ExternalSchemaDir: ""},
		Package:       mode + modePackageSuffix,
		PackagePath:   "",
	})
	if err != nil {
		return nil, err
	}
	if err := details.Result.Err(); err != nil {
		return nil, err
	}
	if scannerMode(mode) {
		return append(details.Result.Files, scannerDecimalSource(suite.Engine, mode+modePackageSuffix)), nil
	}
	return details.Result.Files, nil
}

// buildModeProgram compiles one helper holding every mode's generated package.
//
// Takes t (*testing.T) which reports build failures.
// Takes suite (NativeFuzzSuite) which supplies the driver and build environment.
// Takes cache (*fuzzruntime.ProgramCache) which retains compiled helpers.
// Takes packages ([]modePackage) which holds each mode's generated files.
//
// Returns string which names a verified cached executable.
func buildModeProgram(t *testing.T, suite NativeFuzzSuite, cache *fuzzruntime.ProgramCache, packages []modePackage) string {
	t.Helper()
	ctx, cancel := context.WithTimeoutCause(t.Context(), nativeCompileBound, errNativeCompileDeadline)
	defer cancel()
	directory := t.TempDir()
	var all []emit.GeneratedFile
	for _, item := range packages {
		for _, file := range item.files {
			require.NoError(t, os.MkdirAll(filepath.Join(directory, item.mode+modePackageSuffix), directoryMode))
			writeFile(t, filepath.Join(directory, item.mode+modePackageSuffix, file.Name), file.Content)
			all = append(all, emit.GeneratedFile{Name: item.mode + "/" + file.Name, Content: file.Content})
		}
	}
	return compileHelper(ctx, t, suite, cache, &helperProgram{directory: directory, name: "modes-program", main: modeMain(suite, packages), files: all, sources: nil})
}

// modeMain writes a helper serving every compiled mode through its real driver API.
//
// Takes suite (NativeFuzzSuite) which supplies the engine and driver name.
// Takes packages ([]modePackage) which names the compiled modes.
//
// Returns string which is the helper's main file.
func modeMain(suite NativeFuzzSuite, packages []modePackage) string {
	imports := []string{`"context"`, `"database/sql"`, `"errors"`, `"fmt"`, `"os"`, `"seagull.sh/seagull/internal/testkit/fuzznative"`}
	var factories strings.Builder
	for _, item := range packages {
		name := item.mode + modePackageSuffix
		imports = append(imports, fmt.Sprintf("%s %q", name, nativeModule+"/"+name))
		factory := ""
		switch {
		case nativeMode(item.mode):
			factory = nativePGXFactory
			if item.mode == modeNativeSimple {
				factory = nativePGXSimpleFactory
			}
			if suite.Engine == engineprofile.ClickHouse {
				factory = nativeClickHouseFactory
				imports = append(imports, `"github.com/ClickHouse/clickhouse-go/v2"`)
			} else {
				imports = append(imports, `"github.com/jackc/pgx/v5"`)
			}
		default:
			factory = nativeSQLFactory(suite.Engine, suite.Driver.Name, item.mode == modePrepared)
		}
		fmt.Fprintf(&factories, " %q: %s,\n", item.mode, strings.ReplaceAll(factory, "generated.", name+"."))
	}
	return fmt.Sprintf(`package main
import (
 %s
)
var _ = sql.Open
var _ = errors.Join
var _ context.Context
func main() {
 factories := map[string]fuzznative.Factory{
%s }
 if err := fuzznative.ServeModes(%q, factories, os.Stdin, os.Stdout); err != nil {
  fmt.Fprintln(os.Stderr, err)
  os.Exit(1)
 }
}
`, strings.Join(uniqueImports(imports), "\n "), factories.String(), suite.Engine)
}

// uniqueImports keeps the first of each import, since several native modes link the same
// driver.
//
// Takes imports ([]string) which holds the import specifications in order.
//
// Returns []string which holds each specification once, in first-seen order.
func uniqueImports(imports []string) []string {
	seen := make(map[string]bool, len(imports))
	unique := make([]string, 0, len(imports))
	for _, specification := range imports {
		if !seen[specification] {
			seen[specification] = true
			unique = append(unique, specification)
		}
	}
	return unique
}
