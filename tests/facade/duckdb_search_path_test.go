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
	"seagull.sh/seagull/sdk/dialect/dialect_engine_duckdb"
)

func TestDuckDBMigrationSearchPath(t *testing.T) {
	t.Parallel()
	const schema = `CREATE SCHEMA a;
CREATE SCHEMA b;
CREATE SCHEMA "a,b";
CREATE SCHEMA "Mixed Name";
CREATE SCHEMA "a.b";
CREATE SCHEMA "a""b";
CREATE TYPE main.fallback AS ENUM ('main');
CREATE TYPE a.mood AS ENUM ('a');
CREATE TYPE b.mood AS ENUM ('b');
CREATE TYPE b.second_only AS ENUM ('b');
CREATE TYPE "a,b".mood AS ENUM ('comma');
CREATE TYPE "a.b".mood AS ENUM ('dot');
CREATE TYPE "a""b".mood AS ENUM ('quote');
CREATE TYPE "Mixed Name".mood AS ENUM ('space');`
	for _, tc := range []struct {
		name, setting, comment, schema, typ, code string
	}{
		{"session", "SET SESSION search_path = a", "mood", "a", "mood", ""},
		{"later file", "SET schema = 'b'", "mood", "b", "mood", ""},
		{"use schema", "USE b", "mood", "b", "mood", ""},
		{"pragma order", "PRAGMA search_path='b,a'", "mood", "b", "mood", ""},
		{"ordered path", "SET search_path TO 'a,b'", "mood", "a", "mood", ""},
		{"second schema", "SET search_path TO 'a,b'", "second_only", "b", "second_only", ""},
		{"implicit main", "SET search_path = a", "fallback", "main", "fallback", ""},
		{"qualified type", "SET search_path = a", "b.mood", "b", "mood", ""},
		{"comma in name", `SET search_path = '"a,b",b'`, "mood", "a,b", "mood", ""},
		{"quoted dotted local name", `USE "a.b"`, "mood", "a.b", "mood", ""},
		{"quoted dotted path value", `SET search_path = '"a.b"'`, "mood", "a.b", "mood", ""},
		{"quoted inner quote", `SET search_path = '"a""b",b'`, "mood", `a"b`, "mood", ""},
		{"unterminated setting quote", `SET search_path = 'a"b,b'`, "", "", "", "Q010"},
		{"space in name", `SET search_path = "Mixed Name"`, "mood", "Mixed Name", "mood", ""},
		{"reset", "SET search_path = a; RESET search_path", "mood", "", "", "Q068"},
		{"session reset", "SET search_path = a; RESET SESSION search_path", "mood", "", "", "Q068"},
		{"reset all refused", "RESET ALL", "", "", "", "Q010"},
		{"reset local refused", "RESET LOCAL search_path", "", "", "", "Q010"},
		{"reset global refused", "RESET GLOBAL search_path", "", "", "", "Q010"},
		{"empty schema refused", "SET schema=''", "", "", "", "Q010"},
		{"pragma schema", "PRAGMA schema='a'", "mood", "a", "mood", ""},
		{"quoted setting", `SET "search_path"='a'`, "mood", "a", "mood", ""},
		{"leading empty entry refused", "SET search_path=',a'", "", "", "", "Q010"},
		{"trailing comma", "SET search_path='a,'", "mood", "a", "mood", ""},
		{"reset schema", "SET schema = a; RESET schema", "mood", "", "", "Q068"},
		{"default", "SET search_path = a; SET search_path = DEFAULT", "mood", "", "", "Q068"},
		{"empty setting", "SET search_path = a; SET search_path = ''", "mood", "", "", "Q068"},
		{"missing type", "SET search_path = a", "absent", "", "", "Q068"},
		{"external type omitted from replay", "", "external_only", "", "", "Q068"},
		{"missing path entry leaves mixed list unresolved", "SET search_path = 'a,bogus'", "mood", "", "", "Q069"},
		{"spaces in list significant", "SET search_path = 'a, b'", "mood", "", "", "Q069"},
		{"local refused", "SET LOCAL search_path = a", "", "", "", "Q010"},
		{"global refused", "SET GLOBAL search_path = a", "", "", "", "Q010"},
		{"single setting value", "SET search_path = a,b", "", "", "", "Q010"},
		{"single schema entry", "SET schema = 'a,b'", "", "", "", "Q010"},
		{"unrelated setting", "SET threads = 1", "fallback", "main", "fallback", ""},
		{"computed path", "SET search_path = concat('a', ',b')", "fallback", "", "", "Q069"},
		{"computed string", "SET search_path = ('ma' || 'in')", "fallback", "", "", "Q069"},
		{"computed pragma", "PRAGMA schema = concat('ma', 'in')", "fallback", "", "", "Q069"},
		{"invalid literal assignment leaves path intact", "SET search_path = 'a' )", "fallback", "main", "fallback", "Q010"},
		{"invalid computed assignment leaves path intact", "SET search_path = concat('a', ',b') extra words", "fallback", "main", "fallback", "Q010"},
		{"invalid pragma leaves path intact", "PRAGMA schema = 'a' extra words", "fallback", "main", "fallback", "Q010"},
		{"invalid qualified use leaves path intact", "USE memory.main.extra", "fallback", "main", "fallback", "Q010"},
		{"bare attached with schema setting", "ATTACH ':memory:' AS auxiliary; SET schema=auxiliary", "main.fallback", "", "", "Q069"},
		{"bare attached with path setting", "ATTACH ':memory:' AS auxiliary; SET search_path=auxiliary", "main.fallback", "", "", "Q069"},
		{"create under selected schema", "SET schema = a; CREATE TYPE newtype AS ENUM ('here')", "newtype", "a", "newtype", ""},
		{"attached catalogue", "USE auxiliary.alt", "fallback", "", "", "Q069"},
		{"bare attached catalogue", "ATTACH ':memory:' AS auxiliary; USE auxiliary", "main.fallback", "", "", "Q069"},
		{"relative SET after attachment", "USE auxiliary.alt; SET search_path = a", "mood", "", "", "Q069"},
		{"reset after attachment", "USE auxiliary.alt; RESET search_path", "fallback", "main", "fallback", "Q069"},
		{"catalogue in a string", "SET search_path = 'auxiliary.alt,a'", "fallback", "", "", "Q069"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := fstest.MapFS{"m/001_setup.up.sql": {Data: []byte(schema)}, "m/002_session.up.sql": {Data: []byte(tc.setting)}}
			if tc.comment != "" {
				files["m/003_comment.up.sql"] = &fstest.MapFile{Data: []byte("COMMENT ON TYPE " + tc.comment + " IS 'selected';")}
			}
			analyser, err := seagull.NewAnalyser(dialect_engine_duckdb.New())
			require.NoError(t, err)
			catalogue, findings, err := analyser.Catalogue(t.Context(), seagull.AnalysisInput{Migrations: files, MigrationDir: "m"})
			require.NoError(t, err)
			if tc.code != "" {
				require.Len(t, findings, 1)
				require.Equal(t, tc.code, findings[0].Code, "%+v", findings)
				if tc.code == "Q069" {
					require.Contains(t, findings[0].Message, "Migration changes are skipped until RESET or DEFAULT")
				}
			} else {
				require.Empty(t, findings)
			}
			for _, s := range catalogue.Schemas {
				for _, typ := range s.Enums {
					want := ""
					if s.Name == tc.schema && typ.Name == tc.typ {
						want = "selected"
					}
					require.Equal(t, want, typ.Comment, "%s.%s", s.Name, typ.Name)
				}
			}
			if tc.schema != "" {
				require.Equal(t, "selected", catalogue.Schemas[catalogue.Key(tc.schema)].Enums[catalogue.Key(tc.typ)].Comment)
			}
			require.Equal(t, []string{"main"}, catalogue.SearchPath)
		})
	}
}
