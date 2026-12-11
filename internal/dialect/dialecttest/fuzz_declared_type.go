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
	"reflect"
	"slices"
	"testing"
	"testing/fstest"

	"seagull.sh/seagull/internal/app"
	"seagull.sh/seagull/internal/diag"
	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/sqlmodel"
	"seagull.sh/seagull/internal/testkit/engineprofile"
	"seagull.sh/seagull/internal/testkit/fuzzcase"
)

// declaredTypeEnumFirst selects the literal path with the independent enum first.
const declaredTypeEnumFirst byte = 1 << 7

// declaredTypeInputSize covers the version, operation, path choice and identifier.
const declaredTypeInputSize = 4

// declaredTypeOperations are the four type operations whose owner the model observes.
var declaredTypeOperations = []string{
	"COMMENT ON TYPE %s IS 'new'", "ALTER TYPE %s RENAME TO renamed",
	"ALTER TYPE %s SET SCHEMA archive", "DROP TYPE %s",
}

// addDeclaredTypeSeeds covers both path orders for every operation on PostgreSQL engines.
//
// Takes f (*testing.F) which receives the seeds.
// Takes engine (string) which names the dialect under test.
func addDeclaredTypeSeeds(f *testing.F, engine string) {
	f.Helper()
	if !engineprofile.InFamily(engine, engineprofile.Postgres) {
		return
	}
	for action := range declaredTypeOperations {
		f.Add([]byte{fuzzcase.HistoryVersion, byte(action), 0, 'a'})
		f.Add([]byte{fuzzcase.HistoryVersion, byte(action), declaredTypeEnumFirst, 'a'})
	}
	for selected := range sessionTypeComments {
		f.Add([]byte{fuzzcase.HistoryVersion, byte(selected), sessionTypeCommentHistory, 's'})
	}
}

// checkDeclaredTypeOwner compares an unqualified type operation with the owner selected
// independently from the history's path and relation changes.
//
// Takes t (*testing.T) which reports test failures.
// Takes newDialect (func() dialect.DialectPort) which returns a fresh dialect.
// Takes engine (string) which names the dialect under test.
// Takes data ([]byte) which is the fuzz input selecting the operation and path.
func checkDeclaredTypeOwner(t *testing.T, newDialect func() dialect.DialectPort, engine string, data []byte) {
	t.Helper()
	if !engineprofile.InFamily(engine, engineprofile.Postgres) {
		return
	}
	const identifierByte = 3
	var input [declaredTypeInputSize]byte
	copy(input[:], data)
	item := fmt.Sprintf("item_%x", input[identifierByte])
	checkSessionTypeComment(t, newDialect, engine, item, input)
	rowChanges := []string{"", "ALTER TABLE early." + item + " RENAME TO old_item;",
		"ALTER TABLE early." + item + " SET SCHEMA retired;", "DROP TABLE early." + item + "; CREATE VIEW early." + item + " AS SELECT 1 AS v;"}
	change := int(input[2]&^declaredTypeEnumFirst) % len(rowChanges)
	pathOrder, first := "early,late", "early"
	hasRow := change == 0 || change == len(rowChanges)-1
	if input[2]&declaredTypeEnumFirst != 0 {
		pathOrder = "late,early"
		first = "late"
	} else if !hasRow {
		first = "late"
	}
	setup := "CREATE SCHEMA early; CREATE SCHEMA late; CREATE SCHEMA archive; CREATE SCHEMA retired; CREATE TABLE early." + item + " (v integer); " +
		"CREATE TYPE late." + item + " AS ENUM ('v'); COMMENT ON TYPE late." + item + " IS 'prior'; " + rowChanges[change] + " SET search_path TO " + pathOrder + ";"
	op := int(input[1]) % len(declaredTypeOperations)
	analyse := func(name string) (*sqlmodel.Catalogue, []string) {
		t.Helper()
		ctx, cancel := fuzzContext(t)
		defer cancel()
		analyser, err := app.NewAnalyser(newDialect())
		if err != nil {
			t.Fatal(err)
		}
		files := fstest.MapFS{path.Join(migrationDirectory, fuzzMigrationFile): {Data: []byte(setup + fmt.Sprintf(declaredTypeOperations[op], name) + ";")}}
		catalogue, ds, err := analyser.Catalogue(ctx, app.AnalysisInput{Migrations: files, MigrationDir: migrationDirectory, Queries: nil, QueryDir: "", ExternalSchemas: nil, ExternalSchemaDir: ""})
		if err != nil {
			t.Fatal(err)
		}
		codes := make([]string, len(ds))
		for i, d := range ds {
			codes[i] = d.Code
		}
		return catalogue, codes
	}
	actual, actualCodes := analyse(item)
	qualified, referenceCodes := analyse(first + "." + item)
	var wantCodes []string
	if first == "early" && (op != 0 || engine == engineprofile.CockroachDB) {
		wantCodes = []string{diag.CodeParseError}
	}
	if !slices.Equal(wantCodes, actualCodes) || !slices.Equal(wantCodes, referenceCodes) || !reflect.DeepEqual(actual, qualified) {
		t.Fatalf("type owner %s.%s after %q and %q: unqualified diagnostics %v, qualified diagnostics %v, expected %v",
			first, item, setup, declaredTypeOperations[op], actualCodes, referenceCodes, wantCodes)
	}
}
