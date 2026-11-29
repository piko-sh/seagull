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

package postgres

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/dialectkit"
	"seagull.sh/seagull/internal/sqlmodel"
)

func TestRefusesArgumentFollowsTheEnginesConversions(t *testing.T) {
	t.Parallel()

	smallint := sqlmodel.NewIntegerType("int2", 16, false)
	integer := sqlmodel.NewIntegerType("int4", 32, false)
	bigint := sqlmodel.NewIntegerType("int8", 64, false)
	single := sqlmodel.NewFloatType("float4", 32)
	double := sqlmodel.NewFloatType("float8", 64)
	decimal := sqlmodel.NewSQLType(sqlmodel.TypeCategoryDecimal, "numeric")
	oid := sqlmodel.NewIntegerType("oid", 32, true)

	testCases := []struct {
		name      string
		engine    *Dialect
		argument  dialect.CallArgument
		parameter sqlmodel.SQLType
		want      bool
	}{
		{name: "a bigint for an integer", engine: New(), argument: dialect.CallArgument{Type: bigint}, parameter: integer, want: true},
		{name: "an integer for a smallint", engine: New(), argument: dialect.CallArgument{Type: integer}, parameter: smallint, want: true},
		{name: "a double for a real", engine: New(), argument: dialect.CallArgument{Type: double}, parameter: single, want: true},
		{name: "a smallint for an integer", engine: New(), argument: dialect.CallArgument{Type: smallint}, parameter: integer},
		{name: "an integer for a bigint", engine: New(), argument: dialect.CallArgument{Type: integer}, parameter: bigint},
		{name: "a bigint for an oid", engine: New(), argument: dialect.CallArgument{Type: bigint}, parameter: oid},
		{name: "an integer for a double", engine: New(), argument: dialect.CallArgument{Type: integer}, parameter: double},
		{name: "a bigint for an integer where narrowing is implicit", engine: New(WithFlavour(Flavour{ImplicitNarrowing: true})),
			argument: dialect.CallArgument{Type: bigint}, parameter: integer},
		{name: "an integer column for a float under strict numerics", engine: New(WithFlavour(Flavour{StrictNumericArguments: true})),
			argument: dialect.CallArgument{Type: bigint}, parameter: double, want: true},
		{name: "an integer column for a decimal under strict numerics", engine: New(WithFlavour(Flavour{StrictNumericArguments: true})),
			argument: dialect.CallArgument{Type: bigint}, parameter: decimal, want: true},
		{name: "a decimal column for a float under strict numerics", engine: New(WithFlavour(Flavour{StrictNumericArguments: true})),
			argument: dialect.CallArgument{Type: decimal}, parameter: double, want: true},
		{name: "an integer constant for a float under strict numerics", engine: New(WithFlavour(Flavour{StrictNumericArguments: true})),
			argument: dialect.CallArgument{Type: bigint, Literal: true, Constant: true}, parameter: double},
		{name: "a float for a decimal under strict numerics", engine: New(WithFlavour(Flavour{StrictNumericArguments: true})),
			argument: dialect.CallArgument{Type: double}, parameter: decimal},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, testCase.want, testCase.engine.RefusesArgument(testCase.argument, testCase.parameter))
		})
	}
}

func TestTypeModifiersOutOfTheEnginesRangeAreRefused(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name        string
		columnType  string
		cockroachDB bool
		wantMessage string
	}{
		{name: "an empty varchar", columnType: "varchar(0)", wantMessage: "length for type varchar must be at least 1"},
		{name: "a varchar past the longest", columnType: "varchar(10485761)", wantMessage: "length for type varchar cannot exceed 10485760"},
		{name: "a numeric past the most digits", columnType: "numeric(1001)", wantMessage: "NUMERIC precision 1001 must be between 1 and 1000"},
		{name: "three numeric modifiers", columnType: "numeric(10, 2, 3)", wantMessage: "type numeric takes two modifiers at most"},
		{name: "a modifier on integer", columnType: "integer(5)", wantMessage: "type integer takes no modifier"},
		{name: "a fractional modifier", columnType: "numeric(5, 2.5)", wantMessage: "type modifier 2.5 is not an integer"},
		{name: "a negative length", columnType: "varchar(-1)", wantMessage: "type varchar takes no negative modifier"},
		{name: "a float past 53 bits", columnType: "float(54)", wantMessage: "precision for type float must be less than 54 bits"},
		{name: "a negative scale", columnType: "numeric(5, -2)"},
		{name: "a precision above 6", columnType: "timestamp(7)"},
		{name: "a hexadecimal length", columnType: "varchar(0x10)"},
		{name: "an extension's type", columnType: "geometry(point, 4326)"},
		{name: "a scale above the precision on CockroachDB", columnType: "numeric(5, 6)", cockroachDB: true,
			wantMessage: "scale (6) must be between 0 and precision (5)"},
		{name: "a negative scale on CockroachDB", columnType: "numeric(5, -2)", cockroachDB: true,
			wantMessage: "type numeric takes no negative modifier"},
		{name: "a precision above 6 on CockroachDB", columnType: "timestamp(7)", cockroachDB: true,
			wantMessage: "precision 7 out of range"},
		{name: "a numeric past 1000 digits on CockroachDB", columnType: "numeric(1001)", cockroachDB: true},
		{name: "an empty bit on CockroachDB", columnType: "bit(0)", cockroachDB: true},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			engine := New()
			if testCase.cockroachDB {
				engine = New(cockroachDBParsing()...)
			}
			_, err := applyDDLWith(t, engine, "CREATE TABLE t (c "+testCase.columnType+")")
			if testCase.wantMessage == "" {
				require.NoError(t, err)
				return
			}
			parseError, isParseError := errors.AsType[*dialectkit.ParseError](err)
			require.True(t, isParseError, "want a parse error, got %v", err)
			assert.Equal(t, testCase.wantMessage, parseError.Message)
		})
	}
}
