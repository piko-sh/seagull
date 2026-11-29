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

package chvalues

import (
	"testing"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/sqlmodel"
)

var testTransport = FloatTransport{Syntax: dialect.FloatBitsSyntax{Single: "UInt32", Double: "UInt64", Arrow: "->"}, Local: "sgl_float"}

func TestFloatTransportPreservesNamesAndQuotedTypeDetails(t *testing.T) {
	t.Parallel()
	for _, test := range []struct{ original, expected string }{
		{original: "Float64", expected: "UInt64"},
		{original: "Nullable(Float32)", expected: "Nullable(UInt32)"},
		{original: "Array(Array(Nullable(Float64)))", expected: "Array(Array(Nullable(UInt64)))"},
		{original: "Map(String, Float64)", expected: "Map(String, UInt64)"},
		{original: "Tuple(Float64 Float64, Float32 Float32)", expected: "Tuple(Float64 UInt64, Float32 UInt32)"},
		{original: "Tuple(`Float64` Float64, label Enum8('Float32'=1, 'f''Float64'=2))", expected: "Tuple(`Float64` UInt64, label Enum8('Float32'=1, 'f''Float64'=2))"},
		{original: "Tuple(a REAL, b single, c DOUBLE PRECISION, d FLOAT)", expected: "Tuple(a UInt32, b UInt32, c UInt64, d UInt32)"},
	} {
		require.Equal(t, test.expected, floatTransportType(test.original, testTransport))
	}
}

func TestFloatWrapRebuildsFloatsAndKeepsNativeColumnarBatches(t *testing.T) {
	t.Parallel()
	query := &sqlmodel.AnalysedQuery{
		Parameters: []sqlmodel.QueryParameter{
			{Name: "value", SQLType: sqlmodel.NewFloatType("Float64", 64)},
			{Name: "label", SQLType: sqlmodel.NewSQLType(sqlmodel.TypeCategoryText, "String")},
		},
	}
	rule := FloatWrap(testTransport)
	require.True(t, rule.Applies(query, &query.Parameters[0]))
	require.False(t, rule.Applies(query, &query.Parameters[1]), "a parameter holding no float binds as it is")
	wrap := rule.Wrap(&query.Parameters[0], "Float64")
	require.Equal(t, "String", wrap.TypeText, "the bits travel as text")
	require.Contains(t, wrap.Affix.Before, "reinterpretAsFloat64(")
	require.Contains(t, wrap.Affix.After, "AS Float64")

	query.Command = sqlmodel.QueryCommandCopyFrom
	require.True(t, rule.Applies(query, &query.Parameters[0]), "the database/sql driver rebuilds every float")
	require.False(t, NativeFloatWrap(testTransport).Applies(query, &query.Parameters[0]), "a columnar batch appends the value as it is")
}

func TestFloatDetectionBoundsRecursiveTypes(t *testing.T) {
	t.Parallel()
	array := sqlmodel.NewSQLType(sqlmodel.TypeCategoryArray, "Array")
	array.ElementType = &array
	require.False(t, holdsFloatValue(&array))
	require.False(t, holdsFloatValue(nil))
	require.False(t, holdsFloatValue(new(sqlmodel.NewFloatType("BFloat16", 16))))
}

func TestFloatTransportWrapsNothingWithoutDialectSyntax(t *testing.T) {
	t.Parallel()
	require.Nil(t, FloatWrap(FloatTransport{}))
	require.Nil(t, NativeFloatWrap(FloatTransport{}))
}

func TestFloatTransportNamesLocalsWithTheHelperPrefix(t *testing.T) {
	t.Parallel()
	facts := dialect.Facts{FloatBits: testTransport.Syntax}
	parameter := &sqlmodel.QueryParameter{Name: "value", SQLType: sqlmodel.NewFloatType("Float64", 64)}
	_, wrap := floatCast(parameter, "Float64", NewFloatTransport(&facts, "acme"))
	require.Contains(t, wrap.Before, "acme_float0 -> ")
	require.NotContains(t, wrap.Before+wrap.After, "sgl", "the default vocabulary leaked into a preset")
}
