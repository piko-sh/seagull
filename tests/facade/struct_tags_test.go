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
	"context"
	"strings"

	"seagull.sh/seagull/sdk/analysis"
	"seagull.sh/seagull/sdk/dialect"
	"seagull.sh/seagull/sdk/emit"
	"testing"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull"
)

const tagQueries = `-- sgl.query(ListPosts, many)
SELECT id, title, author_id FROM posts;
`

var tagStyleCases = []struct {
	shape  func(*seagull.Preset)
	name   string
	model  []string
	row    []string
	absent []string
}{
	{
		name:  "the default writes the column's name as it is written",
		shape: func(*seagull.Preset) {},
		model: []string{"`json:\"id\"`", "`json:\"title\"`", "`json:\"author_id\"`"},
		row:   []string{"`json:\"id\"`", "`json:\"author_id\"`"},
	},
	{
		name: "camel case with omitempty",
		shape: func(chosen *seagull.Preset) {
			chosen.JSONTags = seagull.JSONTags{Case: seagull.JSONCaseCamel, Omit: false, OmitEmpty: true}
		},
		model:  []string{"`json:\"id,omitempty\"`", "`json:\"authorId,omitzero\"`"},
		row:    []string{"`json:\"authorId,omitzero\"`"},
		absent: []string{"json:\"author_id"},
	},
	{
		name:   "no json tags",
		shape:  func(chosen *seagull.Preset) { chosen.JSONTags.Omit = true },
		absent: []string{"json:"},
	},
	{
		name: "project-wide struct tags after json",
		shape: func(chosen *seagull.Preset) {
			chosen.StructTags = map[string]string{"db": "{name}", "yaml": "{name},omitempty"}
		},
		model: []string{"`json:\"author_id\" db:\"author_id\" yaml:\"author_id,omitempty\"`"},
		row:   []string{"`json:\"title\" db:\"title\" yaml:\"title,omitempty\"`"},
	},
}

func TestJSONTagOptionsAndStructTagsShapeEveryFieldHoldingAColumn(t *testing.T) {
	t.Parallel()

	for _, target := range featureTargets {
		for _, testCase := range tagStyleCases {
			t.Run(target.name+"/"+testCase.name, func(t *testing.T) {
				t.Parallel()

				chosen := seagull.DefaultPreset()
				testCase.shape(&chosen)
				generated := generateFeatureProject(t, target, tagQueries, chosen)

				for _, tag := range testCase.model {
					require.Contains(t, generated["models.go"], tag)
				}
				for _, tag := range testCase.row {
					require.Contains(t, generated["posts.sql.go"], tag)
				}
				for _, text := range testCase.absent {
					require.NotContains(t, generated["models.go"], text)
					require.NotContains(t, generated["posts.sql.go"], text)
				}
			})
		}
	}
}

func TestAColumnOverrideGivesItsColumnsFieldsStructTags(t *testing.T) {
	t.Parallel()

	for _, target := range featureTargets {
		t.Run(target.name, func(t *testing.T) {
			t.Parallel()

			chosen := seagull.DefaultPreset()
			chosen.StructTags = map[string]string{"db": "{name}"}
			overrides := seagull.WithTypeOverrides(
				seagull.TypeOverride{Column: "posts.title", StructTags: map[string]string{"validate": "required", "db": "headline"}},
				seagull.TypeOverride{Column: "posts.author_id", StructTags: map[string]string{"json": "-"}},
			)
			generated := generateFeatureProject(t, target, tagQueries, chosen, overrides)

			for _, file := range []string{"models.go", "posts.sql.go"} {
				require.Contains(t, generated[file], "`json:\"title\" db:\"headline\" validate:\"required\"`")
				require.Contains(t, generated[file], "`json:\"-\" db:\"author_id\"`")
				require.Contains(t, generated[file], "`json:\"id\" db:\"id\"`")
			}
		})
	}
}

func TestColumnDirectivesGiveStructTagsOverTheConfiguredOnes(t *testing.T) {
	t.Parallel()

	target := featureTargets[0]
	target.migration += "-- sgl.column(posts.title, struct_tags: 'validate:\"required,max=200\"')\n"
	queries := "-- sgl.query(ListPosts, many)\n" +
		"-- sgl.column(author_id, struct_tags: 'json:\"author\" binding:\"required\"')\n" +
		"SELECT id, title, author_id FROM posts;\n"
	overrides := seagull.WithTypeOverrides(seagull.TypeOverride{Column: "posts.title", StructTags: map[string]string{"validate": "required", "db": "title"}})

	generated := generateFeatureProject(t, target, queries, seagull.DefaultPreset(), overrides)

	require.Regexp(t, `Title\s+string\s+`+"`"+`json:"title" db:"title" validate:"required,max=200"`, generated["models.go"])
	require.Regexp(t, `AuthorID\s+Null\[int64\]\s+`+"`"+`json:"author_id"`, generated["models.go"])
	require.Regexp(t, `Title\s+string\s+`+"`"+`json:"title" db:"title" validate:"required,max=200"`, generated["posts.sql.go"])
	require.Regexp(t, `AuthorID\s+Null\[int64\]\s+`+"`"+`json:"author" binding:"required"`, generated["posts.sql.go"])
}

func TestStructTagsAGeneratedFieldCannotCarryAreRefused(t *testing.T) {
	t.Parallel()

	target := featureTargets[0]
	for _, testCase := range []struct {
		name     string
		override seagull.TypeOverride
		problem  string
	}{
		{name: "tags on a SQL type override", override: seagull.TypeOverride{SQLTypeName: "text", StructTags: map[string]string{"validate": "required"}}, problem: "StructTags can only be set on a column override"},
		{name: "a key holding a space", override: seagull.TypeOverride{Column: "posts.title", StructTags: map[string]string{"my key": "x"}}, problem: `struct tag key "my key"`},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			_, err := seagull.New(target.engine(), seagull.WithTypeOverrides(testCase.override))

			require.ErrorIs(t, err, seagull.ErrInvalidConfig)
			require.ErrorContains(t, err, testCase.problem)
		})
	}

	chosen := seagull.DefaultPreset()
	chosen.StructTags = map[string]string{"json": "{name}"}
	_, err := seagull.New(target.engine(), seagull.WithPreset(chosen))
	require.ErrorIs(t, err, seagull.ErrInvalidConfig)
}

func TestAStructTagsDirectiveThatIsNoTagIsReported(t *testing.T) {
	t.Parallel()

	target := featureTargets[0]
	target.migration += "-- sgl.column(posts.title, struct_tags: 'required')\n"
	queries := "-- sgl.query(ListPosts, many)\n-- sgl.column(id, struct_tags: 'db:\"a\" db:\"b\"')\nSELECT id, title FROM posts;\n"
	generator, err := seagull.New(target.engine(), seagull.WithEmitter(target.emitter()))
	require.NoError(t, err)

	input := featureProjectInput(target, queries)
	sql, err := generator.Analyser().Analyse(t.Context(), input.AnalysisInput)
	require.NoError(t, err)
	require.NoError(t, sql.Err())
	require.Len(t, sql.Queries, 1)

	report, err := generator.Generate(t.Context(), input)
	require.NoError(t, err)
	require.Error(t, report.Err())
	require.Empty(t, report.Files)
	var messages []string
	for _, diagnostic := range report.Diagnostics {
		if diagnostic.Code != seagull.CodeInvalidKeywordArgumentValue {
			continue
		}
		span := analysis.Span{Line: diagnostic.Line, Column: diagnostic.Column, EndLine: diagnostic.EndLine, EndColumn: diagnostic.EndColumn}
		if strings.HasSuffix(diagnostic.Filename, ".up.sql") {
			require.Equal(t, analysis.Span{Line: 6, Column: 28, EndLine: 6, EndColumn: 51}, span)
		} else {
			require.Equal(t, analysis.Span{Line: 2, Column: 32, EndLine: 2, EndColumn: 47}, span)
		}
		messages = append(messages, diagnostic.Message)
	}
	require.ElementsMatch(t, []string{
		`struct_tags for posts.title: the struct tag "required" must be written as key:"value" pairs separated by spaces`,
		`struct_tags for column "id": the struct tag "db:\"a\" db:\"b\"" gives the key db more than once`,
	}, messages)
}

func TestExternalSchemaFieldTagsReachThirdPartyEmitters(t *testing.T) {
	t.Parallel()
	target := featureTargets[0]
	target.migration += "CREATE VIEW headlines AS SELECT title AS heading FROM posts;\n"
	queries := "-- sgl.query(ListHeadlines, many)\n-- sgl.column(label, struct_tags: 'json:\"published\"')\n" +
		"WITH source_rows AS (SELECT heading FROM headlines) SELECT heading AS label, length(heading) AS length FROM source_rows;\n"
	input := featureProjectInput(target, queries)
	analyser, err := seagull.NewAnalyser(target.engine())
	require.NoError(t, err)
	catalogue, diagnostics, err := analyser.Catalogue(t.Context(), input.AnalysisInput)
	require.NoError(t, err)
	require.Empty(t, diagnostics)
	column := catalogue.FindColumn("", "posts", "title")
	require.NotNil(t, column)
	declaration := dialect.FieldDeclaration{Text: `db:"headline" json:"external"`, Filename: "declared.sql",
		Span: analysis.Span{Line: 9, Column: 4, EndLine: 9, EndColumn: 28}}
	column.FieldDeclarations = []dialect.FieldDeclaration{declaration}
	source := seagull.WithSchemaSource(&sharedSchema{catalogue: catalogue})
	var request *emit.Request
	emitter := emitterFunc(func(_ context.Context, received *emit.Request) ([]emit.GeneratedFile, error) {
		request = received
		return nil, nil
	})
	generator, err := seagull.New(target.engine(), source, seagull.WithEmitter(emitter),
		seagull.WithTypeOverrides(seagull.TypeOverride{Column: "posts.title", StructTags: map[string]string{"db": "configured", "yaml": "title"}}))
	require.NoError(t, err)
	result, err := generator.Generate(t.Context(), input)
	require.NoError(t, err)
	require.NoError(t, result.Err())
	require.NotNil(t, request)
	require.Equal(t, map[string]string{"db": "headline", "json": "external", "yaml": "title"}, request.ColumnTags("", "headlines", "heading"))
	require.Len(t, request.Queries, 1)
	require.Equal(t, map[string]string{"db": "headline", "json": "published", "yaml": "title"}, request.OutputTags(request.Queries[0], 0))
	require.Empty(t, request.OutputTags(request.Queries[0], 1))
	require.Empty(t, request.OutputTags(request.Queries[0], -1))
	require.Empty(t, request.ColumnTags("", "posts", "missing"))

	column.FieldDeclarations[0].Text = "broken"
	result, err = generator.Generate(t.Context(), input)
	require.NoError(t, err)
	require.Error(t, result.Err())
	require.Len(t, result.Diagnostics, 1)
	problem := result.Diagnostics[0]
	require.Equal(t, seagull.CodeInvalidKeywordArgumentValue, problem.Code)
	require.Equal(t, "declared.sql", problem.Filename)
	require.Equal(t, declaration.Span, analysis.Span{Line: problem.Line, Column: problem.Column, EndLine: problem.EndLine, EndColumn: problem.EndColumn})
	require.Contains(t, problem.Message, "struct_tags for posts.title")
}

func TestFieldTagsAlonePreserveInheritedTypeAndDestination(t *testing.T) {
	t.Parallel()
	target := featureTargets[0]
	target.migration += "-- sgl.column(posts.title, type: 'varchar')\n-- sgl.column(posts.title, go_type: 'example.com/fieldtypes.Label')\n"
	queries := "-- sgl.query(ListTitles, many)\n-- sgl.column(label, struct_tags: 'db:\"headline\"')\n" +
		"SELECT title AS label FROM posts;\n"
	input := featureProjectInput(target, queries)
	analyser, err := seagull.NewAnalyser(target.engine())
	require.NoError(t, err)
	report, err := analyser.Analyse(t.Context(), input.AnalysisInput)
	require.NoError(t, err)
	require.NoError(t, report.Err())
	column := report.Queries[0].OutputColumns[0]
	require.Equal(t, "varchar", column.SQLType.EngineName)
	files := generateFeatureProject(t, target, queries, seagull.DefaultPreset())
	require.Regexp(t, `Label\s+fieldtypes\.Label\s+`+"`"+`json:"label" db:"headline"`, files["posts.sql.go"])
}

func TestConfiguredAndMigrationFieldTagsProduceIdenticalFiles(t *testing.T) {
	t.Parallel()
	target := featureTargets[0]
	declared := target
	declared.migration += "-- sgl.column(posts.title, struct_tags: 'db:\"headline\" validate:\"required\"')\n"
	fromMigration := generateFeatureProject(t, declared, tagQueries, seagull.DefaultPreset())
	fromConfig := generateFeatureProject(t, target, tagQueries, seagull.DefaultPreset(), seagull.WithTypeOverrides(
		seagull.TypeOverride{Column: "posts.title", StructTags: map[string]string{"db": "headline", "validate": "required"}}))
	require.Equal(t, fromMigration, fromConfig)
}
