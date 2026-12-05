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
	"maps"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/diag"
	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/dialect/clickhouse"
	"seagull.sh/seagull/internal/dialect/cockroachdb"
	"seagull.sh/seagull/internal/dialect/duckdb"
	"seagull.sh/seagull/internal/dialect/mysql"
	"seagull.sh/seagull/internal/dialect/postgres"
	"seagull.sh/seagull/internal/dialect/sqlite"
	"seagull.sh/seagull/internal/dialect/timescaledb"
	"seagull.sh/seagull/internal/namespace"
	"seagull.sh/seagull/internal/sqlmodel"
)

func TestAKeyReplacingAHiddenKeyDropsTheHiddenColumn(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name        string
		replaces    bool
		hidden      bool
		newKey      []string
		wantColumns []string
	}{
		{name: "a hidden key replaced", replaces: true, hidden: true, newKey: []string{"a"}, wantColumns: []string{"a"}},
		{name: "a hidden key kept in the new key", replaces: true, hidden: true, newKey: []string{"rowid", "a"},
			wantColumns: []string{"a", "rowid"}},
		{name: "a visible key replaced", replaces: true, hidden: false, newKey: []string{"a"}, wantColumns: []string{"a", "rowid"}},
		{name: "a key the database did not supply", replaces: false, hidden: true, newKey: []string{"a"},
			wantColumns: []string{"a", "rowid"}},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			replaces := func(rules *dialect.DDLRules) { rules.AddedPrimaryKeyReplacesHidden = testCase.replaces }
			builder := newCatalogueBuilder(postgres.New(postgres.WithDDLRules(replaces)), namespace.Default())
			rowID := sqlmodel.NewColumn("rowid", sqlmodel.NewIntegerType("int8", 64, false), false)
			rowID.Hidden = testCase.hidden
			create := ast.NewSchemaChange(&ast.CreateTable{
				Table:           sqlmodel.TableName{Schema: "", Name: "events"},
				RelationStorage: ast.RelationStorage{PrimaryKey: []string{"rowid"}},
				Columns:         []sqlmodel.Column{sqlmodel.NewColumn("a", sqlmodel.NewSQLType(sqlmodel.TypeCategoryText, "text"), false), rowID},
			})
			require.NoError(t, builder.applyMutation(t.Context(), create))
			addKey := ast.NewSchemaChange(&ast.AddConstraint{AlterTableTarget: ast.AlterTable("", "events"), PrimaryKey: testCase.newKey})

			require.NoError(t, builder.applyMutation(t.Context(), addKey))

			table := builder.Catalogue().LookupTable("", "events")
			require.Equal(t, testCase.wantColumns, columnNamesOf(table.Columns))
			require.Equal(t, testCase.newKey, table.PrimaryKey)
		})
	}
}

func TestASequenceMutationChangesOnlyASequence(t *testing.T) {
	t.Parallel()

	sequenceMutation := func(kind ast.MutationKind, name, newName string, ifExists bool) *ast.SchemaChange {
		target := ast.AlteredRelation{
			AlterTableTarget: ast.AlterTableTarget{
				Table:    sqlmodel.TableName{Schema: "", Name: name},
				IfExists: ifExists,
				Only:     false,
			},
			TargetKind: ast.ObjectKindSequence,
		}
		if kind == ast.MutationAlterTableSetSchema {
			return ast.NewSchemaChange(&ast.MoveRelation{AlteredRelation: target, NewSchema: newName})
		}
		return ast.NewSchemaChange(&ast.RenameRelation{AlteredRelation: target, NewName: newName})
	}
	testCases := []struct {
		name          string
		mutation      *ast.SchemaChange
		wantErr       error
		wantTables    []string
		wantSequences map[string][]string
	}{
		{
			name:          "a rename naming a table",
			mutation:      sequenceMutation(ast.MutationAlterTableRenameTable, "items", "goods", false),
			wantErr:       errUnknownObject,
			wantTables:    []string{"items"},
			wantSequences: map[string][]string{"public": {"counter", "spare"}, "archive": nil},
		},
		{
			name:          "a rename naming a sequence",
			mutation:      sequenceMutation(ast.MutationAlterTableRenameTable, "counter", "tally", false),
			wantErr:       nil,
			wantTables:    []string{"items"},
			wantSequences: map[string][]string{"public": {"spare", "tally"}, "archive": nil},
		},
		{
			name:          "a rename onto another sequence",
			mutation:      sequenceMutation(ast.MutationAlterTableRenameTable, "counter", "spare", false),
			wantErr:       errDuplicateObject,
			wantTables:    []string{"items"},
			wantSequences: map[string][]string{"public": {"counter", "spare"}, "archive": nil},
		},
		{
			name:          "a move naming a table",
			mutation:      sequenceMutation(ast.MutationAlterTableSetSchema, "items", "archive", false),
			wantErr:       errUnknownObject,
			wantTables:    []string{"items"},
			wantSequences: map[string][]string{"public": {"counter", "spare"}, "archive": nil},
		},
		{
			name:          "a move naming a sequence",
			mutation:      sequenceMutation(ast.MutationAlterTableSetSchema, "counter", "archive", false),
			wantErr:       nil,
			wantTables:    []string{"items"},
			wantSequences: map[string][]string{"public": {"spare"}, "archive": {"counter"}},
		},
		{
			name:          "a rename written IF EXISTS naming a table",
			mutation:      sequenceMutation(ast.MutationAlterTableRenameTable, "items", "goods", true),
			wantErr:       nil,
			wantTables:    []string{"items"},
			wantSequences: map[string][]string{"public": {"counter", "spare"}, "archive": nil},
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			builder := newCatalogueBuilder(postgres.New(), namespace.Default())
			require.Empty(t, applyMigration(t, builder, "001.sql",
				"CREATE SCHEMA archive;\nCREATE TABLE items (id int);\nCREATE SEQUENCE counter;\nCREATE SEQUENCE spare;", 0))

			err := builder.applyMutation(t.Context(), testCase.mutation)

			if testCase.wantErr == nil {
				require.NoError(t, err)
			} else {
				require.ErrorIs(t, err, testCase.wantErr)
			}
			catalogue := builder.Catalogue()
			require.Equal(t, testCase.wantTables, schemaTableNames(catalogue, "public"))
			for schemaName, wantSequences := range testCase.wantSequences {
				require.Equal(t, wantSequences, schemaSequenceNames(catalogue, schemaName), "the sequences of %s", schemaName)
			}
		})
	}
}

func TestAlterSequenceNamingATableReportsAMissingSequence(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		statement string
	}{
		{name: "a rename", statement: "ALTER SEQUENCE items RENAME TO goods;"},
		{name: "a move", statement: "ALTER SEQUENCE items SET SCHEMA archive;"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			catalogue, diagnostics := replayPostgresMigrations(t,
				"CREATE SCHEMA archive;\nCREATE TABLE items (id int);\n"+testCase.statement)

			require.Len(t, diagnostics, 1)
			require.Equal(t, diag.CodeUnknownObject, diagnostics[0].Code)
			require.Equal(t, 3, diagnostics[0].Line)
			require.Contains(t, diagnostics[0].Message, "sequence items not found")
			require.Equal(t, []string{"items"}, schemaTableNames(catalogue, "public"))
			require.Empty(t, schemaTableNames(catalogue, "archive"))
		})
	}
}

func TestRenamingOrMovingATableOntoATakenNameIsRefused(t *testing.T) {
	t.Parallel()

	const setup = "CREATE SCHEMA archive;\nCREATE TABLE a (x int, y int);\nCREATE TABLE b (id int);\n" +
		"CREATE TABLE archive.c (id int);\nCREATE TABLE c (id int);\nCREATE VIEW v AS SELECT id FROM b;\n" +
		"CREATE SEQUENCE s1;\nCREATE SEQUENCE s2;\n"
	testCases := []struct {
		name        string
		statement   string
		wantCode    string
		wantMessage string
	}{
		{name: "a table renamed onto a table", statement: "ALTER TABLE a RENAME TO b;", wantCode: diag.CodeDuplicateObject,
			wantMessage: "relation public.b already exists"},
		{name: "a table renamed onto a view", statement: "ALTER TABLE a RENAME TO v;", wantCode: diag.CodeDuplicateObject,
			wantMessage: "relation public.v already exists"},
		{name: "a table moved onto a table", statement: "ALTER TABLE c SET SCHEMA archive;", wantCode: diag.CodeDuplicateObject,
			wantMessage: "relation archive.c already exists"},
		{name: "a sequence renamed onto a sequence", statement: "ALTER SEQUENCE s1 RENAME TO s2;",
			wantCode: diag.CodeDuplicateObject, wantMessage: "sequence public.s2 already exists"},
		{name: "a column renamed onto a column", statement: "ALTER TABLE a RENAME COLUMN x TO y;",
			wantCode: diag.CodeDuplicateObject, wantMessage: "column y already exists in table a"},
		{name: "a missing table renamed", statement: "ALTER TABLE missing RENAME TO d;", wantCode: diag.CodeUnknownObject,
			wantMessage: "table missing not found"},
		{name: "a missing column renamed", statement: "ALTER TABLE a RENAME COLUMN z TO w;", wantCode: diag.CodeUnknownObject,
			wantMessage: "column z not found in table a"},
		{name: "a column added twice", statement: "ALTER TABLE a ADD COLUMN x int;", wantCode: diag.CodeDuplicateObject,
			wantMessage: "column x already exists in table a"},
		{name: "a table created twice", statement: "CREATE TABLE b (id int);", wantCode: diag.CodeDuplicateObject,
			wantMessage: "table public.b already exists"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			catalogue, diagnostics := replayPostgresMigrations(t, setup+testCase.statement)

			require.Len(t, diagnostics, 1)
			require.Equal(t, testCase.wantCode, diagnostics[0].Code)
			require.Equal(t, 9, diagnostics[0].Line)
			require.Contains(t, diagnostics[0].Message, testCase.wantMessage)
			require.Equal(t, []string{"a", "b", "c"}, schemaTableNames(catalogue, "public"))
			require.Equal(t, []string{"c"}, schemaTableNames(catalogue, "archive"))
			require.Equal(t, []string{"x", "y"}, columnNamesOf(catalogue.LookupTable("public", "a").Columns))
			require.Equal(t, []string{"s1", "s2"}, schemaSequenceNames(catalogue, "public"))
		})
	}
}

func TestRenamingATableToItsOwnNameKeepsIt(t *testing.T) {
	t.Parallel()

	catalogue, diagnostics := replayPostgresMigrations(t, "CREATE TABLE a (x int);\nALTER TABLE a RENAME COLUMN x TO x;")

	require.Empty(t, diagnostics)
	require.Equal(t, []string{"x"}, columnNamesOf(catalogue.LookupTable("", "a").Columns))
}

func schemaSequenceNames(catalogue *sqlmodel.Catalogue, schemaName string) []string {
	schema := catalogue.Schemas[schemaName]
	if schema == nil || len(schema.Sequences) == 0 {
		return nil
	}
	return slices.Sorted(maps.Keys(schema.Sequences))
}

func TestATableCreatedFromAQueryTakesItsColumnsWithoutTheirSettings(t *testing.T) {
	t.Parallel()

	catalogue, diagnostics := replayPostgresMigrations(t,
		"CREATE TABLE users (id bigint NOT NULL, name text NOT NULL);\n"+
			"-- sgl.column(users.name, go_type: example.com/names.Name)",
		"CREATE TABLE copied AS SELECT id, name, upper(name) AS loud FROM users;")

	require.Empty(t, diagnosticMessages(diagnostics))
	copied := catalogue.LookupTable("", "copied")
	require.NotNil(t, copied)
	require.Equal(t, []string{"id", "name", "loud"}, columnNamesOf(copied.Columns))
	for index := range copied.Columns {
		column := &copied.Columns[index]
		require.True(t, column.Nullable, column.Name)
		require.Nil(t, column.Declaration, column.Name)
		require.Nil(t, column.NullableOverride, column.Name)
	}
	require.Equal(t, sqlmodel.TypeCategoryInteger, copied.Columns[0].SQLType.Category)
}

func TestACommentIsRecordedOnTheRelationOrColumnItNames(t *testing.T) {
	t.Parallel()

	catalogue, diagnostics := replayPostgresMigrations(t,
		"CREATE TABLE users (id bigint, name text);\nCREATE VIEW names AS SELECT name FROM users;",
		"COMMENT ON TABLE users IS 'people';\nCOMMENT ON COLUMN users.name IS 'what they are called';\n"+
			"COMMENT ON VIEW names IS 'just names';\nCOMMENT ON COLUMN names.name IS 'the name';")

	require.Empty(t, diagnosticMessages(diagnostics))
	users := catalogue.LookupTable("", "users")
	names := catalogue.LookupView("", "names")
	testCases := []struct {
		name string
		got  string
		want string
	}{
		{name: "a table", got: users.Comment, want: "people"},
		{name: "a table's column", got: users.Columns[1].Comment, want: "what they are called"},
		{name: "a view", got: names.Comment, want: "just names"},
		{name: "a view's column", got: names.Columns[0].Comment, want: "the name"},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			require.Equal(t, testCase.want, testCase.got)
		})
	}
}

func TestPostgresTypeCommentsKeepEnumArrayAndQuotedTypeNamesDistinct(t *testing.T) {
	t.Parallel()

	schema := replayMigrationsWith(t, postgres.New(), `
CREATE TYPE mood AS ENUM ('calm');
CREATE TYPE "mood[]" AS ENUM ('square');
CREATE TYPE "double precision" AS ENUM ('quoted');
COMMENT ON TYPE mood IS 'element';
COMMENT ON TYPE "mood[]" IS 'quoted brackets';
COMMENT ON TYPE "double precision" IS 'quoted words';
COMMENT ON TYPE mood[] IS 'array';
COMMENT ON TYPE public.mood[][] IS NULL;
COMMENT ON TYPE double precision IS 'built-in';
`).Schemas["public"]
	require.Equal(t, "element", schema.Enums["mood"].Comment)
	require.Equal(t, "quoted brackets", schema.Enums["mood[]"].Comment)
	require.Equal(t, "quoted words", schema.Enums["double precision"].Comment)
}

func TestPostgresTypeCommentsResolveKeywordsAndOrdinaryTypeNames(t *testing.T) {
	t.Parallel()

	catalogue := replayMigrationsWith(t, postgres.New(), `
CREATE SCHEMA reports;
CREATE TYPE reports."integer" AS ENUM ('keyword');
CREATE TYPE reports.int4 AS ENUM ('native');
CREATE TYPE reports."boolean" AS ENUM ('quoted');
CREATE TYPE reports.serial AS ENUM ('column shorthand');
CREATE TYPE reports.citext AS ENUM ('extension spelling');
COMMENT ON TYPE reports."integer" IS 'qualified';
COMMENT ON TYPE reports.int4 IS 'qualified';
SET search_path TO reports, pg_catalog;
COMMENT ON TYPE integer IS 'SQL keyword';
COMMENT ON TYPE int4 IS 'first visible';
COMMENT ON TYPE "boolean" IS 'quoted identifier';
SET search_path TO pg_catalog, reports;
COMMENT ON TYPE int4 IS 'explicit system first';
SET search_path TO reports;
COMMENT ON TYPE int4 IS 'implicit system first';
COMMENT ON TYPE serial IS 'user type';
COMMENT ON TYPE citext IS 'user type';
`)
	enums := catalogue.Schemas["reports"].Enums
	require.Equal(t, "qualified", enums["integer"].Comment)
	require.Equal(t, "first visible", enums["int4"].Comment)
	require.Equal(t, "quoted identifier", enums["boolean"].Comment)
	require.Equal(t, "user type", enums["serial"].Comment)
	require.Equal(t, "user type", enums["citext"].Comment)
}

func TestPostgresJSONTypeKeywordFromVersion17(t *testing.T) {
	t.Parallel()

	const migration = `
CREATE SCHEMA reports;
CREATE TYPE reports."json" AS ENUM ('user');
COMMENT ON TYPE reports."json" IS 'before';
SET search_path TO reports, pg_catalog;
COMMENT ON TYPE json IS 'selected';
`
	for _, tc := range []struct{ version, want string }{
		{"15", "selected"}, {"16", "selected"}, {"17", "before"}, {"18", "before"},
	} {
		t.Run(tc.version, func(t *testing.T) {
			t.Parallel()

			catalogue := replayMigrationsWith(t, postgres.New(postgres.Options.WithServerVersion(tc.version)), migration)
			require.Equal(t, tc.want, catalogue.Schemas["reports"].Enums["json"].Comment)
		})
	}
}

func TestCockroachTypeCommentsSelectTheFirstVisibleUserType(t *testing.T) {
	t.Parallel()

	catalogue := replayMigrationsWith(t, cockroachdb.New(), `
CREATE SCHEMA first;
CREATE SCHEMA second;
CREATE TYPE first.int4 AS ENUM ('first');
CREATE TYPE second.int4 AS ENUM ('second');
SET search_path TO second, first, pg_catalog;
COMMENT ON TYPE int4 IS 'second';
SET search_path TO first, pg_catalog, second;
COMMENT ON TYPE "int4" IS 'first';
`)
	require.Equal(t, "first", catalogue.Schemas["first"].Enums["int4"].Comment)
	require.Equal(t, "second", catalogue.Schemas["second"].Enums["int4"].Comment)
}

func TestCockroachEnumArrayNamesFollowDeclarationOrderAndRename(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name, first, second string
		duplicate           bool
	}{
		{"a generated array keeps its name", "mood", "_mood", true},
		{"two enums own separate arrays", "_mood", "mood", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			b := newCatalogueBuilder(cockroachdb.New(), namespace.Default())
			setup := "CREATE SCHEMA names; CREATE TYPE names." + test.first + " AS ENUM ('first');"
			require.Empty(t, applyMigration(t, b, "001_setup.up.sql", setup, 0))
			create := "CREATE TYPE names." + test.second + " AS ENUM ('second');"
			diagnostics := applyMigration(t, b, "002_enum.up.sql", create, 1)
			enums := b.Catalogue().Schemas["names"].Enums
			refusedArray := func(name string) {
				t.Helper()
				comment := "COMMENT ON TYPE names." + name + " IS 'protected';"
				result := applyMigration(t, b, "003_array.up.sql", comment, 2)
				require.Len(t, result, 1)
				require.Equal(t, diag.CodeParseError, result[0].Code)
				require.Equal(t, "cannot modify implicit array type names."+name, result[0].Message)
			}
			if test.duplicate {
				require.Len(t, diagnostics, 1)
				require.Equal(t, diag.CodeDuplicateObject, diagnostics[0].Code)
				require.Len(t, enums, 1)
				refusedArray("_mood")
			} else {
				require.Empty(t, diagnostics)
				require.NotNil(t, enums["mood"].Array)
				require.Equal(t, "___mood", enums["mood"].Array.Name)
				require.Empty(t, applyMigration(t, b, "003_explicit.up.sql", "COMMENT ON TYPE names._mood IS 'explicit';", 2))
				refusedArray("__mood")
				refusedArray("___mood")
			}
			require.Empty(t, applyMigration(t, b, "004_rename.up.sql", `COMMENT ON TYPE names.mood IS 'original';
ALTER TYPE names.mood RENAME TO renamed;`, 3))
			require.Nil(t, enums["mood"])
			require.Equal(t, "original", enums["renamed"].Comment)
			refusedArray("_renamed")
			if !test.duplicate {
				require.Equal(t, "explicit", enums["_mood"].Comment)
				refusedArray("__mood")
			}

			require.Empty(t, applyMigration(t, b, "005_external.up.sql", "COMMENT ON TYPE names.___mood IS 'external';", 4))
		})
	}
}

func TestRenameEnumOntoAnotherEnumsArray(t *testing.T) {
	t.Parallel()
	for _, engine := range []dialect.DialectPort{postgres.New(), timescaledb.New(), cockroachdb.New()} {
		t.Run(engine.Info().Name, func(t *testing.T) {
			t.Parallel()
			b := newCatalogueBuilder(engine, namespace.Default())
			const setup = `CREATE SCHEMA names;
CREATE TYPE names.cedar AS ENUM ('cedar');
CREATE TYPE names.pine AS ENUM ('pine');
COMMENT ON TYPE names.cedar IS 'incumbent';
COMMENT ON TYPE names.pine IS 'moving';`
			require.Empty(t, applyMigration(t, b, "001_create.up.sql", setup, 0))
			const rename = "ALTER TYPE names.pine RENAME TO _cedar;"
			result := applyMigration(t, b, "002_rename.up.sql", rename, 1)
			enums := b.Catalogue().Schemas["names"].Enums
			require.Equal(t, "incumbent", enums["cedar"].Comment)
			if engine.Info().Name == "cockroachdb" {
				require.Len(t, result, 1)
				require.Equal(t, diag.CodeDuplicateObject, result[0].Code)
				require.Equal(t, "moving", enums["pine"].Comment)
				require.Nil(t, enums["_cedar"])
				return
			}
			require.Empty(t, result)
			require.Nil(t, enums["pine"])
			require.Equal(t, "moving", enums["_cedar"].Comment)
			require.NotNil(t, enums["cedar"].Array)
			require.NotNil(t, enums["_cedar"].Array)
			require.Equal(t, "__cedar", enums["cedar"].Array.Name)
			require.Equal(t, "__cedar_1", enums["_cedar"].Array.Name)
		})
	}
}

func TestSystemInt4ArrayCommentFollowsTheFirstVisibleType(t *testing.T) {
	t.Parallel()
	for _, engine := range []dialect.DialectPort{postgres.New(), timescaledb.New(), cockroachdb.New()} {
		t.Run(engine.Info().Name, func(t *testing.T) {
			t.Parallel()
			builder := newCatalogueBuilder(engine, namespace.Default())
			const setup = `CREATE SCHEMA names;
CREATE TYPE names._int4 AS ENUM ('lower');
CREATE TYPE names."_Int4" AS ENUM ('mixed');
COMMENT ON TYPE names._int4 IS 'local';`
			require.Empty(t, applyMigration(t, builder, "001_setup.up.sql", setup, 0))
			enums := builder.Catalogue().Schemas["names"].Enums
			system := func(ddl string) {
				t.Helper()
				issues := applyMigration(t, builder, "002_system.up.sql", ddl, 1)
				if engine.Info().Name == "cockroachdb" {
					require.Len(t, issues, 1)
					require.Equal(t, diag.CodeParseError, issues[0].Code)
					require.Contains(t, issues[0].Message, "cannot modify implicit array type pg_catalog._int4")
					require.Equal(t, 17, issues[0].Column)
				} else {
					require.Empty(t, issues)
				}
			}
			system("COMMENT ON TYPE pg_catalog._int4 IS 'system';")
			system("COMMENT ON TYPE _int4 IS 'implicit system';")
			require.Equal(t, "local", enums["_int4"].Comment)
			const first = `SET search_path = names, pg_catalog;
COMMENT ON TYPE _int4 IS 'user first';
COMMENT ON TYPE "_Int4" IS 'mixed';`
			require.Empty(t, applyMigration(t, builder, "003_user.up.sql", first, 2))
			require.Equal(t, "user first", enums["_int4"].Comment)
			require.Equal(t, "mixed", enums["_Int4"].Comment)
			require.Empty(t, applyMigration(t, builder, "004_path.up.sql", "SET search_path = pg_catalog, names;", 3))
			system(`COMMENT ON TYPE "_int4" IS 'system first';`)
			require.Equal(t, "user first", enums["_int4"].Comment)
			require.Empty(t, applyMigration(t, builder, "005_mixed.up.sql", `COMMENT ON TYPE "_Int4" IS 'mixed again';`, 4))
			require.Equal(t, "mixed again", enums["_Int4"].Comment)
		})
	}
}

func TestSystemArrayCommentDependsOnlyOnThePathBeforeItsOwner(t *testing.T) {
	t.Parallel()
	for _, engine := range []dialect.DialectPort{postgres.New(), timescaledb.New(), cockroachdb.New()} {
		t.Run(engine.Info().Name, func(t *testing.T) {
			t.Parallel()
			builder := newCatalogueBuilder(engine, namespace.Default())
			const setup = "CREATE SCHEMA names; CREATE TYPE names._int4 AS ENUM ('local');"
			require.Empty(t, applyMigration(t, builder, "001_setup.up.sql", setup, 0))
			enum := builder.Catalogue().Schemas["names"].Enums["_int4"]
			system := ""
			if engine.Info().Name == "cockroachdb" {
				system = diag.CodeParseError
			}
			for _, test := range []struct{ path, code, write, want string }{
				{`SET search_path TO names, "$user", pg_catalog`, "", "local", "local"},
				{`SET search_path TO "$user", pg_catalog, names`, diag.CodePartlyAnalysed, "role", "local"},
				{`SET search_path TO pg_catalog, "$user", names`, system, "system", "local"},
				{`SET search_path TO "$user", names`, system, "implicit", "local"},
				{"SET search_path TO names, pg_catalog; SELECT set_config('search_path','pg_catalog,names',false)", diag.CodePartlyAnalysed, "runtime", "local"},
				{"SET search_path TO names, pg_catalog", "", "resolved", "resolved"},
			} {
				require.Empty(t, applyMigration(t, builder, "002_path.up.sql", test.path+";", 1))
				found := applyMigration(t, builder, "003_comment.up.sql", "COMMENT ON TYPE _int4 IS '"+test.write+"';", 2)
				if test.code == "" {
					require.Empty(t, found, test.path)
				} else {
					require.Len(t, found, 1, test.path)
					require.Equal(t, test.code, found[0].Code, test.path)
				}
				require.Equal(t, test.want, enum.Comment, test.path)
			}
		})
	}
}

func TestDatabaseQualifiedTypeCommentPreservesTheLocalEnum(t *testing.T) {
	t.Parallel()

	for _, engine := range []dialect.DialectPort{postgres.New(), timescaledb.New(), cockroachdb.New(), duckdb.New()} {
		t.Run(engine.Info().Name, func(t *testing.T) {
			t.Parallel()

			builder := newCatalogueBuilder(engine, namespace.Default())
			setup := "CREATE SCHEMA inventory; CREATE TYPE inventory.mood AS ENUM ('calm'); " +
				"COMMENT ON TYPE inventory.mood IS 'local marker';"
			require.Empty(t, applyMigration(t, builder, "001_schema.up.sql", setup, 0))
			targets := []string{`"other.db" . inventory . "mood"`}
			if engine.Info().Name == "postgres" || engine.Info().Name == "timescaledb" {
				targets = append(targets, "project.inventory.mood", "project.inventory.mood [2] []", "project.inventory.mood ARRAY[3]")
			}
			for _, target := range targets {
				diagnostics := applyMigration(t, builder, "002_comment.up.sql", "COMMENT ON TYPE "+target+" IS NULL;", 1)
				require.Equal(t, "local marker", builder.Catalogue().Schemas["inventory"].Enums["mood"].Comment, target)
				require.Len(t, diagnostics, 1, target)
				require.Equal(t, diag.CodePartlyAnalysed, diagnostics[0].Code, target)
				require.Contains(t, diagnostics[0].Message, target)
				require.Equal(t, len("COMMENT ON TYPE ")+1, diagnostics[0].Column)
				require.Equal(t, diagnostics[0].Column+len(target), diagnostics[0].EndColumn)
			}

			require.Empty(t, applyMigration(t, builder, "003_local.up.sql", "COMMENT ON TYPE inventory.mood IS 'changed locally';", 2))
			require.Equal(t, "changed locally", builder.Catalogue().Schemas["inventory"].Enums["mood"].Comment)
		})
	}
}

func TestACommentOnAMissingRelationOrColumnIsRefused(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		engine    dialect.DialectPort
		name      string
		migration string
		want      []string
	}{
		{
			name:   "PostgreSQL refuses a missing table, view or column, and a table or view of the other kind",
			engine: postgres.New(),
			migration: "CREATE TABLE users (id bigint, name text);\nCREATE VIEW names AS SELECT name FROM users;\n" +
				"COMMENT ON TABLE missing IS 'nothing';\nCOMMENT ON VIEW missing IS 'nothing';\n" +
				"COMMENT ON COLUMN missing.name IS 'nothing';\nCOMMENT ON COLUMN users.missing IS 'nothing';\n" +
				"COMMENT ON TABLE names IS 'a view';\nCOMMENT ON VIEW users IS 'a table';\n" +
				"COMMENT ON COLUMN names.name IS 'a view column';",
			want: []string{
				"table missing not found in schema public", "view missing not found in schema public",
				"table missing not found in schema public", "column missing not found in table users",
				"table names not found in schema public", "view users not found in schema public",
			},
		},
		{
			name:   "PostgreSQL takes a column comment on a field of a composite type",
			engine: postgres.New(),
			migration: "CREATE TYPE pair AS (left_side integer, right_side integer);\n" +
				"COMMENT ON COLUMN pair.left_side IS 'the left';\nCOMMENT ON COLUMN pair.missing IS 'nothing';",
			want: []string{"column missing not found in table pair"},
		},
		{
			name:   "CockroachDB refuses a column comment on a view",
			engine: cockroachdb.New(),
			migration: "CREATE TABLE users (id INT8, name STRING);\nCREATE VIEW names AS SELECT name FROM users;\n" +
				"COMMENT ON COLUMN users.name IS 'a table column';\nCOMMENT ON COLUMN names.name IS 'a view column';",
			want: []string{"table names not found in schema public"},
		},
		{
			name:   "DuckDB refuses a missing relation or column and takes a table and a view by either kind",
			engine: duckdb.New(),
			migration: "CREATE TABLE users (id BIGINT, name VARCHAR);\nCREATE VIEW names AS SELECT name FROM users;\n" +
				"COMMENT ON TABLE names IS 'a view';\nCOMMENT ON VIEW users IS 'a table';\n" +
				"COMMENT ON TABLE missing IS 'nothing';\nCOMMENT ON COLUMN users.missing IS 'nothing';",
			want: []string{"table missing not found in schema main", "column missing not found in table users"},
		},
		{
			name:   "MySQL refuses a table comment on a missing table or a view",
			engine: mysql.New(),
			migration: "CREATE TABLE users (id BIGINT, name TEXT);\nCREATE VIEW names AS SELECT name FROM users;\n" +
				"ALTER TABLE users ENGINE = InnoDB COMMENT = 'people';\nALTER TABLE missing COMMENT = 'nothing';\n" +
				"ALTER TABLE names COMMENT = 'a view';",
			want: []string{"table missing not found in schema ", "table names not found in schema "},
		},
		{
			name:   "PostgreSQL comments with COMMENT ON MATERIALIZED VIEW only on a materialized view",
			engine: postgres.New(),
			migration: "CREATE TABLE users (id bigint, name text);\nCREATE MATERIALIZED VIEW counted AS SELECT count(*) AS n FROM users;\n" +
				"CREATE VIEW names AS SELECT name FROM users;\nCOMMENT ON MATERIALIZED VIEW counted IS 'a materialized view';\n" +
				"COMMENT ON MATERIALIZED VIEW names IS 'a view';\nCOMMENT ON MATERIALIZED VIEW users IS 'a table';",
			want: []string{"materialized view names not found in schema public", "materialized view users not found in schema public"},
		},
		{
			name:   "TimescaleDB comments on a continuous aggregate as on a view",
			engine: timescaledb.New(),
			migration: "CREATE TABLE readings (taken timestamptz NOT NULL, reading int);\n" +
				"CREATE MATERIALIZED VIEW daily WITH (timescaledb.continuous) AS SELECT time_bucket('1 day', taken) AS day, sum(reading) AS total " +
				"FROM readings GROUP BY 1 WITH NO DATA;\nCOMMENT ON VIEW daily IS 'a continuous aggregate';\n" +
				"COMMENT ON MATERIALIZED VIEW daily IS 'a continuous aggregate';",
			want: []string{"materialized view daily not found in schema public"},
		},
		{
			name:   "CockroachDB has no COMMENT ON MATERIALIZED VIEW",
			engine: cockroachdb.New(),
			migration: "CREATE TABLE users (id INT8, name STRING);\nCREATE MATERIALIZED VIEW counted AS SELECT count(*) AS n FROM users;\n" +
				"COMMENT ON VIEW counted IS 'a materialized view';\nCOMMENT ON MATERIALIZED VIEW counted IS 'a materialized view';",
			want: []string{"failed to interpret DDL: post-parse hook 2: syntax error near \"MATERIALIZED\": CockroachDB has no COMMENT ON " +
				"MATERIALIZED VIEW; comment on a materialized view with COMMENT ON VIEW"},
		},
		{
			name:   "PostgreSQL refuses a comment on a missing schema or a function that is neither built in nor created",
			engine: postgres.New(),
			migration: "CREATE SCHEMA app;\nCREATE FUNCTION app.answer() RETURNS int LANGUAGE sql AS 'SELECT 42';\n" +
				"COMMENT ON SCHEMA app IS 'the app';\nCOMMENT ON SCHEMA public IS 'the default';\nCOMMENT ON SCHEMA pg_catalog IS 'the system';\n" +
				"COMMENT ON SCHEMA missing IS 'nothing';\nCOMMENT ON FUNCTION app.answer() IS 'the answer';\n" +
				"COMMENT ON FUNCTION lower(text) IS 'built in';\nCOMMENT ON FUNCTION missing() IS 'nothing';\n" +
				"COMMENT ON FUNCTION answer IS 'not on the search path';",
			want: []string{
				"schema missing not found", "function missing not found in schema public", "function answer not found in schema public",
			},
		},
		{
			name:   "CockroachDB refuses a comment on a missing schema or function",
			engine: cockroachdb.New(),
			migration: "CREATE FUNCTION answer() RETURNS INT LANGUAGE SQL AS 'SELECT 42';\nCOMMENT ON FUNCTION answer IS 'the answer';\n" +
				"COMMENT ON SCHEMA missing IS 'nothing';\nCOMMENT ON FUNCTION missing() IS 'nothing';",
			want: []string{"schema missing not found", "function missing not found in schema public"},
		},
		{
			name:   "DuckDB refuses a comment on a missing or built-in function or macro",
			engine: duckdb.New(),
			migration: "CREATE MACRO add_one(x) AS x + 1;\nCREATE MACRO numbers() AS TABLE SELECT 1 AS n;\n" +
				"COMMENT ON MACRO add_one IS 'adds one';\nCOMMENT ON MACRO TABLE numbers IS 'numbers';\n" +
				"COMMENT ON FUNCTION missing IS 'nothing';\nCOMMENT ON FUNCTION lower IS 'built in';",
			want: []string{"function missing not found in schema main", "function lower not found in schema main"},
		},
		{
			name:   "ClickHouse refuses a column comment on a missing table or column unless it says IF EXISTS",
			engine: clickhouse.New(),
			migration: "CREATE TABLE users (id Int64, name String) ENGINE = MergeTree ORDER BY id;\n" +
				"ALTER TABLE users COMMENT COLUMN name 'what they are called', MODIFY COMMENT 'people';\n" +
				"ALTER TABLE users COMMENT COLUMN IF EXISTS missing 'nothing';\n" +
				"ALTER TABLE users COMMENT COLUMN missing 'nothing';\nALTER TABLE missing MODIFY COMMENT 'nothing';",
			want: []string{"column missing not found in table users", "table missing not found in schema default"},
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			builder := newCatalogueBuilder(testCase.engine, namespace.Default())
			diagnostics := applyMigration(t, builder, "migration.sql", testCase.migration, 0)

			require.Equal(t, testCase.want, diagnosticMessages(diagnostics))
		})
	}
}

func TestDroppingAColumnThatIsMissingIsReported(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name        string
		statement   string
		wantCode    string
		wantColumns []string
	}{
		{name: "a missing column", statement: "ALTER TABLE items DROP COLUMN missing;", wantCode: diag.CodeUnknownObject,
			wantColumns: []string{"id", "name"}},
		{name: "a missing column written IF EXISTS", statement: "ALTER TABLE items DROP COLUMN IF EXISTS missing;",
			wantColumns: []string{"id", "name"}},
		{name: "a column that is there", statement: "ALTER TABLE items DROP COLUMN name;", wantColumns: []string{"id"}},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			catalogue, diagnostics := replayPostgresMigrations(t, "CREATE TABLE items (id int, name text);\n"+testCase.statement)

			if testCase.wantCode == "" {
				require.Empty(t, diagnostics)
			} else {
				require.Len(t, diagnostics, 1)
				require.Equal(t, testCase.wantCode, diagnostics[0].Code)
				require.Equal(t, 2, diagnostics[0].Line)
				require.Contains(t, diagnostics[0].Message, "column missing not found in table items")
			}
			var columns []string
			for _, column := range catalogue.Schemas["public"].Tables["items"].Columns {
				columns = append(columns, column.Name)
			}
			require.Equal(t, testCase.wantColumns, columns)
		})
	}
}

func TestDroppingAMissingObjectIsReportedUnlessTheStatementSaysIfExists(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name        string
		statement   string
		wantMessage string
	}{
		{name: "a missing table", statement: "DROP TABLE missing;", wantMessage: "table missing not found"},
		{name: "a missing table written IF EXISTS", statement: "DROP TABLE IF EXISTS missing;"},
		{name: "a missing sequence", statement: "DROP SEQUENCE missing;", wantMessage: "sequence missing not found"},
		{name: "a missing sequence written IF EXISTS", statement: "DROP SEQUENCE IF EXISTS missing;"},
		{name: "a missing view", statement: "DROP VIEW missing;", wantMessage: "view missing not found"},
		{name: "a missing view written IF EXISTS", statement: "DROP VIEW IF EXISTS missing;"},
		{name: "a missing type", statement: "DROP TYPE missing;", wantMessage: "type missing not found"},
		{name: "a missing type written IF EXISTS", statement: "DROP TYPE IF EXISTS missing;"},
		{name: "a missing function", statement: "DROP FUNCTION missing();", wantMessage: "function missing not found"},
		{name: "a missing function written IF EXISTS", statement: "DROP FUNCTION IF EXISTS missing();"},
		{name: "an overload taking an enum", statement: "DROP FUNCTION cheer(mood);"},
		{name: "a table that is there", statement: "DROP TABLE items;"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			_, diagnostics := replayPostgresMigrations(t, "CREATE TABLE items (id int);\n"+
				"CREATE TYPE mood AS ENUM ('happy');\n"+
				"CREATE FUNCTION cheer(m mood) RETURNS int LANGUAGE sql AS $$ SELECT 1 $$;\n"+testCase.statement)

			if testCase.wantMessage == "" {
				require.Empty(t, diagnostics)
				return
			}
			require.Len(t, diagnostics, 1)
			require.Equal(t, diag.CodeUnknownObject, diagnostics[0].Code)
			require.Equal(t, diag.SeverityError, diagnostics[0].Severity)
			require.Equal(t, 4, diagnostics[0].Line)
			require.Contains(t, diagnostics[0].Message, testCase.wantMessage)
		})
	}
}

func TestCreateIndexOnAMissingRelationIsRefused(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		engine    dialect.DialectPort
		name      string
		migration string
	}{
		{
			name:   "postgres, indexing the table under another dialect's name",
			engine: postgres.New(),
			migration: "CREATE TABLE orchestrator_tasks (id text, execute_at bigint, status text);\n" +
				"CREATE INDEX IF NOT EXISTS idx_tasks_pending_dispatch ON tasks (execute_at, id) WHERE status IN ('PENDING');",
		},
		{
			name:      "sqlite",
			engine:    sqlite.New(),
			migration: "CREATE TABLE orchestrator_tasks (id text, execute_at integer);\nCREATE INDEX idx_tasks ON tasks (execute_at);",
		},
		{
			name:      "duckdb",
			engine:    duckdb.New(),
			migration: "CREATE TABLE orchestrator_tasks (id text, execute_at bigint);\nCREATE INDEX idx_tasks ON tasks (execute_at);",
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			builder := newCatalogueBuilder(testCase.engine, namespace.Default())
			diagnostics := applyMigration(t, builder, "migration.sql", testCase.migration, 0)

			require.Len(t, diagnostics, 1)
			require.Equal(t, diag.CodeUnknownObject, diagnostics[0].Code)
			require.Equal(t, 2, diagnostics[0].Line)
			require.Contains(t, diagnostics[0].Message, "tasks not found")
			require.NotNil(t, builder.Catalogue().LookupTable("", "orchestrator_tasks"), "the table itself is still built")
		})
	}
}

func TestCreateIndexOnAMaterialisedViewIsAccepted(t *testing.T) {
	t.Parallel()

	_, diagnostics := replayPostgresMigrations(t,
		"CREATE TABLE orders (id int, total numeric);\n"+
			"CREATE MATERIALIZED VIEW order_totals AS SELECT id, total FROM orders;\n"+
			"CREATE UNIQUE INDEX idx_order_totals_id ON order_totals (id);")

	require.Empty(t, diagnostics)
}

func TestSettingAColumnDefaultChangesOnlyTheDefault(t *testing.T) {
	t.Parallel()

	builder, _ := setupBuilderWithTable("items", sqlmodel.Column{Name: "id", Nullable: true}, sqlmodel.Column{Name: "label"})
	table := builder.Catalogue().LookupTable("public", "items")

	set := ast.NewSchemaChange(&ast.AlterColumn{
		AlterTableTarget: ast.AlterTable("public", "items"),
		Column:           "id",
		Action:           ast.SetDefault(true),
	})
	require.NoError(t, builder.applyMutation(t.Context(), set))
	require.True(t, table.Columns[0].HasDefault)
	require.True(t, table.Columns[0].Nullable)

	dropped := ast.NewSchemaChange(&ast.AlterColumn{
		AlterTableTarget: ast.AlterTable("public", "items"),
		Column:           "id",
		Action:           ast.SetDefault(false),
	})
	require.NoError(t, builder.applyMutation(t.Context(), dropped))
	require.False(t, table.Columns[0].HasDefault)

	missing := ast.NewSchemaChange(&ast.AlterColumn{
		AlterTableTarget: ast.AlterTable("public", "items"),
		Column:           "absent",
		Action:           ast.SetDefault(true),
	})
	require.Error(t, builder.applyMutation(t.Context(), missing))
}

func TestRedefiningAColumnKeepsWhatTheNewDefinitionLeavesOut(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name    string
		altered sqlmodel.Column
		want    sqlmodel.Column
	}{
		{
			name:    "an unstated comment and default are kept",
			altered: sqlmodel.Column{Name: "id"},
			want:    sqlmodel.Column{Name: "id", Comment: "the key", HasDefault: true},
		},
		{
			name:    "a stated default replaces the old one but the comment is kept",
			altered: sqlmodel.Column{Name: "id", HasDefault: true},
			want:    sqlmodel.Column{Name: "id", Comment: "the key", HasDefault: true},
		},
		{
			name:    "a stated comment is kept as written",
			altered: sqlmodel.Column{Name: "id", Comment: "new"},
			want:    sqlmodel.Column{Name: "id", Comment: "new", HasDefault: true},
		},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			altered := testCase.altered
			keepUnstated(&altered, &sqlmodel.Column{Name: "id", Comment: "the key", HasDefault: true})

			require.Equal(t, testCase.want, altered)
		})
	}
}
