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

package dialecttest_test

import (
	"maps"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/app"
	"seagull.sh/seagull/internal/diag"
	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/dialect/dialectkit"
	"seagull.sh/seagull/internal/fault"
)

type ddlForm struct{ engine, name string }

func ddlProfiles(group string) []string {
	switch group {
	case "pg":
		return []string{"postgres", "cockroachdb", "timescaledb"}
	case "my":
		return []string{"mysql", "mariadb"}
	default:
		return []string{group}
	}
}

func ddlForms(t *testing.T, rows []ddlFormRow) map[ddlForm]string {
	t.Helper()
	result := make(map[ddlForm]string)
	for _, row := range rows {
		value := row.sql
		if value == "" {
			value = row.reason
		}
		for name := range strings.FieldsSeq(row.names) {
			for group := range strings.FieldsSeq(row.dialects) {
				for _, engine := range ddlProfiles(group) {
					form := ddlForm{engine: engine, name: name}
					require.NotContains(t, result, form)
					result[form] = value
				}
			}
		}
	}
	return result
}

func parseDDLForm(t *testing.T, engine dialect.ParserPort, sql string) (*ast.SchemaChange, error) {
	t.Helper()
	statements, err := engine.ParseStatements(t.Context(), sql)
	if err != nil {
		return nil, err
	}
	require.Len(t, statements, 1, "%s", sql)
	return engine.ApplyDDL(t.Context(), nil, statements[0])
}

func ddlWithoutMutation(form ddlForm) bool {
	switch form.name {
	case "Install", "Load", "AlterSequence", "Truncate", "Optimize", "System", "Use", "Show", "Set", "Explain", "DescribeTable", "CheckTable":
		return true
	}
	return false
}

func TestDDLFormEnds(t *testing.T) {
	t.Parallel()
	forms := ddlForms(t, ddlFormRows)
	opaque := ddlForms(t, ddlOpaqueRows)
	for form := range opaque {
		require.Contains(t, forms, form)
	}
	fixtures := conformanceFixtures()
	keys := slices.SortedFunc(maps.Keys(forms), func(a, b ddlForm) int {
		if a.engine != b.engine {
			return strings.Compare(a.engine, b.engine)
		}
		return strings.Compare(a.name, b.name)
	})
	for _, form := range keys {
		fixture, ok := fixtures[form.engine]
		require.True(t, ok, "unknown dialect %q", form.engine)
		t.Run(form.engine+"/"+form.name, func(t *testing.T) {
			engine := fixture.NewDialect()
			sql := forms[form]
			change, err := parseDDLForm(t, engine, sql)
			require.NoError(t, err, "base %s", sql)
			if ddlWithoutMutation(form) {
				require.Nil(t, change)
			} else {
				require.NotNil(t, change, "missing mutation for %s", sql)
			}
			if form.name == "CreateHypertable" {

				_, err = parseDDLForm(t, engine, strings.TrimSuffix(sql, ")")+",")
				require.ErrorIs(t, err, fault.ErrParse)
				return
			}
			suffixes := []string{" )"}
			if reason, ok := opaque[form]; ok {
				t.Log(reason)
			} else {
				suffixes = append(suffixes, " ddl_tail_a ddl_tail_b")
			}
			for _, suffix := range suffixes {
				_, err = parseDDLForm(t, engine, sql+suffix)
				require.ErrorIs(t, err, fault.ErrParse, "accepted %s%s", sql, suffix)
				var syntax *dialectkit.ParseError
				require.ErrorAs(t, err, &syntax)
				offset := len(sql)
				if form.name == "CreateContinuousAggregate" {

					offset = strings.LastIndex(sql, "WITH NO DATA")
				}
				require.GreaterOrEqual(t, syntax.Position, offset, "location for %s%s: %v", sql, suffix, err)
				var panicErr *dialectkit.PanicError
				require.NotErrorAs(t, err, &panicErr)
			}
		})
	}
}

func TestDDLRefusalLeavesCatalogueIntact(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"postgres":    "ALTER TABLE sample RENAME COLUMN id TO identifier",
		"timescaledb": "ALTER TABLE sample RENAME COLUMN id TO identifier",
		"cockroachdb": "ALTER TABLE sample RENAME COLUMN id TO identifier",
		"sqlite":      "CREATE TRIGGER sample_tr AFTER INSERT ON sample BEGIN SELECT CASE WHEN NEW.id=1 THEN 'END)' ELSE 'other' END; SELECT NEW.id; END",
		"clickhouse":  "USE archive",
	}
	fixtures := conformanceFixtures()
	for name, sql := range cases {
		t.Run(name, func(t *testing.T) {
			fixture := fixtures[name]
			analyser, err := app.NewAnalyser(fixture.NewDialect())
			require.NoError(t, err)
			const bad = "ddl_tail_a"
			source := "\n" + sql + " " + bad + " ddl_tail_b;"
			base := "CREATE TABLE sample(id INTEGER PRIMARY KEY);"
			if name == "clickhouse" {
				base = "CREATE TABLE sample(id Int32) ENGINE = Memory;"
			}
			files := fstest.MapFS{"m/001_items.up.sql": {Data: []byte(base)}, "m/002_stray.up.sql": {Data: []byte(source)}}
			catalogue, diagnostics, err := analyser.Catalogue(t.Context(), app.AnalysisInput{Migrations: files, MigrationDir: "m"})
			require.NoError(t, err)
			require.Len(t, diagnostics, 1)
			problem := diagnostics[0]
			require.Equal(t, diag.CodeParseError, problem.Code)
			require.Equal(t, "002_stray.up.sql", problem.Filename)
			require.Equal(t, 2, problem.Line)
			require.Equal(t, len(sql)+2, problem.Column)
			require.Equal(t, problem.Column+len(bad), problem.EndColumn)
			require.NotNil(t, catalogue.FindColumn("", "sample", "id"))
			require.Nil(t, catalogue.FindColumn("", "sample", "identifier"))
		})
	}
}

func TestUnsupportedTypeComment(t *testing.T) {
	t.Parallel()
	fixtures := conformanceFixtures()
	for _, name := range []string{"sqlite", "mysql", "mariadb"} {
		t.Run(name, func(t *testing.T) {
			engine := fixtures[name].NewDialect()
			analyser, err := app.NewAnalyser(engine)
			require.NoError(t, err)
			const source = "CREATE TABLE kept(id INTEGER);\n   cOmMeNt /* gap */ ON\nTYPE integer IS 'marker';\nCREATE TABLE later(id INTEGER);"
			files := fstest.MapFS{"m/001_comments.up.sql": {Data: []byte(source)}}
			catalogue, diagnostics, err := analyser.Catalogue(t.Context(), app.AnalysisInput{Migrations: files, MigrationDir: "m"})
			require.NoError(t, err)
			require.Len(t, diagnostics, 1)
			problem := diagnostics[0]
			require.Equal(t, diag.CodeParseError, problem.Code)
			require.Equal(t, "001_comments.up.sql", problem.Filename)
			require.Equal(t, 2, problem.Line)
			require.Equal(t, 4, problem.Column)
			require.Equal(t, problem.Column+len("cOmMeNt"), problem.EndColumn)
			require.NotNil(t, catalogue.FindColumn("", "kept", "id"))
			require.NotNil(t, catalogue.FindColumn("", "later", "id"))

			for _, other := range []string{"COMMENT ON TABLE kept IS 'marker'", "COMMENT ON `TYPE` integer IS 'marker'", "`COMMENT` ON TYPE integer IS 'marker'"} {
				change, err := parseDDLForm(t, engine, other)
				require.NoError(t, err, other)
				require.Nil(t, change, other)
			}
		})
	}
}

func TestDDLFormOptions(t *testing.T) {
	t.Parallel()
	fixtures := conformanceFixtures()
	for form, sql := range ddlForms(t, ddlOptionRows) {
		t.Run(form.engine+"/"+form.name, func(t *testing.T) {
			change, err := parseDDLForm(t, fixtures[form.engine].NewDialect(), sql)
			require.NoError(t, err, sql)
			switch form.name {
			case "RoutineOptions", "ProcedureOptions":
				require.Equal(t, "SELECT 1", change.Op.(*ast.CreateFunction).Function.BodySQL)
			case "SQLStandardBody":
				require.Equal(t, "RETURN (1 + 2)", change.Op.(*ast.CreateFunction).Function.BodySQL)
			}
		})
	}
}

func TestClickHouseUseEndsAtTheDatabase(t *testing.T) {
	t.Parallel()
	engine := conformanceFixtures()["clickhouse"].NewDialect()
	const sql = "USE archive "
	for _, suffix := range []string{"FORMAT Null", "SETTINGS max_threads = 1", "INTO OUTFILE 'outfile'"} {
		_, err := parseDDLForm(t, engine, sql+suffix)
		var syntax *dialectkit.ParseError
		require.ErrorAs(t, err, &syntax, suffix)
		require.Equal(t, len(sql), syntax.Position)
	}
}
