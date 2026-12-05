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

package sqltemplate_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/clickhouse"
	"seagull.sh/seagull/internal/dialect/postgres"
	"seagull.sh/seagull/internal/emit/emitkit"
	"seagull.sh/seagull/internal/sqlmodel"
	"seagull.sh/seagull/internal/sqltemplate"
)

const nativeSetting = "output_format_native_use_flattened_dynamic_and_json_serialization"
const settingsClause = " SETTINGS " + nativeSetting + " = 1"

func TestNativeJSONSettingPreservesTheStatementAndBuilderPlaces(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, sql, want string
	}{
		{"terminator and trailing comment", "SELECT data FROM t /* ; FORMAT Native */;", "SELECT data FROM t" + settingsClause + " /* ; FORMAT Native */;"},
		{"output format", "SELECT data FROM t ORDER BY id /* keep */ FORMAT Native;", "SELECT data FROM t ORDER BY id" + settingsClause + " /* keep */ FORMAT Native;"},
		{"existing settings", "SELECT data FROM t SETTINGS max_threads = 2 -- keep\n FORMAT Native;", "SELECT data FROM t SETTINGS max_threads = 2, " + nativeSetting + " = 1 -- keep\n FORMAT Native;"},
		{"settings after format", "SELECT data FROM t FORMAT Native SETTINGS max_threads = 2;", "SELECT data FROM t FORMAT Native SETTINGS max_threads = 2, " + nativeSetting + " = 1;"},
		{"settings around format", "SELECT data FROM t SETTINGS max_threads = 2 FORMAT Native SETTINGS max_block_size = 3;", "SELECT data FROM t SETTINGS max_threads = 2 FORMAT Native SETTINGS max_block_size = 3, " + nativeSetting + " = 1;"},
		{"explicit after format", "SELECT data FROM t SETTINGS max_threads = 2 FORMAT Native SETTINGS " + nativeSetting + " = 0;", ""},
		{"conflicting explicit settings", "SELECT data FROM t SETTINGS " + nativeSetting + " = 0 FORMAT Native SETTINGS " + nativeSetting + " = 1;", ""},
		{"explicit setting", "SELECT data FROM t SETTINGS max_threads = 1, " + nativeSetting + " = 0;", ""},
		{"explicit quoted setting", "SELECT data FROM t SETTINGS `" + nativeSetting + "` = true;", ""},
		{"setting in earlier arm", "SELECT data FROM t SETTINGS " + nativeSetting + " = 0 UNION ALL SELECT data FROM t ORDER BY id;", "SELECT data FROM t SETTINGS " + nativeSetting + " = 0 UNION ALL SELECT data FROM t ORDER BY id" + settingsClause + ";"},
		{"nested setting", "SELECT data FROM (SELECT data FROM t SETTINGS " + nativeSetting + " = 0) AS x;", "SELECT data FROM (SELECT data FROM t SETTINGS " + nativeSetting + " = 0) AS x" + settingsClause + ";"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			built, issues, input := buildTemplateInput(t, clickhouse.New(), tc.sql, func(input *sqltemplate.Input) {
				input.Query.OutputColumns = []sqlmodel.OutputColumn{{Name: "data", SQLType: sqlmodel.SQLType{Category: sqlmodel.TypeCategoryJSON}}}
			})
			require.Empty(t, issues)
			renderer := emitkit.Renderer{Query: input.Query, Form: input.Info.Placeholders.Execution, Placeholders: input.Info.Placeholders}
			plain, err := emitkit.Render(built.Template, &renderer)
			require.NoError(t, err)
			require.Equal(t, tc.sql, plain.SQL)
			renderer.NativeJSON = true
			result, err := emitkit.Render(built.Template, &renderer)
			require.NoError(t, err)
			want := tc.want
			if want == "" {
				want = tc.sql
			}
			require.Equal(t, want, result.SQL)
		})
	}
}

func TestNativeJSONBuilderFiltersBeforeOutputSettings(t *testing.T) {
	t.Parallel()
	sql := "SELECT data FROM t ORDER BY id LIMIT 2 SETTINGS max_threads = 1 FORMAT Native;"
	built, issues, input := buildTemplateInput(t, clickhouse.New(), sql, func(input *sqltemplate.Input) {
		input.Query.DynamicRuntime = true
		input.Query.OutputColumns = []sqlmodel.OutputColumn{{Name: "data", SQLType: sqlmodel.SQLType{Category: sqlmodel.TypeCategoryJSON}}}
	})
	require.Empty(t, issues)
	renderer := emitkit.Renderer{Query: input.Query, Form: input.Info.Placeholders.Execution, Placeholders: input.Info.Placeholders, NativeJSON: true}
	rows, err := emitkit.Render(built.Template, &renderer)
	require.NoError(t, err)
	require.Equal(t, "SELECT * FROM (SELECT data FROM t ORDER BY id LIMIT 2) AS result_rows SETTINGS max_threads = 1, "+nativeSetting+" = 1 FORMAT Native;", rows.SQL)
	at := strings.Index(rows.SQL, " SETTINGS")
	require.Equal(t, at, rows.Marks.Filter.InsertAt)
	require.Equal(t, at, rows.Marks.OrderBy.Start)
	require.Equal(t, at, rows.Marks.Pagination.Start)
	require.NotNil(t, built.CountTemplate)
	count, err := emitkit.Render(*built.CountTemplate, &renderer)
	require.NoError(t, err)
	require.Equal(t, "SELECT COUNT(*) FROM (SELECT data FROM t ORDER BY id LIMIT 2) AS result_rows SETTINGS max_threads = 1 FORMAT Native", count.SQL)
}

func TestNativeJSONSettingReadsTheOuterEmittedQuery(t *testing.T) {
	t.Parallel()
	engine := dialect.Wrap(clickhouse.New())
	setting := nativeSetting
	for _, tc := range []struct {
		name, sql string
		enabled   bool
	}{
		{"case, whitespace and comments", "SELECT 1 SeTtInGs /* update */ " + setting + " = /* wire */ TrUe FORMAT Native;", true},
		{"quoted name after format", "SELECT 1 FORMAT Native SETTINGS `" + setting + "` = '1';", true},
		{"line comment", "SELECT 1 -- disabled: SETTINGS " + setting + " = 1;", false},
		{"only in literal", "SELECT 'SETTINGS " + setting + " = 1' AS summary;", false},
		{"nested query only", "SELECT * FROM (SELECT 1 AS id SETTINGS " + setting + "=1) AS inside;", false},
		{"inner disabled and outer enabled", "SELECT * FROM (SELECT 1 AS id SETTINGS " + setting + "=0) AS inside SETTINGS " + setting + "=1;", true},
		{"outer override", "SELECT * FROM (SELECT 1 AS id SETTINGS " + setting + "=1) AS inside SETTINGS " + setting + "=0;", false},
		{"follows another setting", "SELECT 1 SETTINGS max_threads=1, " + setting + " = 'true';", true},
		{"not a literal", "SELECT 1 SETTINGS " + setting + " = 1 + 0;", false},
		{"old statement", "SELECT 1 SETTINGS " + setting + "=1; SELECT 2;", false},
		{"last statement", "SELECT 1; SELECT 2 SETTINGS " + setting + "=1;", true},
		{"before format enabled", "SELECT 1 SETTINGS " + setting + "=1 FORMAT Native SETTINGS " + setting + "=0;", true},
		{"before format disabled", "SELECT 1 SETTINGS " + setting + "=0 FORMAT Native SETTINGS " + setting + "=1;", false},
		{"after format supplies the value", "SELECT 1 SETTINGS max_threads=2 FORMAT Native SETTINGS " + setting + "=1;", true},
		{"last assignment enables", "SELECT 1 SETTINGS " + setting + "=0, " + setting + "=1;", true},
		{"last assignment disables", "SELECT 1 SETTINGS " + setting + "=1, " + setting + "=0;", false},
		{"uppercase setting name", "SELECT 1 SETTINGS " + strings.ToUpper(setting) + "=1;", false},
		{"uppercase quoted name", "SELECT 1 SETTINGS `" + strings.ToUpper(setting) + "`=1;", false},
		{"quoted mixed-case true", "SELECT 1 SETTINGS " + setting + "='TrUe';", true},
		{"outer compound", "SELECT 1 AS id UNION ALL SELECT 2 AS id SETTINGS " + setting + "=1;", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, tc.enabled, sqltemplate.NativeJSONSettingEnabled(t.Context(), engine, tc.sql))
		})
	}
	require.False(t, sqltemplate.NativeJSONSettingEnabled(t.Context(), dialect.Wrap(postgres.New()), "SELECT 1 SETTINGS "+setting+"=1"))
}
