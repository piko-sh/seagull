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

package catalogue

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/diag"
	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/dialect/cockroachdb"
	"seagull.sh/seagull/internal/dialect/postgres"
	"seagull.sh/seagull/internal/dialect/timescaledb"
	"seagull.sh/seagull/internal/namespace"
	"seagull.sh/seagull/internal/sqlmodel"
)

type markedDDLStatement struct {
	ast.ParsedStatementRaw
}

type markedDDLDialect struct {
	*postgres.Dialect
	applications int
}

func (d *markedDDLDialect) ParseStatements(ctx context.Context, sql string) ([]ast.ParsedStatement, error) {
	statements, err := d.Dialect.ParseStatements(ctx, sql)
	for i := range statements {
		statements[i].Raw = markedDDLStatement{ParsedStatementRaw: statements[i].Raw}
	}
	return statements, err
}

func (d *markedDDLDialect) ApplyDDL(ctx context.Context, types dialect.DDLTypeLookup, statement ast.ParsedStatement) (*ast.SchemaChange, error) {
	marked, ok := statement.Raw.(markedDDLStatement)
	if !ok {
		return nil, dialect.ErrForeignStatement
	}
	d.applications++
	statement.Raw = marked.ParsedStatementRaw
	return d.Dialect.ApplyDDL(ctx, types, statement)
}

func TestWrappedDDLStatementsResolveTheVisibleEnum(t *testing.T) {
	t.Parallel()
	engine := &markedDDLDialect{Dialect: postgres.New(), applications: 0}
	builder := newCatalogueBuilder(engine, namespace.Default())
	const sql = `CREATE TYPE public."integer" AS ENUM ('declared');
CREATE TABLE uses_enum (v public."integer", n INTEGER);`
	require.Empty(t, applyMigration(t, builder, "001_wrapped.up.sql", sql, 0))
	require.Equal(t, 2, engine.applications)
	columns := builder.Catalogue().Schemas["public"].Tables["uses_enum"].Columns
	require.Equal(t, sqlmodel.TypeCategoryEnum, columns[0].SQLType.Category)
	require.Equal(t, []string{"declared"}, columns[0].SQLType.EnumValues)
	require.Equal(t, sqlmodel.TypeCategoryInteger, columns[1].SQLType.Category)
}

func TestCockroachIntegerCommentFindsTheEnumBeyondPgCatalog(t *testing.T) {
	t.Parallel()
	b := newCatalogueBuilder(cockroachdb.New(), namespace.Default())
	const setup = `CREATE SCHEMA names;
CREATE TYPE names."integer" AS ENUM ('lower');
CREATE TYPE names."Integer" AS ENUM ('mixed');
SET search_path TO pg_catalog, names;`
	require.Empty(t, applyMigration(t, b, "001_types.up.sql", setup, 0))
	enums := b.Catalogue().Schemas["names"].Enums
	for _, tc := range []struct{ sql, lower, mixed string }{
		{sql: "COMMENT ON TYPE INTEGER IS 'bare';", lower: "bare", mixed: ""},
		{sql: `COMMENT ON TYPE "integer" IS 'quoted';`, lower: "quoted", mixed: ""},
		{sql: `COMMENT ON TYPE "Integer" IS 'case sensitive';`, lower: "quoted", mixed: "case sensitive"},
		{sql: `SET search_path TO names; COMMENT ON TYPE "integer" IS NULL;`, lower: "", mixed: "case sensitive"},
		{sql: `SET search_path TO pg_catalog, names, "$user"; COMMENT ON TYPE INTEGER IS 'known';`, lower: "known", mixed: "case sensitive"},
	} {
		require.Empty(t, applyMigration(t, b, "002_marker.up.sql", tc.sql, 1))
		require.Equal(t, tc.lower, enums["integer"].Comment)
		require.Equal(t, tc.mixed, enums["Integer"].Comment)
	}
	const controls = `COMMENT ON TYPE pg_catalog.int4 IS 'physical';
COMMENT ON TYPE int8 IS 'physical';
COMMENT ON TYPE pg_catalog.integer IS 'absent';
SET search_path TO pg_catalog;
COMMENT ON TYPE INTEGER IS 'outside';`
	findings := applyMigration(t, b, "003_controls.up.sql", controls, 2)
	require.Len(t, findings, 4)
	for i, line := range []int{1, 2, 3, 5} {
		require.Equal(t, diag.CodeParseError, findings[i].Code)
		require.Equal(t, line, findings[i].Line)
	}
	require.Equal(t, "known", enums["integer"].Comment)
}

func TestCockroachIntegerCommentsRespectCompetingAndUnresolvedOwners(t *testing.T) {
	t.Parallel()
	b := newCatalogueBuilder(cockroachdb.New(), namespace.Default())
	const setup = `CREATE SCHEMA first; CREATE SCHEMA second; CREATE SCHEMA principal;
CREATE TYPE first."integer" AS ENUM ('first');
CREATE TYPE second."integer" AS ENUM ('second');
CREATE TYPE principal."integer" AS ENUM ('principal');
COMMENT ON TYPE principal."integer" IS 'principal prior';`
	require.Empty(t, applyMigration(t, b, "001_scopes.up.sql", setup, 0))
	for _, tc := range []struct{ setting, comment, wantCode, wantFirst, wantSecond string }{
		{setting: "SET search_path TO pg_catalog, first, second", comment: "COMMENT ON TYPE INTEGER IS 'first'", wantFirst: "first"},
		{setting: "SET search_path TO pg_catalog, second, first", comment: `COMMENT ON TYPE "integer" IS 'second'`, wantFirst: "first", wantSecond: "second"},
		{setting: `SET search_path TO pg_catalog, first, "$user", second`, comment: "COMMENT ON TYPE INTEGER IS 'known'", wantFirst: "known", wantSecond: "second"},
		{setting: `SET search_path TO "$user", pg_catalog, first, second`, comment: "COMMENT ON TYPE INTEGER IS 'role'", wantCode: diag.CodePartlyAnalysed, wantFirst: "known", wantSecond: "second"},
		{setting: "SET search_path TO pg_catalog, first, second; SELECT set_config('search_path','pg_catalog,second,first',false)", comment: `COMMENT ON TYPE "integer" IS 'setter'`, wantCode: diag.CodePartlyAnalysed, wantFirst: "known", wantSecond: "second"},
		{setting: "SET search_path TO pg_catalog, first, second", comment: "COMMENT ON TYPE INTEGER[] IS 'array'", wantCode: diag.CodeParseError, wantFirst: "known", wantSecond: "second"},
		{setting: "SET search_path TO pg_catalog, first, second", comment: `COMMENT ON TYPE "integer"[] IS 'array'`, wantCode: diag.CodeParseError, wantFirst: "known", wantSecond: "second"},
	} {
		require.Empty(t, applyMigration(t, b, "002_path.up.sql", tc.setting+";", 1))
		findings := applyMigration(t, b, "003_comment.up.sql", tc.comment+";", 2)
		if tc.wantCode == "" {
			require.Empty(t, findings)
		} else {
			require.Len(t, findings, 1)
			require.Equal(t, tc.wantCode, findings[0].Code)
		}
		first := b.Catalogue().Schemas["first"].Enums["integer"]
		require.Equal(t, tc.wantFirst, first.Comment)
		require.Nil(t, first.Array)
		require.Equal(t, tc.wantSecond, b.Catalogue().Schemas["second"].Enums["integer"].Comment)
		require.Equal(t, "principal prior", b.Catalogue().Schemas["principal"].Enums["integer"].Comment)
	}
	const competitor = `CREATE SCHEMA records; CREATE TABLE records."integer" (id int4);
SET search_path TO pg_catalog, records, first;`
	require.Empty(t, applyMigration(t, b, "004_competitor.up.sql", competitor, 3))
	findings := applyMigration(t, b, "005_competitor_comment.up.sql", "COMMENT ON TYPE INTEGER IS 'record';", 4)
	require.Len(t, findings, 1)
	require.Equal(t, diag.CodeParseError, findings[0].Code)
	require.Equal(t, "known", b.Catalogue().Schemas["first"].Enums["integer"].Comment)
}

func TestCockroachEnumCreationRefusesItsReadOnlySchemaBeforeCheckingTheName(t *testing.T) {
	t.Parallel()
	b := newCatalogueBuilder(cockroachdb.New(), namespace.Default())
	const statements = `CREATE SCHEMA app;
CREATE TYPE pg_catalog."integer" AS ENUM ('alias');
CREATE TYPE "pg_catalog".mood AS ENUM ('system');
CREATE TYPE IF NOT EXISTS pg_catalog.int4 AS ENUM ('replacement');
CREATE TYPE IF NOT EXISTS pg_catalog._int4 AS ENUM ('replacement');
CREATE TYPE app.mood AS ENUM ('local');
CREATE TYPE IF NOT EXISTS app.mood AS ENUM ('replacement');
SET search_path TO pg_catalog, app;
CREATE TYPE bare AS ENUM ('system');
SET search_path TO app, pg_catalog;
CREATE TYPE bare AS ENUM ('local');`
	findings := applyMigration(t, b, "001_enums.up.sql", statements, 0)
	require.Len(t, findings, 5)
	for i, line := range []int{2, 3, 4, 5, 9} {
		require.Equal(t, diag.CodeParseError, findings[i].Code)
		require.Equal(t, line, findings[i].Line)
		require.Contains(t, findings[i].Message, `schema cannot be modified: "pg_catalog"`)
	}
	const runtime = `SET search_path TO pg_catalog;
SELECT set_config('search_path', 'app', false);
CREATE TYPE uncertain AS ENUM ('unknown');
CREATE TYPE app.certain AS ENUM ('known');`
	uncertain := applyMigration(t, b, "002_session.up.sql", runtime, 1)
	require.Len(t, uncertain, 1)
	require.Equal(t, diag.CodePartlyAnalysed, uncertain[0].Code)
	require.Equal(t, []string{"known"}, b.Catalogue().Schemas["app"].Enums["certain"].Values)
	require.Nil(t, b.Catalogue().Schemas["pg_catalog"])
	for _, name := range []string{"mood", "bare"} {
		require.Equal(t, []string{"local"}, b.Catalogue().Schemas["app"].Enums[name].Values)
	}
}

func TestEnumCreationInPgCatalogKeepsOtherDialectAndVersionRules(t *testing.T) {
	t.Parallel()
	for _, engine := range []dialect.DialectPort{
		postgres.New(), timescaledb.New(), cockroachdb.New(postgres.Options.WithServerVersion("26.3")),
		cockroachdb.New(postgres.Options.WithServerVersion("26.4.1")),
	} {
		info := engine.Info()
		t.Run(info.Name+"-"+info.ServerVersion.String(), func(t *testing.T) {
			t.Parallel()
			b := newCatalogueBuilder(engine, namespace.Default())
			const sql = `CREATE TYPE pg_catalog."integer" AS ENUM ('catalogue');`
			require.Empty(t, applyMigration(t, b, "001_enum.up.sql", sql, 0))
			require.Equal(t, []string{"catalogue"}, b.Catalogue().Schemas["pg_catalog"].Enums["integer"].Values)
		})
	}
}

func TestSQLIntegerKeywordAndDeclaredTypeOwnDifferentObjects(t *testing.T) {
	t.Parallel()
	for _, engine := range []dialect.DialectPort{postgres.New(), timescaledb.New()} {
		t.Run(engine.Info().Name, func(t *testing.T) {
			t.Parallel()
			b := newCatalogueBuilder(engine, namespace.Default())
			const sql = `
CREATE TYPE pg_catalog."integer" AS ENUM ('catalogue');
CREATE SCHEMA app;
CREATE TYPE app."integer" AS ENUM ('local');
SET search_path TO app, pg_catalog;
COMMENT ON TYPE pg_catalog.integer IS 'catalogue marker';
COMMENT ON TYPE INTEGER IS 'built-in marker';
COMMENT ON TYPE "integer" IS 'local marker';
CREATE TABLE app.typed (
    keyword INTEGER,
    physical pg_catalog.int4,
    qualified pg_catalog.integer,
    quoted pg_catalog."integer",
    local "integer"
);
SET search_path TO pg_catalog, app;
COMMENT ON TYPE "integer" IS 'system first';
COMMENT ON TYPE INTEGER IS 'built-in again';
`
			require.Empty(t, applyMigration(t, b, "001_owners.up.sql", sql, 0))
			require.Equal(t, "system first", b.Catalogue().Schemas["pg_catalog"].Enums["integer"].Comment)
			require.Equal(t, "local marker", b.Catalogue().Schemas["app"].Enums["integer"].Comment)
			cols := b.Catalogue().Schemas["app"].Tables["typed"].Columns
			for _, col := range cols[:2] {
				require.Equal(t, sqlmodel.TypeCategoryInteger, col.SQLType.Category)
				require.Equal(t, "int4", col.SQLType.EngineName)
			}
			for _, col := range cols[2:4] {
				require.Equal(t, sqlmodel.TypeCategoryEnum, col.SQLType.Category)
				require.Equal(t, "pg_catalog", col.SQLType.Schema)
				require.Equal(t, []string{"catalogue"}, col.SQLType.EnumValues)
			}
			require.Equal(t, []string{"local"}, cols[4].SQLType.EnumValues)
			require.Equal(t, "app", cols[4].SQLType.Schema)
		})
	}
}

func TestAStoredIntegerIdentifierUsesOnlyVisibleDeclarations(t *testing.T) {
	t.Parallel()
	for _, engine := range []dialect.DialectPort{postgres.New(), timescaledb.New(), cockroachdb.New()} {
		t.Run(engine.Info().Name, func(t *testing.T) {
			t.Parallel()
			b := newCatalogueBuilder(engine, namespace.Default())
			const sql = `
CREATE SCHEMA app;
CREATE TYPE app."integer" AS ENUM ('local');
SET search_path TO public;
CREATE TABLE app.outside_path (x "integer");
SET search_path TO app, pg_catalog;
CREATE TABLE app.visible (x "integer");
SET search_path TO app, "$user", pg_catalog;
CREATE TABLE app.known_prefix (x "integer");
SET search_path TO "$user", app, pg_catalog;
CREATE TABLE app.role_first (x "integer", y app."integer");
SELECT set_config('search_path', 'public', false);
CREATE TABLE app.runtime_path (x "integer", y app."integer");
SET search_path TO app, pg_catalog;
ALTER TABLE app.outside_path ALTER COLUMN x TYPE "integer";
`
			require.Empty(t, applyMigration(t, b, "001_scopes.up.sql", sql, 0))
			tables := b.Catalogue().Schemas["app"].Tables
			require.Equal(t, []string{"local"}, tables["visible"].Columns[0].SQLType.EnumValues)
			require.Equal(t, []string{"local"}, tables["known_prefix"].Columns[0].SQLType.EnumValues)
			require.Equal(t, sqlmodel.TypeCategoryInteger, tables["role_first"].Columns[0].SQLType.Category)
			require.Equal(t, []string{"local"}, tables["role_first"].Columns[1].SQLType.EnumValues)
			require.Equal(t, []string{"local"}, tables["outside_path"].Columns[0].SQLType.EnumValues)
			require.Equal(t, sqlmodel.TypeCategoryInteger, tables["runtime_path"].Columns[0].SQLType.Category)
			require.Equal(t, []string{"local"}, tables["runtime_path"].Columns[1].SQLType.EnumValues)
		})
	}
}

func TestCockroachQualifiedIntegerRequiresTheNamedType(t *testing.T) {
	t.Parallel()
	builder := newCatalogueBuilder(cockroachdb.New(), namespace.Default())
	const setup = `CREATE SCHEMA app;
CREATE TYPE app."integer" AS ENUM ('local');
CREATE TYPE app."Integer" AS ENUM ('mixed');
CREATE SCHEMA "PG_CATALOG";
CREATE TYPE "PG_CATALOG"."integer" AS ENUM ('different schema');
SET search_path TO app, pg_catalog;
CREATE TABLE app.good (n INTEGER, physical pg_catalog.int4, local "integer", mixed app."Integer",
    other "PG_CATALOG"."integer", unclassified pg_catalog."Integer");`
	require.Empty(t, applyMigration(t, builder, "001_setup.sql", setup, 0))
	catalogue := builder.Catalogue()
	good := catalogue.LookupTable("app", "good")
	require.NotNil(t, good)
	require.Equal(t, "int8", good.Columns[0].SQLType.EngineName)
	require.Equal(t, "int4", good.Columns[1].SQLType.EngineName)
	require.Equal(t, []string{"local"}, good.Columns[2].SQLType.EnumValues)
	require.Equal(t, []string{"mixed"}, good.Columns[3].SQLType.EnumValues)
	require.Equal(t, []string{"different schema"}, good.Columns[4].SQLType.EnumValues)
	require.Equal(t, sqlmodel.TypeCategoryUnknown, good.Columns[5].SQLType.Category)
	require.Equal(t, "Integer", good.Columns[5].SQLType.EngineName)

	for _, statement := range []string{
		`CREATE TABLE app.bad (id INT PRIMARY KEY, x pg_catalog.integer);`,
		`CREATE TABLE app.bad (x pg_catalog."integer");`,
		`CREATE TABLE app.bad (x PG_CATALOG.INTEGER);`,
		`CREATE TABLE app.bad (x "pg_catalog"."integer"[]);`,
		`ALTER TABLE app.good ADD ok TEXT, ADD x pg_catalog."integer";`,
		`ALTER TABLE app.good ALTER COLUMN physical SET DATA TYPE pg_catalog.integer;`,
		`ALTER TABLE app.good ALTER COLUMN physical TYPE pg_catalog.integer[];`,
	} {
		problems := applyMigration(t, builder, "002_column.sql", statement, 1)
		require.Len(t, problems, 1, statement)
		require.Equal(t, diag.CodeUnknownObject, problems[0].Code)
		require.Contains(t, problems[0].Message, "type pg_catalog.integer does not exist")
		require.Nil(t, catalogue.LookupTable("app", "bad"))
		require.Nil(t, catalogue.FindColumn("app", "good", "x"))
		require.Nil(t, catalogue.FindColumn("app", "good", "ok"))
		require.Equal(t, "int4", catalogue.FindColumn("app", "good", "physical").SQLType.EngineName)
	}
	require.Empty(t, applyMigration(t, builder, "003_next.sql", "CREATE TABLE app.bad (x INTEGER);", 2))
	require.Equal(t, "int8", catalogue.FindColumn("app", "bad", "x").SQLType.EngineName)
}

func TestCockroachMissingColumnTypeRefusesTheWholeAlter(t *testing.T) {
	t.Parallel()
	builder := newCatalogueBuilder(cockroachdb.New(), namespace.Default())
	const migration = `CREATE TABLE b109_mixed (id INT4 PRIMARY KEY, x INT4);
ALTER TABLE b109_mixed ADD COLUMN valid INT4, ALTER COLUMN x TYPE pg_catalog.integer;
ALTER TABLE b109_mixed ALTER COLUMN x TYPE pg_catalog.integer, ADD COLUMN later INT4;
ALTER TABLE b109_mixed ADD COLUMN after_statement TEXT;`
	problems := applyMigration(t, builder, "001_mixed.sql", migration, 0)
	require.Len(t, problems, 2)
	for index, problem := range problems {
		require.Equal(t, diag.CodeUnknownObject, problem.Code)
		require.Contains(t, problem.Message, "type pg_catalog.integer does not exist")
		require.Equal(t, index+2, problem.Line)
	}
	table := builder.Catalogue().LookupTable("public", "b109_mixed")
	require.NotNil(t, table)
	names := make([]string, 0, len(table.Columns))
	for _, column := range table.Columns {
		names = append(names, column.Name)
	}
	require.Equal(t, []string{"id", "x", "after_statement"}, names)
	require.Equal(t, "int4", table.Columns[1].SQLType.EngineName)
}

func TestCockroachBindsAlterTypesAfterTheTableAndBeforeTheColumnGuard(t *testing.T) {
	t.Parallel()
	builder := newCatalogueBuilder(cockroachdb.New(), namespace.Default())
	const migration = `CREATE TABLE guarded (id INT4 PRIMARY KEY, x INT4);
ALTER TABLE guarded ADD valid INT4, ADD COLUMN IF NOT EXISTS x pg_catalog.integer;
ALTER TABLE IF EXISTS absent ADD valid INT4, ALTER COLUMN x TYPE pg_catalog.integer;
CREATE TABLE IF NOT EXISTS guarded (x pg_catalog.integer);
ALTER TABLE guarded ADD COLUMN IF NOT EXISTS x pg_catalog.integer;
CREATE TABLE guarded (x pg_catalog.integer);
ALTER TABLE guarded ADD COLUMN IF NOT EXISTS x INT4, ADD COLUMN good TEXT;`
	problems := applyMigration(t, builder, "001_guarded.sql", migration, 0)
	require.Len(t, problems, 3)
	require.Equal(t, []int{2, 5, 6}, []int{problems[0].Line, problems[1].Line, problems[2].Line})
	require.Equal(t, diag.CodeUnknownObject, problems[0].Code)
	require.Equal(t, diag.CodeUnknownObject, problems[1].Code)
	require.Equal(t, diag.CodeDuplicateObject, problems[2].Code)
	require.Nil(t, builder.Catalogue().LookupTable("public", "absent"))
	table := builder.Catalogue().LookupTable("public", "guarded")
	require.NotNil(t, table)
	require.Len(t, table.Columns, 3)
	require.Equal(t, "good", table.Columns[2].Name)
	require.Equal(t, "int4", table.Columns[1].SQLType.EngineName)
}

func TestCockroachQualifiedIntegerUsesAnExplicitDescriptor(t *testing.T) {
	t.Parallel()
	builder := newCatalogueBuilder(cockroachdb.New(), namespace.Default())

	enum := new(sqlmodel.Enum)
	enum.Schema, enum.Name, enum.Values = "pg_catalog", "integer", []string{"supplied"}
	builder.resolveSchema(enum.Schema).Enums[enum.Name] = enum
	const sql = `CREATE TABLE seen (a pg_catalog.integer, list pg_catalog."integer"[], keyword INTEGER);`
	require.Empty(t, applyMigration(t, builder, "001_supplied.sql", sql, 0))
	columns := builder.Catalogue().LookupTable("public", "seen").Columns
	for i := range columns[:2] {
		column := &columns[i]
		require.Equal(t, sqlmodel.TypeCategoryEnum, column.SQLType.Category)
		require.Equal(t, enum.Schema, column.SQLType.Schema)
		require.Equal(t, enum.Values, column.SQLType.EnumValues)
	}
	require.True(t, columns[1].IsArray)
	require.Equal(t, "int8", columns[2].SQLType.EngineName)
	const mixed = `ALTER TABLE seen ADD valid INT4, ALTER COLUMN keyword TYPE pg_catalog."integer";`
	require.Empty(t, applyMigration(t, builder, "002_supplied.sql", mixed, 1))
	changed := builder.Catalogue().LookupTable("public", "seen").Columns
	require.Len(t, changed, 5)
	require.Equal(t, "keyword", changed[2].Name)
	require.Equal(t, enum.Values, changed[2].SQLType.EnumValues)
	require.Equal(t, "rowid", changed[3].Name)
	require.True(t, changed[3].Hidden)
	require.Equal(t, "int8", changed[3].SQLType.EngineName)
	require.Equal(t, "valid", changed[4].Name)
	require.Equal(t, "int4", changed[4].SQLType.EngineName)

	registered := sqlmodel.NewSQLType(sqlmodel.TypeCategoryText, "integer")
	registered.Schema = "pg_catalog"
	engine := cockroachdb.New(postgres.Options.WithExtraTypes(map[string]sqlmodel.SQLType{"integer": registered}))
	custom := newCatalogueBuilder(engine, namespace.Default())
	require.Empty(t, applyMigration(t, custom, "001_registered.sql", "CREATE TABLE ext (x pg_catalog.integer);", 0))
	value := custom.Catalogue().FindColumn("public", "ext", "x").SQLType
	require.Equal(t, registered, value)
}

func TestQualifiedIntegerKeepsOtherDialectAndVersionRules(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		engine   dialect.DialectPort
		physical string
	}{
		{postgres.New(), "int4"},
		{timescaledb.New(), "int4"},
		{cockroachdb.New(postgres.Options.WithServerVersion("26.3")), "int8"},
		{cockroachdb.New(postgres.Options.WithServerVersion("26.4.1")), "int8"},
	} {
		info := tc.engine.Info()
		t.Run(info.Name+"-"+info.ServerVersion.String(), func(t *testing.T) {
			t.Parallel()
			builder := newCatalogueBuilder(tc.engine, namespace.Default())
			const sql = `CREATE TABLE alias_control (x pg_catalog.integer, y pg_catalog."integer");`
			require.Empty(t, applyMigration(t, builder, "001_control.sql", sql, 0))
			columns := builder.Catalogue().LookupTable("public", "alias_control").Columns
			for i := range columns[:2] {
				require.Equal(t, tc.physical, columns[i].SQLType.EngineName)
			}
		})
	}
}
