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
	"fmt"
	"path/filepath"
	"slices"
	"testing"

	"seagull.sh/seagull/internal/testkit/engineprofile"
	"seagull.sh/seagull/sdk/dialect"
)

// CheckSuite supplies the native connections and driver-specific options of an engine
// suite.
type CheckSuite struct {
	// AbsentFunctions maps unavailable functions to the reasons for their exclusion.
	AbsentFunctions map[string]string

	// ANSIQuotes constructs a dialect with ANSI_QUOTES enabled when the suite supports it.
	ANSIQuotes func() dialect.Dialect

	// FunctionSpec names the function specification for the suite.
	FunctionSpec string

	// Native supplies native and database/sql access to the engine.
	Native NativeFuzzSuite
}

// Check describes a live check and the engines on which it can run.
type Check struct {
	// Test runs the deterministic check.
	Test func(*testing.T, CheckSuite)

	// Fuzz registers the fuzz oracle.
	Fuzz func(*testing.F, CheckSuite)

	// requires gives the reason an engine cannot run the check, or an empty string.
	requires func(engineprofile.Profile) string

	// Name identifies the Go test or fuzz target.
	Name string

	// Campaign names the campaign entry, or is empty for an unscheduled check.
	Campaign string

	// Lane selects the campaign's execution lane.
	Lane string

	// Workers sets the number of campaign workers.
	Workers int

	// ExposeSkip keeps an excluded check selectable by Go test.
	ExposeSkip bool
}

// Applies explains whether the engine can run this check.
//
// Takes profile (engineprofile.Profile) which describes the engine's capabilities.
//
// Returns bool which reports whether the check can run.
// Returns string which explains a skipped check, or is empty when it can run.
func (c Check) Applies(profile engineprofile.Profile) (bool, string) {
	if !profile.RunsLocally() {
		return false, "there is no local engine for this profile"
	}
	if c.requires != nil {
		if reason := c.requires(profile); reason != "" {
			return false, reason
		}
	}
	return true, ""
}

// RunCheck invokes the registered oracle for a generated top-level test.
//
// Takes t (*testing.T) which reports a failed check.
// Takes suite (CheckSuite) which supplies the live engine and its configuration.
func RunCheck(t *testing.T, suite CheckSuite) {
	t.Helper()
	check := checkNamed(t, t.Name(), suite.Native.Engine)
	check.Test(t, suite)
}

// RunFuzzCheck invokes the registered oracle for a generated Go fuzz target.
//
// Takes f (*testing.F) which registers the seeds and fuzz target.
// Takes suite (CheckSuite) which supplies the live engine and its configuration.
func RunFuzzCheck(f *testing.F, suite CheckSuite) {
	f.Helper()
	check := checkNamed(f, f.Name(), suite.Native.Engine)
	check.Fuzz(f, suite)
}

// checkNamed also guards manually selected checks on a profile that cannot execute one.
//
// Takes tb (testing.TB) which reports errors and skips unsupported checks.
// Takes name (string) which identifies the requested Go test or fuzz target.
// Takes engine (string) which selects the database dialect.
//
// Returns Check which holds the matching check for the engine.
func checkNamed(tb testing.TB, name, engine string) Check {
	tb.Helper()
	profile, found := engineprofile.Of(engine)
	if !found {
		tb.Fatalf("unknown integration engine %q", engine)
	}
	for _, check := range liveChecks {
		if check.Name == name {
			if ok, reason := check.Applies(profile); !ok {
				tb.Skip(reason)
			}
			return check
		}
	}
	tb.Fatalf("unknown integration check %q", name)
	return Check{}
}

// testSQL adapts an oracle using a database/sql fixture.
//
// Takes run (func(*testing.T, FuzzSuite)) which runs the underlying check.
//
// Returns func(*testing.T, CheckSuite) which runs the test with the suite's database/sql
// fixture.
func testSQL(run func(*testing.T, FuzzSuite)) func(*testing.T, CheckSuite) {
	return func(t *testing.T, s CheckSuite) { run(t, s.Native.FuzzSuite) }
}

// testNative adapts a native test to a registered suite check.
//
// Takes run (func(*testing.T, NativeFuzzSuite)) which runs the underlying check.
//
// Returns func(*testing.T, CheckSuite) which runs the test with the suite's native
// fixture.
func testNative(run func(*testing.T, NativeFuzzSuite)) func(*testing.T, CheckSuite) {
	return func(t *testing.T, s CheckSuite) { run(t, s.Native) }
}

// fuzzSQL adapts a database/sql fuzz target to a registered suite check.
//
// Takes run (func(*testing.F, FuzzSuite)) which runs the underlying check.
//
// Returns func(*testing.F, CheckSuite) which registers the fuzz target with the suite's
// database/sql fixture.
func fuzzSQL(run func(*testing.F, FuzzSuite)) func(*testing.F, CheckSuite) {
	return func(f *testing.F, s CheckSuite) { run(f, s.Native.FuzzSuite) }
}

// fuzzNative adapts a native fuzz target to a registered suite check.
//
// Takes run (func(*testing.F, NativeFuzzSuite)) which runs the underlying check.
//
// Returns func(*testing.F, CheckSuite) which registers the fuzz target with the suite's
// native fixture.
func fuzzNative(run func(*testing.F, NativeFuzzSuite)) func(*testing.F, CheckSuite) {
	return func(f *testing.F, s CheckSuite) { run(f, s.Native) }
}

// testSpec adapts a database/sql test that reads the suite's function specification.
//
// Takes run (func(*testing.T, FuzzSuite, string)) which runs the underlying check.
//
// Returns func(*testing.T, CheckSuite) which runs the test with its function
// specification.
func testSpec(run func(*testing.T, FuzzSuite, string)) func(*testing.T, CheckSuite) {
	return func(t *testing.T, s CheckSuite) { run(t, s.Native.FuzzSuite, s.FunctionSpec) }
}

// testUserVariables checks user variables with the suite's default and optional
// ANSI_QUOTES modes.
//
// Takes t (*testing.T) which reports a failed check.
// Takes s (CheckSuite) which supplies the suite configuration.
func testUserVariables(t *testing.T, s CheckSuite) {
	if s.ANSIQuotes == nil {
		CheckFuzzUserVariables(t, s.Native.FuzzSuite)
		return
	}
	t.Run("default", func(t *testing.T) { CheckFuzzUserVariables(t, s.Native.FuzzSuite) })
	t.Run("ANSI_QUOTES", func(t *testing.T) {
		sql := s.Native.FuzzSuite
		sql.Dialect = s.ANSIQuotes
		CheckFuzzUserVariablesWithANSIQuotes(t, sql)
	})
}

// limitedUser checks whether the suite supports separate migration privileges.
//
// Takes p (engineprofile.Profile) which describes the engine's capabilities.
//
// Returns string which gives the reason to skip, or is empty when the engine qualifies.
func limitedUser(p engineprofile.Profile) string {
	if _, known := limitedUserEngines[p.Name]; !known {
		return "the fixture needs database users with separate CREATE privileges"
	}
	return ""
}

// cliMigration checks whether the stock CLI and test suite support the migration
// workflow.
//
// Takes p (engineprofile.Profile) which describes the engine's capabilities.
//
// Returns string which gives the reason to skip, or is empty when the engine qualifies.
func cliMigration(p engineprofile.Profile) string {
	switch p.Name {
	case engineprofile.SQLite:
		return "the command's FuzzCLIMigrate runs this model on SQLite"
	case engineprofile.DuckDB:
		return "the stock sgl binary does not link a DuckDB driver"
	}
	if _, known := cliTableQueries[p.Name]; !known {
		return "the CLI harness has no catalogue observation for this engine"
	}
	return ""
}

// mysqlFamily selects engines in the MySQL family.
//
// Takes p (engineprofile.Profile) which describes the engine's capabilities.
//
// Returns string which gives the reason to skip, or is empty when the engine qualifies.
func mysqlFamily(p engineprofile.Profile) string {
	if !p.InFamily(engineprofile.MySQL) {
		return "the regression exercises MySQL-family integer or timestamp semantics"
	}
	return ""
}

// sqliteRebuild selects SQLite engines for foreign-key rebuild checks.
//
// Takes p (engineprofile.Profile) which describes the engine's capabilities.
//
// Returns string which gives the reason to skip, or is empty when the engine qualifies.
func sqliteRebuild(p engineprofile.Profile) string {
	if p.Name != engineprofile.SQLite {
		return "the rebuild fixture exercises SQLite foreign-key PRAGMAs"
	}
	return ""
}

// functionResultTypes selects engines that expose declared function result types.
//
// Takes p (engineprofile.Profile) which describes the engine's capabilities.
//
// Returns string which gives the reason to skip, or is empty when the engine qualifies.
func functionResultTypes(p engineprofile.Profile) string {
	if p.Name == engineprofile.SQLite {
		return "SQLite exposes storage classes instead of distinct declared result types"
	}
	return ""
}

// sessionInterruption selects engines whose test sessions can be interrupted
// mid-statement.
//
// Takes p (engineprofile.Profile) which describes the engine's capabilities.
//
// Returns string which gives the reason to skip, or is empty when the engine qualifies.
func sessionInterruption(p engineprofile.Profile) string {
	if _, ok := interruptionEngines[p.Name]; !ok {
		return fmt.Sprintf("the integration harness cannot end a %s session mid-statement", p.Name)
	}
	return ""
}

// migrationLock selects engines with a default migration lock.
//
// Takes p (engineprofile.Profile) which describes the engine's capabilities.
//
// Returns string which gives the reason to skip, or is empty when the engine qualifies.
func migrationLock(p engineprofile.Profile) string {
	if p.Migrations.DefaultLock == engineprofile.LockNone {
		return "the engine has no migration lock to arbitrate competing migrators"
	}
	return ""
}

// nonTransactionalSeed selects transactional engines with a fixture that runs outside a
// transaction.
//
// Takes p (engineprofile.Profile) which describes the engine's capabilities.
//
// Returns string which gives the reason to skip, or is empty when the engine qualifies.
func nonTransactionalSeed(p engineprofile.Profile) string {
	if !p.Migrations.TransactionalDDL || !seedVacuumEngines[p.Name] {
		return "the fixture needs a transactional engine and a statement that must run outside a transaction"
	}
	return ""
}

// LiveChecks lists the registered live checks in campaign order.
//
// Returns []Check which contains a shallow copy of the check list.
func LiveChecks() []Check {
	return slices.Clone(liveChecks)
}

// testCheck registers a named, directly selectable Go test.
//
// Takes name (string) which names the Go test.
// Takes run (func(*testing.T, CheckSuite)) which runs the underlying check.
//
// Returns Check which registers the named test.
func testCheck(name string, run func(*testing.T, CheckSuite)) Check {
	return Check{Name: name, Test: run, Fuzz: nil, requires: nil, Campaign: "", Lane: "", Workers: 0, ExposeSkip: false}
}

// fuzzCheck registers a live Go fuzz target in the database lane.
//
// Takes name (string) which names the fuzz target.
// Takes campaign (string) which names the scheduled campaign.
// Takes run (func(*testing.F, CheckSuite)) which runs the underlying check.
//
// Returns Check which registers the scheduled fuzz target.
func fuzzCheck(name, campaign string, run func(*testing.F, CheckSuite)) Check {
	return Check{Name: name, Fuzz: run, Test: nil, requires: nil, Campaign: campaign, Lane: "database", Workers: 1, ExposeSkip: false}
}

// campaign schedules a deterministic check with the stated resource cost.
//
// Takes name (string) which identifies the campaign.
// Takes lane (string) which selects the execution lane.
// Takes workers (int) which sets the campaign worker count.
//
// Returns Check which holds the updated campaign settings.
func (c Check) campaign(name, lane string, workers int) Check {
	c.Campaign, c.Lane, c.Workers = name, lane, workers
	return c
}

// when limits the check to profiles for which the oracle can run.
//
// Takes reason (func(engineprofile.Profile) string) which evaluates the suite's
// eligibility.
//
// Returns Check which holds the eligibility condition.
func (c Check) when(reason func(engineprofile.Profile) string) Check {
	c.requires = reason
	return c
}

// reportSkip publishes the Go test on profiles where it reports an exclusion.
//
// Returns Check which remains selectable even on an unsupported engine.
func (c Check) reportSkip() Check {
	c.ExposeSkip = true
	return c
}

// liveChecks lists the live integration tests and fuzz targets.
var liveChecks = []Check{
	fuzzCheck("FuzzQueryEquivalence", "query", func(f *testing.F, s CheckSuite) { FuzzDatabase(f, s.Native.FuzzSuite, OracleQuery) }),
	fuzzCheck("FuzzCount", "count", func(f *testing.F, s CheckSuite) { FuzzDatabase(f, s.Native.FuzzSuite, OracleCount) }),
	fuzzCheck("FuzzResultTypes", "types", func(f *testing.F, s CheckSuite) { FuzzDatabase(f, s.Native.FuzzSuite, OracleTypes) }),
	fuzzCheck("FuzzGeneratedNativeValues", "native-values", fuzzNative(FuzzGeneratedNativeValues)),
	fuzzCheck("FuzzGeneratedNativeShapes", "native-shapes", fuzzNative(FuzzGeneratedNativeShapes)),
	fuzzCheck("FuzzDMLSequence", "dml-sequence", fuzzSQL(FuzzDMLSequence)),
	fuzzCheck("FuzzSchemaEquivalence", "schema-equivalence", fuzzSQL(FuzzSchemaEquivalence)),
	fuzzCheck("FuzzAcceptance", "acceptance", fuzzSQL(FuzzAcceptance)),
	testCheck("TestFuzzWorkflowSoak", testNative(CheckFuzzWorkflowSoak)).campaign("workflow-soak", "soak", 1),
	testCheck("TestGoldenNullSweep", func(t *testing.T, s CheckSuite) {
		CheckGoldenNullSweep(t, s.Native.FuzzSuite, filepath.Join("..", "..", "..", "internal", "dialect", s.Native.Engine, "testdata"))
	}).campaign("golden-sweep", "gate", 1),
	testCheck("TestFunctionSpecAudit", testSpec(CheckFunctionSpec)).campaign("function-spec", "gate", 1),
	testCheck("TestMigrationKill", func(t *testing.T, s CheckSuite) { CheckMigrationKill(t, s.Native, "TestMigrationKillChild") }).campaign("migration-kill", "stress", 1),
	testCheck("TestConcurrentMigrators", testNative(CheckConcurrentMigrators)).campaign("concurrent-migrators", "stress", 1).when(migrationLock).reportSkip(),
	fuzzCheck("FuzzMigrationExecution", "migration-execution", fuzzNative(FuzzMigrationExecution)),
	fuzzCheck("FuzzMigrationReplay", "migrations", func(f *testing.F, s CheckSuite) { FuzzDatabase(f, s.Native.FuzzSuite, OracleMigration) }),
	fuzzCheck("FuzzMigrationLifecycle", "migration-lifecycle", fuzzNative(FuzzMigrationLifecycle)),
	fuzzCheck("FuzzGeneratedBuilder", "native-builder", fuzzNative(FuzzGeneratedBuilder)),
	fuzzCheck("FuzzGeneratedValues", "native-typed", fuzzNative(FuzzGeneratedValues)),
	fuzzCheck("FuzzNativeModes", "native-modes", fuzzNative(FuzzNativeModes)),
	fuzzCheck("FuzzQueryModes", "query-modes", fuzzNative(FuzzQueryModes)),
	fuzzCheck("FuzzDMLModel", "dml-model", fuzzNative(FuzzDMLModel)),
	fuzzCheck("FuzzSchemaHistory", "schema-history", fuzzNative(FuzzSchemaHistory)),
	fuzzCheck("FuzzSemanticRelations", "semantic-relations", fuzzNative(FuzzSemanticRelations)),
	fuzzCheck("FuzzCLIMigrate", "cli-migrate", fuzzNative(FuzzCLIMigrate)).when(cliMigration),
	testCheck("TestFileEncodings", testNative(CheckFileEncodings)),
	testCheck("TestForeignKeyRebuild", testNative(CheckForeignKeyRebuild)).when(sqliteRebuild),
	testCheck("TestFunctionNameAudit", func(t *testing.T, s CheckSuite) {
		CheckFunctionNames(t, s.Native.FuzzSuite, s.FunctionSpec, s.AbsentFunctions)
	}),
	testCheck("TestFunctionTypeAudit", testSpec(CheckFunctionTypes)).when(functionResultTypes),
	testCheck("TestFuzzBitwisePrefix", testSQL(CheckFuzzBitwisePrefix)),
	testCheck("TestFuzzCapabilityAudit", testSQL(CheckFuzzCapabilityAudit)),
	testCheck("TestFuzzConstantForms", testSQL(CheckFuzzConstantForms)),
	testCheck("TestFuzzConstantNegation", testSQL(CheckFuzzConstantNegation)).when(mysqlFamily),
	testCheck("TestFuzzCountOracle", testSQL(CheckFuzzCountOracle)),
	testCheck("TestFuzzDollarIdentifiers", testSQL(CheckFuzzDollarIdentifiers)),
	testCheck("TestFuzzDollarParameterNames", testSQL(CheckFuzzDollarParameterNames)),
	testCheck("TestFuzzDollarSliceBounds", testSQL(CheckFuzzDollarSliceBounds)),
	testCheck("TestFuzzExpressionRegressions", testSQL(CheckFuzzExpressionRegressions)),
	testCheck("TestFuzzIntegerArithmeticExtremes", testSQL(CheckFuzzIntegerArithmeticExtremes)).when(mysqlFamily),
	testCheck("TestFuzzMigrationDependencies", testSQL(CheckFuzzMigrationDependencies)),
	testCheck("TestFuzzMixedPositionalBindings", testSQL(CheckFuzzMixedPositionalBindings)),
	testCheck("TestFuzzParameterNameCollisions", testSQL(CheckFuzzParameterNameCollisions)),
	testCheck("TestFuzzTypeAliases", testSQL(CheckFuzzTypeAliases)),
	testCheck("TestFuzzUserVariables", testUserVariables),
	testCheck("TestKeywordAliasParity", testSQL(CheckKeywordAliasParity)),
	testCheck("TestKeywordIdentifierParity", testSQL(CheckKeywordIdentifierParity)),
	testCheck("TestLimitedUserMigrations", testNative(CheckLimitedUserMigrations)).when(limitedUser),
	testCheck("TestMigrationInterruption", testNative(CheckMigrationInterruption)).when(sessionInterruption),
	testCheck("TestMigrationKillChild", testNative(RunMigrationKillChild)),
	testCheck("TestSeedForeignKeyRebuild", testNative(CheckSeedForeignKeyRebuild)).when(sqliteRebuild),
	testCheck("TestSeedOutsideTransaction", testNative(CheckSeedOutsideTransaction)).when(nonTransactionalSeed),
	testCheck("TestSplitterConstructs", testSQL(CheckSplitterConstructs)),
}
