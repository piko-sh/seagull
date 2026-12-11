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
	"fmt"
	"path"
	"slices"
	"testing"
	"testing/fstest"

	"seagull.sh/seagull/internal/app"
	"seagull.sh/seagull/internal/diag"
	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/sqlmodel"
	"seagull.sh/seagull/internal/testkit/engineprofile"
)

// sessionTypeCommentHistory selects the additional role and session path checks.
const sessionTypeCommentHistory byte = 1 << 6

// sessionTypeCommentCase is one session search-path setting and the outcome it should
// give an unqualified COMMENT ON TYPE.
type sessionTypeCommentCase struct {
	// setting is the SQL that changes the session search path.
	setting string

	// lateComment is the comment expected on the late schema's type afterwards.
	lateComment string

	// code is the diagnostic code the setting should add, or empty.
	code string
}

// sessionTypeComments holds the literal paths and SQL setter measured on the PostgreSQL
// engines. Only CockroachDB refuses a comment on the selected domain.
var sessionTypeComments = []sessionTypeCommentCase{
	{setting: "SET search_path TO early, pg_temp, pg_catalog", lateComment: "late prior", code: diag.CodeParseError},
	{setting: `SET search_path TO early, "$user", pg_temp, pg_catalog`, lateComment: "late prior", code: diag.CodeParseError},
	{setting: "SET search_path TO late, early, pg_temp, pg_catalog", lateComment: "changed", code: ""},
	{setting: `SET search_path TO "$user", late, early, pg_temp, pg_catalog`, lateComment: "late prior", code: diag.CodePartlyAnalysed},
	{setting: "SET search_path TO late, early, pg_temp, pg_catalog; SELECT set_config('search_path','early,late,pg_temp,pg_catalog',false)", lateComment: "late prior", code: diag.CodePartlyAnalysed},
}

// checkSessionTypeComment checks both stored markers and the source diagnostic. A runtime
// role or SQL function can select a different type in the same input.
//
// Takes t (*testing.T) which reports test failures.
// Takes newDialect (func() dialect.DialectPort) which returns a fresh dialect.
// Takes engine (string) which names the dialect under test.
// Takes item (string) which names the types the migration declares.
// Takes input ([declaredTypeInputSize]byte) which selects the session setting.
func checkSessionTypeComment(t *testing.T, newDialect func() dialect.DialectPort, engine, item string, input [declaredTypeInputSize]byte) {
	t.Helper()
	if input[2]&sessionTypeCommentHistory == 0 {
		return
	}
	tc := sessionTypeComments[int(input[1])%len(sessionTypeComments)]
	const setup = `CREATE SCHEMA early; CREATE SCHEMA late; CREATE SCHEMA principal;
CREATE DOMAIN early.%[1]s AS INT; CREATE TYPE late.%[1]s AS ENUM ('later'); CREATE TYPE principal.%[1]s AS ENUM ('owner');
COMMENT ON TYPE late.%[1]s IS 'late prior'; COMMENT ON TYPE principal.%[1]s IS 'owner prior';
CREATE TYPE late._int4 AS ENUM ('lower'); CREATE TYPE late."_Int4" AS ENUM ('mixed');
SET search_path TO late, pg_catalog; COMMENT ON TYPE _int4 IS '%[1]s';
SET search_path TO pg_catalog, late; COMMENT ON TYPE _int4 IS 'system';
COMMENT ON TYPE pg_catalog._int4 IS 'qualified system'; COMMENT ON TYPE "_Int4" IS 'mixed'; `
	const localInteger = `CREATE TYPE late."integer" AS ENUM ('local');
SET search_path TO late, pg_catalog;
CREATE TABLE late.aliases (keyword INTEGER, named "integer", physical pg_catalog.int4); `
	statement := fmt.Sprintf(setup, item) + tc.setting + "; COMMENT ON TYPE " + item + " IS 'changed'; COMMENT ON TYPE project.principal." + item + " IS NULL; " + localInteger
	if engine != engineprofile.CockroachDB {
		statement += fmt.Sprintf(`CREATE TYPE pg_catalog."integer" AS ENUM ('catalogue');
COMMENT ON TYPE pg_catalog.integer IS '%s'; COMMENT ON TYPE INTEGER IS 'keyword'; `, item)
	}
	files := fstest.MapFS{path.Join(migrationDirectory, fuzzMigrationFile): {Data: []byte(statement)}}
	analyser, err := app.NewAnalyser(newDialect())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := fuzzContext(t)
	defer cancel()
	catalogue, findings, err := analyser.Catalogue(ctx, app.AnalysisInput{Migrations: files, MigrationDir: migrationDirectory, Queries: nil, QueryDir: "", ExternalSchemas: nil, ExternalSchemaDir: ""})
	if err != nil {
		t.Fatal(err)
	}
	got := make([]string, len(findings))
	for i, f := range findings {
		got[i] = f.Code
	}
	var want []string
	if engine == engineprofile.CockroachDB {
		want = []string{diag.CodeParseError, diag.CodeParseError}
	}
	if tc.code != "" && (tc.code != diag.CodeParseError || engine == engineprofile.CockroachDB) {
		want = append(want, tc.code)
	}
	want = append(want, diag.CodePartlyAnalysed)
	checkSessionIntegerOwners(t, catalogue, engine, item)
	enums := catalogue.Schemas["late"].Enums
	if lower, mixed := enums["_int4"], enums["_Int4"]; lower == nil || mixed == nil || lower.Comment != item || mixed.Comment != "mixed" {
		t.Fatalf("system array lookup changed the local markers: lower %+v, mixed %+v", lower, mixed)
	}
	late := enums[item].Comment
	owner := catalogue.Schemas["principal"].Enums[item].Comment
	if !slices.Equal(got, want) || late != tc.lateComment || owner != "owner prior" {
		t.Fatalf("type markers after %q are late %q and principal %q with diagnostics %v, expected %q, %q and %v", tc.setting, late, owner, got, tc.lateComment, "owner prior", want)
	}
}

// checkSessionIntegerOwners compares the keyword, named enum and physical integer type.
//
// Takes t (*testing.T) which reports test failures.
// Takes catalogue (*sqlmodel.Catalogue) which is the replayed catalogue.
// Takes engine (string) which names the dialect under test.
// Takes item (string) which is the expected comment on pg_catalog's integer enum.
func checkSessionIntegerOwners(t *testing.T, catalogue *sqlmodel.Catalogue, engine, item string) {
	t.Helper()
	columns := catalogue.Schemas["late"].Tables["aliases"].Columns
	if columns[0].SQLType.Category != sqlmodel.TypeCategoryInteger || columns[2].SQLType.EngineName != "int4" ||
		columns[1].SQLType.Schema != "late" || !slices.Equal(columns[1].SQLType.EnumValues, []string{"local"}) {
		t.Fatalf("stored integer keyword, identifier and int4 disagree with the declared owners: %+v", columns)
	}
	if engine != engineprofile.CockroachDB && catalogue.Schemas["pg_catalog"].Enums["integer"].Comment != item {
		t.Fatalf("the SQL keyword INTEGER overwrote the catalogue enum marker %q", item)
	}
}
