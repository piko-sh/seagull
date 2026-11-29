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
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/cockroachdb"
	"seagull.sh/seagull/internal/dialect/postgres"
	"seagull.sh/seagull/internal/namespace"
)

func TestDropRoutineIdentifiesOneOverload(t *testing.T) {
	t.Parallel()
	const integer = "CREATE FUNCTION f(x integer) RETURNS integer LANGUAGE sql AS 'SELECT x';"
	const text = "CREATE FUNCTION f(x text) RETURNS text LANGUAGE sql AS 'SELECT x';"
	const zero = "CREATE FUNCTION f() RETURNS integer LANGUAGE sql AS 'SELECT 0';"
	cases := []struct {
		name         string
		declarations []string
		drop         string
		remaining    []string
		problem      string
	}{
		{"one overload", []string{integer, text}, "DROP FUNCTION f(integer)", []string{"text"}, ""},
		{"ambiguous", []string{integer, text}, "DROP FUNCTION f", []string{"int4", "text"}, "not unique"},
		{"conditional ambiguous", []string{integer, text}, "DROP FUNCTION IF EXISTS f", []string{"int4", "text"}, "not unique"},
		{"absent zero-input overload", []string{integer, text}, "DROP FUNCTION f()", []string{"int4", "text"}, "not found"},
		{"guarded absent overload", []string{integer, text}, "DROP FUNCTION IF EXISTS f()", []string{"int4", "text"}, ""},
		{"present zero-input overload", []string{integer, text, zero}, "DROP FUNCTION f()", []string{"int4", "text"}, ""},
		{"unique without parentheses", []string{zero}, "DROP FUNCTION f", nil, ""},
		{"IN and OUT", []string{"CREATE FUNCTION f(IN x int, OUT y text) LANGUAGE sql AS 'SELECT x::text'", "CREATE FUNCTION f(IN x text, OUT y text) LANGUAGE sql AS 'SELECT x'"}, "DROP FUNCTION f(IN integer,OUT text)", []string{"text"}, ""},
		{"INOUT", []string{"CREATE FUNCTION f(INOUT x int) LANGUAGE sql AS 'SELECT x'", text}, "DROP FUNCTION f(INOUT integer)", []string{"text"}, ""},
		{"VARIADIC", []string{"CREATE FUNCTION f(VARIADIC x integer[]) RETURNS integer LANGUAGE sql AS 'SELECT 0'", text}, "DROP FUNCTION f(VARIADIC integer[])", []string{"text"}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			catalogue, ds := replayPostgresMigrations(t, append(slices.Clone(tc.declarations), tc.drop)...)
			if tc.problem != "" {
				require.Len(t, ds, 1)
				require.Contains(t, ds[0].Message, tc.problem)
			} else {
				require.Empty(t, ds)
			}
			var actual []string
			for _, f := range catalogue.Schemas["public"].Functions["f"] {
				if len(f.Arguments) == 0 {
					actual = append(actual, "()")
				} else {
					actual = append(actual, f.Arguments[0].Type.EngineName)
				}
			}
			slices.Sort(actual)
			assert.Equal(t, tc.remaining, actual)
		})
	}
}

func TestDropRoutineUsesTheDialectsSearchPath(t *testing.T) {
	t.Parallel()
	for _, flavour := range []struct {
		name        string
		engine      dialect.DialectPort
		firstSchema bool
	}{{"postgres", postgres.New(), false}, {"cockroachdb", cockroachdb.New(), true}} {
		for _, equal := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/equal=%t", flavour.name, equal), func(t *testing.T) {
				t.Parallel()
				builder := newCatalogueBuilder(flavour.engine, namespace.Default())
				typ := "text"
				if equal {
					typ = "int"
				}
				statements := []string{"CREATE SCHEMA a", "CREATE SCHEMA b", "CREATE FUNCTION a.f(x int) RETURNS int LANGUAGE SQL AS 'SELECT x'", "CREATE FUNCTION b.f(x " + typ + ") RETURNS " + typ + " LANGUAGE SQL AS 'SELECT x'", "SET search_path=a,b"}
				for i, s := range statements {
					require.Empty(t, applyMigration(t, builder, "routine.up.sql", s, i))
				}
				ds := applyMigration(t, builder, "drop.up.sql", "DROP FUNCTION f", len(statements))
				if equal || flavour.firstSchema {
					require.Empty(t, ds)
					assert.Empty(t, builder.Catalogue().Schemas["a"].Functions["f"])
				} else {
					require.Len(t, ds, 1)
					assert.Contains(t, ds[0].Message, "not unique")
					assert.Len(t, builder.Catalogue().Schemas["a"].Functions["f"], 1)
				}
				assert.Len(t, builder.Catalogue().Schemas["b"].Functions["f"], 1)
			})
		}
	}
}

func TestDropProcedureUsesInputSlots(t *testing.T) {
	t.Parallel()
	const declaration = "CREATE PROCEDURE p(IN x int,OUT y text) LANGUAGE plpgsql AS $$BEGIN y:=x::text; END$$;"
	for _, tc := range []struct {
		signature string
		missing   bool
	}{{"(integer)", false}, {"(IN integer,OUT text)", false}, {"(integer,text)", false}, {"(IN integer,OUT integer)", false}, {"(text)", true}} {
		t.Run(tc.signature, func(t *testing.T) {
			t.Parallel()
			c, ds := replayPostgresMigrations(t, declaration, "DROP PROCEDURE p"+tc.signature)
			if tc.missing {
				require.Len(t, ds, 1)
				assert.Contains(t, ds[0].Message, "not found")
				require.Len(t, c.Schemas["public"].Functions["p"], 1)
				assert.Len(t, c.Schemas["public"].Functions["p"][0].Arguments, 2)
			} else {
				require.Empty(t, ds)
				assert.Empty(t, c.Schemas["public"].Functions["p"])
			}
		})
	}
}
