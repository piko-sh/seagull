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

package dialecttest

import (
	"errors"
	"fmt"
	"testing"

	"seagull.sh/seagull/internal/dialect"
)

// dropTable starts a DROP TABLE statement.
const dropTable = "DROP TABLE "

// cockroachDialect is the name reported by CockroachDB fixtures.
const cockroachDialect = "cockroachdb"

// ddlRuleFact is a DDL statement whose outcome an Info fact decides where it holds. Where
// it does not hold the probe does not run, as engines refuse such statements for other
// reasons too.
type ddlRuleFact struct {
	// holds reports whether the Info states the fact.
	holds func(info *dialect.Info) bool

	// field names the Info field, a DDLRules field as DDL.Name.
	field string

	// statement is the statement the fact decides, with %[1]s standing for the probe's table
	// prefix.
	statement string

	// setup lists the statements that create what the statement needs.
	setup []string

	// drop lists the tables to drop afterwards, in order.
	drop []string

	// refused is true when the engine refuses the statement where the fact holds.
	refused bool
}

// ddlRuleFacts lists the DDL facts a portable statement observes.
var ddlRuleFacts = []ddlRuleFact{
	{
		field: "DDL.MissingForeignKeyTargetsRefused", holds: func(info *dialect.Info) bool { return info.DDL.MissingForeignKeyTargetsRefused },
		setup: nil, statement: "CREATE TABLE %[1]s_fk (a INTEGER REFERENCES %[1]s_missing (a))", drop: []string{"fk"}, refused: true,
	},
	{
		field: "DuplicateUniqueRefused", holds: func(info *dialect.Info) bool { return info.DuplicateUniqueRefused },
		setup:     []string{"CREATE TABLE %[1]s_du (a INTEGER, UNIQUE (a))"},
		statement: "ALTER TABLE %[1]s_du ADD UNIQUE (a)", drop: []string{"du"}, refused: true,
	},
	{
		field: "DDL.KeyColumnsRefuseDropNotNull", holds: func(info *dialect.Info) bool { return info.DDL.KeyColumnsRefuseDropNotNull },
		setup:     []string{"CREATE TABLE %[1]s_kn (a INTEGER PRIMARY KEY, b INTEGER)"},
		statement: "ALTER TABLE %[1]s_kn ALTER COLUMN a DROP NOT NULL", drop: []string{"kn"}, refused: true,
	},
	{
		field: "DDL.PrimaryKeyColumnsUndroppable", holds: func(info *dialect.Info) bool { return info.DDL.PrimaryKeyColumnsUndroppable },
		setup:     []string{"CREATE TABLE %[1]s_pd (a INTEGER PRIMARY KEY, b INTEGER)"},
		statement: "ALTER TABLE %[1]s_pd DROP COLUMN a", drop: []string{"pd"}, refused: true,
	},
	{
		field: "DDL.ReferencedColumnDropNeedsCascade", holds: func(info *dialect.Info) bool { return info.DDL.ReferencedColumnDropNeedsCascade },
		setup: []string{
			"CREATE TABLE %[1]s_rp (a INTEGER PRIMARY KEY, b INTEGER UNIQUE)",
			"CREATE TABLE %[1]s_rc (b INTEGER REFERENCES %[1]s_rp (b))",
		},
		statement: "ALTER TABLE %[1]s_rp DROP COLUMN b", drop: []string{"rc", "rp"}, refused: true,
	},
	{
		field: "DDL.ChecksHoldColumns", holds: func(info *dialect.Info) bool { return info.DDL.ChecksHoldColumns },
		setup:     []string{"CREATE TABLE %[1]s_ck (a INTEGER, b INTEGER, CHECK (a > 0))"},
		statement: "ALTER TABLE %[1]s_ck RENAME COLUMN a TO c", drop: []string{"ck"}, refused: true,
	},
	{
		field: "DDL.UniqueIndexesAreConstraints", holds: func(info *dialect.Info) bool { return info.DDL.UniqueIndexesAreConstraints },
		setup:     []string{"CREATE TABLE %[1]s_ui (a INTEGER)", "CREATE UNIQUE INDEX %[1]s_ui_a ON %[1]s_ui (a)"},
		statement: "ALTER TABLE %[1]s_ui DROP CONSTRAINT %[1]s_ui_a", drop: []string{"ui"}, refused: false,
	},
	{
		field: "DDL.AlterColumnNeedsColumn", holds: func(info *dialect.Info) bool { return info.DDL.AlterColumnNeedsColumn },
		setup:     []string{"CREATE TABLE %[1]s_ac (a INTEGER)"},
		statement: "ALTER TABLE %[1]s_ac ALTER COLUMN missing DROP DEFAULT", drop: []string{"ac"}, refused: true,
	},
	{
		field: "DDL.NotNullConstraintsNamed", holds: func(info *dialect.Info) bool { return info.DDL.NotNullConstraintsNamed },
		setup:     []string{"CREATE TABLE %[1]s_nn (a INTEGER CONSTRAINT %[1]s_nn_a NOT NULL)"},
		statement: "ALTER TABLE %[1]s_nn DROP CONSTRAINT %[1]s_nn_a", drop: []string{"nn"}, refused: false,
	},
	{
		field: "DDL.PrimaryKeyConstraintRecorded", holds: func(info *dialect.Info) bool { return info.DDL.PrimaryKeyConstraintRecorded },
		setup:     []string{"CREATE TABLE %[1]s_pk (a INTEGER, CONSTRAINT %[1]s_pk_key PRIMARY KEY (a))"},
		statement: "ALTER TABLE %[1]s_pk RENAME CONSTRAINT %[1]s_pk_key TO %[1]s_pk_renamed", drop: []string{"pk"}, refused: false,
	},
	{
		field: "DDL.KeyNamesAreIndexNames", holds: func(info *dialect.Info) bool { return info.DDL.KeyNamesAreIndexNames },
		setup:     []string{"CREATE TABLE %[1]s_kx (a INTEGER, b INTEGER, CONSTRAINT %[1]s_kx_k UNIQUE (a))"},
		statement: "CREATE INDEX %[1]s_kx_k ON %[1]s_kx (b)", drop: []string{"kx"}, refused: true,
	},
}

// ddlProbeFields lists the Info fields ddlRuleFacts observe.
//
// Returns []string which holds the field names.
func ddlProbeFields() []string {
	fields := make([]string, 0, len(ddlRuleFacts))
	for index := range ddlRuleFacts {
		fields = append(fields, ddlRuleFacts[index].field)
	}
	return fields
}

// checkDDLRules runs the statement of each DDL fact the Info states and checks that the
// engine refuses or accepts it as the fact says. An engine that refuses a plain CREATE
// TABLE, as ClickHouse does without a table engine, is skipped.
//
// Takes t (*testing.T) which reports test failures.
// Takes fixture (*EngineFixture) which supplies the database and the Info.
func checkDDLRules(t *testing.T, fixture *EngineFixture) {
	t.Helper()

	prefix := fixture.Table + "_d"
	requirePortableDDL(t, fixture, prefix)
	for index := range ddlRuleFacts {
		fact := &ddlRuleFacts[index]
		if !fact.holds(&fixture.Info) {
			continue
		}
		t.Run(fact.field, func(t *testing.T) {
			defer dropQuietly(t, fixture, tableDrops(prefix, fact.drop)...)
			for _, statement := range fact.setup {
				requireExecuted(t, fixture, fmt.Sprintf(statement, prefix))
			}
			statement := fmt.Sprintf(fact.statement, prefix)
			_, err := fixture.Database.ExecContext(t.Context(), statement)
			reportAcceptance(t, fixture, statement, err == nil, !fact.refused, "Info."+fact.field)
		})
	}
}

// checkQueryTablesKeepNotNull checks Info.QueryTablesKeepNotNull. A table created from a
// query keeps a literal column NOT NULL only where the Info says.
//
// Takes t (*testing.T) which reports test failures.
// Takes fixture (*EngineFixture) which supplies the database and the Info.
func checkQueryTablesKeepNotNull(t *testing.T, fixture *EngineFixture) {
	t.Helper()

	table := fixture.Table + "_ctas"
	requireQueryTable(t, fixture, "CREATE TABLE "+table+" AS SELECT id, 1 AS n FROM "+fixture.Table)
	defer dropQuietly(t, fixture, dropTable+table)
	insert := fmt.Sprintf("INSERT INTO %s (id, n) VALUES (4, NULL)", table) //nolint:gosec // names the probe's own table
	_, err := fixture.Database.ExecContext(t.Context(), insert)
	reportAcceptance(t, fixture, insert, err == nil, !fixture.Info.QueryTablesKeepNotNull, "Info.QueryTablesKeepNotNull")
}

// checkViewDependencies checks Info.ViewsOnRename and Info.ViewsOnDrop. Renaming a table
// a view reads is refused, or leaves the view reading it, or breaks the view, as the Info
// says, and so is dropping it.
//
// Takes t (*testing.T) which reports test failures.
// Takes fixture (*EngineFixture) which supplies the database and the Info.
func checkViewDependencies(t *testing.T, fixture *EngineFixture) {
	t.Helper()

	table, renamed, view := fixture.Table+"_vt", fixture.Table+"_vr", fixture.Table+"_vv"
	requireQueryTable(t, fixture, "CREATE TABLE "+table+" AS SELECT id FROM "+fixture.Table)
	defer dropQuietly(t, fixture, "DROP VIEW "+view, dropTable+table, dropTable+renamed)
	requireExecuted(t, fixture, "CREATE VIEW "+view+" AS SELECT id FROM "+table)
	readView := "SELECT id FROM " + view
	current := table
	onRename := dialect.ViewsRefuse
	if renameTable(t, fixture, table, renamed) {
		current = renamed
		onRename = viewOutcome(queryError(t, fixture, readView))
	}
	if onRename != fixture.Info.ViewsOnRename {
		t.Errorf("renaming a table a view reads gave %d, but Info.ViewsOnRename is %d", onRename, fixture.Info.ViewsOnRename)
	}
	onDrop := dialect.ViewsRefuse
	if _, err := fixture.Database.ExecContext(t.Context(), dropTable+current); err == nil {
		onDrop = viewOutcome(queryError(t, fixture, readView))
	}
	want := fixture.Info.ViewsOnDrop
	if want == dialect.ViewsFollow {
		want = dialect.ViewsBreak
	}
	if onDrop != want {
		t.Errorf("dropping a table a view reads gave %d, but Info.ViewsOnDrop is %d", onDrop, fixture.Info.ViewsOnDrop)
	}
}

// renameTable renames a table with ALTER TABLE ... RENAME TO, or with RENAME TABLE where
// the engine has only that form, as ClickHouse does.
//
// Takes t (*testing.T) which supplies the context.
// Takes fixture (*EngineFixture) which supplies the database.
// Takes from (string) which names the table.
// Takes to (string) which is its new name.
//
// Returns bool which is false when the engine refuses both forms.
func renameTable(t *testing.T, fixture *EngineFixture, from, to string) bool {
	t.Helper()

	for _, statement := range []string{"ALTER TABLE " + from + " RENAME TO " + to, "RENAME TABLE " + from + " TO " + to} {
		if _, err := fixture.Database.ExecContext(t.Context(), statement); err == nil {
			return true
		}
	}
	return false
}

// viewOutcome reads what a change to a view's table did from whether the view still
// reads.
//
// Takes err (error) which is the view's read error, or nil.
//
// Returns dialect.ViewDependencyRule which is ViewsFollow or ViewsBreak.
func viewOutcome(err error) dialect.ViewDependencyRule {
	if err != nil {
		return dialect.ViewsBreak
	}
	return dialect.ViewsFollow
}

// requirePortableDDL skips the test on an engine that refuses a plain CREATE TABLE.
//
// Takes t (*testing.T) which is skipped.
// Takes fixture (*EngineFixture) which supplies the database.
// Takes prefix (string) which starts the names of the probe's tables.
func requirePortableDDL(t *testing.T, fixture *EngineFixture, prefix string) {
	t.Helper()

	gate := prefix + "_gate"
	if _, err := fixture.Database.ExecContext(t.Context(), "CREATE TABLE "+gate+" (a INTEGER)"); err != nil {
		t.Skipf("the engine refuses a plain CREATE TABLE, so portable DDL cannot probe it: %v", err)
	}
	dropQuietly(t, fixture, dropTable+gate)
}

// requireQueryTable runs a CREATE TABLE ... AS SELECT, skipping the test on an engine
// that refuses one without its own clauses.
//
// Takes t (*testing.T) which is skipped.
// Takes fixture (*EngineFixture) which supplies the database.
// Takes statement (string) which is the statement.
func requireQueryTable(t *testing.T, fixture *EngineFixture, statement string) {
	t.Helper()

	if _, err := fixture.Database.ExecContext(t.Context(), statement); err != nil {
		t.Skipf("the engine refuses a plain CREATE TABLE ... AS SELECT: %v", err)
	}
}

// tableDrops writes a DROP TABLE for each named probe table.
//
// Takes prefix (string) which starts the table names.
// Takes suffixes ([]string) which end them.
//
// Returns []string which holds the statements.
func tableDrops(prefix string, suffixes []string) []string {
	statements := make([]string, 0, len(suffixes))
	for _, suffix := range suffixes {
		statements = append(statements, dropTable+prefix+"_"+suffix)
	}
	return statements
}

// dropQuietly runs clean-up statements, ignoring an engine that refuses one, as a probe
// may have left nothing to drop.
//
// Takes t (*testing.T) which supplies the context.
// Takes fixture (*EngineFixture) which supplies the database.
// Takes statements (...string) which are the statements.
func dropQuietly(t *testing.T, fixture *EngineFixture, statements ...string) {
	t.Helper()

	for _, statement := range statements {
		_, _ = fixture.Database.ExecContext(t.Context(), statement) //nolint:errcheck // the object may not exist
	}
}

// checkRelationRowTypes observes the difference between an absent type and a type whose
// owning relation prevents DROP TYPE. A syntax error proves neither condition.
//
// Takes t (*testing.T) which reports test failures.
// Takes fixture (*EngineFixture) which supplies the database and the Info.
func checkRelationRowTypes(t *testing.T, fixture *EngineFixture) {
	t.Helper()
	kinds := fixture.Info.DDL.RelationRowTypes
	if kinds == 0 {
		t.Skip("relation row types are unclassified for this engine release")
	}
	const missing, dependent = "42704", "2BP01"
	assertDropState := func(name, want string) {
		t.Helper()
		_, err := fixture.Database.ExecContext(t.Context(), "DROP TYPE "+name)
		var state interface{ SQLState() string }
		if !errors.As(err, &state) || state.SQLState() != want {
			t.Fatalf("DROP TYPE %s: %v, expected SQLSTATE %s", name, err, want)
		}
	}
	assertDropState(fixture.Table+"_absent", missing)
	for _, relation := range []struct {
		name, create, drop string
		kind               dialect.RowTypeRelations
	}{
		{"row_table", "CREATE TABLE %s (id INTEGER)", "DROP TABLE ", dialect.TableRowType},
		{"row_view", "CREATE VIEW %s AS SELECT 1 AS id", "DROP VIEW ", dialect.ViewRowType},
		{"row_materialized", "CREATE MATERIALIZED VIEW %s AS SELECT 1 AS id", "DROP MATERIALIZED VIEW ", dialect.MaterializedViewRowType},
	} {
		name := fixture.Table + "_" + relation.name
		statement := fmt.Sprintf(relation.create, name)
		if _, err := fixture.Database.ExecContext(t.Context(), statement); err != nil {
			t.Fatalf(failedFormat, statement, err)
		}
		t.Cleanup(func() {
			if _, err := fixture.Database.Exec(relation.drop + name); err != nil {
				t.Errorf("cleaning up %s: %v", name, err)
			}
		})
		want := missing
		if kinds&relation.kind != 0 {
			want = dependent
		}
		if want == dependent {
			checkStoredRecordColumn(t, fixture, name)
		}
		assertDropState(name, want)
	}
}

// checkStoredRecordColumn tests a real column declaration against the owning relation.
//
// Takes t (*testing.T) which reports test failures.
// Takes fixture (*EngineFixture) which supplies the database and the Info.
// Takes name (string) which names the relation whose row type the column uses.
func checkStoredRecordColumn(t *testing.T, fixture *EngineFixture, name string) {
	t.Helper()
	holder := name + "_holder"
	_, err := fixture.Database.ExecContext(t.Context(), fmt.Sprintf("CREATE TABLE %s (value %s)", holder, name))
	if fixture.Info.DDL.RefusesRecordColumns {
		var state interface{ SQLState() string }
		if !errors.As(err, &state) || state.SQLState() != "0A000" {
			t.Fatalf("create column of type %s: %v, expected SQLSTATE 0A000", name, err)
		}
		return
	}
	if err != nil {
		t.Fatalf("create column of type %s: %v", name, err)
	}
	if _, err := fixture.Database.ExecContext(t.Context(), "DROP TABLE "+holder); err != nil {
		t.Fatal(err)
	}
}

// checkEnumArrayNames compares an implicit array comment and a declaration on that name
// with the engine. A protected descriptor refuses both before its enum is dropped.
//
// Takes t (*testing.T) which reports test failures.
// Takes fixture (*EngineFixture) which supplies the database and the Info.
func checkEnumArrayNames(t *testing.T, fixture *EngineFixture) {
	t.Helper()
	switch fixture.Info.Name {
	case cockroachDialect:
		const sampledMajor, sampledMinor = 26, 4
		if fixture.Info.ServerVersion != (dialect.ServerVersion{Major: sampledMajor, Minor: sampledMinor, Patch: 0}) {
			t.Skip("enum array names are unclassified on this CockroachDB release")
		}
	case "postgres", "timescaledb":
	default:
		t.Skip("this engine does not use the PostgreSQL enum declaration")
	}
	name := fixture.Table + "_enum"
	if _, err := fixture.Database.ExecContext(t.Context(), "CREATE TYPE "+name+" AS ENUM ('first')"); err != nil {
		t.Fatal(err)
	}
	defer dropQuietly(t, fixture, "DROP TYPE "+name, "DROP TYPE IF EXISTS _"+name)
	for _, probe := range []struct{ sql, state string }{
		{"COMMENT ON TYPE _" + name + " IS 'array marker'", "2BP01"},
		{"CREATE TYPE _" + name + " AS ENUM ('second')", "42710"},
	} {
		_, err := fixture.Database.ExecContext(t.Context(), probe.sql)
		if !fixture.Info.DDL.ProtectsEnumArrayNames {
			if err != nil {
				t.Fatalf("%s: %v", probe.sql, err)
			}
			continue
		}
		var state interface{ SQLState() string }
		if !errors.As(err, &state) || state.SQLState() != probe.state {
			t.Fatalf("%s: %v, expected SQLSTATE %s", probe.sql, err, probe.state)
		}
	}
}

// checkCatalogArrayTypeComment independently reads the name attached to int4 by both
// pg_type links and verifies the observed refusal on that exact system descriptor.
//
// Takes t (*testing.T) which reports test failures.
// Takes fixture (*EngineFixture) which supplies the database and the Info.
func checkCatalogArrayTypeComment(t *testing.T, fixture *EngineFixture) {
	t.Helper()
	const measuredMajor, measuredMinor = 26, 4
	if fixture.Info.Name != cockroachDialect || fixture.Info.ServerVersion != (dialect.ServerVersion{Major: measuredMajor, Minor: measuredMinor, Patch: 0}) {
		t.Skip("system array comment refusal is classified on CockroachDB 26.4.0")
	}
	const query = `SELECT a.typname FROM pg_catalog.pg_type e
JOIN pg_catalog.pg_type a ON a.oid=e.typarray AND a.typelem=e.oid AND a.typnamespace=e.typnamespace
JOIN pg_catalog.pg_namespace n ON n.oid=e.typnamespace
WHERE n.nspname='pg_catalog' AND e.typname='int4'`
	var array string
	if err := fixture.Database.QueryRowContext(t.Context(), query).Scan(&array); err != nil {
		t.Fatal(err)
	}
	if array != "_int4" || array != fixture.Info.DDL.ProtectedCatalogTypeArray {
		t.Fatalf("stored int4 array %q, configured %q", array, fixture.Info.DDL.ProtectedCatalogTypeArray)
	}
	_, err := fixture.Database.ExecContext(t.Context(), "COMMENT ON TYPE pg_catalog._int4 IS NULL")
	var state interface{ SQLState() string }
	if !errors.As(err, &state) || state.SQLState() != "2BP01" {
		t.Fatalf("COMMENT ON TYPE pg_catalog._int4: %v, expected SQLSTATE 2BP01", err)
	}
}

// checkReadOnlyEnumSchema verifies that the immutable schema check takes precedence over
// IF NOT EXISTS, including for a physical built-in type.
//
// Takes t (*testing.T) which reports test failures.
// Takes fixture (*EngineFixture) which supplies the database and the Info.
func checkReadOnlyEnumSchema(t *testing.T, fixture *EngineFixture) {
	t.Helper()
	const major, minor = 26, 4
	if fixture.Info.Name != cockroachDialect || fixture.Info.ServerVersion != (dialect.ServerVersion{Major: major, Minor: minor, Patch: 0}) {
		t.Skip("enum creation in an immutable schema is classified on CockroachDB 26.4.0")
	}
	if fixture.Info.DDL.ReadOnlyEnumSchema != "pg_catalog" {
		t.Fatalf("expected the physical pg_catalog schema, got %q", fixture.Info.DDL.ReadOnlyEnumSchema)
	}
	_, err := fixture.Database.ExecContext(t.Context(), "CREATE TYPE IF NOT EXISTS pg_catalog.int4 AS ENUM ('replacement')")
	var state interface{ SQLState() string }
	if !errors.As(err, &state) || state.SQLState() != "42501" {
		t.Fatalf("expected the schema refusal on an existing pg_catalog type, got %v", err)
	}
}

// checkEnumCommentIdentifierAlias distinguishes the physical integer OIDs from the SQL
// spelling which can name a user enum in COMMENT ON TYPE.
//
// Takes t (*testing.T) which reports test failures.
// Takes fixture (*EngineFixture) which supplies the database and the Info.
func checkEnumCommentIdentifierAlias(t *testing.T, fixture *EngineFixture) {
	t.Helper()
	const major, minor = 26, 4
	if fixture.Info.Name != cockroachDialect || fixture.Info.ServerVersion != (dialect.ServerVersion{Major: major, Minor: minor, Patch: 0}) {
		t.Skip("integer comment lookup is classified on CockroachDB 26.4.0")
	}
	const query = `SELECT count(*), count(*) FILTER (WHERE (t.oid=23 AND t.typname='int4') OR (t.oid=20 AND t.typname='int8'))
FROM pg_catalog.pg_type t JOIN pg_catalog.pg_namespace n ON n.oid=t.typnamespace
WHERE n.nspname='pg_catalog' AND t.typname IN ('integer','int4','int8')`
	var total, physical int
	if err := fixture.Database.QueryRowContext(t.Context(), query).Scan(&total, &physical); err != nil {
		t.Fatal(err)
	}
	required := fixture.Info.DDL.RequiredStoredType
	if required.Schema != "pg_catalog" || required.Name != "integer" {
		t.Fatalf("expected qualified column type pg_catalog.integer to require a descriptor, got %v", required)
	}
	if total != 2 || physical != 2 || fixture.Info.DDL.EnumCommentIdentifierAlias != "integer" {
		t.Fatalf("expected physical int4/int8 and an ordinary integer comment identifier, got %d/%d and %q",
			physical, total, fixture.Info.DDL.EnumCommentIdentifierAlias)
	}
}
