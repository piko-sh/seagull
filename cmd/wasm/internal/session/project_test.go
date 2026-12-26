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

package session_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/cmd/wasm/internal/session"
	"seagull.sh/seagull/internal/testkit/scaling"
)

const (
	shelfConfiguration = "version: 1\n" +
		"databases:\n" +
		"  - name: shelf\n" +
		"    dialect: postgres\n" +
		"    migrations: db/migrations\n" +
		"    queries: db/queries\n" +
		"    go:\n" +
		"      package: shelf\n" +
		"      out: shelf\n" +
		"      types:\n" +
		"        overrides:\n" +
		"          - column: authors.pen_name\n" +
		"            go: example.com/pen-kit.Name\n"
	shelfMigration = "CREATE TABLE authors (\n" +
		"    id BIGSERIAL PRIMARY KEY,\n" +
		"    full_name TEXT NOT NULL,\n" +
		"    pen_name TEXT NOT NULL,\n" +
		"    tags TEXT[] NOT NULL\n" +
		");\n" +
		"COMMENT ON TABLE authors IS 'People who write books.';\n" +
		"COMMENT ON COLUMN authors.full_name IS 'The name on the passport.';\n"
	shelfQueries = "-- ListAuthors lists every author by name.\n" +
		"-- sgl.query(ListAuthors, many)\n" +
		"SELECT * FROM authors ORDER BY full_name;\n" +
		"\n" +
		"-- sgl.query(GetAuthor, one)\n" +
		"SELECT id, full_name FROM authors WHERE id = $1;\n"
)

var generatedCodeOverrides = []struct {
	check    func(t *testing.T, response session.Response)
	name     string
	override json.RawMessage
}{
	{
		name:     "non-null elements",
		override: settings(fields{"go": fields{"types": fields{"non_null_elements": true}}}),
		check: func(t *testing.T, response session.Response) {
			require.Contains(t, findFile(t, response, "models.go").Content, "Tags     []string")
			require.True(t, response.Config.NonNullElements)
		},
	},
	{
		name:     "stars kept as written",
		override: settings(fields{"go": fields{"keep_stars": true, "driver": "pgx"}}),
		check: func(t *testing.T, response session.Response) {
			require.Contains(t, findQuery(t, response, "ListAuthors").SQLSent, "SELECT * FROM authors ORDER BY full_name;")
			require.True(t, response.Config.KeepStars)
		},
	},
	{
		name:     "the interface of the query methods, named",
		override: settings(fields{"go": fields{"interface": fields{"enabled": true, "name": "Shelf"}}}),
		check: func(t *testing.T, response session.Response) {
			require.Contains(t, findFile(t, response, "querier_interface.go").Content, "type Shelf interface")
			require.True(t, response.Config.Interface)
			require.Equal(t, "Shelf", response.Config.InterfaceName)
		},
	},
	{
		name:     "struct tags",
		override: settings(fields{"go": fields{"struct_tags": map[string]string{"db": "{name}"}}}),
		check: func(t *testing.T, response session.Response) {
			require.Contains(t, findFile(t, response, "models.go").Content, "`json:\"full_name\" db:\"full_name\"`")
			require.Equal(t, map[string]string{"db": "{name}"}, response.Config.StructTags)
		},
	},
	{
		name:     "json tags in camel case with omitempty",
		override: settings(fields{"go": fields{"json_tags": fields{"case": "camel", "omitempty": true}}}),
		check: func(t *testing.T, response session.Response) {
			require.Contains(t, findFile(t, response, "models.go").Content, "`json:\"fullName,omitempty\"`")
			require.Equal(t, "camel", response.Config.JSONCase)
			require.True(t, response.Config.JSONOmitEmpty)
		},
	},
	{
		name:     "json tags left out",
		override: settings(fields{"go": fields{"json_tags": fields{"omit": true}}}),
		check: func(t *testing.T, response session.Response) {
			require.NotContains(t, findFile(t, response, "models.go").Content, "json:")
			require.True(t, response.Config.JSONOmit)
		},
	},
	{
		name:     "empty slices",
		override: settings(fields{"go": fields{"empty_slices": true}}),
		check: func(t *testing.T, response session.Response) {
			require.Contains(t, findFile(t, response, "authors.sql.go").Content, "results := []ListAuthorsRow{}")
			require.True(t, response.Config.EmptySlices)
		},
	},
	{
		name:     "doc comments",
		override: settings(fields{"go": fields{"doc_comments": true}}),
		check: func(t *testing.T, response session.Response) {
			require.Contains(t, findFile(t, response, "authors.sql.go").Content, "// ListAuthors lists every author by name.\nfunc (queries *Queries) ListAuthors(")
			require.Contains(t, findFile(t, response, "models.go").Content, "// People who write books.\ntype Authors struct")
			require.True(t, response.Config.DocComments)
		},
	},
	{
		name:     "models reused",
		override: settings(fields{"go": fields{"reuse_models": true}}),
		check: func(t *testing.T, response session.Response) {
			list := findQuery(t, response, "ListAuthors")
			require.Equal(t, "Authors", list.RowType)
			require.Equal(t, "model", list.RowKind)
			require.True(t, response.Config.ReuseModels)
		},
	},
	{
		name:     "fields aligned",
		override: settings(fields{"go": fields{"align_fields": true}}),
		check: func(t *testing.T, response session.Response) {
			require.True(t, response.Config.AlignFields)
		},
	},
	{
		name:     "errors wrapped",
		override: settings(fields{"go": fields{"wrap_errors": true}}),
		check: func(t *testing.T, response session.Response) {
			require.Contains(t, findFile(t, response, "authors.sql.go").Content, "sglWrapError(")
			require.True(t, response.Config.WrapErrors)
		},
	},
	{
		name:     "package names",
		override: settings(fields{"go": fields{"types": fields{"package_names": map[string]string{"example.com/pen-kit": "pens"}}}}),
		check: func(t *testing.T, response session.Response) {
			require.Contains(t, findFile(t, response, "models.go").Content, "pens.Name")
			require.Equal(t, map[string]string{"example.com/pen-kit": "pens"}, response.Config.PackageNames)
		},
	},
}

var dialectOptionOverrides = []struct {
	check    func(t *testing.T, response session.Response)
	files    map[string]string
	name     string
	override json.RawMessage
}{
	{
		name: "group_by_use_nulls on ClickHouse",
		files: map[string]string{
			"db/migrations/0001_init.up.sql": "CREATE TABLE sales (region String, amount UInt64) ENGINE = MergeTree ORDER BY region;\n",
			"db/queries/sales.sql": "-- sgl.query(SalesByRegion, many)\n" +
				"SELECT region, sum(amount) AS total FROM sales GROUP BY ROLLUP(region);\n",
		},
		override: settings(fields{"dialect": "clickhouse", "dialect_options": fields{"group_by_use_nulls": true}}),
		check: func(t *testing.T, response session.Response) {
			require.True(t, findQuery(t, response, "SalesByRegion").Columns[0].Nullable, "the rolled-up row holds NULL for the region")
			require.Equal(t, new(true), response.Config.GroupByUseNulls)
		},
	},
	{
		name: "ansi_quotes on MySQL",
		files: map[string]string{
			"db/migrations/0001_init.up.sql": "CREATE TABLE notes (id BIGINT PRIMARY KEY, body TEXT NOT NULL);\n",
			"db/queries/notes.sql":           "-- sgl.query(NoteBodies, many)\nSELECT \"body\" FROM notes;\n",
		},
		override: settings(fields{"dialect": "mysql", "dialect_options": fields{"ansi_quotes": true}}),
		check: func(t *testing.T, response session.Response) {
			require.Equal(t, "notes.body", findQuery(t, response, "NoteBodies").Columns[0].Source, "a double-quoted name is the column")
			require.Equal(t, new(true), response.Config.ANSIQuotes)
		},
	},
	{
		name: "search_path on PostgreSQL",
		files: map[string]string{
			"db/migrations/0001_init.up.sql": "CREATE SCHEMA library;\nCREATE TABLE books (id BIGINT PRIMARY KEY, title TEXT NOT NULL);\n",
			"db/queries/books.sql":           "-- sgl.query(ListBooks, many)\nSELECT id, title FROM books;\n",
		},
		override: settings(fields{"dialect": "postgres", "dialect_options": fields{"search_path": []string{"library", "public"}}}),
		check: func(t *testing.T, response session.Response) {
			require.Equal(t, []string{"library", "public"}, response.Config.SearchPath)
			require.Equal(t, "library", response.Catalogue.DefaultSchema, "unqualified tables are created in the first schema of the path")
		},
	},
}

func shelfProject() map[string]string {
	return map[string]string{
		"sgl.yaml":                       shelfConfiguration,
		"db/migrations/0001_init.up.sql": shelfMigration,
		"db/queries/authors.sql":         shelfQueries,
	}
}

func fileContents(response session.Response) string {
	var builder strings.Builder
	for _, file := range response.Files {
		builder.WriteString(file.Name + "\n" + file.Content)
	}
	return builder.String()
}

func TestRunAppliesTheGeneratedCodeOverrides(t *testing.T) {
	t.Parallel()

	baseline := run(t, shelfProject(), nil)
	require.True(t, baseline.OK, baseline.Error)
	require.Zero(t, baseline.Counts.Errors, baseline.Diagnostics)

	for _, testCase := range generatedCodeOverrides {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			response := run(t, shelfProject(), testCase.override)

			require.True(t, response.OK, response.Error)
			require.Zero(t, response.Counts.Errors, response.Diagnostics)
			require.Empty(t, response.Config.Warnings)
			require.NotEqual(t, fileContents(baseline), fileContents(response), "the override changes the generated code")
			testCase.check(t, response)
		})
	}
}

func TestRunWrapsErrorsAsTheConfigurationAndTheOverrideSay(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		override json.RawMessage
		name     string
		setting  string
		wrapping bool
	}{
		{name: "neither asks", setting: "", override: nil, wrapping: false},
		{name: "sgl.yaml asks", setting: "      wrap_errors: true\n", override: nil, wrapping: true},
		{name: "the override asks", setting: "", override: settings(fields{"go": fields{"wrap_errors": true}}), wrapping: true},
		{name: "the override turns off what sgl.yaml asks", setting: "      wrap_errors: true\n", override: settings(fields{"go": fields{"wrap_errors": false}}), wrapping: false},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			files := shelfProject()
			files["sgl.yaml"] = shelfConfiguration + testCase.setting

			response := run(t, files, testCase.override)

			require.True(t, response.OK, response.Error)
			require.Zero(t, response.Counts.Errors, response.Diagnostics)
			require.Equal(t, testCase.wrapping, response.Config.WrapErrors)
			require.Equal(t, testCase.wrapping, strings.Contains(findFile(t, response, "authors.sql.go").Content, "sglWrapError("))
		})
	}
}

func TestRunAppliesTheDialectOptionOverrides(t *testing.T) {
	t.Parallel()

	for _, testCase := range dialectOptionOverrides {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			response := run(t, testCase.files, testCase.override)

			require.True(t, response.OK, response.Error)
			require.Zero(t, response.Counts.Errors, response.Diagnostics)
			require.Empty(t, response.Config.Warnings)
			testCase.check(t, response)
		})
	}
}

func TestRunLeavesOutADialectOptionTheDialectDoesNotTake(t *testing.T) {
	t.Parallel()

	response := run(t, starter(t, "sqlite"), settings(fields{"dialect_options": fields{"group_by_use_nulls": true, "ansi_quotes": false, "search_path": []string{"library"}}}))

	require.True(t, response.OK, response.Error)
	require.Zero(t, response.Counts.Errors, response.Diagnostics)
	require.Equal(t, []string{
		"dialect_options.group_by_use_nulls does not apply to sqlite; the playground left it out",
		"dialect_options.ansi_quotes does not apply to sqlite; the playground left it out",
		"dialect_options.search_path does not apply to sqlite; the playground left it out",
	}, response.Config.Warnings)
	require.Nil(t, response.Config.GroupByUseNulls)
	require.Nil(t, response.Config.ANSIQuotes)
	require.Empty(t, response.Config.SearchPath)
}

func TestRunRefusesOverridesTheConfigurationRefuses(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name     string
		override json.RawMessage
		message  string
	}{
		{name: "an unknown json case", override: settings(fields{"go": fields{"json_tags": fields{"case": "kebab"}}}), message: `go.json_tags.case "kebab" must be snake, camel or pascal`},
		{name: "a json struct tag", override: settings(fields{"go": fields{"struct_tags": map[string]string{"json": "{name}"}}}), message: "go.struct_tags cannot give json, which the json tag settings shape"},
		{name: "an interface name that is no identifier", override: settings(fields{"go": fields{"interface": fields{"enabled": true, "name": "My Store"}}}), message: `go.interface.name "My Store" must be a Go identifier`},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			response := run(t, starter(t, "sqlite"), testCase.override)

			require.False(t, response.OK)
			require.False(t, response.Internal)
			require.Contains(t, response.Error, "the playground's settings")
			require.Contains(t, response.Error, testCase.message)
		})
	}
}

func TestRunRefusesAnOverrideLargerThanThePlaygroundTakes(t *testing.T) {
	t.Parallel()

	manyTags, manyPackages := map[string]string{}, map[string]string{}
	for index := range 65 {
		manyTags[fmt.Sprintf("tag%d", index)] = "{name}"
		manyPackages[fmt.Sprintf("example.com/kit%d", index)] = "kit"
	}
	testCases := []struct {
		name     string
		override json.RawMessage
		message  string
	}{
		{
			name:     "too many struct tags",
			override: settings(fields{"go": fields{"struct_tags": manyTags}}),
			message:  "settings.go.struct_tags holds 65 entries, more than the playground takes: at most 64",
		},
		{
			name:     "too many package names",
			override: settings(fields{"go": fields{"types": fields{"package_names": manyPackages}}}),
			message:  "settings.go.types.package_names holds 65 entries, more than the playground takes: at most 64",
		},
		{
			name:     "too long a search path",
			override: settings(fields{"dialect_options": fields{"search_path": make([]string, 65)}}),
			message:  "settings.dialect_options.search_path holds 65 entries, more than the playground takes: at most 64",
		},
		{
			name:     "a struct tag value too long",
			override: settings(fields{"go": fields{"struct_tags": map[string]string{"db": strings.Repeat("é", 257)}}}),
			message:  "settings.go.struct_tags.db holds a text of 257 characters, more than the playground takes: at most 256",
		},
		{
			name:     "a dialect name too long",
			override: settings(fields{"dialect": strings.Repeat("x", 300)}),
			message:  "settings.dialect holds a text of 300 characters, more than the playground takes: at most 256",
		},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			response := run(t, starter(t, "sqlite"), testCase.override)

			require.False(t, response.OK)
			require.False(t, response.Internal)
			require.Equal(t, "the playground's settings: "+testCase.message, response.Error)
		})
	}
}

func TestRunTakesAnOverrideAtThePlaygroundsLimits(t *testing.T) {
	t.Parallel()

	tags := map[string]string{}
	for index := range 64 {
		tags[fmt.Sprintf("tag%d", index)] = strings.Repeat("n", 256)
	}

	response := run(t, starter(t, "sqlite"), settings(fields{"go": fields{"struct_tags": tags}}))

	require.True(t, response.OK, response.Error)
	require.Len(t, response.Config.StructTags, 64)
}

func TestRunHoldsParserLimitsToThePlaygrounds(t *testing.T) {
	t.Parallel()

	nested := "-- sgl.query(Nested, one)\nSELECT " + strings.Repeat("(", 1000) + "1" + strings.Repeat(")", 1000) + " AS deep;\n"
	testCases := []struct {
		name     string
		dialect  string
		options  string
		queries  string
		warnings []string
		refused  bool
	}{
		{
			name:    "parse depth and tokens raised to their ceilings",
			dialect: "sqlite",
			options: "      max_parse_depth: 4096\n      max_tokens_per_statement: 1000000\n",
			queries: nested,
			warnings: []string{
				"dialect_options.max_parse_depth 4096 is above the playground's limit; the playground used 256",
				"dialect_options.max_tokens_per_statement 1000000 is above the playground's limit; the playground used 100000",
			},
			refused: true,
		},
		{
			name:    "parse depth raised past its ceiling",
			dialect: "sqlite",
			options: "      max_parse_depth: 100000000\n",
			queries: nested,
			warnings: []string{
				"dialect_options.max_parse_depth 100000000 is above the playground's limit; the playground used 256",
			},
			refused: true,
		},
		{
			name:     "type depth raised past its ceiling",
			dialect:  "clickhouse",
			options:  "      max_type_parse_depth: 1000\n",
			queries:  "-- sgl.query(One, one)\nSELECT 1 AS one;\n",
			warnings: []string{"dialect_options.max_type_parse_depth 1000 is above the playground's limit; the playground used 64"},
			refused:  false,
		},
		{
			name:     "limits lowered below the playground's",
			dialect:  "sqlite",
			options:  "      max_parse_depth: 100\n      max_tokens_per_statement: 5000\n",
			queries:  "-- sgl.query(One, one)\nSELECT 1 AS one;\n",
			warnings: []string{},
			refused:  false,
		},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			files := starter(t, testCase.dialect)
			files["sgl.yaml"] = "version: 1\ndatabases:\n  - name: app\n    dialect: " + testCase.dialect + "\n    dialect_options:\n" + testCase.options
			files["db/queries/example.sql"] = testCase.queries

			scaling.Within(t, time.Second, func(ctx context.Context) {
				response := session.Run(ctx, session.Request{Files: files, Settings: nil, SkipFailingQueries: false, V: session.ProtocolVersion})

				require.True(t, response.OK, response.Error)
				require.Equal(t, testCase.warnings, response.Config.Warnings)
				if testCase.refused {
					require.Positive(t, response.Counts.Errors, "the nesting is deeper than the playground's limit")
					return
				}
				require.Zero(t, response.Counts.Errors, response.Diagnostics)
			})
		})
	}
}

func TestRunValidatesAConfigurationOfManyDatabasesQuickly(t *testing.T) {
	t.Parallel()

	var configuration strings.Builder
	configuration.WriteString("version: 1\ndatabases:\n  - name: app\n    dialect: sqlite\n")
	for index := range 255 {
		fmt.Fprintf(&configuration, "  - {name: d%d, dialect: sqlite, go: {out: gen/d%d}}\n", index, index)
	}
	files := starter(t, "sqlite")
	files["sgl.yaml"] = configuration.String()

	scaling.Within(t, time.Second, func(ctx context.Context) {
		response := session.Run(ctx, session.Request{Files: files, SkipFailingQueries: false, Settings: settings(fields{"go": fields{"json_tags": fields{"case": "camel"}}}), V: session.ProtocolVersion})

		require.True(t, response.OK, response.Error)
		require.Equal(t, "camel", response.Config.JSONCase)
	})
}

func TestSettingsMergeAndValidateDatabaseSections(t *testing.T) {
	t.Parallel()
	files := starter(t, "sqlite")
	files["sgl.yaml"] = "version: 1\ndatabases:\n  - name: app\n    dialect: sqlite\n    go:\n      wrap_errors: true\n      json_tags: {case: camel, omitempty: true}\n      struct_tags: {db: '{name}'}\n"
	response := run(t, files, settings(fields{"go": fields{"wrap_errors": false, "json_tags": fields{"omitempty": false}, "struct_tags": fields{}}}))
	require.True(t, response.OK, response.Error)
	require.False(t, response.Config.WrapErrors)
	require.Equal(t, "camel", response.Config.JSONCase)
	require.False(t, response.Config.JSONOmitEmpty)
	require.Empty(t, response.Config.StructTags)
	for _, input := range []string{`{"name":"other"}`, `{"go":{"prepard":true}}`, `{"go":{"prepared":"yes"}}`, `{"dialect_options":{"ansi_quotes":"yes"}}`, `{"go":{"prepared":null}}`, `{"go":{"types":{"overrides":[{"tablee":"users"}]}}}`, `{"go":[]}`} {
		failure := run(t, files, json.RawMessage(input))
		require.False(t, failure.OK, input)
		require.False(t, failure.Internal, input)
	}
}
