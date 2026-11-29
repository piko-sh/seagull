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

package mysql

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/dialect/dialectkit"
)

var mariaDBRanges = TypeModifierRanges{DecimalScale: 38, ZeroBits: true, AnyYearWidth: true, CastFloatPrecisionRefused: true}

func TestColumnTypeModifiersOutsideTheEngineRangeAreRefused(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name       string
		columnType string
		ranges     TypeModifierRanges
		want       string
	}{
		{name: "an empty VARCHAR", columnType: "VARCHAR(0)", ranges: TypeModifierRanges{}, want: ""},
		{name: "a DECIMAL past 65 digits", columnType: "DECIMAL(66)", ranges: TypeModifierRanges{},
			want: "DECIMAL takes a precision of at most 65"},
		{name: "a NUMERIC past 65 digits", columnType: "NUMERIC(66, 2)", ranges: TypeModifierRanges{},
			want: "NUMERIC takes a precision of at most 65"},
		{name: "a DECIMAL scale past its precision", columnType: "DECIMAL(10, 11)", ranges: TypeModifierRanges{},
			want: "DECIMAL takes a scale no larger than its precision"},
		{name: "a DECIMAL scale past 30 on MySQL", columnType: "DECIMAL(65, 31)", ranges: TypeModifierRanges{},
			want: "DECIMAL takes a scale of at most 30"},
		{name: "a DECIMAL scale of 38 on MariaDB", columnType: "DECIMAL(65, 38)", ranges: mariaDBRanges, want: ""},
		{name: "a DECIMAL scale past 38 on MariaDB", columnType: "DECIMAL(65, 39)", ranges: mariaDBRanges,
			want: "DECIMAL takes a scale of at most 38"},
		{name: "an INT display width of 255", columnType: "INT(255) UNSIGNED", ranges: TypeModifierRanges{}, want: ""},
		{name: "an INT display width past 255", columnType: "INT(256)", ranges: TypeModifierRanges{},
			want: "INT takes a display width of at most 255"},
		{name: "an INT1 display width past 255", columnType: "INT1(256)", ranges: TypeModifierRanges{},
			want: "INT1 takes a display width of at most 255"},
		{name: "an INT with a scale", columnType: "INT(10, 2)", ranges: TypeModifierRanges{}, want: "INT takes one modifier"},
		{name: "a CHAR past 255", columnType: "CHAR(256)", ranges: TypeModifierRanges{},
			want: "CHAR takes a length of at most 255"},
		{name: "a NATIONAL CHAR past 255", columnType: "NATIONAL CHAR(256)", ranges: TypeModifierRanges{},
			want: "CHAR takes a length of at most 255"},
		{name: "a BINARY past 255", columnType: "BINARY(256)", ranges: TypeModifierRanges{},
			want: "BINARY takes a length of at most 255"},
		{name: "a VARCHAR past 65535", columnType: "VARCHAR(65536)", ranges: TypeModifierRanges{},
			want: "VARCHAR takes a length of at most 65535"},
		{name: "a length past the largest modifier", columnType: "VARCHAR(99999999999)", ranges: TypeModifierRanges{},
			want: "VARCHAR takes a length of at most 65535"},
		{name: "a DATETIME past microseconds", columnType: "DATETIME(7)", ranges: TypeModifierRanges{},
			want: "DATETIME takes a fractional seconds precision of at most 6"},
		{name: "a TIMESTAMP of microseconds", columnType: "TIMESTAMP(6)", ranges: TypeModifierRanges{}, want: ""},
		{name: "a BIT past 64", columnType: "BIT(65)", ranges: TypeModifierRanges{}, want: "BIT takes a width of at most 64"},
		{name: "a BIT of no bits on MySQL", columnType: "BIT(0)", ranges: TypeModifierRanges{}, want: "BIT takes at least 1 bit"},
		{name: "a BIT of no bits on MariaDB", columnType: "BIT(0)", ranges: mariaDBRanges, want: ""},
		{name: "a YEAR(2) on MySQL", columnType: "YEAR(2)", ranges: TypeModifierRanges{},
			want: "YEAR takes only a display width of 4"},
		{name: "a YEAR(2) on MariaDB", columnType: "YEAR(2)", ranges: mariaDBRanges, want: ""},
		{name: "a DOUBLE with one modifier", columnType: "DOUBLE(10)", ranges: TypeModifierRanges{},
			want: "DOUBLE takes two modifiers or none"},
		{name: "a REAL with one modifier", columnType: "REAL(10)", ranges: TypeModifierRanges{},
			want: "REAL takes two modifiers or none"},
		{name: "a DOUBLE PRECISION past 255 digits", columnType: "DOUBLE PRECISION(256, 2)", ranges: TypeModifierRanges{},
			want: "DOUBLE PRECISION takes a precision of at most 255"},
		{name: "a FLOAT scale past 30", columnType: "FLOAT(255, 31)", ranges: TypeModifierRanges{},
			want: "FLOAT takes a scale of at most 30"},
		{name: "a FLOAT of 255 digits", columnType: "FLOAT(255, 30)", ranges: TypeModifierRanges{}, want: ""},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			mutation, err := applyWith(t, New(WithTypeModifierRanges(testCase.ranges)), "CREATE TABLE t (c "+testCase.columnType+")")

			if testCase.want == "" {
				require.NoError(t, err)
				require.Len(t, mutation.CreatedTable().Columns, 1)
				return
			}
			require.Nil(t, mutation)
			parseError, ok := errors.AsType[*dialectkit.ParseError](err)
			require.True(t, ok, "got %v", err)
			assert.Equal(t, testCase.want, parseError.Message)
		})
	}
}

func TestConversionTargetModifiersOutsideTheEngineRangeAreRefused(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name   string
		target string
		ranges TypeModifierRanges
		want   string
	}{
		{name: "a FLOAT precision on MySQL", target: "FLOAT(30)", ranges: TypeModifierRanges{}, want: ""},
		{name: "a FLOAT precision on MariaDB", target: "FLOAT(30)", ranges: mariaDBRanges,
			want: "a conversion to FLOAT takes no precision"},
		{name: "a FLOAT on MariaDB", target: "FLOAT", ranges: mariaDBRanges, want: ""},
		{name: "a FLOAT with a scale", target: "FLOAT(10, 2)", ranges: TypeModifierRanges{},
			want: "a conversion to FLOAT takes one modifier"},
		{name: "a DECIMAL past 65 digits", target: "DECIMAL(66)", ranges: TypeModifierRanges{},
			want: "DECIMAL takes a precision of at most 65"},
		{name: "a DECIMAL scale past 30 on MySQL", target: "DECIMAL(65, 31)", ranges: TypeModifierRanges{},
			want: "DECIMAL takes a scale of at most 30"},
		{name: "a DECIMAL scale of 31 on MariaDB", target: "DECIMAL(65, 31)", ranges: mariaDBRanges, want: ""},
		{name: "a TIME past microseconds", target: "TIME(7)", ranges: TypeModifierRanges{},
			want: "TIME takes a fractional seconds precision of at most 6"},
		{name: "a CHAR of any length", target: "CHAR(256)", ranges: TypeModifierRanges{}, want: ""},
		{name: "a BINARY of any length", target: "BINARY(70000)", ranges: TypeModifierRanges{}, want: ""},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			analysis, err := analyseWith(t, New(WithTypeModifierRanges(testCase.ranges)), "SELECT CAST(1 AS "+testCase.target+") AS a")

			if testCase.want == "" {
				require.NoError(t, err)
				require.NotNil(t, analysis)
				return
			}
			require.Nil(t, analysis)
			parseError, ok := errors.AsType[*dialectkit.ParseError](err)
			require.True(t, ok, "got %v", err)
			assert.Equal(t, testCase.want, parseError.Message)
		})
	}
}
