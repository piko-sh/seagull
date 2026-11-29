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
	"seagull.sh/seagull/sdk/dialect"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_cockroachdb"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_postgres"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_timescaledb"
)

func TestDomainCommentOnTheFirstVisibleType(t *testing.T) {
	t.Parallel()

	const setup = `CREATE SCHEMA early;
CREATE SCHEMA late;
CREATE SCHEMA blank;
CREATE DOMAIN early.item AS INT;
CREATE TYPE late.item AS ENUM ('later');
COMMENT ON TYPE late.item IS 'prior';
`
	const action = "; COMMENT ON TYPE item IS 'changed';"
	for _, tc := range []struct {
		name, path, code, marker string
	}{
		{"domain first", "SET search_path = early, pg_temp, pg_catalog", "Q010", "prior"},
		{"session role after domain", `SET search_path = early, "$user", pg_temp, pg_catalog`, "Q010", "prior"},
		{"separately quoted entries", "SET search_path = 'early', 'pg_temp', 'pg_catalog'", "Q010", "prior"},
		{"single quoted entry containing commas", "SET search_path = 'early,pg_temp,pg_catalog'", "", "prior"},
		{"enum first", "SET search_path = late, early, pg_temp, pg_catalog", "", "changed"},
		{"earlier schema may hold an external type", "SET search_path = blank, early, pg_temp, pg_catalog", "", "prior"},
		{"unknown role before domain", `SET search_path = "$user", early, pg_temp, pg_catalog`, "", "prior"},
		{"implicit temporary schema", "SET search_path = early, late, pg_catalog", "", "prior"},
		{"implicit system schema", "SET search_path = early, pg_temp", "", "prior"},
		{"temporary schema first", "SET search_path = pg_temp, early, pg_catalog", "", "prior"},
		{"database switch followed by a literal path", "SET database = remote; SET search_path = early, pg_temp, pg_catalog", "", "prior"},
		{"role switch followed by a literal path", "SET ROLE another; SET search_path = early, pg_temp, pg_catalog", "", "prior"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cat, codes := replayDeclaredTypes(t, dialect_engine_cockroachdb.New(), setup+tc.path+action)
			if tc.code != "" {
				require.Equal(t, []string{tc.code}, codes)
			} else {
				require.Empty(t, codes)
			}
			require.Equal(t, tc.marker, cat.Schemas["late"].Enums["item"].Comment)
		})
	}

	const checked = "SET search_path = early, pg_temp, pg_catalog"
	for _, tc := range []struct {
		name   string
		engine dialect.Dialect
	}{
		{"PostgreSQL", dialect_engine_postgres.New()},
		{"TimescaleDB", dialect_engine_timescaledb.New()},
		{"unclassified CockroachDB", dialect_engine_cockroachdb.New(dialect_engine_cockroachdb.WithServerVersion("26.4.1"))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cat, codes := replayDeclaredTypes(t, tc.engine, setup+checked+action)
			require.Empty(t, codes)
			require.Equal(t, "prior", cat.Schemas["late"].Enums["item"].Comment)
		})
	}
}

func TestDomainCommentSessionAcrossMigrations(t *testing.T) {
	t.Parallel()

	const declare = "CREATE SCHEMA early; CREATE DOMAIN early.item AS INT;"
	const scope = "SET search_path = early, pg_temp, pg_catalog;"
	const comment = "COMMENT ON TYPE item IS 'checked';"
	for _, tc := range []struct {
		name, first, second string
		refusal             bool
	}{
		{"session declaration and path survive commit", declare + scope, comment, true},
		{"new literal path after a database switch", declare + "SET database = remote;", scope + comment, false},
		{"new declaration after opaque SQL in the same session", "SELECT 1;", declare + scope + comment, true},
		{"transaction-local setting may expire under declaration", "SET LOCAL database = other;" + declare + scope, scope + comment, false},
		{"local search path expires", declare + "SET LOCAL search_path = early, pg_temp, pg_catalog;", comment, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := fstest.MapFS{
				"m/001_schema.up.sql":  {Data: []byte(tc.first)},
				"m/002_comment.up.sql": {Data: []byte(tc.second)},
			}
			analyser, err := seagull.NewAnalyser(dialect_engine_cockroachdb.New())
			require.NoError(t, err)
			_, findings, err := analyser.Catalogue(t.Context(), seagull.AnalysisInput{Migrations: files, MigrationDir: "m"})
			require.NoError(t, err)
			if !tc.refusal {
				require.Empty(t, findings)
				return
			}
			require.Len(t, findings, 1)
			require.Equal(t, "Q010", findings[0].Code)
			require.Contains(t, findings[0].Message, "cannot comment on domain early.item with COMMENT ON TYPE")
			require.Contains(t, findings[0].Filename, "002_comment.up.sql")
		})
	}
}

func TestRoleDependentTypeCommentsPreserveBothEnumMarkers(t *testing.T) {
	t.Parallel()

	const setup = `CREATE SCHEMA early;
CREATE SCHEMA late;
CREATE SCHEMA principal;
CREATE DOMAIN early.item AS INT;
CREATE TYPE late.item AS ENUM ('later');
CREATE TYPE principal.item AS ENUM ('owner');
COMMENT ON TYPE late.item IS 'late prior';
COMMENT ON TYPE principal.item IS 'owner prior';
`
	for _, tc := range []struct{ name, setting, target, lateMarker, code string }{
		{"unknown role before enum", `SET search_path="$user",late,early,pg_temp,pg_catalog`, "item", "late prior", "Q069"},
		{"SQL setter", "SET search_path=late,early,pg_temp,pg_catalog; SELECT set_config('search_path','early,late,pg_temp,pg_catalog',false)", "item", "late prior", "Q069"},
		{"role after known first enum", `SET search_path=late,"$user",early,pg_temp,pg_catalog`, "item", "new", ""},
		{"literal path restores enum ordering", `SET search_path="$user",late,early; SET search_path=late,early,pg_temp,pg_catalog`, "item", "new", ""},
		{"qualified target", `SET search_path="$user",late,early`, "late.item", "new", ""},
	} {
		for _, profile := range []struct {
			name   string
			engine dialect.Dialect
		}{
			{"postgres", dialect_engine_postgres.New()},
			{"timescaledb", dialect_engine_timescaledb.New()},
			{"cockroachdb", dialect_engine_cockroachdb.New()},
		} {
			t.Run(profile.name+"/"+tc.name, func(t *testing.T) {
				sql := setup + tc.setting + "; COMMENT ON TYPE " + tc.target + " IS 'new';"
				cat, codes := replayDeclaredTypes(t, profile.engine, sql)
				if tc.code != "" {
					require.Equal(t, []string{tc.code}, codes)
				} else {
					require.Empty(t, codes)
				}
				require.Equal(t, tc.lateMarker, cat.Schemas["late"].Enums["item"].Comment)
				require.Equal(t, "owner prior", cat.Schemas["principal"].Enums["item"].Comment)
			})
		}
	}
}
