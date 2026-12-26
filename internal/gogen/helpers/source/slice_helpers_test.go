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
	"testing"

	"github.com/stretchr/testify/require"
)

func TestListWritesOnePlaceholderPerElement(t *testing.T) {
	t.Parallel()

	query := "SELECT id FROM t WHERE a = #1 AND id IN (#2) AND b = #3"
	mark := sglListMark{Empty: "IN (SELECT NULL WHERE 0)", Operator: 37, Start: 40, End: 44}

	testCases := []struct {
		name  string
		want  string
		first int
		count int
	}{
		{name: "many elements are numbered from the list's first number", first: 2, count: 3, want: "SELECT id FROM t WHERE a = #1 AND id IN (#2,#3,#4) AND b = #3"},
		{name: "one element keeps one placeholder", first: 2, count: 1, want: "SELECT id FROM t WHERE a = #1 AND id IN (#2) AND b = #3"},
		{name: "a list after another is numbered after its elements", first: 5, count: 2, want: "SELECT id FROM t WHERE a = #1 AND id IN (#5,#6) AND b = #3"},
		{name: "an empty slice writes the empty test over the operator and the list", first: 2, count: 0, want: "SELECT id FROM t WHERE a = #1 AND id IN (SELECT NULL WHERE 0) AND b = #3"},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			require.Equal(t, testCase.want, sglSplice(query, sglList(mark, testCase.first, testCase.count)))
		})
	}
}

func TestListWritesTheEmptyExclusionForNotIn(t *testing.T) {
	t.Parallel()

	query := "SELECT id FROM t WHERE id NOT IN (#1)"
	mark := sglListMark{Empty: "NOT IN (SELECT NULL WHERE 0)", Operator: 26, Start: 33, End: 37}

	require.Equal(t, "SELECT id FROM t WHERE id NOT IN (SELECT NULL WHERE 0)", sglSplice(query, sglList(mark, 1, 0)))
	require.Equal(t, "SELECT id FROM t WHERE id NOT IN (#1,#2)", sglSplice(query, sglList(mark, 1, 2)))
}

func TestRuntimeStatementWritesSliceMarksAtTheirOriginalOffsets(t *testing.T) {
	t.Parallel()
	const sql = "WHERE a IN (#2) AND b = #1"
	mark := sglListMark{Empty: "IN (SELECT NULL WHERE FALSE)", Operator: 8, Start: 11, End: 15}
	for _, count := range []int{0, 1, 3} {
		var statement sglStatement
		statement.begin(sql, sglListSize(2, count))
		sglExpandAt(&statement, mark, 2, count)
		require.Equal(t, sglSplice(sql, sglList(mark, 2, count)), statement.String())
	}
}

func TestListNullSplicesPredicatesAlongsideExpandedLists(t *testing.T) {
	t.Parallel()

	const sql = "SELECT id FROM jobs WHERE (1 = 0) OR status IN (#1)"
	mark := sglListMark{Empty: "IN (SELECT NULL WHERE 0)", Operator: 44, Start: 47, End: 51}

	testCases := []struct {
		name  string
		count int
		null  bool
		want  string
	}{
		{
			name:  "nil slice sets IS NULL to true and IN to empty membership",
			count: 0,
			null:  true,
			want:  "SELECT id FROM jobs WHERE (1 = 1) OR status IN (SELECT NULL WHERE 0)",
		},
		{
			name:  "empty slice sets IS NULL to false and IN to empty membership",
			count: 0,
			null:  false,
			want:  "SELECT id FROM jobs WHERE (1 = 0) OR status IN (SELECT NULL WHERE 0)",
		},
		{
			name:  "single element sets IS NULL to false and expands one placeholder",
			count: 1,
			null:  false,
			want:  "SELECT id FROM jobs WHERE (1 = 0) OR status IN (#1)",
		},
		{
			name:  "multiple elements set IS NULL to false and expand each placeholder",
			count: 3,
			null:  false,
			want:  "SELECT id FROM jobs WHERE (1 = 0) OR status IN (#1,#2,#3)",
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			got := sglSplice(sql, sglListNull(26, 33, "(1 = 1)", "(1 = 0)", testCase.null), sglList(mark, 1, testCase.count))
			require.Equal(t, testCase.want, got)
		})
	}
}

func TestExpandCountedNumbersOnlyTheFirstPlaceholderOfAList(t *testing.T) {
	t.Parallel()

	const sql = "a IN (#2) AND b IN (#3) AND c = #1"
	left := sglListMark{Empty: "IN (NONE)", Operator: 2, Start: 5, End: 9}
	right := sglListMark{Empty: "IN (NONE)", Operator: 16, Start: 19, End: 23}

	testCases := []struct {
		name  string
		want  string
		lists []sglListExpansion
	}{
		{name: "lists in number order", want: "a IN (#2,#,#) AND b IN (#5,#) AND c = #1", lists: []sglListExpansion{sglList(left, 2, 3), sglList(right, 5, 2)}},
		{name: "a list after a larger number keeps its numbers", want: "a IN (#4,#) AND b IN (#2,#3) AND c = #1", lists: []sglListExpansion{sglList(left, 4, 2), sglList(right, 2, 2)}},
		{name: "a repeated list keeps its numbers", want: "a IN (#2,#) AND b IN (#2,#3) AND c = #1", lists: []sglListExpansion{sglList(left, 2, 2), sglList(right, 2, 2)}},
		{name: "an empty list and one element", want: "a IN (NONE) AND b IN (#2) AND c = #1", lists: []sglListExpansion{sglList(left, 2, 0), sglList(right, 2, 1)}},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var statement sglStatement
			statement.begin(sql, 0)
			sglExpandCounted(&statement, testCase.lists)

			require.Equal(t, testCase.want, statement.String())
		})
	}
}
