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
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull"
	"seagull.sh/seagull/sdk/analysis"
	"seagull.sh/seagull/sdk/dialect"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_cockroachdb"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_postgres"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_timescaledb"
)

const competingRowAndEnum = `CREATE SCHEMA early;
CREATE SCHEMA late;
CREATE SCHEMA moved;
CREATE TYPE late.item AS ENUM ('later');
COMMENT ON TYPE late.item IS 'prior';
`

func TestTypeCommentRespectsDeclaredRelationOrder(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, relation, path, want string }{
		{"table first", "CREATE TABLE early.item (v integer)", "early, late", "prior"},
		{"view first", "CREATE VIEW early.item AS SELECT 1 AS v", "early, late", "prior"},
		{"materialized view first", "CREATE MATERIALIZED VIEW early.item AS SELECT 1 AS v", "early, late", "prior"},
		{"enum first", "CREATE TABLE early.item (v integer)", "late, early", "observed"},
		{"relation renamed away", "CREATE TABLE early.item (v integer); ALTER TABLE early.item RENAME TO former", "early, late", "observed"},
		{"relation renamed into place", "CREATE TABLE early.former (v integer); ALTER TABLE early.former RENAME TO item", "early, late", "prior"},
		{"table moved away", "CREATE TABLE early.item (v integer); ALTER TABLE early.item SET SCHEMA moved", "early, late", "observed"},
		{"table moved into place", "CREATE TABLE moved.item (v integer); ALTER TABLE moved.item SET SCHEMA early", "early, late", "prior"},
		{"removed table", "CREATE TABLE early.item (v integer); DROP TABLE early.item", "early, late", "observed"},
		{"recreated view", "CREATE TABLE early.item (v integer); DROP TABLE early.item; CREATE VIEW early.item AS SELECT 1 AS v", "early, late", "prior"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			project := competingRowAndEnum + tc.relation + "; SET search_path TO " + tc.path + "; COMMENT ON TYPE item IS 'observed';"
			catalogue, codes := replayDeclaredTypes(t, dialect_engine_postgres.New(), project)
			require.Empty(t, codes)
			require.Equal(t, tc.want, catalogue.Schemas["late"].Enums["item"].Comment)
		})
	}
}

func TestTypeDDLResolvesItsFirstDeclaredOwner(t *testing.T) {
	t.Parallel()
	for _, profile := range []struct {
		name           string
		engine         dialect.Dialect
		rowCommentCode string
	}{
		{"PostgreSQL", dialect_engine_postgres.New(), ""},
		{"TimescaleDB", dialect_engine_timescaledb.New(), ""},
		{"CockroachDB", dialect_engine_cockroachdb.New(), "Q010"},
	} {
		t.Run(profile.name, func(t *testing.T) {
			for _, tc := range []struct{ name, statement, enumSchema, enumName, enumMarker, rowCode string }{
				{"comment", "COMMENT ON TYPE item IS 'observed'", "late", "item", "observed", profile.rowCommentCode},
				{"rename", "ALTER TYPE item RENAME TO successor", "late", "successor", "prior", "Q010"},
				{"move", "ALTER TYPE item SET SCHEMA moved", "moved", "item", "prior", "Q010"},
				{"drop", "DROP TYPE item", "", "", "", "Q010"},
			} {
				for _, rowFirst := range []bool{true, false} {
					path := "late,early"
					if rowFirst {
						path = "early,late"
					}
					t.Run(tc.name+"/"+path, func(t *testing.T) {
						sql := competingRowAndEnum + "CREATE TABLE early.item (v integer); SET search_path TO " + path + "; " + tc.statement + ";"
						catalogue, codes := replayDeclaredTypes(t, profile.engine, sql)
						schema, name, marker := tc.enumSchema, tc.enumName, tc.enumMarker
						if rowFirst {
							schema, name, marker = "late", "item", "prior"
						}
						if rowFirst && tc.rowCode != "" {
							require.Equal(t, []string{tc.rowCode}, codes)
						} else {
							require.Empty(t, codes)
						}
						require.Contains(t, catalogue.Schemas["early"].Tables, "item")
						for _, s := range catalogue.Schemas {
							for _, e := range s.Enums {
								require.Equal(t, schema+"."+name, s.Name+"."+e.Name)
								require.Equal(t, marker, e.Comment)
							}
						}
						if schema != "" {
							require.Contains(t, catalogue.Schemas[schema].Enums, name)
						}
					})
				}
			}
		})
	}
}

func TestCockroachMaterializedViewOwnsItsRecordType(t *testing.T) {
	t.Parallel()
	const setup = competingRowAndEnum + "CREATE MATERIALIZED VIEW early.item AS SELECT 1 AS v; SET search_path TO "
	for _, operation := range []string{
		"COMMENT ON TYPE item IS 'new'", "COMMENT ON TYPE early.item IS 'new'",
		"ALTER TYPE item RENAME TO successor", "ALTER TYPE item SET SCHEMA moved", "DROP TYPE item",
	} {
		t.Run(operation, func(t *testing.T) {
			catalogue, codes := replayDeclaredTypes(t, dialect_engine_cockroachdb.New(), setup+"early,late; "+operation+";")
			require.Equal(t, []string{"Q010"}, codes)
			require.Contains(t, catalogue.Schemas["early"].Views, "item")
			require.Equal(t, "prior", catalogue.Schemas["late"].Enums["item"].Comment)
		})
	}
	catalogue, codes := replayDeclaredTypes(t, dialect_engine_cockroachdb.New(), setup+"late,early; COMMENT ON TYPE item IS 'new';")
	require.Empty(t, codes)
	require.Equal(t, "new", catalogue.Schemas["late"].Enums["item"].Comment)
}

func TestUncertainRowTypePathPreservesCompetingObjects(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, selection, statement, code, marker string }{
		{"session schema", `SET search_path TO "$user",early,late`, "COMMENT ON TYPE item IS 'new'", "Q069", "prior"},
		{"user after row", `SET search_path TO early,"$user",late`, "COMMENT ON TYPE item IS 'new'", "", "prior"},
		{"unknown schema", "SET search_path TO external,early,late", "DROP TYPE item", "Q069", "prior"},
		{"session function", "SET search_path TO early,late; SELECT set_config('search_path', 'late,early', false)", "DROP TYPE item", "Q069", "prior"},
		{"session function before enum", "SET search_path TO late,early; SELECT set_config('search_path', 'early,late', false)", "COMMENT ON TYPE item IS 'new'", "Q069", "prior"},
		{"qualified target", `SET search_path TO "$user",early,late`, "COMMENT ON TYPE late.item IS 'new'", "", "new"},
		{"restored literal", `SET search_path TO "$user",early,late; SET search_path TO late,early`, "COMMENT ON TYPE item IS 'new'", "", "new"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sql := competingRowAndEnum + "CREATE TABLE early.item (v integer); " + tc.selection + "; " + tc.statement + ";"
			catalogue, codes := replayDeclaredTypes(t, dialect_engine_postgres.New(), sql)
			if tc.code != "" {
				require.Equal(t, []string{tc.code}, codes)
			} else {
				require.Empty(t, codes)
			}
			require.Equal(t, tc.marker, catalogue.Schemas["late"].Enums["item"].Comment)
		})
	}
}

func replayDeclaredTypes(t *testing.T, engine dialect.Dialect, sql string) (*analysis.Catalogue, []string) {
	t.Helper()
	analyser, err := seagull.NewAnalyser(engine)
	require.NoError(t, err)
	files := fstest.MapFS{"m/001_schema.up.sql": {Data: []byte(sql)}}
	catalogue, findings, err := analyser.Catalogue(t.Context(), seagull.AnalysisInput{Migrations: files, MigrationDir: "m"})
	require.NoError(t, err)
	codes := make([]string, len(findings))
	for i, d := range findings {
		codes[i] = d.Code
	}
	return catalogue, codes
}
