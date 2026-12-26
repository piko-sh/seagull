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

package gogen

import (
	"testing"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/emit/emitkit"
	"seagull.sh/seagull/internal/sqlmodel"
)

func TestReadPlanTakesTheFirstReadThatApplies(t *testing.T) {
	t.Parallel()

	tags := sqlmodel.OutputColumn{Name: "tags", SQLType: sqlmodel.SQLType{Category: sqlmodel.TypeCategoryArray, ElementType: &sqlmodel.SQLType{Category: sqlmodel.TypeCategoryText}}}
	label := sqlmodel.OutputColumn{Name: "label", SQLType: sqlmodel.NewSQLType(sqlmodel.TypeCategoryText, "text"), Declaration: &sqlmodel.TypeDeclaration{Text: "example.com/kinds.Label"}}
	plain := sqlmodel.OutputColumn{Name: "id", SQLType: sqlmodel.NewSQLType(sqlmodel.TypeCategoryText, "text")}
	payload := sqlmodel.OutputColumn{Name: "payload", SQLType: sqlmodel.NewSQLType(sqlmodel.TypeCategoryBinary, "blob"), Declaration: &sqlmodel.TypeDeclaration{Text: "database/sql.Null[[]byte]"}}
	testCases := []struct {
		name    string
		reader  Capabilities
		column  sqlmodel.OutputColumn
		kind    ReadKind
		retains bool
	}{
		{name: "a column read as it is", reader: Capabilities{}, column: plain, kind: ReadAsIs, retains: false},
		{name: "a column the SQL wraps as JSON", reader: jsonReader(), column: tags, kind: ReadJSON, retains: true},
		{name: "a column the driver converts, unwrapped", reader: convertingReader(), column: tags, kind: ReadConverting, retains: true},
		{name: "an override read through the adapter", reader: overrideReader(ColumnReadAsIs, true), column: label, kind: ReadOverride, retains: true},
		{name: "an override scanning itself", reader: overrideReader(ColumnReadAsIs, false), column: label, kind: ReadAsIs, retains: true},
		{name: "an override whose value every scan copies", reader: overrideReader(ColumnReadAsIs, false), column: payload, kind: ReadAsIs, retains: false},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			query := &sqlmodel.AnalysedQuery{
				Name: "ListRows", Filename: "rows.sql", Command: sqlmodel.QueryCommandMany,
				OutputColumns: []sqlmodel.OutputColumn{testCase.column},
				Template: sqlmodel.SQLTemplate{Segments: []sqlmodel.SQLSegment{
					textSegment("SELECT "),
					{Kind: sqlmodel.SegmentColumn, Column: 0, Children: []sqlmodel.SQLSegment{textSegment(testCase.column.Name)}},
					textSegment(" FROM rows"),
				}},
			}
			emission := renderingEmission(renderingInfo(dollarForm, dollarForm), emitkit.ListExpand, testCase.reader, query)

			reads, err := emission.ColumnReads(query)

			require.NoError(t, err)
			require.Len(t, reads, 1)
			require.Equal(t, testCase.kind, reads[0].Kind)
			require.Equal(t, testCase.retains, reads[0].Retains)
			require.False(t, reads[0].Unwrapped)
		})
	}
}

func TestRewriteLeavesAColumnTheQueryUsesAsItIsWritten(t *testing.T) {
	t.Parallel()

	tags := sqlmodel.OutputColumn{Name: "tags", SourceTable: "posts", SourceColumn: "tags",
		SQLType: sqlmodel.SQLType{Category: sqlmodel.TypeCategoryArray, ElementType: &sqlmodel.SQLType{Category: sqlmodel.TypeCategoryText}}}
	testCases := []struct {
		name    string
		shape   sqlmodel.ResultShape
		wraps   bool
		refused bool
	}{
		{name: "a column no clause uses", shape: sqlmodel.ResultShape{}, wraps: true, refused: false},
		{name: "a column ordered by its output name", shape: sqlmodel.ResultShape{Named: []int{0}}, wraps: false, refused: true},
		{name: "a compound statement", shape: sqlmodel.ResultShape{Compound: true}, wraps: false, refused: true},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			query := &sqlmodel.AnalysedQuery{Name: "ListTags", OutputColumns: []sqlmodel.OutputColumn{tags}, ResultShape: testCase.shape}
			emission := renderingEmission(renderingInfo(dollarForm, dollarForm), emitkit.ListExpand, jsonReader())

			rewrite := emission.Rewrite(query, 0)

			require.Equal(t, testCase.wraps, rewrite.Wraps)
			require.Equal(t, testCase.refused, rewrite.Refused)
			require.Len(t, emission.RewriteRefusals(query), map[bool]int{true: 1, false: 0}[testCase.refused])
		})
	}
}
