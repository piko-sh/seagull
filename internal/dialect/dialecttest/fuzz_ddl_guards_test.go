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
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/app"
	"seagull.sh/seagull/internal/diag"
	"seagull.sh/seagull/internal/dialect/dialects"
)

func TestGenerateGuardedDDLGrammar(t *testing.T) {
	for _, profile := range []struct{ engine, version string }{
		{"postgres", ""}, {"cockroachdb", ""}, {"timescaledb", ""}, {"sqlite", ""}, {"duckdb", ""}, {"clickhouse", ""},
		{"mysql", "8.4.13"}, {"mysql", "9.0"}, {"mysql", "9.1"}, {"mysql", "9.7.4"}, {"mariadb", "11.4"}, {"mariadb", "12.3.3"},
	} {
		t.Run(profile.engine+profile.version, func(t *testing.T) {
			engine, err := dialects.New(profile.engine, dialects.Options{ServerVersion: profile.version})
			require.NoError(t, err)
			for choice := range ddlGuardCases {
				input := string([]byte{byte(choice), byte(choice % 2)})
				problems, err := generateInvariantProblems(t.Context(), engine, guardedDDLModel, input, fuzzInputDeadline)
				require.NoError(t, err)
				if len(problems) != 0 {
					info := engine.Info()
					t.Errorf("%s: %v", newDDLGuardCase(&info, input).migration, problems)
				}
			}
		})
	}
}

func TestMariaDBGuardedIndexLeavesForeignKeyBackingIndex(t *testing.T) {
	const definitions = `CREATE TABLE p7_parent(id INT PRIMARY KEY);
CREATE TABLE p7_child(id INT, parent_id INT, FOREIGN KEY(parent_id) REFERENCES p7_parent(id));
CREATE INDEX p7_keep ON p7_child(id);`
	for _, candidate := range []string{"", "\nCREATE INDEX IF NOT EXISTS p7_keep ON p7_child(parent_id);"} {
		engine, err := dialects.New("mariadb", dialects.Options{})
		require.NoError(t, err)
		generator, err := app.New(engine)
		require.NoError(t, err)
		actual, diagnostics := catalogueFromMigration(t, generator, definitions+candidate)
		require.Empty(t, diagnostics)
		columns := map[string][]string{}
		for _, index := range actual.LookupTable("", "p7_child").Indexes {
			columns[index.Name] = index.Columns
		}
		require.Equal(t, map[string][]string{"parent_id": {"parent_id"}, "p7_keep": {"id"}}, columns)
	}
}

func TestMariaDBRejectsCombinedCreateGuards(t *testing.T) {
	for _, version := range []string{"11.4", "12.3.3"} {
		engine, err := dialects.New("mariadb", dialects.Options{ServerVersion: version})
		require.NoError(t, err)
		generator, err := app.New(engine)
		require.NoError(t, err)
		for _, statement := range []string{"CREATE OR REPLACE INDEX IF NOT EXISTS mixed ON source_items(id);", "CREATE OR REPLACE VIEW IF NOT EXISTS mixed AS SELECT id FROM source_items;"} {
			_, diagnostics := catalogueFromMigration(t, generator, "CREATE TABLE source_items (id INT);\n"+statement)
			require.Len(t, diagnostics, 1, statement)
			d := diagnostics[0]
			require.Equal(t, diag.CodeParseError, d.Code)
			require.Equal(t, 2, d.Line)
			require.Equal(t, strings.Index(statement, "IF NOT EXISTS")+1, d.Column)
			require.Contains(t, d.Message, "OR REPLACE and IF NOT EXISTS")
		}
	}
}
