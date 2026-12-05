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

package generate

import (
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"maps"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/emit"
	"seagull.sh/seagull/internal/gogen"
	"seagull.sh/seagull/internal/gogen/goast"
	"seagull.sh/seagull/internal/gomodel"
	"seagull.sh/seagull/internal/sqlmodel"
)

func bulkStatement(command sqlmodel.QueryCommand, statement gogen.BulkStatement) gogen.BulkStrategy {
	return gogen.BulkStrategy{{
		Name:      "stub",
		Commands:  []sqlmodel.QueryCommand{command},
		Statement: statement,
		Method:    func(*gogen.Query) (ast.Decl, error) { return nil, nil },
	}}
}

func TestEmitQueryNames_StaticQueries(t *testing.T) {
	t.Parallel()

	queries := []*sqlmodel.AnalysedQuery{
		{Name: "list_tasks", SQL: "SELECT id, name FROM tasks"},
		{Name: "create_task", SQL: "INSERT INTO tasks (name) VALUES ($1)"},
		{Name: "get_task_by_id", SQL: "SELECT id, name FROM tasks WHERE id = $1"},
	}

	file, err := queryNamesFor(t.Context(), queries)
	require.NoError(t, err)
	assert.Equal(t, "query_names.go", file.Name)

	source := string(file.Content)

	fileSet := token.NewFileSet()
	_, parseError := parser.ParseFile(fileSet, "query_names.go", source, parser.AllErrors)
	require.NoError(t, parseError, "generated query_names.go must be valid Go:\n%s", source)

	assert.Contains(t, source, "queryNameMap")
	assert.Contains(t, source, "func QueryName(")
	assert.Contains(t, source, `"ListTasks"`)
	assert.Contains(t, source, `"CreateTask"`)
	assert.Contains(t, source, `"GetTaskByID"`)
}

func TestEmitQueryNames_IncludesDynamicQueries(t *testing.T) {
	t.Parallel()

	queries := []*sqlmodel.AnalysedQuery{
		{Name: "list_tasks", SQL: "SELECT id FROM tasks"},
		{Name: "search_tasks", IsDynamic: true, SQL: "SELECT id FROM tasks WHERE name LIKE $1"},
		{Name: "find_tasks", DynamicRuntime: true, SQL: "SELECT id FROM tasks WHERE status = $1"},
	}

	file, err := queryNamesFor(t.Context(), queries)
	require.NoError(t, err)

	source := string(file.Content)

	fileSet := token.NewFileSet()
	_, parseError := parser.ParseFile(fileSet, "query_names.go", source, parser.AllErrors)
	require.NoError(t, parseError, "generated query_names.go must be valid Go:\n%s", source)

	assert.Contains(t, source, `"ListTasks"`)
	assert.Contains(t, source, `"SearchTasks"`)
	assert.Contains(t, source, `"FindTasks"`)
}

func TestEmitQueryNames_NamesACopyFromQueryByTheSQLItsMethodRuns(t *testing.T) {
	t.Parallel()

	tests := []struct {
		batch      gogen.BulkStrategy
		name       string
		wantExact  bool
		wantPrefix bool
	}{
		{name: "a method that repeats the VALUES row runs the SQL edited from the row on", batch: bulkStatement(sqlmodel.QueryCommandCopyFrom, gogen.BulkStatementRepeatsRow), wantExact: true, wantPrefix: true},
		{name: "a method that prepares a batch from the SQL runs it as it is", batch: bulkStatement(sqlmodel.QueryCommandCopyFrom, gogen.BulkStatementAsIs), wantExact: true},
		{name: "a method that streams through a copy protocol runs no SQL text", batch: bulkStatement(sqlmodel.QueryCommandCopyFrom, gogen.BulkStatementNone)},
		{name: "a driver that runs a copy as a plain statement runs the SQL as it is", batch: nil, wantExact: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			driver := testDriver()
			driver.Bulk = test.batch
			emission := testEmission(testDialectInfo(dollar, dialect.PlaceholderSigil{}), textMappings(), driver)
			emission.Request.Package = "generated"
			emission.Request.Style.QueryNames = emit.QueryNames{Enabled: true, File: "query_names.go", Function: "QueryName"}
			emission.Request.Queries = []*sqlmodel.AnalysedQuery{{
				Name: "import_tasks", Filename: "tasks.sql", Command: sqlmodel.QueryCommandCopyFrom,
				Parameters: []sqlmodel.QueryParameter{{Name: "name", Number: 1, SQLType: sqlmodel.SQLType{Category: sqlmodel.TypeCategoryText}}},
				SQL:        "INSERT INTO tasks (name) VALUES ($1)",
				Template: template(text("INSERT INTO tasks (name) VALUES "),
					sqlmodel.SQLSegment{Kind: sqlmodel.SegmentValuesRow, Children: []sqlmodel.SQLSegment{text("("), parameter(0), text(")")}}),
			}}

			file, err := queryNamesFile(t.Context(), mustPlan(emission.Request, emission.Driver))
			require.NoError(t, err)

			source := string(file.Content)
			require.Equal(t, test.wantExact, strings.Contains(source, `importTasksSQL: "ImportTasks"`), source)
			require.Equal(t, test.wantPrefix, strings.Contains(source, `var queryNamePrefixes = []string{importTasksSQL[:32]}`), source)
		})
	}
}

func TestEmitQueryNames_NamesEachOfTwoQueriesWrittenAlike(t *testing.T) {
	t.Parallel()

	queries := []*sqlmodel.AnalysedQuery{
		{Name: "get_one_task", Command: sqlmodel.QueryCommandOne, SQL: "SELECT id, name FROM tasks"},
		{Name: "list_tasks", Command: sqlmodel.QueryCommandMany, SQL: "SELECT id, name FROM tasks"},
	}

	file, err := queryNamesFor(t.Context(), queries)
	require.NoError(t, err)

	source := string(file.Content)

	fileSet := token.NewFileSet()
	_, parseError := parser.ParseFile(fileSet, "query_names.go", source, parser.AllErrors)
	require.NoError(t, parseError, "generated query_names.go must be valid Go:\n%s", source)

	require.Equal(t, 1, strings.Count(source, "queryNameMap = map[string]string{"))
	require.Contains(t, source, `getOneTaskSQL: "GetOneTask"`)
	require.Contains(t, source, `listTasksSQL: "ListTasks"`)
}

func TestEmitQueryNames_EmptyQueries(t *testing.T) {
	t.Parallel()

	file, err := queryNamesFor(t.Context(), nil)
	require.NoError(t, err)

	source := string(file.Content)

	fileSet := token.NewFileSet()
	_, parseError := parser.ParseFile(fileSet, "query_names.go", source, parser.AllErrors)
	require.NoError(t, parseError, "generated query_names.go must be valid Go:\n%s", source)

	assert.Contains(t, source, "queryNameMap")
	assert.Contains(t, source, "func QueryName(")
}

func TestEmitQueryNames_PackageName(t *testing.T) {
	t.Parallel()

	emission := testEmission(testDialectInfo(dollar, dialect.PlaceholderSigil{}), textMappings(), testDriver())
	emission.Request.Package = "mypackage"
	emission.Request.Queries = []*sqlmodel.AnalysedQuery{withTemplate(&sqlmodel.AnalysedQuery{Name: "get_user", SQL: "SELECT id FROM users"})}
	emission.Request.Style.QueryNames = emit.QueryNames{Enabled: true, File: "query_names.go", Function: "QueryName"}
	file, err := queryNamesFile(t.Context(), mustPlan(emission.Request, emission.Driver))
	require.NoError(t, err)

	source := string(file.Content)
	lines := strings.Split(source, "\n")

	foundPackage := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "package ") {
			assert.Equal(t, "package mypackage", trimmed)
			foundPackage = true
			break
		}
	}
	assert.True(t, foundPackage)
}

func TestEmitQueryNames_NamesEditedSQLByTheConstantsPrefix(t *testing.T) {
	t.Parallel()

	slice := sqlmodel.QueryParameter{Name: "ids", Number: 1, IsSlice: true, SQLType: sqlmodel.SQLType{Category: sqlmodel.TypeCategoryText}}
	queries := []*sqlmodel.AnalysedQuery{
		{Name: "tasks_by_ids", Filename: "tasks.sql", Command: sqlmodel.QueryCommandMany, Parameters: []sqlmodel.QueryParameter{slice},
			SQL: "SELECT id FROM tasks WHERE id IN ($1)"},
		{Name: "search_tasks", Filename: "tasks.sql", Command: sqlmodel.QueryCommandMany, DynamicRuntime: true,
			Template:      template(text("SELECT id FROM tasks"), clause(sqlmodel.SegmentFilter), clause(sqlmodel.SegmentOrderBy), clause(sqlmodel.SegmentPagination)),
			CountTemplate: new(template(text("SELECT COUNT(*) FROM tasks"), clause(sqlmodel.SegmentFilter)))},
	}

	file, err := queryNamesFor(t.Context(), queries)
	require.NoError(t, err)

	source := string(file.Content)
	assert.Contains(t, source, `var queryNameMap = map[string]string{searchTasksSQL: "SearchTasks", searchTasksCountSQL: "SearchTasks", tasksByIDsSQL: "TasksByIDs"}`)
	assert.Contains(t, source, `var queryNamePrefixes = []string{tasksByIDsSQL[:30], searchTasksCountSQL[:26], searchTasksSQL[:20]}`)
	assert.Contains(t, source, `var queryNamePrefixNames = []string{"TasksByIDs", "SearchTasks", "SearchTasks"}`)
}

func TestEmitQueryNames_FollowsThePlansOrderNotTheSourceOrder(t *testing.T) {
	t.Parallel()

	forward, err := queryNamesFor(t.Context(), []*sqlmodel.AnalysedQuery{
		{Name: "b_task", Filename: "tasks.sql", SQL: "SELECT 2"},
		{Name: "a_task", Filename: "tasks.sql", SQL: "SELECT 1"},
	})
	require.NoError(t, err)
	backward, err := queryNamesFor(t.Context(), []*sqlmodel.AnalysedQuery{
		{Name: "a_task", Filename: "tasks.sql", SQL: "SELECT 1"},
		{Name: "b_task", Filename: "tasks.sql", SQL: "SELECT 2"},
	})
	require.NoError(t, err)

	assert.Equal(t, string(forward.Content), string(backward.Content))
	assert.Contains(t, string(forward.Content), `{aTaskSQL: "ATask", bTaskSQL: "BTask"}`)
}

func TestEmitQueryNames_NamesABatchByItsPrefixOnlyWhenTheDriverRepeatsTheRow(t *testing.T) {
	t.Parallel()

	tests := []struct {
		batch      gogen.BulkStrategy
		name       string
		wantPrefix bool
	}{
		{name: "a driver that repeats the VALUES row edits the SQL from the row on", batch: bulkStatement(sqlmodel.QueryCommandBatch, gogen.BulkStatementRepeatsRow), wantPrefix: true},
		{name: "a driver that queues each row runs the SQL as it is", batch: bulkStatement(sqlmodel.QueryCommandBatch, gogen.BulkStatementAsIs), wantPrefix: false},
		{name: "a driver that runs a batch as a plain statement runs the SQL as it is", batch: nil, wantPrefix: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			driver := testDriver()
			driver.Bulk = test.batch
			emission := testEmission(testDialectInfo(dollar, dialect.PlaceholderSigil{}), textMappings(), driver)
			emission.Request.Package = "generated"
			emission.Request.Style.QueryNames = emit.QueryNames{Enabled: true, File: "query_names.go", Function: "QueryName"}
			emission.Request.Queries = []*sqlmodel.AnalysedQuery{{
				Name: "insert_tasks", Filename: "tasks.sql", Command: sqlmodel.QueryCommandBatch,
				Parameters: []sqlmodel.QueryParameter{{Name: "name", Number: 1, SQLType: sqlmodel.SQLType{Category: sqlmodel.TypeCategoryText}}},
				SQL:        "INSERT INTO tasks (name) VALUES ($1)",
				Template: template(text("INSERT INTO tasks (name) VALUES "),
					sqlmodel.SQLSegment{Kind: sqlmodel.SegmentValuesRow, Children: []sqlmodel.SQLSegment{text("("), parameter(0), text(")")}}),
			}}

			file, err := queryNamesFile(t.Context(), mustPlan(emission.Request, emission.Driver))
			require.NoError(t, err)

			source := string(file.Content)
			assert.Contains(t, source, `insertTasksSQL: "InsertTasks"`)
			if test.wantPrefix {
				assert.Contains(t, source, `var queryNamePrefixes = []string{insertTasksSQL[:32]}`)
				return
			}
			assert.NotContains(t, source, "queryNamePrefixes")
		})
	}
}

func TestEmitQueryNamesBuildsQueryNameMap(t *testing.T) {
	queries := []*sqlmodel.AnalysedQuery{
		{Name: "list_tasks", Command: sqlmodel.QueryCommandMany, Template: template(text("SELECT 1"))},
		{Name: "create_task", Command: sqlmodel.QueryCommandExec, Template: template(text("SELECT 2"))},
		{Name: "bulk_insert", Command: sqlmodel.QueryCommandCopyFrom, Template: template(text("SELECT 3"))},
	}

	emission := testEmission(testDialectInfo(dollar, dialect.PlaceholderSigil{}), textMappings(), testDriver())
	emission.Request.Queries = queries
	emission.Request.Style.QueryNames = emit.QueryNames{Enabled: true, File: "otel.go", Function: "QueryNameResolver"}
	file, err := queryNamesFile(t.Context(), mustPlan(emission.Request, emission.Driver))
	require.NoError(t, err)
	require.Equal(t, "otel.go", file.Name)

	source := string(file.Content)
	requireValidGo(t, file.Content)
	assert.Contains(t, source, "var queryNameMap = map[string]string")
	assert.Contains(t, source, "listTasksSQL:")
	assert.Contains(t, source, "\"ListTasks\"")
	assert.Contains(t, source, "func QueryNameResolver(")
	assert.Contains(t, source, "bulkInsertSQL:", "a driver without a batch builder runs a copy as a plain statement")
	assert.NotContains(t, source, "queryNamePrefixes", "static queries are named by their whole SQL alone")
}

func TestPackageAddsInlineJSONWhenReferenced(t *testing.T) {
	t.Parallel()

	model := gomodel.GeneratedFile{Name: "extra.go", Content: []byte("package db\n\ntype Doc struct {\n\tBody JSON\n\tMeta pkg.JSON\n}\n")}
	driver := testDriver()
	driver.Helpers = stubHelpers{files: []gomodel.GeneratedFile{model}, references: []string{"JSON"}}
	files, err := Package(t.Context(), testRequest(), driver)
	require.NoError(t, err)

	require.Contains(t, fileNames(files), "sgl_json.go")
	source := ""
	for _, file := range files {
		if file.Name == "sgl_json.go" {
			source = string(file.Content)
		}
	}
	require.True(t, strings.HasPrefix(source, "// Code generated by sgl. DO NOT EDIT.\n\npackage db\n"))
	require.Contains(t, source, "type JSON []byte")
	require.NotContains(t, source, "sglScanInto")
	require.Contains(t, source, `"sgl: encode %T to JSON: %w"`)
	_, parseErr := parser.ParseFile(token.NewFileSet(), "sgl_json.go", source, parser.AllErrors)
	require.NoError(t, parseErr)
}

func TestInlineJSONFileCoversTheScanAdapterAlone(t *testing.T) {
	t.Parallel()

	files := []gomodel.GeneratedFile{{Name: "q.sql.go", Content: []byte("package db\n\nfunc f() { _ = sglScanInto(&x) }\n")}}

	file, err := inlineJSONFile(t.Context(), testEmission(testDialectInfo(question(true), question(true)), textMappings(), testDriver()), fixtureReferences(t, files))
	require.NoError(t, err)

	source := string(file.Content)
	require.Equal(t, "sgl_json.go", file.Name)
	require.Contains(t, source, "func sglScanInto[T any](dest *T) sql.Scanner")
	require.Contains(t, source, "type sglJSONScanner[T any] struct")
	require.NotContains(t, source, "type JSON []byte")
	_, parseErr := parser.ParseFile(token.NewFileSet(), "sgl_json.go", source, parser.AllErrors)
	require.NoError(t, parseErr)
}

func TestInlineJSONFileSkipsQualifiedAndAbsentReferences(t *testing.T) {
	t.Parallel()

	files := []gomodel.GeneratedFile{
		{Name: "models.go", Content: []byte("package db\n\nvar v dbjson.JSON\n")},
		{Name: "notes.txt", Content: []byte("JSON sglScanInto")},
	}

	file, err := inlineJSONFile(t.Context(), testEmission(testDialectInfo(question(true), question(true)), textMappings(), testDriver()), fixtureReferences(t, files))
	require.NoError(t, err)

	require.Empty(t, file.Content)
}

func TestConvertStringsFileIsWrittenOnlyWhenTheCodeCallsIt(t *testing.T) {
	t.Parallel()

	slices := "func sglConvertStrings[To, From ~string](values []From) []To {"
	pointers := "func sglConvertStringPointers[To, From ~string](values []*From) []*To {"
	mapFunction := "func sglConvertStringMap[To ~string, Key comparable, From ~string](values map[Key]From) map[Key]To {"
	testCases := []struct {
		name     string
		source   string
		wants    []string
		unwanted []string
	}{
		{name: "a call of the slice helper", source: "package db\n\nvar v = sglConvertStrings[string](moods)\n", wants: []string{slices}, unwanted: []string{pointers, mapFunction}},
		{name: "a call of the pointer helper", source: "package db\n\nvar v = sglConvertStringPointers[string](moods)\n", wants: []string{pointers}, unwanted: []string{slices, mapFunction}},
		{name: "a call of the map helper", source: "package db\n\nvar v = sglConvertStringMap[string](moods)\n", wants: []string{mapFunction}, unwanted: []string{slices, pointers}},
		{name: "a qualified name", source: "package db\n\nvar v = other.sglConvertStrings[string](moods)\n"},
		{name: "no reference", source: "package db\n\nvar v = moods\n"},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			files := []gomodel.GeneratedFile{{Name: "q.sql.go", Content: []byte(testCase.source)}}
			file, err := convertStringsFile(t.Context(), testEmission(testDialectInfo(question(true), question(true)), textMappings(), testDriver()),
				fixtureReferences(t, files))
			require.NoError(t, err)

			if len(testCase.wants) == 0 {
				require.Empty(t, file.Content)
				return
			}
			require.Equal(t, "convert_strings.go", file.Name)
			for _, want := range testCase.wants {
				require.Contains(t, string(file.Content), want)
			}
			for _, unwanted := range testCase.unwanted {
				require.NotContains(t, string(file.Content), unwanted)
			}
		})
	}
}

func TestInlineJSONFileTypeChecks(t *testing.T) {
	t.Parallel()

	files := []gomodel.GeneratedFile{{Name: "q.sql.go", Content: []byte("package db\n\nvar _ JSON\nvar _ = sglScanInto[int]\n")}}
	emission := testEmission(testDialectInfo(question(true), question(true)), textMappings(), testDriver())
	emission.Request.Package = "db"
	file, err := inlineJSONFile(t.Context(), emission, fixtureReferences(t, files))
	require.NoError(t, err)
	codec, err := jsonCodecFile(t.Context(), emission, fixtureReferences(t, []gomodel.GeneratedFile{file}))
	require.NoError(t, err)
	require.Equal(t, "sgl_json_codec.go", codec.Name, "the JSON helpers encode and decode through the codec")

	fileSet := token.NewFileSet()
	parsed, err := parser.ParseFile(fileSet, file.Name, file.Content, parser.AllErrors)
	require.NoError(t, err)
	parsedCodec, err := parser.ParseFile(fileSet, codec.Name, codec.Content, parser.AllErrors)
	require.NoError(t, err)
	config := types.Config{Importer: importer.Default()}
	_, err = config.Check("db", fileSet, []*ast.File{parsed, parsedCodec}, nil)
	require.NoError(t, err)
}

func TestJSONCodecFileIsLeftOutWhenNothingEncodesJSON(t *testing.T) {
	t.Parallel()

	emission := testEmission(testDialectInfo(question(true), question(true)), textMappings(), testDriver())
	emission.Request.Package = "db"
	files := []gomodel.GeneratedFile{{Name: "q.sql.go", Content: []byte("package db\n\nvar _ = 1\n")}}
	codec, err := jsonCodecFile(t.Context(), emission, fixtureReferences(t, files))
	require.NoError(t, err)
	require.Empty(t, codec.Content)
}

func fixtureReferences(t *testing.T, files []gomodel.GeneratedFile) map[string]struct{} {
	t.Helper()
	names := make(map[string]struct{})
	for _, file := range files {
		if !strings.HasSuffix(file.Name, ".go") {
			continue
		}
		tree, err := parser.ParseFile(token.NewFileSet(), file.Name, file.Content, parser.SkipObjectResolution)
		require.NoError(t, err)
		maps.Copy(names, goast.UnqualifiedIdentifiers(tree.Decls))
	}
	return names
}
