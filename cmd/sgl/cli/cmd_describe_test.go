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

package cli_test

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/cmd/sgl/cli"
	"seagull.sh/seagull/cmd/sgl/internal/clitest"
	"seagull.sh/seagull/sdk/emit"
	"seagull.sh/seagull/sdk/emit/emit_driver_databasesql"
)

func TestDescribe(t *testing.T) {
	t.Parallel()

	project := sqliteProject(t)
	result := project.Run("describe", "GetAuthor")
	requireCode(t, result, 0)
	assert.Contains(t, result.Stdout, `GetAuthor (one) in database "app", db/queries/example.sql:1`)
	assert.Contains(t, result.Stdout, "Parameters:\n    ?1  id  bigint  not null", "a SQLite parameter is shown as SQLite writes it")
	assert.Contains(t, result.Stdout, "bio   text    null      authors.bio")
	assert.Contains(t, result.Stdout, "Go:\n    const getAuthorSQL = `SELECT id, name, bio FROM authors WHERE id = ?1;`\n")
	assert.Contains(t, result.Stdout, "type GetAuthorRow struct {")
	assert.Contains(t, result.Stdout, "func (queries *Queries) GetAuthor(ctx context.Context, id int64) (GetAuthorRow, error)")

	result = project.Run("describe", "CreateAuthor", "--format", "json")
	requireCode(t, result, 0)
	var described struct {
		Name       string `json:"name"`
		Command    string `json:"command"`
		Go         string `json:"go"`
		Parameters []struct {
			Name        string `json:"name"`
			Placeholder string `json:"placeholder"`
			Nullable    bool   `json:"nullable"`
		} `json:"parameters"`
		Columns []any `json:"columns"`
	}
	require.NoError(t, json.Unmarshal([]byte(result.Stdout), &described))
	assert.Equal(t, "CreateAuthor", described.Name)
	assert.Equal(t, "exec", described.Command)
	require.Len(t, described.Parameters, 2)
	assert.Equal(t, "name", described.Parameters[0].Name)
	assert.Equal(t, "?2", described.Parameters[1].Placeholder)
	assert.True(t, described.Parameters[1].Nullable)
	assert.Empty(t, described.Columns)
	assert.Contains(t, described.Go, "CreateAuthorParams")
	assert.Contains(t, described.Go, "const createAuthorSQL = `INSERT INTO authors (name, bio) VALUES (?1, ?2);`\n\n")

	result = project.Run("describe", "GetAuthr")
	requireCode(t, result, 2)
	assert.Contains(t, result.Stderr, `did you mean "GetAuthor"?`)

	requireCode(t, project.Run("describe"), 2)
	requireCode(t, project.Run("describe", "GetAuthor", "--format", "yaml"), 2)
}

func TestDescribeWithoutGeneratedCode(t *testing.T) {
	t.Parallel()

	project := sqliteProject(t)
	project.Write("db/queries/broken.sql", "-- sgl.query(Broken, one)\nSELECT id FROM authors WHERE name = 'unterminated;\n")
	result := project.Run("describe", "ListAuthors")
	requireCode(t, result, 0)
	assert.Contains(t, result.Stdout, "Parameters:\n    none")
	assert.NotContains(t, result.Stdout, "Go:")
}

func TestDescribeShowsParametersInTheDialectsForm(t *testing.T) {
	t.Parallel()

	tests := []struct {
		dialect string
		want    string
	}{
		{dialect: "postgres", want: "Parameters:\n    $1  id"},
		{dialect: "mysql", want: "Parameters:\n    ?  id"},
		{dialect: "clickhouse", want: "Parameters:\n    {p_id:UInt64}  id  UInt64"},
	}
	for _, testCase := range tests {
		t.Run(testCase.dialect, func(t *testing.T) {
			t.Parallel()

			project := clitest.NewProject(t)
			requireCode(t, project.Run("init", "--dialect", testCase.dialect), 0)
			result := project.Run("describe", "GetAuthor")
			requireCode(t, result, 0)
			assert.Contains(t, result.Stdout, testCase.want)
		})
	}
}

func TestDescribeFindsAQueryByItsHeaderOrMethodName(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		asked  string
		header string
	}{
		{name: "a snake_case header by its header name", asked: "get_report_by_id", header: "get_report_by_id"},
		{name: "a snake_case header by its method name", asked: "GetReportByID", header: "get_report_by_id"},
		{name: "a camelCase header by its method name", asked: "GetReportByID", header: "getReportByID"},
		{name: "a PascalCase header by its name", asked: "GetReportByID", header: "GetReportByID"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			project := sqliteProject(t)
			project.Write("db/queries/reports.sql", "-- sgl.query("+testCase.header+", one)\nSELECT id, name FROM authors WHERE id = ?1;\n")
			result := project.Run("describe", testCase.asked)
			requireCode(t, result, 0)
			require.Contains(t, result.Stdout, testCase.header+" (one) in database \"app\", db/queries/reports.sql:1")
			require.Contains(t, result.Stdout, "Go:\n    const ")
			require.Contains(t, result.Stdout, "func (queries *Queries) GetReportByID(ctx context.Context, id int64) (GetReportByIDRow, error)")
		})
	}
}

func TestDescribeSuggestsAMethodName(t *testing.T) {
	t.Parallel()

	project := sqliteProject(t)
	project.Write("db/queries/reports.sql", "-- sgl.query(get_report_by_id, one)\nSELECT id, name FROM authors WHERE id = ?1;\n")
	result := project.Run("describe", "GetReportById")
	requireCode(t, result, 2)
	require.Contains(t, result.Stderr, `did you mean "GetReportByID"?`)
}

func TestDescribeFindsAQueryWhoseMethodAvoidsAGeneratedName(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		asked string
	}{
		{name: "by its header name", asked: "WithTx"},
		{name: "by the method the generated code gives it", asked: "WithTx2"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			project := sqliteProject(t)
			project.Write("db/queries/transactions.sql", "-- sgl.query(WithTx, many)\nSELECT id FROM authors;\n")
			result := project.Run("describe", testCase.asked)
			requireCode(t, result, 0)
			require.Contains(t, result.Stdout, "WithTx (many) in database \"app\", db/queries/transactions.sql:1")
			require.Contains(t, result.Stdout, "func (queries *Queries) WithTx2(ctx context.Context) ([]WithTx2Row, error)")
			require.NotContains(t, result.Stdout, "type Queries struct")
		})
	}
}

func TestDescribePrintsTheSQLWithoutItsDirectiveLines(t *testing.T) {
	t.Parallel()

	project := sqliteProject(t)
	project.Write("db/queries/reports.sql", "-- sgl.query(GetReport, one)\n-- Reads one report.\n-- :id as sgl.param(report_id)\n"+
		"SELECT id, name FROM authors WHERE id = :id;\n")

	result := project.Run("describe", "GetReport")
	requireCode(t, result, 0)
	require.Contains(t, result.Stdout, "SQL:\n    -- Reads one report.\n    SELECT id, name FROM authors WHERE id = ?1;\n\n")

	result = project.Run("describe", "GetReport", "--format", "json")
	requireCode(t, result, 0)
	var described struct {
		SQL string `json:"sql"`
	}
	require.NoError(t, json.Unmarshal([]byte(result.Stdout), &described))
	require.Equal(t, "-- Reads one report.\nSELECT id, name FROM authors WHERE id = ?1;", described.SQL)
}

func TestDescribeShowsTheQueryMethodWhenABuilderMethodSharesItsName(t *testing.T) {
	t.Parallel()

	project := sqliteProject(t)
	project.Write("db/queries/browse.sql", "-- sgl.query(Browse, many, dynamic: runtime)\nSELECT id, name FROM authors;\n\n"+
		"-- sgl.query(Count, one)\nSELECT count(*) AS total FROM authors;\n")

	result := project.RunWith(t.Context(), nil, "describe", "Count")

	requireCode(t, result, 0)
	assert.Contains(t, result.Stdout, "func (queries *Queries) Count(ctx context.Context)")
	assert.Contains(t, result.Stdout, "SELECT count(*) AS total FROM authors")
	assert.NotContains(t, result.Stdout, "BrowseBuilder")
}

func TestDescribeShowsTheEmittedNativeJSONSetting(t *testing.T) {
	t.Parallel()
	const setting = "output_format_native_use_flattened_dynamic_and_json_serialization"
	for _, driver := range []string{"database/sql", "clickhouse"} {
		t.Run(driver, func(t *testing.T) {
			t.Parallel()
			project := clitest.NewProject(t)
			project.Write("sgl.yaml", "databases:\n  - name: app\n    dialect: clickhouse\n    go:\n      driver: "+driver+"\n")
			project.Write("db/migrations/001_docs.up.sql", "CREATE TABLE docs(id Int32, data JSON) ENGINE=Memory;\n")
			for _, tc := range []struct {
				name, sql, want string
			}{
				{"native-star", "SELECT * FROM docs;", "SELECT * FROM docs SETTINGS " + setting + " = 1;"},
				{"star and list", "SELECT * FROM docs WHERE id IN {ids:Array(Int32)};", "SELECT * FROM docs WHERE id IN {p_ids:Array(Int32)} SETTINGS " + setting + " = 1;"},
				{"existing-setting", "SELECT data FROM docs SETTINGS max_threads=2 FORMAT Native;",
					"SELECT data FROM docs SETTINGS max_threads=2, " + setting + " = 1 FORMAT Native;"},
				{"explicit-setting", "SELECT data FROM docs SETTINGS " + setting + "=0;", "SELECT data FROM docs SETTINGS " + setting + "=0;"},
				{"wrapped", "SELECT toJSONString(data) AS text FROM docs;", "SELECT toJSONString(data) AS text FROM docs;"},
				{"scalar", "SELECT id FROM docs;", "SELECT id FROM docs;"},
				{"runtime", "SELECT data FROM docs;", "SELECT data FROM docs SETTINGS " + setting + " = 1;"},
				{"comment", "SELECT data FROM docs /* SETTINGS " + setting + " = 1 */;", "SELECT data FROM docs SETTINGS " + setting + " = 1 /* SETTINGS " + setting + " = 1 */;"},
				{"mixed", "SELECT data, toJSONString(data) AS text FROM docs;", "SELECT data, toJSONString(data) AS text FROM docs SETTINGS " + setting + " = 1;"},
			} {
				t.Run(tc.name, func(t *testing.T) {
					header := "-- sgl.query(ReadDocs, many)\n"
					if tc.name == "runtime" {
						header = "-- sgl.query(ReadDocs, many, dynamic: runtime)\n"
					}
					project.Write("db/queries/docs.sql", header+tc.sql+"\n")
					result := project.Run("describe", "ReadDocs", "--format", "json")
					requireCode(t, result, 0)
					var got struct{ SQL, Go string }
					require.NoError(t, json.Unmarshal([]byte(result.Stdout), &got))
					require.NotEmpty(t, got.Go)
					require.Equal(t, tc.want, got.SQL)
				})
			}
		})
	}
}

func TestDescribeGetsTheWireSettingFromTheConfiguredEmitter(t *testing.T) {
	t.Parallel()
	const setting = "output_format_native_use_flattened_dynamic_and_json_serialization"
	project := clitest.NewProject(t)
	project.Write("sgl.yaml", "databases:\n  - name: app\n    dialect: clickhouse\n    go:\n      driver: alternate\n")
	project.Write("db/migrations/001_docs.up.sql", "CREATE TABLE docs(data JSON) ENGINE=Memory;\n")
	project.Write("db/queries/docs.sql", "-- sgl.query(Find, many)\nSELECT * FROM docs /* SETTINGS "+setting+" = 1 */;\n")
	for _, tc := range []struct{ module, want string }{
		{"github.com/ClickHouse/clickhouse-go/v2", "SELECT * FROM docs SETTINGS " + setting + " = 1 /* SETTINGS " + setting + " = 1 */;"},
		{"example.org/other", "SELECT * FROM docs /* SETTINGS " + setting + " = 1 */;"},
		{"github.com/duckdb/duckdb-go/v2", "SELECT * FROM docs /* SETTINGS " + setting + " = 1 */;"},
	} {
		options := []cli.Option{cli.WithEmitter("alternate", func(*cli.EmitterRequest) (emit.EmitterPort, error) {
			return emit_driver_databasesql.New(emit_driver_databasesql.WithDriver(tc.module)), nil
		})}
		result := project.RunWith(t.Context(), options, "describe", "Find", "--format", "json")
		requireCode(t, result, 0)
		var got struct{ SQL, Go string }
		require.NoError(t, json.Unmarshal([]byte(result.Stdout), &got))
		require.Equal(t, tc.want, got.SQL)
		require.NotEmpty(t, got.Go)
		if tc.module == "github.com/duckdb/duckdb-go/v2" {
			require.Contains(t, got.Go, "CAST(", "the configured driver wraps the JSON output in the generated SQL")
		}
	}
	project.Write("db/queries/broken.sql", "-- sgl.query(Broken,one)\nSELECT 'unclosed;\n")
	options := []cli.Option{cli.WithEmitter("alternate", func(*cli.EmitterRequest) (emit.EmitterPort, error) {
		return emit_driver_databasesql.New(), nil
	})}
	result := project.RunWith(t.Context(), options, "describe", "Find", "--format", "json")
	requireCode(t, result, 0)
	var got struct{ SQL, Go string }
	require.NoError(t, json.Unmarshal([]byte(result.Stdout), &got))
	require.Equal(t, "SELECT * FROM docs /* SETTINGS "+setting+" = 1 */;", got.SQL)
	require.Empty(t, got.Go)
}

type describedSQLEmitter string

func (sql describedSQLEmitter) Emit(context.Context, *emit.Request) ([]emit.GeneratedFile, error) {
	source := "package store\ntype Queries struct{}\nconst findSQL = " + strconv.Quote(string(sql)) +
		"\nfunc (*Queries) Find() string { return findSQL }\n"
	return []emit.GeneratedFile{{Name: "find.go", Content: []byte(source)}}, nil
}

func TestDescribeReadsTheSettingFromIndependentlyWrittenSQL(t *testing.T) {
	t.Parallel()
	const setting = "output_format_native_use_flattened_dynamic_and_json_serialization"
	for _, tc := range []struct {
		name, emitted, display string
	}{
		{"unrelated trailing annotation", "SELECT toJSONString(data) FROM docs -- disabled: SETTINGS " + setting + " = 1;", "SELECT * FROM docs;"},
		{"independent outer setting", "SELECT data FROM docs SeTtInGs max_threads = 1, " + setting + " /* wire */ = TRUE FORMAT Native", "SELECT * FROM docs SETTINGS " + setting + " = 1;"},
		{"pre-format value wins", "SELECT data FROM docs SETTINGS " + setting + "=1 FORMAT Native SETTINGS " + setting + "=0", "SELECT * FROM docs SETTINGS " + setting + " = 1;"},
		{"quoted true", "SELECT data FROM docs SETTINGS `" + setting + "`='TrUe'", "SELECT * FROM docs SETTINGS " + setting + " = 1;"},
		{"upper-case identifier", "SELECT data FROM docs SETTINGS " + strings.ToUpper(setting) + "=1", "SELECT * FROM docs;"},
		{"nested setting", "SELECT * FROM (SELECT data FROM docs SETTINGS " + setting + " = 1) AS inside", "SELECT * FROM docs;"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			project := clitest.NewProject(t)
			project.Write("sgl.yaml", "databases:\n  - name: app\n    dialect: clickhouse\n    go:\n      driver: alternate\n")
			project.Write("db/migrations/001_docs.up.sql", "CREATE TABLE docs(data JSON) ENGINE=Memory;\n")
			project.Write("db/queries/docs.sql", "-- sgl.query(Find, many)\nSELECT * FROM docs;\n")
			options := []cli.Option{cli.WithEmitter("alternate", func(*cli.EmitterRequest) (emit.EmitterPort, error) {
				return describedSQLEmitter(tc.emitted), nil
			})}
			result := project.RunWith(t.Context(), options, "describe", "Find", "--format", "json")
			requireCode(t, result, 0)
			var got struct{ SQL, Go string }
			require.NoError(t, json.Unmarshal([]byte(result.Stdout), &got))
			require.Equal(t, tc.display, got.SQL)
			require.Contains(t, got.Go, tc.emitted)
		})
	}
}
