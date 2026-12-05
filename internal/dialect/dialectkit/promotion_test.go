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

package dialectkit_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/dialect/dialectkit"
	"seagull.sh/seagull/internal/sqlmodel"
)

func TestPromoteTakesTheFirstStepThatDecides(t *testing.T) {
	t.Parallel()

	integer := sqlmodel.NewIntegerType("int4", 32, false)
	bigint := sqlmodel.NewIntegerType("int8", 64, false)
	unsignedInteger := sqlmodel.NewIntegerType("uint4", 32, true)
	float4 := sqlmodel.NewFloatType("float4", 32)
	float8 := sqlmodel.NewFloatType("float8", 64)
	text := sqlmodel.NewSQLType(sqlmodel.TypeCategoryText, "text")
	unknown := sqlmodel.NewSQLType(sqlmodel.TypeCategoryUnknown, "")
	boolean := sqlmodel.NewSQLType(sqlmodel.TypeCategoryBoolean, "boolean")
	ladder := dialectkit.IntegerLadder{
		Beyond: func() sqlmodel.SQLType { return sqlmodel.NewSQLType(sqlmodel.TypeCategoryDecimal, "decimal") },
		Signed: []dialectkit.IntegerRung{{Name: "int8", Width: 64}},
	}
	asText := func(sqlmodel.SQLType) sqlmodel.SQLType { return text }
	hook := func(left, right sqlmodel.SQLType) *sqlmodel.SQLType {
		if left.Category == sqlmodel.TypeCategoryBoolean {
			return &right
		}
		return nil
	}

	cases := []struct {
		name  string
		left  sqlmodel.SQLType
		right sqlmodel.SQLType
		steps []dialectkit.PromotionStep
		want  string
	}{
		{name: "no step keeps the left", left: integer, right: text, steps: nil, want: "int4"},
		{name: "a hook decides first", left: boolean, right: text, steps: []dialectkit.PromotionStep{dialectkit.PromotionHooks([]func(left, right sqlmodel.SQLType) *sqlmodel.SQLType{hook}), dialectkit.KeepLeftAcrossCategories}, want: "text"},
		{name: "a silent hook passes on", left: integer, right: text, steps: []dialectkit.PromotionStep{dialectkit.PromotionHooks([]func(left, right sqlmodel.SQLType) *sqlmodel.SQLType{hook}), dialectkit.KeepLeftAcrossCategories}, want: "int4"},
		{name: "an unknown left gives way", left: unknown, right: bigint, steps: []dialectkit.PromotionStep{dialectkit.UnknownGivesWay}, want: "int8"},
		{name: "an unknown right gives way", left: bigint, right: unknown, steps: []dialectkit.PromotionStep{dialectkit.UnknownGivesWay}, want: "int8"},
		{name: "wider float within its category", left: float4, right: float8, steps: []dialectkit.PromotionStep{dialectkit.WiderWithin(sqlmodel.TypeCategoryFloat)}, want: "float8"},
		{name: "a tie keeps the left", left: float8, right: float8, steps: []dialectkit.PromotionStep{dialectkit.WiderWithin(sqlmodel.TypeCategoryFloat)}, want: "float8"},
		{name: "a category outside WiderWithin falls through", left: integer, right: bigint, steps: []dialectkit.PromotionStep{dialectkit.WiderWithin(sqlmodel.TypeCategoryFloat)}, want: "int4"},
		{name: "higher integer rank wins", left: integer, right: bigint, steps: []dialectkit.PromotionStep{dialectkit.IntegersBy(ladder)}, want: "int8"},
		{name: "mixed signs meet on the ladder", left: unsignedInteger, right: integer, steps: []dialectkit.PromotionStep{dialectkit.IntegersBy(ladder)}, want: "int8"},
		{name: "mixed signs beyond the ladder", left: sqlmodel.NewIntegerType("uint8", 64, true), right: integer, steps: []dialectkit.PromotionStep{dialectkit.IntegersBy(ladder)}, want: "decimal"},
		{name: "converting decides by the converted pair", left: integer, right: float8, steps: []dialectkit.PromotionStep{dialectkit.Converting(asText)}, want: "text"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			require.Equal(t, testCase.want, dialectkit.Promote(testCase.left, testCase.right, testCase.steps...).EngineName)
		})
	}
}
