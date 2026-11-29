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
	"testing"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/sqlmodel"
)

func TestIfNullIsNullOnlyWhenBothArgumentsMayBe(t *testing.T) {
	t.Parallel()

	integer := func(nullable bool) sqlmodel.SQLType {
		sqlType := sqlmodel.NewIntegerType("int", widthInt, false)
		sqlType.Nullable = nullable
		return sqlType
	}
	testCases := []struct {
		name          string
		first, second sqlmodel.SQLType
		wantNullable  bool
	}{
		{name: "a nullable value with a default that is never NULL", first: integer(true), second: integer(false), wantNullable: false},
		{name: "a value that is never NULL", first: integer(false), second: integer(true), wantNullable: false},
		{name: "two nullable values", first: integer(true), second: integer(true), wantNullable: true},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			resolution, err := newFunctionResolver(dialect.ServerVersion{}).ResolveFunctionCall(nil, "IFNULL", "", []sqlmodel.SQLType{testCase.first, testCase.second})
			require.NoError(t, err)
			require.NotNil(t, resolution)
			require.Equal(t, sqlmodel.TypeCategoryInteger, resolution.ReturnType.Category)
			nullable := resolution.NullableBehaviour != sqlmodel.FunctionNullableNeverNull
			require.Equal(t, testCase.wantNullable, nullable)
			require.Equal(t, testCase.wantNullable, resolution.ReturnType.Nullable)
		})
	}
}

func TestIfIsNullOnlyWhenAResultMayBe(t *testing.T) {
	t.Parallel()

	integer := func(nullable bool) sqlmodel.SQLType {
		sqlType := sqlmodel.NewIntegerType("int", widthInt, false)
		sqlType.Nullable = nullable
		return sqlType
	}
	testCases := []struct {
		name                     string
		condition, first, second sqlmodel.SQLType
		wantNullable             bool
	}{
		{name: "two results that are never NULL", condition: integer(false), first: integer(false), second: integer(false), wantNullable: false},
		{name: "a nullable condition picks the second result", condition: integer(true), first: integer(false), second: integer(false), wantNullable: false},
		{name: "a nullable first result", condition: integer(false), first: integer(true), second: integer(false), wantNullable: true},
		{name: "a nullable second result", condition: integer(false), first: integer(false), second: integer(true), wantNullable: true},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			resolution, err := newFunctionResolver(dialect.ServerVersion{}).ResolveFunctionCall(nil, "IF", "",
				[]sqlmodel.SQLType{testCase.condition, testCase.first, testCase.second})
			require.NoError(t, err)
			require.NotNil(t, resolution)
			require.Equal(t, sqlmodel.TypeCategoryInteger, resolution.ReturnType.Category)
			require.Equal(t, testCase.wantNullable, resolution.NullableBehaviour != sqlmodel.FunctionNullableNeverNull)
		})
	}
}

func TestFloorAndCeilOfAnIntegerFollowTheEngine(t *testing.T) {
	t.Parallel()

	mySQL := dialect.ServerVersion{Major: 9, Minor: 7, Patch: 4}
	testCases := []struct {
		name         string
		release      dialect.ServerVersion
		argument     sqlmodel.SQLType
		wantName     string
		wantWidth    int
		wantUnsigned bool
		wantCategory sqlmodel.SQLTypeCategory
	}{
		{name: "MySQL widens an INT to a BIGINT", release: mySQL, argument: sqlmodel.NewIntegerType("int", widthInt, false),
			wantName: bigintTypeName, wantWidth: widthBigint, wantUnsigned: false, wantCategory: sqlmodel.TypeCategoryInteger},
		{name: "MySQL keeps an unsigned integer unsigned", release: mySQL, argument: sqlmodel.NewIntegerType("tinyint", widthTinyint, true),
			wantName: bigintTypeName, wantWidth: widthBigint, wantUnsigned: true, wantCategory: sqlmodel.TypeCategoryInteger},
		{name: "MariaDB keeps the integer's type", release: dialect.ServerVersion{}, argument: sqlmodel.NewIntegerType("int", widthInt, false),
			wantName: "int", wantWidth: widthInt, wantUnsigned: false, wantCategory: sqlmodel.TypeCategoryInteger},
		{name: "a FLOAT gives a DOUBLE", release: mySQL, argument: builtinTypeMap["float"],
			wantName: doubleTypeName, wantWidth: builtinTypeMap[doubleTypeName].Width, wantUnsigned: false, wantCategory: sqlmodel.TypeCategoryFloat},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			resolution, err := newFunctionResolver(testCase.release).ResolveFunctionCall(nil, "CEIL", "", []sqlmodel.SQLType{testCase.argument})
			require.NoError(t, err)
			require.NotNil(t, resolution)
			require.Equal(t, testCase.wantCategory, resolution.ReturnType.Category)
			require.Equal(t, testCase.wantName, resolution.ReturnType.EngineName)
			require.Equal(t, testCase.wantWidth, resolution.ReturnType.Width)
			require.Equal(t, testCase.wantUnsigned, resolution.ReturnType.Unsigned)
		})
	}
}

func TestDateArithmeticTypesTheValueItShifts(t *testing.T) {
	t.Parallel()

	text := sqlmodel.NewSQLType(sqlmodel.TypeCategoryText, "varchar")
	integer := sqlmodel.NewIntegerType("int", widthInt, false)
	date := sqlmodel.NewTemporalType("date", sqlmodel.TemporalKindDate, false)
	datetime := sqlmodel.NewTemporalType("datetime", sqlmodel.TemporalKindTimestamp, false)
	clock := sqlmodel.NewTemporalType("time", sqlmodel.TemporalKindTime, false)
	unit := sqlmodel.NewSQLType(sqlmodel.TypeCategoryText, "text")
	unknown := sqlmodel.NewSQLType(sqlmodel.TypeCategoryUnknown, "")
	dayInterval := sqlmodel.NewSQLType(sqlmodel.TypeCategoryUnknown, dayIntervalTypeName)
	hourInterval := sqlmodel.NewSQLType(sqlmodel.TypeCategoryUnknown, intervalTypeName)
	testCases := []struct {
		name       string
		function   string
		arguments  []sqlmodel.SQLType
		wantEngine string
	}{
		{name: "DATE_ADD of a string gives a string", function: "date_add", arguments: []sqlmodel.SQLType{text, unknown}, wantEngine: "varchar"},
		{name: "DATE_SUB of a number gives a string", function: "date_sub", arguments: []sqlmodel.SQLType{integer, unknown}, wantEngine: "varchar"},
		{name: "ADDDATE of a date by days gives a date", function: "adddate", arguments: []sqlmodel.SQLType{date, integer}, wantEngine: "date"},
		{name: "DATE_ADD of a date by a month gives a date", function: "date_add", arguments: []sqlmodel.SQLType{date, dayInterval}, wantEngine: "date"},
		{name: "DATE_SUB of a date by an hour gives a date and time", function: "date_sub", arguments: []sqlmodel.SQLType{date, hourInterval}, wantEngine: "datetime"},
		{name: "ADDDATE of a date by an hour gives a date and time", function: "adddate", arguments: []sqlmodel.SQLType{date, hourInterval}, wantEngine: "datetime"},
		{name: "SUBDATE of a date and time gives a date and time", function: "subdate", arguments: []sqlmodel.SQLType{datetime, integer}, wantEngine: "datetime"},
		{name: "ADDTIME of a time gives a time", function: "addtime", arguments: []sqlmodel.SQLType{clock, text}, wantEngine: "time"},
		{name: "SUBTIME of a string gives a string", function: "subtime", arguments: []sqlmodel.SQLType{text, text}, wantEngine: "varchar"},
		{name: "DATE_ADD of a parameter gives a date and time", function: "date_add", arguments: []sqlmodel.SQLType{unknown, unknown}, wantEngine: "datetime"},
		{name: "TIMESTAMPADD shifts its third argument", function: "timestampadd", arguments: []sqlmodel.SQLType{unit, integer, text}, wantEngine: "varchar"},
		{name: "TIMESTAMPADD of a date and time gives a date and time", function: "timestampadd", arguments: []sqlmodel.SQLType{unit, integer, datetime}, wantEngine: "datetime"},
		{name: "TIMESTAMPADD of a date by days gives a date", function: "timestampadd", arguments: []sqlmodel.SQLType{dayInterval, integer, date}, wantEngine: "date"},
		{name: "TIMESTAMPADD of a date by hours gives a date and time", function: "timestampadd", arguments: []sqlmodel.SQLType{unit, integer, date}, wantEngine: "datetime"},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			resolution, err := newFunctionResolver(dialect.ServerVersion{}).ResolveFunctionCall(nil, testCase.function, "", testCase.arguments)
			require.NoError(t, err)
			require.NotNil(t, resolution)
			require.Equal(t, testCase.wantEngine, resolution.ReturnType.EngineName)
			require.Equal(t, sqlmodel.FunctionNullableCalledOnNull, resolution.NullableBehaviour,
				"a value shifted past the range of its type is NULL")
		})
	}
}

func TestTimeArithmeticNullsPastTheRangeOnMySQL9Only(t *testing.T) {
	t.Parallel()

	clock := sqlmodel.NewTemporalType("time", sqlmodel.TemporalKindTime, false)
	date := sqlmodel.NewTemporalType("date", sqlmodel.TemporalKindDate, false)
	datetime := sqlmodel.NewTemporalType("datetime", sqlmodel.TemporalKindTimestamp, false)
	text := sqlmodel.NewSQLType(sqlmodel.TypeCategoryText, "varchar")
	integer := sqlmodel.NewIntegerType("int", widthInt, false)
	mySQL9 := dialect.ServerVersion{Major: 9, Minor: 7, Patch: 4}
	mySQL84 := dialect.ServerVersion{Major: 8, Minor: 4, Patch: 0}
	flavour := dialect.ServerVersion{}
	testCases := []struct {
		name      string
		release   dialect.ServerVersion
		function  string
		arguments []sqlmodel.SQLType
		want      sqlmodel.FunctionNullableBehaviour
	}{
		{name: "ADDTIME of a time by a time is NULL past the range on MySQL 9", release: mySQL9, function: "addtime",
			arguments: []sqlmodel.SQLType{clock, clock}, want: sqlmodel.FunctionNullableCalledOnNull},
		{name: "ADDTIME of a time by a time clips on MySQL 8.4", release: mySQL84, function: "addtime",
			arguments: []sqlmodel.SQLType{clock, clock}, want: sqlmodel.FunctionNullableReturnsNullOnNull},
		{name: "SUBTIME of a time by a time clips on a flavour", release: flavour, function: "subtime",
			arguments: []sqlmodel.SQLType{clock, clock}, want: sqlmodel.FunctionNullableReturnsNullOnNull},
		{name: "ADDTIME of a time by a string may hold no time on MySQL 8.4", release: mySQL84, function: "addtime",
			arguments: []sqlmodel.SQLType{clock, text}, want: sqlmodel.FunctionNullableCalledOnNull},
		{name: "ADDTIME of a date and time is NULL past the range on MySQL 8.4", release: mySQL84, function: "addtime",
			arguments: []sqlmodel.SQLType{datetime, clock}, want: sqlmodel.FunctionNullableCalledOnNull},
		{name: "FROM_DAYS is NULL past the range on MySQL 9", release: mySQL9, function: "from_days",
			arguments: []sqlmodel.SQLType{integer}, want: sqlmodel.FunctionNullableCalledOnNull},
		{name: "FROM_DAYS gives the zero date past the range on MySQL 8.4", release: mySQL84, function: "from_days",
			arguments: []sqlmodel.SQLType{integer}, want: sqlmodel.FunctionNullableReturnsNullOnNull},
		{name: "TIMEDIFF of two times is NULL only for a NULL argument", release: mySQL9, function: "timediff",
			arguments: []sqlmodel.SQLType{clock, clock}, want: sqlmodel.FunctionNullableReturnsNullOnNull},
		{name: "TIMEDIFF of a date and time and a time is NULL", release: mySQL9, function: "timediff",
			arguments: []sqlmodel.SQLType{datetime, clock}, want: sqlmodel.FunctionNullableCalledOnNull},
		{name: "TIMEDIFF of a date and time and a date subtracts on MySQL 9", release: mySQL9, function: "timediff",
			arguments: []sqlmodel.SQLType{datetime, date}, want: sqlmodel.FunctionNullableReturnsNullOnNull},
		{name: "TIMEDIFF of a date and time and a date is NULL on MySQL 8.4", release: mySQL84, function: "timediff",
			arguments: []sqlmodel.SQLType{datetime, date}, want: sqlmodel.FunctionNullableCalledOnNull},
		{name: "TIMEDIFF of a string may hold no time", release: mySQL9, function: "timediff",
			arguments: []sqlmodel.SQLType{text, clock}, want: sqlmodel.FunctionNullableCalledOnNull},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			resolution, err := newFunctionResolver(testCase.release).ResolveFunctionCall(nil, testCase.function, "", testCase.arguments)

			require.NoError(t, err)
			require.NotNil(t, resolution)
			require.Equal(t, testCase.want, resolution.NullableBehaviour)
		})
	}
}

func TestShiftedDateArgumentNamesTheValueEachDateFunctionShifts(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name         string
		function     string
		wantPosition int
		wantShifts   bool
	}{
		{name: "DATE_ADD shifts its first argument", function: "date_add", wantPosition: 0, wantShifts: true},
		{name: "DATE_SUB shifts its first argument", function: "date_sub", wantPosition: 0, wantShifts: true},
		{name: "ADDDATE shifts its first argument", function: "adddate", wantPosition: 0, wantShifts: true},
		{name: "SUBDATE shifts its first argument", function: "subdate", wantPosition: 0, wantShifts: true},
		{name: "ADDTIME shifts its first argument", function: "addtime", wantPosition: 0, wantShifts: true},
		{name: "SUBTIME shifts its first argument", function: "subtime", wantPosition: 0, wantShifts: true},
		{name: "TIMESTAMPADD shifts the value after its unit and interval", function: "timestampadd", wantPosition: 2,
			wantShifts: true},
		{name: "TIMESTAMPDIFF shifts no value", function: "timestampdiff", wantPosition: 0, wantShifts: false},
		{name: "a name in upper case is not looked up", function: "DATE_ADD", wantPosition: 0, wantShifts: false},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			position, shifts := ShiftedDateArgument(testCase.function)

			require.Equal(t, testCase.wantShifts, shifts)
			require.Equal(t, testCase.wantPosition, position)
		})
	}
}

func TestUnixTimestampIsExactWhereTheValueHasFractionalSeconds(t *testing.T) {
	t.Parallel()

	precise := sqlmodel.NewTemporalType("datetime", sqlmodel.TemporalKindTimestamp, false)
	precise.Precision = new(3)
	testCases := []struct {
		name         string
		argument     sqlmodel.SQLType
		wantCategory sqlmodel.SQLTypeCategory
	}{
		{name: "a date and time in whole seconds", argument: sqlmodel.NewTemporalType("datetime", sqlmodel.TemporalKindTimestamp, false), wantCategory: sqlmodel.TypeCategoryInteger},
		{name: "a date and time with fractional seconds", argument: precise, wantCategory: sqlmodel.TypeCategoryDecimal},
		{name: "a string read as a date and time", argument: sqlmodel.NewSQLType(sqlmodel.TypeCategoryText, "varchar"), wantCategory: sqlmodel.TypeCategoryDecimal},
		{name: "a parameter", argument: sqlmodel.NewSQLType(sqlmodel.TypeCategoryUnknown, ""), wantCategory: sqlmodel.TypeCategoryDecimal},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			resolution, err := newFunctionResolver(dialect.ServerVersion{}).ResolveFunctionCall(nil, "unix_timestamp", "", []sqlmodel.SQLType{testCase.argument})
			require.NoError(t, err)
			require.NotNil(t, resolution)
			require.Equal(t, testCase.wantCategory, resolution.ReturnType.Category)
			require.Equal(t, sqlmodel.FunctionNullableCalledOnNull, resolution.NullableBehaviour)
		})
	}
}

func TestExtractMayBeNullOverAStringReadAsADate(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name         string
		value        sqlmodel.SQLType
		wantNullable sqlmodel.FunctionNullableBehaviour
	}{
		{name: "a date and time", value: sqlmodel.NewTemporalType("datetime", sqlmodel.TemporalKindTimestamp, false), wantNullable: sqlmodel.FunctionNullableReturnsNullOnNull},
		{name: "a parameter", value: sqlmodel.NewSQLType(sqlmodel.TypeCategoryUnknown, ""), wantNullable: sqlmodel.FunctionNullableReturnsNullOnNull},
		{name: "a string", value: sqlmodel.NewSQLType(sqlmodel.TypeCategoryText, "varchar"), wantNullable: sqlmodel.FunctionNullableCalledOnNull},
		{name: "a number", value: sqlmodel.NewIntegerType("int", widthInt, false), wantNullable: sqlmodel.FunctionNullableCalledOnNull},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			resolution, err := newFunctionResolver(dialect.ServerVersion{}).ResolveFunctionCall(nil, "extract", "", []sqlmodel.SQLType{testCase.value})
			require.NoError(t, err)
			require.NotNil(t, resolution)
			require.Equal(t, "bigint", resolution.ReturnType.EngineName)
			require.Equal(t, testCase.wantNullable, resolution.NullableBehaviour)
		})
	}
}

func TestSpecTypesFromArgumentAsTheRemovedResolverDid(t *testing.T) {
	t.Parallel()

	functions := New().BuiltinFunctions().Functions
	testCases := []struct {
		name      string
		aggregate bool
	}{
		{name: "min", aggregate: true},
		{name: "max", aggregate: true},
		{name: "bit_and", aggregate: true},
		{name: "bit_or", aggregate: true},
		{name: "bit_xor", aggregate: true},
		{name: "first_value", aggregate: false},
		{name: "last_value", aggregate: false},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			signatures := functions[testCase.name]
			require.NotEmpty(t, signatures)
			for _, signature := range signatures {
				require.Equal(t, 1, signature.ReturnTypeFromArgument)
				expected := sqlmodel.FunctionNullableCalledOnNull
				if testCase.name == "min" || testCase.name == "max" {
					expected = sqlmodel.FunctionNullableNoValues
				}
				require.Equal(t, expected, signature.NullableBehaviour)
				require.Zero(t, signature.NullingArgument)
				require.Zero(t, signature.NullUnlessLiteral)
				require.Zero(t, signature.NullOnNonNumeric)
				require.Equal(t, testCase.aggregate, signature.IsAggregate)
				require.False(t, signature.ReturnsSet)
				require.Equal(t, sqlmodel.DataAccessReadOnly, signature.DataAccess)
			}
		})
	}
}

func TestPreparedInputsBelongToTheResolvedNumericBuiltin(t *testing.T) {
	t.Parallel()
	arguments := []sqlmodel.SQLType{sqlmodel.NewSQLType(sqlmodel.TypeCategoryUnknown, ""), builtinTypeMap["int"]}
	hooked := New(WithFunctionCallHook(func(name string, _ []sqlmodel.SQLType) *ast.FunctionResolution {
		if name == "mod" {
			return numericResolution(builtinTypeMap["text"], sqlmodel.FunctionNullableCalledOnNull)
		}
		return nil
	}))
	for _, tc := range []struct {
		name     string
		engine   *Dialect
		schema   string
		prepared bool
	}{
		{"unqualified builtin", New(), "", true},
		{"qualified name", New(), "custom", false},
		{"custom hook", hooked, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			match, err := tc.engine.ResolveFunctionCall(t.Context(), nil, "mod", tc.schema, arguments)
			require.NoError(t, err)
			require.NotNil(t, match)
			require.Equal(t, tc.prepared, match.Preparation() != nil)
		})
	}
}
