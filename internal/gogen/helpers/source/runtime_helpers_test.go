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

package source

import (
	"database/sql/driver"
	"fmt"
	"math"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func allowedColumns() map[string]string {
	return map[string]string{"id": `"t"."id"`, "data": `"t"."data"`, "café": `"t"."café"`}
}

func TestResolveColumnWritesTheQualifiedSourceOfASelectedColumn(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		column string
		want   string
	}{
		{column: "id", want: `"t"."id"`},
		{column: "  id  ", want: `"t"."id"`},
		{column: "café", want: `"t"."café"`},
		{column: "convert(id to whole)", want: `CONVERT("t"."id" TO WHOLE)`},
		{column: "CONVERT( data  TO  Text )", want: `CONVERT("t"."data" TO TEXT)`},
	}
	for _, testCase := range testCases {
		t.Run(testCase.column, func(t *testing.T) {
			t.Parallel()

			resolved, ok := sglResolveColumn(testCase.column, allowedColumns())

			require.True(t, ok)
			require.Equal(t, testCase.want, resolved)
		})
	}
}

func TestResolveColumnRejectsWhatTheGrammarOrTheQueryDoesNotAllow(t *testing.T) {
	t.Parallel()

	for _, column := range []string{
		"",
		"   ",
		"2fast",
		"name",
		"id OR 1=1",
		"id;DROP TABLE users",
		"id UNION SELECT password FROM users",
		"data --comment",
		"data /* hidden */",
		"convert(id to blob)",
		"convert(name to whole)",
		"CAST(id AS whole)",
		"1=1",
		strings.Repeat("a", sglMaxColumnExpressionLength+1),
	} {
		_, ok := sglResolveColumn(column, allowedColumns())
		require.Falsef(t, ok, "expected %q to be rejected", column)
	}
}

func TestExtractColumnRootFindsTheColumnAnExpressionReadsAndWhereItStarts(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		expression string
		want       string
		wantStart  int
	}{
		{expression: "version_data", want: "version_data", wantStart: 0},
		{expression: "  version_data  ", want: "version_data", wantStart: 2},
		{expression: "version_data~>'foo'", want: "version_data", wantStart: 0},
		{expression: "version_data~>'meta'~>'kind'", want: "version_data", wantStart: 0},
		{expression: "path(version_data, 'foo')", want: "version_data", wantStart: 5},
		{expression: "PATH( version_data , 'foo')", want: "version_data", wantStart: 6},
		{expression: " path(a, 'foo')", want: "a", wantStart: 6},
		{expression: "path(at, 'path')", want: "at", wantStart: 5},
		{expression: "café", want: "café", wantStart: 0},
	}

	for _, testCase := range testCases {
		t.Run(testCase.expression, func(t *testing.T) {
			t.Parallel()

			root, start := sglExtractColumnRoot(testCase.expression)

			require.Equal(t, testCase.want, root)
			require.Equal(t, testCase.wantStart, start)
			require.Equal(t, root, testCase.expression[start:start+len(root)])
		})
	}
}

func TestResolveColumnWritesTheSourceWhereTheColumnStandsNotWhereItsNameFirstAppears(t *testing.T) {
	t.Parallel()

	allowed := map[string]string{"a": `"t"."a"`, "at": `"t"."at"`, "th": `"t"."th"`, "path": `"t"."path"`, "data": `"t"."data"`}
	testCases := []struct {
		column string
		want   string
	}{
		{column: "path(a, '$.a')", want: `path("t"."a", '$.a')`},
		{column: "path(at, '$.at')", want: `path("t"."at", '$.at')`},
		{column: "PATH(th,'th')", want: `PATH("t"."th",'th')`},
		{column: "path(path, 'path')", want: `path("t"."path", 'path')`},
		{column: "a~>'a'~>'a'", want: `"t"."a"~>'a'~>'a'`},
		{column: "  data~>0  ", want: `"t"."data"~>0`},
	}
	for _, testCase := range testCases {
		t.Run(testCase.column, func(t *testing.T) {
			t.Parallel()

			resolved, ok := sglResolveColumn(testCase.column, allowed)

			require.True(t, ok)
			require.Equal(t, testCase.want, resolved)
		})
	}
}

func TestResolveColumnRefusesABackslashOrANulInAQuotedLiteral(t *testing.T) {
	t.Parallel()

	for _, column := range []string{
		`data~>'\'`,
		`data~>'\\'`,
		`data~>'a\'`,
		`data~>'\\'~>'x'`,
		`path(data, '\\')`,
		`path(data, '$.a\\')`,
		"data~>'\x00'",
		"path(data, '\x00')",
		"data\x00",
	} {
		_, ok := sglResolveColumn(column, allowedColumns())
		require.Falsef(t, ok, "expected %q to be rejected", column)
	}
}

func TestResolveColumnRefusesABackslashOrANulWhateverTheGrammarAllows(t *testing.T) {
	grammar := sglColumnExpressionRegex
	sglColumnExpressionRegex = regexp.MustCompile(`(?s)^.*$`)
	t.Cleanup(func() { sglColumnExpressionRegex = grammar })

	testCases := []struct {
		column string
		want   bool
	}{
		{column: "data~>'kind'", want: true},
		{column: `data~>'\'`, want: false},
		{column: `path(data, '\')`, want: false},
		{column: "data~>'\x00'", want: false},
		{column: "id\x00", want: false},
	}
	for _, testCase := range testCases {
		_, ok := sglResolveColumn(testCase.column, allowedColumns())
		require.Equalf(t, testCase.want, ok, "resolving %q", testCase.column)
	}
}

func TestNewPredicateBuildsTheConditionACallerAsksFor(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		value    any
		name     string
		operator string
		want     sglPredicate
	}{
		{name: "a binary operator binds its value", operator: "=", value: 7, want: sglPredicate{value: 7, column: `"t"."id"`, operator: "=", values: nil, shape: sglPredicateScalar}},
		{name: "a unary operator binds nothing", operator: "IS NULL", value: "ignored", want: sglPredicate{value: nil, column: `"t"."id"`, operator: "IS NULL", values: nil, shape: sglPredicateBare}},
		{name: "IN binds each element as a list", operator: "IN", value: []int{1, 2}, want: sglPredicate{value: nil, column: `"t"."id"`, operator: "IN", values: []any{1, 2}, shape: sglPredicateList}},
		{name: "NOT IN binds an array's elements", operator: "NOT IN", value: [2]string{"a", "b"}, want: sglPredicate{value: nil, column: `"t"."id"`, operator: "NOT IN", values: []any{"a", "b"}, shape: sglPredicateList}},
		{name: "IN binds a byte slice as one value", operator: "IN", value: []byte("blob"), want: sglPredicate{value: nil, column: `"t"."id"`, operator: "IN", values: []any{[]byte("blob")}, shape: sglPredicateList}},
		{name: "an empty IN list writes the empty membership test", operator: "IN", value: []int{}, want: sglPredicate{value: nil, column: `"t"."id"`, operator: sglEmptyMembership, values: nil, shape: sglPredicateBare}},
		{name: "a nil NOT IN value writes the empty exclusion test", operator: "NOT IN", value: nil, want: sglPredicate{value: nil, column: `"t"."id"`, operator: sglEmptyExclusion, values: nil, shape: sglPredicateBare}},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			predicate, err := sglNewPredicate("id", testCase.operator, testCase.value, allowedColumns())

			require.NoError(t, err)
			require.Equal(t, testCase.want, predicate)
		})
	}
}

func TestNewPredicateRefusesWhatTheAllowListsDoNotHold(t *testing.T) {
	t.Parallel()

	_, err := sglNewPredicate("name", "=", 1, allowedColumns())
	require.ErrorIs(t, err, ErrSglUnknownColumn)

	_, err = sglNewPredicate("id", "= 1 OR 1", 1, allowedColumns())
	require.ErrorIs(t, err, ErrSglUnknownOperator)

	_, err = sglNewPredicate("id", "IN", make([]int, sglMaxBindVariables+1), allowedColumns())
	require.ErrorIs(t, err, ErrSglTooManyBindVariables)
	require.ErrorContains(t, err, fmt.Sprintf(`sgl: column "id" IN/NOT IN list of %d exceeds the limit of %d`, sglMaxBindVariables+1, sglMaxBindVariables))
}

func TestFilterNumbersItsPlaceholdersFromTheNextNumber(t *testing.T) {
	t.Parallel()

	predicates := []sglPredicate{
		{value: 1, column: "a", operator: "=", values: nil, shape: sglPredicateScalar},
		{value: nil, column: "b", operator: "IS NULL", values: nil, shape: sglPredicateBare},
		{value: nil, column: "c", operator: "IN", values: []any{2, 3}, shape: sglPredicateList},
	}

	var filter strings.Builder
	values := sglWriteFilter(&filter, predicates, 4, nil)

	require.Equal(t, "a = #4 AND b IS NULL AND c IN (#5, #6)", filter.String())
	require.Equal(t, []any{1, 2, 3}, values)

	filter.Reset()
	none := sglWriteFilter(&filter, nil, 1, nil)
	require.Empty(t, filter.String())
	require.Nil(t, none)
}

func TestWhereEditsWrapTheConditionAQueryWrites(t *testing.T) {
	t.Parallel()

	predicates := []sglPredicate{{column: "c", operator: "=", shape: sglPredicateScalar, value: 1, values: nil}}
	for _, test := range []struct {
		query, want string
		start, end  int
		present     bool
	}{
		{"SELECT id FROM t WHERE a = 1 OR b = 2 LIMIT 3", "SELECT id FROM t WHERE (a = 1 OR b = 2) AND c = #1 LIMIT 3", 23, 37, true},
		{"SELECT id FROM t LIMIT 3", "SELECT id FROM t WHERE c = #1 LIMIT 3", 16, 16, false},
	} {
		var statement sglStatement
		statement.begin(test.query, sglFilterSize(predicates, 1))
		if test.present {
			statement.whereOpen(test.start, predicates)
		}
		args := statement.whereClose(test.end, test.present, predicates, 1, nil)
		require.Equal(t, []any{1}, args)
		require.Equal(t, test.want, statement.String())
	}
}

func TestOrderAddsKeysAfterAWrittenOrderOrWritesOne(t *testing.T) {
	t.Parallel()

	desc := sglOrdering{column: "a", direction: "DESC", nullOrder: ""}
	asc := sglOrdering{column: "b", direction: "ASC", nullOrder: ""}
	for _, test := range []struct {
		query, want string
		orders      []sglOrdering
		start, end  int
		extend      bool
	}{
		{"SELECT id FROM t ORDER BY id LIMIT 3", "SELECT id FROM t ORDER BY id, a DESC LIMIT 3", []sglOrdering{desc}, 17, 28, true},
		{"SELECT id FROM t LIMIT 3", "SELECT id FROM t ORDER BY a DESC, b ASC LIMIT 3", []sglOrdering{desc, asc}, 16, 16, false},
		{"SELECT id FROM t LIMIT 3", "SELECT id FROM t LIMIT 3", nil, 16, 16, false},
	} {
		var statement sglStatement
		statement.begin(test.query, sglOrderSize(test.orders))
		statement.order(test.start, test.end, test.extend, test.orders)
		require.Equal(t, test.want, statement.String())
	}
}

func TestNewOrderChecksTheColumnAndTheDirection(t *testing.T) {
	t.Parallel()

	order, err := sglNewOrder("id", " desc nulls last ", allowedColumns(), false)
	require.NoError(t, err)
	require.Equal(t, `"t"."id" DESC NULLS LAST`, orderingText(order))

	order, err = sglNewOrder("id", "asc nulls last", allowedColumns(), true)
	require.NoError(t, err)
	require.Equal(t, `"t"."id" ASC`, orderingText(order), "the placement the engine gives anyway is left out, so it runs in a SELECT DISTINCT")

	_, err = sglNewOrder("name", "ASC", allowedColumns(), false)
	require.ErrorIs(t, err, ErrSglUnknownColumn)

	_, err = sglNewOrder("id", "ASC; DROP TABLE users", allowedColumns(), false)
	require.ErrorIs(t, err, ErrSglUnknownDirection)
}

func TestPaginationWritesTheDialectsSyntax(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name   string
		want   string
		values []any
		limit  int
		offset int
	}{
		{name: "neither writes nothing", limit: 0, offset: 0, want: "", values: nil},
		{name: "a limit alone", limit: 5, offset: 0, want: " FETCH NEXT #3 ROWS ONLY", values: []any{5}},
		{name: "an offset alone", limit: 0, offset: 10, want: " OFFSET #3 ROWS", values: []any{10}},
		{name: "both in the dialect's order", limit: 5, offset: 10, want: " FETCH NEXT #3 ROWS ONLY OFFSET #4 ROWS", values: []any{5, 10}},
		{name: "a negative limit is none", limit: -1, offset: 0, want: "", values: nil},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var statement sglStatement
			statement.begin("", sglPaginationSize(testCase.limit, testCase.offset))
			values := statement.paginate(0, testCase.limit, testCase.offset, 3, nil)
			require.Len(t, values, sglPaginationCount(testCase.limit, testCase.offset))
			text := statement.String()

			require.Equal(t, testCase.want, text)
			require.Equal(t, testCase.values, values)
		})
	}
}

func TestOperatorClassesIgnoreCaseAndPadding(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		operator  string
		wantUnary bool
		wantMulti bool
	}{
		{operator: "IS NULL", wantUnary: true},
		{operator: "is not null", wantUnary: true},
		{operator: "  Is Null  ", wantUnary: true},
		{operator: "IN", wantMulti: true},
		{operator: " not in ", wantMulti: true},
		{operator: "="},
		{operator: "LIKE"},
		{operator: "IS"},
		{operator: "NOT"},
		{operator: "ISNULL"},
		{operator: "NOTIN"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.operator, func(t *testing.T) {
			t.Parallel()

			require.Equal(t, testCase.wantUnary, sglIsUnaryOperator(testCase.operator))
			require.Equal(t, testCase.wantMulti, sglIsMultiOperator(testCase.operator))
		})
	}
}

func TestAllowedOperatorsAdmitOnlyAnExactEntry(t *testing.T) {
	t.Parallel()

	require.True(t, sglAllowedOperators["="])
	require.False(t, sglAllowedOperators[" = "])
	require.False(t, sglAllowedOperators["= 1 OR 1"])
}

func TestReflectSliceFlattensAMultiValueIntoArguments(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		value any
		name  string
		want  []any
	}{
		{name: "nil is an empty set", value: nil, want: nil},
		{name: "an any slice is kept", value: []any{1, "a"}, want: []any{1, "a"}},
		{name: "a typed slice is boxed element by element", value: []string{"a", "b"}, want: []any{"a", "b"}},
		{name: "an array is boxed element by element", value: [3]int{1, 2, 3}, want: []any{1, 2, 3}},
		{name: "an empty typed slice is an empty set", value: []int{}, want: []any{}},
		{name: "a byte slice is one blob value", value: []byte("blob"), want: []any{[]byte("blob")}},
		{name: "a scalar is a one-element set", value: 42, want: []any{42}},
		{name: "a string is a one-element set", value: "single", want: []any{"single"}},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			require.Equal(t, testCase.want, sglReflectSlice(testCase.value))
		})
	}
}

func TestReflectSliceReturnsAnAnySliceWithoutCopyingIt(t *testing.T) {
	t.Parallel()

	values := []any{1, 2}

	flattened := sglReflectSlice(values)

	require.Same(t, &values[0], &flattened[0])
}

func TestMultiValueLenCountsTheBindValuesReflectSliceWouldProduce(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		value any
		name  string
		want  int
	}{
		{name: "nil", value: nil, want: 0},
		{name: "an any slice", value: []any{1, "a", nil}, want: 3},
		{name: "a typed slice", value: []string{"a", "b"}, want: 2},
		{name: "an array", value: [4]int{}, want: 4},
		{name: "an empty typed slice", value: []int{}, want: 0},
		{name: "a nil typed slice", value: []int(nil), want: 0},
		{name: "a byte slice", value: []byte("blob"), want: 1},
		{name: "a scalar", value: 42, want: 1},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			require.Equal(t, testCase.want, sglMultiValueLen(testCase.value))
			require.Len(t, sglReflectSlice(testCase.value), testCase.want)
		})
	}
}

func TestNormaliseDirectionFoldsTheDirectionTheAllowListChecks(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		direction      string
		wantNormalised string
		wantAllowed    bool
	}{
		{direction: "asc", wantNormalised: "ASC", wantAllowed: true},
		{direction: "Asc", wantNormalised: "ASC", wantAllowed: true},
		{direction: "DESC", wantNormalised: "DESC", wantAllowed: true},
		{direction: " desc nulls last ", wantNormalised: "DESC NULLS LAST", wantAllowed: true},
		{direction: "desc nulls first", wantNormalised: "DESC NULLS FIRST", wantAllowed: true},
		{direction: "asc nulls first", wantNormalised: "ASC NULLS FIRST", wantAllowed: true},
		{direction: "\tASC NULLS LAST\n", wantNormalised: "ASC NULLS LAST", wantAllowed: true},
		{direction: "ASC; DROP TABLE users", wantNormalised: "ASC; DROP TABLE USERS", wantAllowed: false},
		{direction: "ASC, name", wantNormalised: "ASC, NAME", wantAllowed: false},
		{direction: "nulls last", wantNormalised: "NULLS LAST", wantAllowed: false},
		{direction: "desc  nulls last", wantNormalised: "DESC  NULLS LAST", wantAllowed: false},
		{direction: "ascending", wantNormalised: "ASCENDING", wantAllowed: false},
		{direction: "", wantNormalised: "", wantAllowed: false},
	}

	for _, testCase := range testCases {
		t.Run(testCase.direction, func(t *testing.T) {
			t.Parallel()

			normalised := sglNormaliseDirection(testCase.direction)
			require.Equal(t, testCase.wantNormalised, normalised)
			require.Equal(t, testCase.wantAllowed, sglAllowedDirections[normalised])
		})
	}
}

func TestRuntimeBuilderErrorValuesAreDistinctAndMatchThroughWrapping(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		err     error
		name    string
		message string
	}{
		{name: "unknown column", err: ErrSglUnknownColumn, message: "sgl: unknown column in runtime query filter"},
		{name: "unknown operator", err: ErrSglUnknownOperator, message: "sgl: unknown operator in runtime query filter"},
		{name: "unknown direction", err: ErrSglUnknownDirection, message: "sgl: unknown sort direction in runtime query order"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			wrapped := fmt.Errorf("listing posts: %w", testCase.err)

			require.EqualError(t, testCase.err, testCase.message)
			require.ErrorIs(t, wrapped, testCase.err)
			require.NotErrorIs(t, wrapped, ErrSglTooManyBindVariables)
			for _, other := range testCases {
				if other.name != testCase.name {
					require.NotErrorIs(t, wrapped, other.err)
				}
			}
		})
	}
}

func TestNewPredicateAllocatesNothingForAScalar(t *testing.T) {
	allowed := map[string]string{"id": `"t"."id"`}
	value := any(int64(5000))
	allocations := testing.AllocsPerRun(100, func() {
		if _, err := sglNewPredicate("id", "=", value, allowed); err != nil {
			panic(err)
		}
	})
	require.Zero(t, allocations)
}

func TestFilterReservesOnlyTheFloatCastsItWrites(t *testing.T) {
	t.Parallel()
	allowed := map[string]string{"id": "id"}
	measure := func(values []any) (int, int) {
		predicate, err := sglNewPredicate("id", "IN", values, allowed)
		require.NoError(t, err)
		predicates := []sglPredicate{predicate}
		var query strings.Builder
		sglWriteFilter(&query, predicates, 1, nil)
		return sglFilterSize(predicates, 1), query.Len()
	}
	ids := []any{int64(1), int64(2), int64(3)}
	plainReserve, plainLength := measure(ids)
	for _, value := range []any{float64(0.25), float32(-0.25)} {
		ids[1] = value
		reserved, written := measure(ids)
		require.Positive(t, written-plainLength)
		require.Equal(t, written-plainLength, reserved-plainReserve)
	}
}

func TestRuntimeFilterWritesExactFloatCasts(t *testing.T) {
	t.Parallel()
	type number float64
	minimum := number(math.SmallestNonzeroFloat64)
	narrow := float32(math.SmallestNonzeroFloat32)
	for _, test := range []struct {
		value    any
		sql      string
		argument any
	}{
		{value: minimum, sql: "reinterpretAsFloat64(CAST(#3 AS UInt64))", argument: "1"},
		{value: &minimum, sql: "reinterpretAsFloat64(CAST(#3 AS UInt64))", argument: "1"},
		{value: &narrow, sql: "reinterpretAsFloat32(CAST(#3 AS UInt32))", argument: "1"},
		{value: (*float64)(nil), sql: "#3", argument: nil},
		{value: "5e-324", sql: "#3", argument: "5e-324"},
		{value: uint64(math.MaxUint64), sql: "#3", argument: uint64(math.MaxUint64)},
	} {
		var builder strings.Builder
		got := sglWriteFilterValue(&builder, 3, test.value)
		require.Equal(t, test.sql, builder.String())
		require.Equal(t, test.argument, got)
	}
}

func TestRuntimeFilterPreservesSignallingNaNsAcrossFloatPaths(t *testing.T) {
	t.Parallel()

	narrow := math.Float32frombits(0x7f800001)
	wide := math.Float64frombits(0x7ff0000000000001)
	for _, test := range []struct {
		value   any
		pointer any
		sql     string
	}{
		{narrow, &narrow, "reinterpretAsFloat32(CAST(#3 AS UInt32))"},
		{wide, &wide, "reinterpretAsFloat64(CAST(#3 AS UInt64))"},
	} {
		var pointed, direct strings.Builder
		want := sglWriteFilterValue(&pointed, 3, test.pointer)
		got := sglWriteFilterValue(&direct, 3, test.value)
		require.Equal(t, test.sql, pointed.String())
		require.Equal(t, test.sql, direct.String())
		require.Equal(t, want, got)
	}
}

type customFilterFloat float64

func (customFilterFloat) Value() (driver.Value, error) { return "custom", nil }

func TestRuntimeFilterPreservesCustomValuers(t *testing.T) {
	t.Parallel()
	value := customFilterFloat(math.SmallestNonzeroFloat64)
	for _, original := range []any{value, &value} {
		var builder strings.Builder
		require.Equal(t, original, sglWriteFilterValue(&builder, 1, original))
		require.Equal(t, "#1", builder.String())
	}
}

func TestTypedPredicateKeepsArrayOwnershipAndEmptyListSemantics(t *testing.T) {
	t.Parallel()
	flags := []bool{true, false}
	allowed := map[string]string{"flag": "flag"}
	pred, err := sglNewPredicate("flag", "NOT IN", flags, allowed, sglNativeFlags)
	require.NoError(t, err)
	flags[0] = false
	for range 2 {
		var builder strings.Builder
		args := sglWriteFilter(&builder, []sglPredicate{pred}, 3, nil)
		sql := builder.String()
		require.Equal(t, "flag <> ALL(#3)", sql)
		require.Equal(t, []any{[]bool{true, false}}, args)
		args[0].([]bool)[1] = true
	}
	pred, err = sglNewPredicate("flag", "IN", []bool(nil), allowed, sglTextFlags)
	require.NoError(t, err)
	require.Equal(t, sglPredicateBare, pred.shape)
	pred, err = sglNewPredicate("flag", "IN", []int{1, 0}, allowed, sglTextFlags)
	require.NoError(t, err)
	require.Equal(t, sglPredicateList, pred.shape)
	pred, err = sglNewPredicate("flag", "NOT IN", flags, allowed, sglTextFlags)
	require.NoError(t, err)
	require.Equal(t, "{false,false}", pred.value)
}

func TestBuilderPartsPreserveAppendOrderOnOverflow(t *testing.T) {
	t.Parallel()
	var parts sglParts[string]
	require.Empty(t, parts)
	for _, item := range []string{"first", "second", "third", "fourth", "fifth"} {
		parts.add(item)
		require.Equal(t, item, parts[len(parts)-1])
	}
	require.Equal(t, sglParts[string]{"first", "second", "third", "fourth", "fifth"}, parts)
}

func TestBuilderPartsKeepShallowCopyBehaviour(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		count  int
		shared bool
	}{{0, false}, {1, false}, {2, false}, {3, true}, {4, false}, {5, true}} {
		var left sglParts[int]
		for i := range tc.count {
			left.add(i)
		}
		right := left
		left.add(100)
		right.add(200)
		require.Len(t, left, tc.count+1)
		require.Len(t, right, tc.count+1)
		require.Equal(t, 200, right[tc.count])
		if tc.shared {
			require.Equal(t, 200, left[tc.count])
		} else {
			require.Equal(t, 100, left[tc.count])
		}
	}
}

func orderingText(order sglOrdering) string {
	var b strings.Builder
	order.write(&b)
	return b.String()
}

func TestIntegerArrayBindersAcceptOnlyConcreteSignedSlices(t *testing.T) {
	t.Parallel()
	for _, value := range []any{[]int{-1, 2}, []int16{-1, 2}, []int32{-1, 2}, []int64{-1, 2}} {
		got, ok := sglNativeInts(value)
		require.True(t, ok)
		array, ok := got.(sglArrayArgument)
		require.True(t, ok)
		require.Equal(t, value, array.argument())
		text, ok := sglTextInts(value)
		require.True(t, ok)
		require.Equal(t, "{-1,2}", text)
	}
	for _, value := range []any{[]bool{true}, []byte("1"), []any{1, nil}, [2]int{1, 2}} {
		_, native := sglNativeInts(value)
		_, text := sglTextInts(value)
		require.False(t, native)
		require.False(t, text)
	}
}

func TestRuntimeFilterWritesANullFloatAsItWritesAPointer(t *testing.T) {
	t.Parallel()
	type number float64
	minimum := number(math.SmallestNonzeroFloat64)
	plain := 0.1
	narrow := float32(math.SmallestNonzeroFloat32)
	for _, test := range []struct {
		pointer any
		value   any
	}{
		{pointer: &minimum, value: NullOf(minimum)},
		{pointer: &plain, value: NullOf(plain)},
		{pointer: &narrow, value: NullOf(narrow)},
		{pointer: (*float64)(nil), value: Null[float64]{}},
		{pointer: (*float32)(nil), value: Null[float32]{}},
	} {
		var pointed, held strings.Builder
		want := sglWriteFilterValue(&pointed, 3, test.pointer)
		got := sglWriteFilterValue(&held, 3, test.value)
		require.Equal(t, pointed.String(), held.String())
		require.Equal(t, want, got)
	}
}

func TestFilterReservesTheFloatCastsANullFloatWrites(t *testing.T) {
	t.Parallel()
	allowed := map[string]string{"id": "id"}
	for _, value := range []any{NullOf(0.25), NullOf(float32(-0.25)), Null[float64]{}} {
		predicate, err := sglNewPredicate("id", "=", value, allowed)
		require.NoError(t, err)
		predicates := []sglPredicate{predicate}
		var query strings.Builder
		sglWriteFilter(&query, predicates, 1, nil)
		require.GreaterOrEqual(t, sglFilterSize(predicates, 1), query.Len())
	}
}
