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

package clickhouse

import (
	"cmp"
	"slices"

	"seagull.sh/seagull/internal/sqlmodel"
)

// engineNameVariant is the type name ClickHouse gives a Variant.
const engineNameVariant = "Variant"

// unitedWhereUncommon passes on a promoted type, or a Variant of both operands where the
// promotion found no common type. ClickHouse turns use_variant_as_common_type on from
// 26.1, the first release of 26, so if(i8 > f4, i8, f4) is Variant(Float32, Int64).
//
// Takes left (sqlmodel.SQLType) which is the first operand's type.
// Takes right (sqlmodel.SQLType) which is the second operand's type.
// Takes promoted (sqlmodel.SQLType) which is the promotion's result.
//
// Returns sqlmodel.SQLType which is the promoted type or the Variant.
func unitedWhereUncommon(left, right, promoted sqlmodel.SQLType) sqlmodel.SQLType {
	if promoted.Category != sqlmodel.TypeCategoryUnknown {
		return promoted
	}
	return variantOf(left, right)
}

// joinsVariant reports whether a pair of types meets in a Variant without a promotion, as
// a Variant with a number or with another Variant.
//
// Takes left (sqlmodel.SQLType) which is the first type.
// Takes right (sqlmodel.SQLType) which is the second type.
//
// Returns bool which is true for such a pair.
func joinsVariant(left, right sqlmodel.SQLType) bool {
	leftVariant, rightVariant := left.Category == sqlmodel.TypeCategoryUnion, right.Category == sqlmodel.TypeCategoryUnion
	switch {
	case leftVariant && rightVariant:
		return true
	case leftVariant:
		return isPromotableNumericCategory(right.Category)
	case rightVariant:
		return isPromotableNumericCategory(left.Category)
	default:
		return false
	}
}

// variantOf unites two types as a Variant. A Variant operand gives its members, members
// are never Nullable, and each type is held once, ordered by name as ClickHouse orders
// them.
//
// Takes left (sqlmodel.SQLType) which is the first type.
// Takes right (sqlmodel.SQLType) which is the second type.
//
// Returns sqlmodel.SQLType which is the Variant.
func variantOf(left, right sqlmodel.SQLType) sqlmodel.SQLType {
	var members []sqlmodel.SQLType
	for _, operand := range []*sqlmodel.SQLType{&left, &right} {
		if operand.Category != sqlmodel.TypeCategoryUnion {
			members = append(members, *operand)
			continue
		}
		for index := range operand.UnionMembers {
			members = append(members, operand.UnionMembers[index].SQLType)
		}
	}
	slices.SortStableFunc(members, func(a, b sqlmodel.SQLType) int { return cmp.Compare(a.EngineName, b.EngineName) })
	members = slices.CompactFunc(members, func(a, b sqlmodel.SQLType) bool { return a.EngineName == b.EngineName })
	variant := sqlmodel.NewSQLType(sqlmodel.TypeCategoryUnion, engineNameVariant)
	variant.UnionMembers = make([]sqlmodel.UnionMember, len(members))
	for index := range members {
		members[index].Nullable = false
		variant.UnionMembers[index] = sqlmodel.UnionMember{Tag: synthesiseAnonymousFieldName(index + 1), SQLType: members[index]}
	}
	return variant
}
