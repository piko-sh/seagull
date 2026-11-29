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
	"strings"
	"testing"
	"testing/fstest"

	"seagull.sh/seagull/internal/app"
	"seagull.sh/seagull/internal/diag"
	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/sqlmodel"
	"seagull.sh/seagull/internal/testkit/engineprofile"
	"seagull.sh/seagull/internal/testkit/fuzzcase"
)

// storedTypeHistory selects named-type ownership projects in the schema-history envelope.
const storedTypeHistory byte = 1 << 5

// storedIdentifierHistory selects the identifier length and quoting cases.
const storedIdentifierHistory byte = 1 << 2

// firstOwnerSchema is the first literal schema on both projects' search paths.
const firstOwnerSchema = "early"

const (
	// storedArrayCase selects the two CockroachDB enum/array declaration orders.
	storedArrayCase byte = 1 << 1

	// alternateOwner selects the explicit underscore enum first in the array case.
	alternateOwner byte = 1

	// postgresIdentifierLimit is the observed maximum byte length of a stored name.
	postgresIdentifierLimit = 63

	// identifierPrefixLength starts the generated names just below PostgreSQL's limit.
	identifierPrefixLength = 60

	// identifierUTF8 selects a two-byte suffix after the three length bits.
	identifierUTF8 byte = 1 << 3

	// identifierLengthMask selects the extra bytes following the fixed prefix.
	identifierLengthMask = identifierUTF8 - 1

	// identifierQuoted selects a quoted uppercase prefix.
	identifierQuoted byte = 1 << 4

	// storedPublicSchema owns the qualified columns in the stored-type histories.
	storedPublicSchema = "public"
)

// addStoredTypeSeeds exercises named ranges and relation values on the measured profiles.
//
// Takes f (*testing.F) which receives the seeds.
// Takes info (*dialect.Info) which describes the dialect and its server version.
//
// Returns bool which is true when seeds were added for a measured profile.
func addStoredTypeSeeds(f *testing.F, info *dialect.Info) bool {
	f.Helper()
	switch info.Name {
	case engineprofile.Postgres, engineprofile.TimescaleDB:
		f.Add([]byte{fuzzcase.HistoryVersion, 0, storedTypeHistory, 'r'})
	case engineprofile.CockroachDB:
		const measuredMajor, measuredMinor = 26, 4
		if info.ServerVersion != (dialect.ServerVersion{Major: measuredMajor, Minor: measuredMinor, Patch: 0}) {
			return false
		}
		f.Add([]byte{fuzzcase.HistoryVersion, storedArrayCase, storedTypeHistory, 'a'})
		f.Add([]byte{fuzzcase.HistoryVersion, storedArrayCase | alternateOwner, storedTypeHistory, 'a'})
	default:
		return false
	}
	f.Add([]byte{fuzzcase.HistoryVersion, 1, storedTypeHistory, 'v'})
	return true
}

// checkStoredTypeHistory generates the project and checks its independently known types.
//
// Takes t (*testing.T) which reports test failures.
// Takes newDialect (func() dialect.DialectPort) which returns a fresh dialect.
// Takes engine (string) which names the dialect under test.
// Takes data ([]byte) which is the fuzz input selecting the history and marker.
func checkStoredTypeHistory(t *testing.T, newDialect func() dialect.DialectPort, engine string, data []byte) {
	t.Helper()
	const markerByte = 3
	if len(data) <= markerByte || data[2] != storedTypeHistory {
		return
	}
	marker := fmt.Sprintf("field_%02x", data[markerByte])
	if data[1]&storedIdentifierHistory != 0 {
		checkStoredIdentifierOwner(t, newDialect, engine, data[markerByte], marker)
		return
	}
	if engine == engineprofile.CockroachDB && data[1]&storedArrayCase != 0 {
		checkStoredEnumArrayNames(t, newDialect, marker, data[1]&alternateOwner != 0)
		checkStoredIntegerCommentAlias(t, newDialect, marker, data[1]&alternateOwner != 0)
		return
	}
	if data[1]&1 != 0 {
		checkStoredRelationFields(t, newDialect, marker, engine == engineprofile.CockroachDB)
	} else if engine != engineprofile.CockroachDB {
		checkStoredRangeOwners(t, newDialect, marker)
	}
}

// storedTypeProject feeds the migration and projection through normal project generation.
//
// Takes t (*testing.T) which reports test failures.
// Takes newDialect (func() dialect.DialectPort) which returns a fresh dialect.
// Takes migration (string) which is the migration SQL.
// Takes projection (string) which is the body of the Observe query.
//
// Returns *app.DetailedResult which holds the generated project and its catalogue.
func storedTypeProject(t *testing.T, newDialect func() dialect.DialectPort, migration, projection string) *app.DetailedResult {
	t.Helper()
	ctx, cancel := fuzzContext(t)
	defer cancel()
	gen, err := app.New(newDialect())
	if err != nil {
		t.Fatal(err)
	}
	files := fstest.MapFS{
		path.Join(migrationDirectory, fuzzMigrationFile): {Data: []byte(migration)},
		path.Join(queryDirectory, fuzzQueryFile):         {Data: []byte("-- sgl.query(Observe, many)\n" + projection)},
	}
	result, err := gen.GenerateDetailed(ctx, fuzzInput(files))
	if err != nil {
		t.Fatal(err)
	}
	return result
}

// checkStoredRangeOwners checks the displaced enum array, both range members and a bound.
//
// Takes t (*testing.T) which reports test failures.
// Takes newDialect (func() dialect.DialectPort) which returns a fresh dialect.
// Takes marker (string) which is the comment expected on the displaced enum array.
func checkStoredRangeOwners(t *testing.T, newDialect func() dialect.DialectPort, marker string) {
	t.Helper()
	const ddl = `CREATE SCHEMA early;
CREATE SCHEMA late;
SET search_path TO early, late;
CREATE TYPE early.seed AS ENUM ('one');
CREATE TYPE early._seed AS RANGE (SUBTYPE = integer, MULTIRANGE_TYPE_NAME = prices);
CREATE TYPE late.prices AS ENUM ('shadow');
COMMENT ON TYPE seed[] IS '%s';
CREATE TABLE public.holder (span _seed, spans prices);`
	project := storedTypeProject(t, newDialect, fmt.Sprintf(ddl, marker), "SELECT span, spans, lower(span) AS bound FROM public.holder;")
	const companion = "prices"
	const projectedColumns = 3
	out := storedTypeOutputs(t, project, projectedColumns)
	owner := project.Catalogue.LookupSchema(firstOwnerSchema)
	if owner == nil || owner.Enums["seed"] == nil {
		t.Fatal("missing early.seed enum")
	}
	single, multi := owner.RangeTypes["_seed"], owner.RangeTypes[companion]
	if single == nil || multi == nil {
		t.Fatalf("missing range or multirange: %v", owner.RangeTypes)
	}
	if single.Multirange || single.Peer != (sqlmodel.TableName{Schema: firstOwnerSchema, Name: companion}) || single.Array.Name != "__seed_1" {
		t.Fatalf("expected range early._seed, peer early.prices and array __seed_1: %+v", single)
	}
	if !multi.Multirange || multi.Peer != (sqlmodel.TableName{Schema: firstOwnerSchema, Name: "_seed"}) || multi.Array.Name != "_prices" {
		t.Fatalf("expected multirange early.prices, peer early._seed and array _prices: %+v", multi)
	}
	checkStoredTypeName(t, single.Subtype, sqlmodel.TypeCategoryInteger, "", "int4")
	if project.Catalogue.Schemas["late"].Enums[companion] == nil {
		t.Fatal("missing shadow enum late.prices")
	}
	array := owner.Enums["seed"].Array
	if array == nil || *array != (sqlmodel.TypeArray{Name: "__seed", Comment: marker}) {
		t.Fatalf("expected displaced enum array __seed with marker %q, got %+v", marker, array)
	}
	for i, name := range []string{"_seed", companion} {
		checkStoredTypeName(t, &out[i].SQLType, sqlmodel.TypeCategoryRange, firstOwnerSchema, name)
	}
	checkStoredTypeName(t, &out[2].SQLType, sqlmodel.TypeCategoryInteger, "", "int4")
}

// checkStoredRelationFields follows the first path owner across a rename. The source
// table's NOT NULL constraint permits a NULL field in an independently stored record.
//
// Takes t (*testing.T) which reports test failures.
// Takes newDialect (func() dialect.DialectPort) which returns a fresh dialect.
// Takes field (string) which names the source table's column.
// Takes refuses (bool) which is true when the engine refuses a record-typed column.
func checkStoredRelationFields(t *testing.T, newDialect func() dialect.DialectPort, field string, refuses bool) {
	t.Helper()
	const ddl = `CREATE SCHEMA early;
CREATE SCHEMA late;
CREATE TABLE early.item (%s integer NOT NULL);
CREATE TYPE late.item AS ENUM ('shadow');
SET search_path TO early, late;
CREATE TABLE public.holder (stored item NOT NULL);
ALTER TABLE early.item RENAME TO renamed;`
	project := storedTypeProject(t, newDialect, fmt.Sprintf(ddl, field), "SELECT stored, (stored)."+field+" AS member FROM public.holder;")
	if project.Catalogue.Schemas["late"].Enums["item"] == nil {
		t.Fatal("missing shadow enum late.item")
	}
	if refuses {
		findings := project.CatalogueDiagnostics
		if len(findings) != 1 || findings[0].Code != diag.CodeParseError || project.Catalogue.LookupTable(storedPublicSchema, "holder") != nil {
			t.Fatalf("expected CockroachDB to refuse the row-typed holder: %v", findings)
		}
		return
	}
	out := storedTypeOutputs(t, project, 2)
	column := project.Catalogue.FindColumn(storedPublicSchema, "holder", "stored")
	if column == nil {
		t.Fatal("missing public.holder.stored")
	}
	checkStoredTypeName(t, &column.SQLType, sqlmodel.TypeCategoryComposite, firstOwnerSchema, "renamed")
	checkStoredTypeName(t, &out[0].SQLType, sqlmodel.TypeCategoryComposite, firstOwnerSchema, "renamed")
	checkStoredTypeName(t, &out[1].SQLType, sqlmodel.TypeCategoryInteger, "", "int4")
	if !out[1].Nullable {
		t.Fatal("independently stored row member must admit NULL")
	}
}

// storedTypeOutputs checks that the query and generated Go files both reached the caller.
//
// Takes t (*testing.T) which reports test failures.
// Takes project (*app.DetailedResult) which is the generated project.
// Takes count (int) which is the expected number of output columns.
//
// Returns []sqlmodel.OutputColumn which is the single query's output columns.
func storedTypeOutputs(t *testing.T, project *app.DetailedResult, count int) []sqlmodel.OutputColumn {
	t.Helper()
	if err := project.Result.Err(); err != nil {
		t.Fatal(err)
	}
	if len(project.Result.Files) == 0 || len(project.Analysis.Queries) != 1 || len(project.Analysis.Queries[0].OutputColumns) != count {
		t.Fatalf("expected generated files and one query with %d output columns", count)
	}
	return project.Analysis.Queries[0].OutputColumns
}

// checkStoredTypeName compares a SQL value's category and qualified owner.
//
// Takes t (*testing.T) which reports test failures.
// Takes got (*sqlmodel.SQLType) which is the stored type.
// Takes category (sqlmodel.SQLTypeCategory) which is the expected category.
// Takes schema (string) which is the expected owning schema, or empty.
// Takes name (string) which is the expected engine name.
func checkStoredTypeName(t *testing.T, got *sqlmodel.SQLType, category sqlmodel.SQLTypeCategory, schema, name string) {
	t.Helper()
	if got == nil {
		t.Fatalf("missing %s %s.%s", category, schema, name)
	}
	if got.Category != category || got.Schema != schema || got.EngineName != name {
		t.Fatalf("expected %s %s.%s, got %s %s.%s", category, schema, name, got.Category, got.Schema, got.EngineName)
	}
}

// checkStoredEnumArrayNames checks which enum receives a marker after the two measured
// declaration orders. Renaming the base moves its protected array.
//
// Takes t (*testing.T) which reports test failures.
// Takes newDialect (func() dialect.DialectPort) which returns a fresh dialect.
// Takes marker (string) which is the comment written to the enums.
// Takes underscoreFirst (bool) which is true when _mood is declared before mood.
func checkStoredEnumArrayNames(t *testing.T, newDialect func() dialect.DialectPort, marker string, underscoreFirst bool) {
	t.Helper()
	first, second := "mood", "_mood"
	if underscoreFirst {
		first, second = second, first
	}
	const ddl = `CREATE SCHEMA names;
CREATE TYPE names.%s AS ENUM ('first');
CREATE TYPE names.%s AS ENUM ('second');
COMMENT ON TYPE names._mood IS '%s';
ALTER TYPE names.mood RENAME TO renamed;
COMMENT ON TYPE names._renamed IS 'array';
COMMENT ON TYPE names.renamed IS '%s';
CREATE TYPE IF NOT EXISTS pg_catalog.%s AS ENUM ('system');
CREATE TYPE IF NOT EXISTS names.renamed AS ENUM ('replacement');`
	project := storedTypeProject(t, newDialect, fmt.Sprintf(ddl, first, second, marker, marker, marker), "SELECT 1 AS id;")
	enums := project.Catalogue.Schemas["names"].Enums
	renamed := enums["renamed"]
	if renamed == nil || renamed.Comment != marker || enums["mood"] != nil {
		t.Fatalf("renamed enum marker: %+v", enums)
	}
	findings := project.CatalogueDiagnostics
	system := project.Catalogue.Schemas["pg_catalog"]
	if system != nil && system.Enums[marker] != nil || len(findings) == 0 || findings[len(findings)-1].Code != diag.CodeParseError ||
		len(renamed.Values) != 1 || renamed.Values[0] == "replacement" {
		t.Fatalf("read-only schema or idempotent enum creation changed the owners: %+v, %v", renamed, findings)
	}
	findings = findings[:len(findings)-1]
	expected := []string{diag.CodeDuplicateObject, diag.CodeParseError, diag.CodeParseError}
	if underscoreFirst {
		expected = []string{diag.CodeParseError}
		if len(enums) != 2 || enums["_mood"] == nil || enums["_mood"].Comment != marker {
			t.Fatalf("explicit underscore enum marker: %+v", enums)
		}
	} else if len(enums) != 1 {
		t.Fatalf("implicit underscore array and duplicate declaration: %+v", enums)
	}
	if !slices.EqualFunc(findings, expected, func(found diag.SourceError, code string) bool { return found.Code == code }) {
		t.Fatalf("enum and array diagnostics for underscoreFirst=%t: got %v, want %v", underscoreFirst, findings, expected)
	}
}

// checkStoredIntegerCommentAlias follows the positive physical enum marker when
// pg_catalog precedes its schema on the CockroachDB session path.
//
// Takes t (*testing.T) which reports test failures.
// Takes newDialect (func() dialect.DialectPort) which returns a fresh dialect.
// Takes marker (string) which is the comment written to the type.
// Takes quoted (bool) which is true to name the type as "integer" rather than INTEGER.
func checkStoredIntegerCommentAlias(t *testing.T, newDialect func() dialect.DialectPort, marker string, quoted bool) {
	t.Helper()
	identifier := "INTEGER"
	if quoted {
		identifier = `"integer"`
	}
	const ddl = `CREATE SCHEMA names; CREATE TYPE names."integer" AS ENUM ('local');
SET search_path TO pg_catalog, names; COMMENT ON TYPE %s IS '%s';`
	project := storedTypeProject(t, newDialect, fmt.Sprintf(ddl, identifier, marker), "SELECT 1 AS id;")
	enum := project.Catalogue.Schemas["names"].Enums["integer"]
	if enum == nil || enum.Comment != marker || len(project.CatalogueDiagnostics) != 0 {
		t.Fatalf("COMMENT ON TYPE %s: enum %+v, diagnostics %v", identifier, enum, project.CatalogueDiagnostics)
	}
}

// checkStoredIdentifierOwner checks the enum spelling, its marker and its column's owner
// when two declared names may collapse to one stored identifier.
//
// Takes t (*testing.T) which reports test failures.
// Takes newDialect (func() dialect.DialectPort) which returns a fresh dialect.
// Takes engine (string) which names the dialect under test.
// Takes variant (byte) which selects the identifier length, encoding and quoting.
// Takes marker (string) which is the comment written to the enum.
func checkStoredIdentifierOwner(t *testing.T, newDialect func() dialect.DialectPort, engine string, variant byte, marker string) {
	t.Helper()
	prefix := strings.Repeat("i", identifierPrefixLength+int(variant&identifierLengthMask))
	first, other := "a", "b"
	if variant&identifierUTF8 != 0 {
		first, other = "é", "ê"
	}
	quote := ""
	if variant&identifierQuoted != 0 {
		prefix, quote = strings.ToUpper(prefix), `"`
	}
	want, second := prefix+first, prefix+other
	if engine != engineprofile.CockroachDB && len(want) > postgresIdentifierLimit {
		want = prefix[:min(len(prefix), postgresIdentifierLimit)]
		second = want
	}
	const ddl = `CREATE TYPE public.%[1]s AS ENUM ('first');
CREATE TYPE public.%[2]s AS ENUM ('second');
COMMENT ON TYPE public.%[3]s IS '%[4]s';
CREATE TABLE public.samples (reading public.%[1]s);`
	migration := fmt.Sprintf(ddl, quote+prefix+first+quote, quote+prefix+other+quote, quote+want+quote, marker)
	project := storedTypeProject(t, newDialect, migration, "SELECT reading FROM public.samples;")
	schema := project.Catalogue.Schemas[storedPublicSchema]
	enum := schema.Enums[want]
	if enum == nil || enum.Comment != marker || len(enum.Values) != 1 || enum.Values[0] != "first" {
		t.Fatalf("expected enum %q to keep its marker and first label, got %+v", want, enum)
	}
	if want == second {
		if len(schema.Enums) != 1 || len(project.CatalogueDiagnostics) != 1 || project.CatalogueDiagnostics[0].Code != diag.CodeDuplicateObject || project.CatalogueDiagnostics[0].Line != 2 {
			t.Fatalf("expected the second declaration to collide with %q, got %v", want, project.CatalogueDiagnostics)
		}
	} else if len(schema.Enums) != 2 || schema.Enums[second] == nil || len(project.CatalogueDiagnostics) != 0 {
		t.Fatalf("expected independent enums %q and %q, got %v", want, second, project.CatalogueDiagnostics)
	}
	column := project.Catalogue.FindColumn(storedPublicSchema, "samples", "reading")
	if column == nil {
		t.Fatal("missing typed column")
	}
	checkStoredTypeName(t, &column.SQLType, sqlmodel.TypeCategoryEnum, storedPublicSchema, want)
}
