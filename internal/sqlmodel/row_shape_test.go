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

package sqlmodel

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRowShapeSaysWhenACountCountsTheResultRows(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		name   string
		shape  RowShape
		shapes bool
		counts bool
	}{
		{name: "rows read as they are", shape: RowShape{}, shapes: false, counts: false},
		{name: "a GROUP BY or HAVING", shape: RowShape{Grouped: true}, shapes: true, counts: true},
		{name: "SELECT ALL", shape: RowShape{Quantifier: RowQuantifierAll}, shapes: true, counts: true},
		{name: "DISTINCT", shape: RowShape{Quantifier: RowQuantifierDistinct}, shapes: true, counts: true},
		{name: "an aggregate in the select list", shape: RowShape{ItemsShapeRows: true}, shapes: true, counts: true},
		{name: "an ORDER BY that adds rows", shape: RowShape{OrderAddsRows: true}, shapes: true, counts: true},
		{name: "a compound", shape: RowShape{Compound: true}, shapes: false, counts: true},
		{name: "its own LIMIT", shape: RowShape{PicksRows: true}, shapes: false, counts: true},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			require.Equal(t, testCase.shapes, testCase.shape.ShapesRows())
			require.Equal(t, testCase.counts, testCase.shape.CountsResultRows())
		})
	}
}

func TestRowQuantifierIsWrittenByName(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		quantifier RowQuantifier
		name       string
		text       string
	}{
		{quantifier: RowQuantifierNone, name: "none", text: "none"},
		{quantifier: RowQuantifierAll, name: "all", text: "all"},
		{quantifier: RowQuantifierDistinct, name: "distinct", text: "distinct"},
		{quantifier: RowQuantifierDistinctOn, name: "distinct_on", text: "distinct_on"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			text, err := testCase.quantifier.MarshalText()
			require.NoError(t, err)
			require.Equal(t, testCase.text, string(text))
			require.Equal(t, testCase.name, testCase.quantifier.String())
			var decoded RowQuantifier
			require.NoError(t, decoded.UnmarshalText(text))
			require.Equal(t, testCase.quantifier, decoded)
			require.Equal(t, testCase.quantifier == RowQuantifierNone, testCase.quantifier.IsZero())
		})
	}

	_, err := RowQuantifier(9).MarshalText()
	require.ErrorIs(t, err, errUnknownRowQuantifier)
	require.Equal(t, "RowQuantifier(9)", RowQuantifier(9).String())
	var decoded RowQuantifier
	require.ErrorIs(t, decoded.UnmarshalText([]byte("some")), errUnknownRowQuantifier)
}
