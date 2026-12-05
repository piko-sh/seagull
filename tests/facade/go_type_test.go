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
	"log/slog"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_postgres"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_sqlite"
	"seagull.sh/seagull/sdk/emit"
	"seagull.sh/seagull/sdk/emit/emit_driver_databasesql"
	"seagull.sh/seagull/sdk/emit/emit_driver_pgx"
)

type goTypeSource struct {
	name     string
	build    func(goType string) (fstest.MapFS, []seagull.Option)
	wantFile string
	wantLine int
}

var goTypeSources = []goTypeSource{
	{
		name: "migration column directive",
		build: func(goType string) (fstest.MapFS, []seagull.Option) {
			project := tasksProject()
			project["db/migrations/0002_notes.up.sql"] = &fstest.MapFile{Data: []byte(
				"CREATE TABLE notes (id INTEGER PRIMARY KEY, body TEXT NOT NULL);\n" +
					"-- sgl.column(notes.body, go_type: \"" + goType + "\")\n")}
			project["db/queries/notes.sql"] = &fstest.MapFile{Data: []byte(
				"-- sgl.query(ListNotes, many)\nSELECT id, body FROM notes;\n")}
			return project, nil
		},
		wantFile: "0002_notes.up.sql",
		wantLine: 2,
	},
	{
		name: "query column directive",
		build: func(goType string) (fstest.MapFS, []seagull.Option) {
			project := tasksProject()
			project["db/queries/titles.sql"] = &fstest.MapFile{Data: []byte(
				"-- sgl.query(ListTitles, many)\n-- sgl.column(title, go_type: \"" + goType + "\")\nSELECT id, title FROM tasks;\n")}
			return project, nil
		},
		wantFile: "titles.sql",
		wantLine: 2,
	},
	{
		name: "column type override",
		build: func(goType string) (fstest.MapFS, []seagull.Option) {
			goPackage, goName := splitGoType(goType)
			return tasksProject(), []seagull.Option{seagull.WithTypeOverrides(
				seagull.TypeOverride{Column: "tasks.title", GoPackage: goPackage, GoName: goName},
			)}
		},
	},
	{
		name: "SQL type override",
		build: func(goType string) (fstest.MapFS, []seagull.Option) {
			goPackage, goName := splitGoType(goType)
			return tasksProject(), []seagull.Option{seagull.WithTypeOverrides(
				seagull.TypeOverride{SQLTypeName: "text", GoPackage: goPackage, GoName: goName},
			)}
		},
	},
}

var arrayOverrideProject = fstest.MapFS{
	"db/migrations/0001_items.up.sql": &fstest.MapFile{Data: []byte(
		"CREATE TABLE items (id BIGINT PRIMARY KEY, amounts numeric[] NOT NULL, tags text[]);\n")},
	"db/queries/items.sql": &fstest.MapFile{Data: []byte(
		"-- sgl.query(GetItem, one)\nSELECT * FROM items WHERE id = $1;\n\n" +
			"-- sgl.query(SetAmounts, exec)\nUPDATE items SET amounts = $1 WHERE id = $2;\n\n" +
			"-- sgl.query(GetTags, one)\n-- sgl.column(tags, go_type: \"[]*string\")\nSELECT tags FROM items WHERE id = $1;\n")},
}

var quantifiedOverrideProject = fstest.MapFS{
	"db/migrations/0001_items.up.sql": &fstest.MapFile{Data: []byte(
		"CREATE TABLE items (id BIGINT PRIMARY KEY, code TEXT NOT NULL);\n")},
	"db/queries/items.sql": &fstest.MapFile{Data: []byte(
		"-- sgl.query(ItemsWithCodes, many)\nSELECT id FROM items WHERE code = ANY($1);\n\n" +
			"-- sgl.query(ItemsWithoutCodes, many)\nSELECT id FROM items WHERE code <> ALL($1::text[]);\n\n" +
			"-- sgl.query(ItemWithCode, one)\nSELECT id FROM items WHERE code = $1;\n")},
}

func splitGoType(goType string) (string, string) {
	head, arguments := goType, ""
	if before, after, found := strings.Cut(goType, "["); found && before != "" && strings.HasSuffix(goType, "]") {
		head, arguments = before, "["+after
	}
	goPackage, goName, qualified := strings.CutLast(head, ".")
	if !qualified {
		return "", goType
	}
	return goPackage, goName + arguments
}

func requireUnusableGoType(t *testing.T, diagnostics []seagull.SourceError, source goTypeSource, goType string) {
	t.Helper()

	for _, diagnostic := range diagnostics {
		if diagnostic.Code != seagull.CodeUnusableGoTypeOverride {
			continue
		}
		require.Equal(t, seagull.SeverityError, diagnostic.Severity)
		require.Contains(t, diagnostic.Message, goType)
		if source.wantFile != "" {
			require.True(t, strings.HasSuffix(diagnostic.Filename, source.wantFile), "%s is in %s", diagnostic.Filename, source.wantFile)
			require.Equal(t, source.wantLine, diagnostic.Line)
		}
		return
	}
	require.Failf(t, "no Q049 diagnostic", "%v", diagnostics)
}

func TestUnusableGoTypesAreReportedInGeneration(t *testing.T) {
	t.Parallel()

	for _, source := range goTypeSources {
		for _, goType := range []string{"bad type", "not a type", "map[string]int", "example.com/menu.123"} {
			t.Run(source.name+"/"+goType, func(t *testing.T) {
				t.Parallel()

				project, options := source.build(goType)
				input := seagull.Input{
					AnalysisInput: seagull.AnalysisInput{Migrations: project, MigrationDir: "db/migrations", QueryDir: "db/queries"},
					Package:       "store",
				}
				options = append(options, seagull.WithLogger(slog.New(slog.DiscardHandler)))
				generator, err := seagull.New(dialect_engine_sqlite.New(), options...)
				require.NoError(t, err)

				result, err := generator.Generate(t.Context(), input)
				require.NoError(t, err)
				require.Error(t, result.Err())
				require.Empty(t, result.Files)
				requireUnusableGoType(t, result.Diagnostics, source, goType)
			})
		}
	}
}

func generatedSource(t *testing.T, result *seagull.Result) string {
	t.Helper()

	var builder strings.Builder
	for _, file := range result.Files {
		if !arrayHelperFile(file.Name) {
			builder.Write(file.Content)
		}
	}
	return builder.String()
}

func TestOverrideTypesAreImportedUnderTheNameTheirPathImplies(t *testing.T) {
	t.Parallel()

	tests := []struct {
		goType     string
		wantImport string
		wantType   string
	}{
		{goType: "gopkg.in/guregu/null.v4.String", wantImport: `"gopkg.in/guregu/null.v4"`, wantType: "null.String"},
		{goType: "github.com/twpayne/go-geom.Point", wantImport: `"github.com/twpayne/go-geom"`, wantType: "geom.Point"},
		{goType: "github.com/kevinburke/go-types.PrefixUUID", wantImport: `"github.com/kevinburke/go-types"`, wantType: "types.PrefixUUID"},
	}
	for _, source := range goTypeSources {
		for _, testCase := range tests {
			t.Run(source.name+"/"+testCase.goType, func(t *testing.T) {
				t.Parallel()

				project, options := source.build(testCase.goType)
				input := seagull.Input{
					AnalysisInput: seagull.AnalysisInput{Migrations: project, MigrationDir: "db/migrations", QueryDir: "db/queries"},
					Package:       "store",
				}
				options = append(options, seagull.WithLogger(slog.New(slog.DiscardHandler)))
				generator, err := seagull.New(dialect_engine_sqlite.New(), options...)
				require.NoError(t, err)

				result, err := generator.Generate(t.Context(), input)
				require.NoError(t, err)
				require.NoError(t, result.Err())
				source := generatedSource(t, result)
				require.Contains(t, source, testCase.wantImport)
				require.Contains(t, source, testCase.wantType)
			})
		}
	}
}

func TestPackageNamesNameTheImportOfAPackageWhosePathDoesNotImplyIt(t *testing.T) {
	t.Parallel()

	for _, source := range goTypeSources {
		t.Run(source.name, func(t *testing.T) {
			t.Parallel()

			project, options := source.build("example.com/app/pkgdir.Code")
			input := seagull.Input{
				AnalysisInput: seagull.AnalysisInput{Migrations: project, MigrationDir: "db/migrations", QueryDir: "db/queries"},
				Package:       "store",
			}
			options = append(options,
				seagull.WithLogger(slog.New(slog.DiscardHandler)),
				seagull.WithPackageNames(map[string]string{"example.com/app/pkgdir": "otherpkg"}),
			)
			generator, err := seagull.New(dialect_engine_sqlite.New(), options...)
			require.NoError(t, err)

			result, err := generator.Generate(t.Context(), input)
			require.NoError(t, err)
			require.NoError(t, result.Err())
			generated := generatedSource(t, result)
			require.Contains(t, generated, `otherpkg "example.com/app/pkgdir"`)
			require.Contains(t, generated, "otherpkg.Code")
			require.NotContains(t, generated, "pkgdir.Code")
		})
	}
}

func TestPackageNamesThatCannotBeUsedAreRefused(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		names map[string]string
	}{
		{name: "a malformed path", names: map[string]string{"example.com//pkgdir": "otherpkg"}},
		{name: "a name that is not an identifier", names: map[string]string{"example.com/app/pkgdir": "other-pkg"}},
		{name: "the blank identifier", names: map[string]string{"example.com/app/pkgdir": "_"}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			_, err := seagull.New(dialect_engine_sqlite.New(), seagull.WithPackageNames(testCase.names))
			require.ErrorIs(t, err, seagull.ErrInvalidConfig)
		})
	}
}

func TestOverrideTypesOfTheGeneratedPackageAreNotImported(t *testing.T) {
	t.Parallel()

	for _, source := range goTypeSources {
		t.Run(source.name, func(t *testing.T) {
			t.Parallel()

			project, options := source.build("example.com/app/store.Label")
			input := seagull.Input{
				AnalysisInput: seagull.AnalysisInput{Migrations: project, MigrationDir: "db/migrations", QueryDir: "db/queries"},
				Package:       "store",
				PackagePath:   "example.com/app/store",
			}
			options = append(options, seagull.WithLogger(slog.New(slog.DiscardHandler)))
			generator, err := seagull.New(dialect_engine_sqlite.New(), options...)
			require.NoError(t, err)

			result, err := generator.Generate(t.Context(), input)
			require.NoError(t, err)
			require.NoError(t, result.Err())
			generated := generatedSource(t, result)
			require.NotContains(t, generated, `"example.com/app/store"`)
			require.NotContains(t, generated, "store.Label")
			require.Contains(t, generated, " Label")
		})
	}
}

func TestOverridesOfArrayColumnsNameTheirElementsEverywhere(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		emitter   emit.EmitterPort
		wantReads []string
	}{
		{name: "database/sql", emitter: emit_driver_databasesql.New(), wantReads: []string{
			`to_json("items"."amounts") AS "amounts"`, "sglScanInto(&row.Amounts)", "sglScanArray(&row.Tags)"}},
		{name: "pgx", emitter: emit_driver_pgx.New(), wantReads: []string{"&row.Amounts", "&row.Tags"}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			generator, err := seagull.New(dialect_engine_postgres.New(),
				seagull.WithEmitter(testCase.emitter),
				seagull.WithLogger(slog.New(slog.DiscardHandler)),
				seagull.WithTypeOverrides(seagull.TypeOverride{Column: "items.amounts", GoPackage: "github.com/shopspring/decimal", GoName: "Decimal"}),
			)
			require.NoError(t, err)
			result, err := generator.Generate(t.Context(), seagull.Input{
				AnalysisInput: seagull.AnalysisInput{Migrations: arrayOverrideProject, MigrationDir: "db/migrations", QueryDir: "db/queries"},
				Package:       "store",
			})
			require.NoError(t, err)
			require.NoError(t, result.Err())

			generated := generatedSource(t, result)
			require.Equal(t, 2, strings.Count(generated, "Amounts []*decimal.Decimal `json:\"amounts\"`"), "the model and the row reading the column")
			require.Contains(t, generated, "Amounts []*decimal.Decimal\n")
			require.Contains(t, generated, "Tags []*string `json:\"tags\"`")
			require.NotContains(t, generated, "*[]")
			for _, want := range testCase.wantReads {
				require.Contains(t, generated, want)
			}
		})
	}
}

func TestAQuantifiedComparisonBindsASliceOfTheOverrideOfTheColumnItReads(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		emitter emit.EmitterPort
	}{
		{name: "database/sql", emitter: emit_driver_databasesql.New()},
		{name: "pgx", emitter: emit_driver_pgx.New()},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			generator, err := seagull.New(dialect_engine_postgres.New(),
				seagull.WithEmitter(testCase.emitter),
				seagull.WithLogger(slog.New(slog.DiscardHandler)),
				seagull.WithTypeOverrides(seagull.TypeOverride{Column: "items.code", GoPackage: "example.com/codes", GoName: "Code"}),
			)
			require.NoError(t, err)
			result, err := generator.Generate(t.Context(), seagull.Input{
				AnalysisInput: seagull.AnalysisInput{
					Migrations:   quantifiedOverrideProject,
					MigrationDir: "db/migrations",
					QueryDir:     "db/queries",
				},
				Package: "store",
			})
			require.NoError(t, err)
			require.NoError(t, result.Err())

			generated := generatedSource(t, result)
			require.Contains(t, generated, "ItemsWithCodes(ctx context.Context, code []codes.Code)")
			require.Contains(t, generated, "ItemsWithoutCodes(ctx context.Context, code []codes.Code)")
			require.Contains(t, generated, "ItemWithCode(ctx context.Context, code codes.Code)")
			require.NotContains(t, generated, "code []string")
		})
	}
}

func TestOverrideTypesMayBeInstancesOfGenericTypesAndTheStandardUUID(t *testing.T) {
	t.Parallel()

	tests := []struct {
		goType      string
		wantImports []string
		wantType    string
	}{
		{goType: "github.com/x/opt.Option[github.com/google/uuid.UUID]", wantImports: []string{`"github.com/x/opt"`, `"github.com/google/uuid"`}, wantType: "opt.Option[uuid.UUID]"},
		{goType: "example.com/pairs.Pair[string, []example.com/y.Z]", wantImports: []string{`"example.com/pairs"`, `"example.com/y"`}, wantType: "pairs.Pair[string, []y.Z]"},
		{goType: "uuid.UUID", wantImports: []string{`"uuid"`}, wantType: ".UUID"},
	}
	for _, source := range goTypeSources {
		for _, testCase := range tests {
			t.Run(source.name+"/"+testCase.goType, func(t *testing.T) {
				t.Parallel()

				project, options := source.build(testCase.goType)
				input := seagull.Input{
					AnalysisInput: seagull.AnalysisInput{Migrations: project, MigrationDir: "db/migrations", QueryDir: "db/queries"},
					Package:       "store",
				}
				options = append(options, seagull.WithLogger(slog.New(slog.DiscardHandler)))
				generator, err := seagull.New(dialect_engine_sqlite.New(), options...)
				require.NoError(t, err)

				result, err := generator.Generate(t.Context(), input)
				require.NoError(t, err)
				require.NoError(t, result.Err())
				generated := generatedSource(t, result)
				for _, want := range testCase.wantImports {
					require.Contains(t, generated, want)
				}
				require.Contains(t, generated, testCase.wantType)
			})
		}
	}
}

func TestTypeOverridesThatMatchNoTypeAreReported(t *testing.T) {
	t.Parallel()

	project := fstest.MapFS{
		"db/migrations/0001_items.up.sql": &fstest.MapFile{Data: []byte("CREATE TABLE items (id integer PRIMARY KEY, embedding vector(3), labels text[]);\n")},
		"db/queries/items.sql":            &fstest.MapFile{Data: []byte("-- sgl.query(GetItem, one)\nSELECT id, embedding, labels FROM items WHERE id = $1;\n")},
	}
	tests := []struct {
		name    string
		sqlType string
		want    bool
	}{
		{name: "a misspelt type", sqlType: "notatype", want: true},
		{name: "a schema-qualified built-in type", sqlType: "pg_catalog.int4", want: true},
		{name: "an array of a misspelt type", sqlType: "notatype[]", want: true},
		{name: "a built-in type", sqlType: "integer", want: false},
		{name: "an array type", sqlType: "text[]", want: false},
		{name: "a type the dialect does not know that a column has", sqlType: "vector", want: false},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			generator, err := seagull.New(dialect_engine_postgres.New(),
				seagull.WithLogger(slog.New(slog.DiscardHandler)),
				seagull.WithTypeOverrides(seagull.TypeOverride{SQLTypeName: testCase.sqlType, GoName: "string"}),
			)
			require.NoError(t, err)
			report, err := generator.Generate(t.Context(), seagull.Input{
				Package:       "store",
				AnalysisInput: seagull.AnalysisInput{Migrations: project, MigrationDir: "db/migrations", QueryDir: "db/queries"},
			})
			require.NoError(t, err)
			require.NoError(t, report.Err())
			var reported bool
			for _, diagnostic := range report.Diagnostics {
				if diagnostic.Code == seagull.CodeUnmatchedTypeOverride {
					reported = true
					require.Equal(t, seagull.SeverityWarning, diagnostic.Severity)
					require.Contains(t, diagnostic.Message, testCase.sqlType)
				}
			}
			require.Equal(t, testCase.want, reported, "%v", report.Diagnostics)
		})
	}
}

func arrayHelperFile(name string) bool {
	return name == "scan_arrays.go" || name == "array_literals.go"
}

func TestColumnOverridesFollowCTEAndDerivedProjections(t *testing.T) {
	t.Parallel()
	project := fstest.MapFS{
		"migrations/0001_codes.up.sql": {Data: []byte("CREATE TABLE codes (id integer PRIMARY KEY, code text NOT NULL);\n" +
			"CREATE TABLE labels (id integer PRIMARY KEY, label text NOT NULL);\n" +
			"-- sgl.column(codes.code, go_type: \"example.com/codes.Code\", struct_tags: 'db:\"source_code\"')\n")},
	}
	tests := []struct {
		name, query          string
		overridden, nullable bool
	}{
		{"Collated", `SELECT (code COLLATE "C")::text AS v FROM codes`, true, false},
		{"CollatedNarrowing", `SELECT (code::varchar(1) COLLATE "C")::text AS v FROM codes`, false, false},
		{"Renamed", "WITH c(v) AS (SELECT code FROM codes) SELECT d.label AS result FROM (SELECT c.v AS label FROM c) AS d", true, false},
		{"Qualified", "WITH codes AS (SELECT label AS code FROM labels) SELECT code FROM public.codes", true, false},
		{"Star", "WITH c AS (SELECT code AS v FROM codes) SELECT d.* FROM (SELECT * FROM c) AS d", true, false},
		{"Padded", "SELECT d.v FROM labels LEFT JOIN (SELECT id, code AS v FROM codes) AS d ON labels.id = d.id", true, true},
		{"SameSource", "SELECT d.v FROM (SELECT code AS v FROM codes UNION ALL SELECT code FROM codes) AS d", true, false},
		{"Mixed", "SELECT d.v FROM (SELECT code AS v FROM codes UNION ALL SELECT label FROM labels) AS d", false, false},
		{"RightMerged", "SELECT d.v FROM (SELECT v FROM (SELECT label AS v FROM labels) AS l RIGHT JOIN (SELECT code AS v FROM codes) AS r USING (v)) AS d", true, false},
		{"FullMerged", "SELECT d.v FROM (SELECT v FROM (SELECT code AS v FROM codes) AS l FULL JOIN (SELECT label AS v FROM labels) AS r USING (v)) AS d", false, false},
		{"LeftResult", "SELECT d.v FROM (SELECT code AS v FROM codes EXCEPT SELECT label FROM labels) AS d", true, false},
		{"Recursive", "WITH RECURSIVE c(a, b, v, n) AS (SELECT code, code, code, 1 FROM codes UNION ALL SELECT b, v, upper(v), n+1 FROM c WHERE n < 4) SELECT a FROM c", false, false},
		{"Computed", "WITH codes AS (SELECT upper(label) AS code FROM labels) SELECT code FROM codes", false, false},
		{"Shadowed", "WITH codes AS (SELECT label AS code FROM labels) SELECT code FROM codes", false, false},
		{"Converted", "WITH c AS (SELECT CAST(CAST(code AS integer) AS text) AS v FROM codes) SELECT v FROM c", false, false},
	}
	var queries strings.Builder
	for _, tc := range tests {
		queries.WriteString("-- sgl.query(" + tc.name + ", many)\n" + tc.query + ";\n")
	}
	queries.WriteString("-- sgl.query(BindDeclared, many)\n-- $1 as sgl.param(override, type: text)\nSELECT code FROM codes WHERE code = $1;\n" +
		"-- sgl.query(BindRestated, many)\nSELECT code FROM codes WHERE code = CAST($1 AS text);\n" +
		"-- sgl.query(BindSame, many)\nSELECT c.code FROM codes c JOIN codes d ON c.id = d.id WHERE c.code = $1 OR d.code = $1;\n" +
		"-- sgl.query(BindAssigned, exec)\nUPDATE codes SET code = $1;\n" +
		"-- sgl.query(BindLike, many)\nSELECT code FROM codes WHERE code LIKE $1;\n" +
		"-- sgl.query(BindCast, many)\nSELECT code FROM codes WHERE code = CAST($1 AS varchar(4));\n" +
		"-- sgl.query(BindMixed, many)\nSELECT code FROM codes JOIN labels ON codes.id = labels.id WHERE code = $1 OR label = $1;\n")
	queries.WriteString("-- sgl.query(BindCode, many)\nWITH c AS (SELECT code AS v FROM codes) SELECT v FROM c WHERE v = $1;\n")
	project["queries/codes.sql"] = &fstest.MapFile{Data: []byte(queries.String())}
	analyser, err := seagull.NewAnalyser(dialect_engine_postgres.New())
	require.NoError(t, err)
	report, err := analyser.Analyse(t.Context(), seagull.AnalysisInput{Migrations: project, MigrationDir: "migrations", QueryDir: "queries"})
	require.NoError(t, err)
	require.NoError(t, report.Err())
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			query := findQuery(t, report.Queries, tc.name)
			require.Len(t, query.OutputColumns, 1)
			column := query.OutputColumns[0]
			require.Equal(t, tc.overridden, column.Declaration != nil)
			require.Equal(t, tc.nullable, column.Nullable)
			if tc.overridden {
				require.Equal(t, "codes", column.Origin.Table.Name)
				require.Equal(t, "code", column.Origin.Column)
			}
			if tc.name == "Renamed" {
				require.Equal(t, "d", column.SourceQualifier)
				require.Equal(t, "label", column.SourceColumn)
			}
		})
	}
	for _, name := range []string{"BindCode", "BindAssigned", "BindRestated", "BindSame", "BindLike", "BindCast", "BindMixed", "BindDeclared"} {
		t.Run(name, func(t *testing.T) {
			query := findQuery(t, report.Queries, name)
			require.Len(t, query.Parameters, 1)
			parameter := query.Parameters[0]
			if name == "BindCode" || name == "BindAssigned" || name == "BindRestated" || name == "BindSame" {
				require.NotNil(t, parameter.Declaration)
				require.Equal(t, "codes", parameter.Origin.Table.Name)
				require.Equal(t, "code", parameter.Origin.Column)
			} else {
				require.Nil(t, parameter.Declaration)
				require.Equal(t, emit.ColumnOrigin{}, parameter.Origin)
			}
		})
	}
}

func TestAnArrayOverrideFollowsTheColumnThroughAViewAndCTE(t *testing.T) {
	t.Parallel()
	project := fstest.MapFS{
		"migrations/0001_codes.up.sql": {Data: []byte("CREATE TABLE codes (items text[] NOT NULL);\n" +
			"-- sgl.column(codes.items, go_type: \"example.com/codes.Code\", non_null_elements: true)\n" +
			"CREATE VIEW labels AS WITH c AS (SELECT items AS v FROM codes) SELECT v AS labels FROM c;\n")},
		"queries/labels.sql": {Data: []byte("-- sgl.query(Labels, many)\nSELECT d.v FROM (SELECT labels AS v FROM labels) AS d;\n")},
	}
	analyser, err := seagull.NewAnalyser(dialect_engine_postgres.New())
	require.NoError(t, err)
	report, err := analyser.Analyse(t.Context(), seagull.AnalysisInput{Migrations: project, MigrationDir: "migrations", QueryDir: "queries"})
	require.NoError(t, err)
	require.NoError(t, report.Err())
	column := findQuery(t, report.Queries, "Labels").OutputColumns[0]
	require.Equal(t, "labels", column.Origin.Table.Name)
	require.NotNil(t, column.Declaration)
	require.Equal(t, "example.com/codes.Code", column.Declaration.Text)
	require.NotNil(t, column.SQLType.ElementType)
	require.False(t, column.SQLType.ElementType.Nullable)
}
