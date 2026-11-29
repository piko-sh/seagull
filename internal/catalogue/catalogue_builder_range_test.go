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

package catalogue

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"seagull.sh/seagull/internal/dialect/postgres"
)

func TestDeclaredRangeNamesShadowLaterEnums(t *testing.T) {
	t.Parallel()
	catalogue := replayMigrationsWith(t, postgres.New(), `
CREATE SCHEMA early;
CREATE SCHEMA late;
CREATE TYPE early.range_range AS RANGE (SUBTYPE = int4);
CREATE TYPE late.multirange_range AS ENUM ('shadow');
CREATE TYPE late._range_range AS ENUM ('shadow');
SET search_path = early, late;
COMMENT ON TYPE multirange_range IS 'companion';
COMMENT ON TYPE _range_range IS 'array';
CREATE TABLE early.holder (value range_range);
`)
	require.Empty(t, catalogue.Schemas["late"].Enums["multirange_range"].Comment)
	require.Empty(t, catalogue.Schemas["late"].Enums["_range_range"].Comment)
	require.Equal(t, "early", catalogue.Schemas["early"].Tables["holder"].Columns[0].SQLType.Schema)
}

func TestRangeNameCollisionLeavesTheOriginalEnum(t *testing.T) {
	t.Parallel()
	catalogue, diagnostics := replayPostgresMigrations(t,
		"CREATE TYPE occupied AS ENUM ('original');",
		"CREATE TYPE r AS RANGE (SUBTYPE = int4, MULTIRANGE_TYPE_NAME = occupied);")
	require.Len(t, diagnostics, 1)
	require.Contains(t, diagnostics[0].Message, "already exists")
	require.Equal(t, []string{"original"}, catalogue.Schemas["public"].Enums["occupied"].Values)
}

func TestDeclaredRangeKeepsItsMemberAndArrayIdentities(t *testing.T) {
	t.Parallel()
	catalogue := replayMigrationsWith(t, postgres.New(), `
CREATE SCHEMA ranges;
CREATE SCHEMA companions;
CREATE SCHEMA moved;
SET search_path = companions, ranges;
CREATE TYPE ranges.seed AS ENUM ('seed');
CREATE TYPE ranges._seed AS RANGE (SUBTYPE = int4, MULTIRANGE_TYPE_NAME = prices);
COMMENT ON TYPE ranges.__seed IS 'original enum array';
COMMENT ON TYPE ranges.__seed_1 IS 'range array';
COMMENT ON TYPE prices[] IS 'companion array';
COMMENT ON TYPE prices IS 'companion';
ALTER TYPE ranges._seed RENAME TO price;
ALTER TYPE companions.prices SET SCHEMA moved;
`)
	ranges := catalogue.Schemas["ranges"]
	require.Equal(t, "original enum array", ranges.Enums["seed"].Array.Comment)
	require.Equal(t, "__seed", ranges.Enums["seed"].Array.Name)
	rangeType := ranges.RangeTypes["price"]
	require.NotNil(t, rangeType)
	require.Equal(t, "_price", rangeType.Array.Name)
	require.Equal(t, "range array", rangeType.Array.Comment)
	require.Equal(t, "moved", rangeType.Peer.Schema)
	require.Equal(t, "prices", rangeType.Peer.Name)
	companion := catalogue.Schemas["moved"].RangeTypes["prices"]
	require.NotNil(t, companion)
	require.Equal(t, "ranges", companion.Peer.Schema)
	require.Equal(t, "price", companion.Peer.Name)
	require.Equal(t, "companion", companion.Comment)
	require.Equal(t, "companion array", companion.Array.Comment)
	require.Nil(t, catalogue.Schemas["companions"].RangeTypes["prices"])
}

func TestDroppingRangeRequiresItsDependants(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name       string
		drop       string
		diagnostic string
	}{
		{name: "the companion belongs to the range", drop: "DROP TYPE prices_multirange CASCADE;", diagnostic: "requires it"},
		{name: "a column depends on the range", drop: "DROP TYPE prices;", diagnostic: "depends on it"},
		{name: "cascade removes both dependencies", drop: "DROP TYPE prices CASCADE;"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			catalogue, diagnostics := replayPostgresMigrations(t,
				"CREATE TYPE prices AS RANGE (SUBTYPE = int4);",
				"CREATE TABLE holder (keep integer, spans prices[], groups prices_multirange);",
				tc.drop)
			schema := catalogue.Schemas["public"]
			columns := schema.Tables["holder"].Columns
			if tc.diagnostic != "" {
				require.Len(t, diagnostics, 1)
				require.Contains(t, diagnostics[0].Message, tc.diagnostic)
				require.Len(t, schema.RangeTypes, 2)
				require.Len(t, columns, 3)
				return
			}
			require.Empty(t, diagnostics)
			require.Empty(t, schema.RangeTypes)
			require.Len(t, columns, 1)
			require.Equal(t, "keep", columns[0].Name)
		})
	}
}

type countingArrayDialect struct {
	*postgres.Dialect
	names int
}

func (engine *countingArrayDialect) TypeArrayName(element string, attempt int) string {
	engine.names++
	return engine.Dialect.TypeArrayName(element, attempt)
}

func TestOrdinaryEnumDeclarationsInspectALinearNumberOfArrayNames(t *testing.T) {
	t.Parallel()
	const number = 100
	var sql strings.Builder
	for index := range number {
		fmt.Fprintf(&sql, "CREATE TYPE status%d AS ENUM ('open');\n", index)
	}
	engine := &countingArrayDialect{Dialect: postgres.New()}
	catalogue := replayMigrationsWith(t, engine, sql.String())
	require.Len(t, catalogue.Schemas["public"].Enums, number)
	t.Logf("%d ordinary enums inspected %d array names", number, engine.names)
	require.LessOrEqual(t, engine.names, 2*number)
}

func TestImplicitArraysCannotBeChangedIndependently(t *testing.T) {
	t.Parallel()
	for _, sql := range []string{
		"ALTER TYPE __seed RENAME TO renamed;",
		"ALTER TYPE __seed SET SCHEMA late;",
		"DROP TYPE __seed;",
		"DROP TYPE __seed CASCADE;",
		"ALTER TYPE __seed_1 RENAME TO renamed;",
		"DROP TYPE __seed_1;",
	} {
		t.Run(sql, func(t *testing.T) {
			t.Parallel()
			catalogue, diagnostics := replayPostgresMigrations(t, `
CREATE SCHEMA early;
CREATE SCHEMA late;
CREATE TYPE early.seed AS ENUM ('item');
CREATE TYPE late.__seed AS ENUM ('enum array shadow');
CREATE TYPE late.__seed_1 AS ENUM ('range array shadow');
CREATE TYPE early._seed AS RANGE (subtype = int4);
SET search_path = early, late;`, sql)
			require.Len(t, diagnostics, 1)
			require.Contains(t, diagnostics[0].Message, "array type")
			require.Equal(t, []string{"enum array shadow"}, catalogue.Schemas["late"].Enums["__seed"].Values)
			require.Equal(t, []string{"range array shadow"}, catalogue.Schemas["late"].Enums["__seed_1"].Values)
		})
	}
}

func TestRenamingAnElementRenamesItsArrayAndMovingItKeepsTheSpelling(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		sql, schema, element, array string
	}{
		{"ALTER TYPE early.seed RENAME TO renamed;", "early", "renamed", "_renamed"},
		{"ALTER TYPE early.seed SET SCHEMA moved;", "moved", "seed", "__seed"},
	} {
		t.Run(tc.sql, func(t *testing.T) {
			t.Parallel()
			catalogue := replayMigrationsWith(t, postgres.New(), `
CREATE SCHEMA early;
CREATE SCHEMA moved;
CREATE TYPE early.seed AS ENUM ('item');
CREATE TYPE early._seed AS RANGE (subtype = int4);
COMMENT ON TYPE early.seed[] IS 'array marker';
`, tc.sql)
			array := catalogue.Schemas[tc.schema].Enums[tc.element].Array
			require.NotNil(t, array)
			require.Equal(t, tc.array, array.Name)
			require.Equal(t, "array marker", array.Comment)
		})
	}
}

func TestClearingAnEnumArrayCommentKeepsOnlyAnExceptionalName(t *testing.T) {
	t.Parallel()
	catalogue := replayMigrationsWith(t, postgres.New(), `
CREATE TYPE untouched AS ENUM ('n');
COMMENT ON TYPE untouched[] IS 'before';
COMMENT ON TYPE _untouched IS NULL;
CREATE TYPE seed AS ENUM ('value');
CREATE TYPE _seed AS RANGE (SUBTYPE = int4);
COMMENT ON TYPE __seed IS 'before';
COMMENT ON TYPE seed[] IS NULL;
`)
	enums := catalogue.Schemas["public"].Enums
	require.Nil(t, enums["untouched"].Array)
	require.NotNil(t, enums["seed"].Array)
	require.Equal(t, "__seed", enums["seed"].Array.Name)
	require.Empty(t, enums["seed"].Array.Comment)
}
