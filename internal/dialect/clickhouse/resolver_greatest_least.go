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
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/sqlmodel"
)

// resolveGreatestLeast types greatest and least as ClickHouse does, which differs from
// the least supertype if, coalesce and UNION use.
//
// A signed and an unsigned integer give the signed integer twice the unsigned one's
// width, a UInt64 and an Int64 give the UInt64 for greatest and the Int64 for least, and
// a float with a decimal gives a Float64.
//
// Takes argumentTypes ([]sqlmodel.SQLType) which are the call argument types.
// Takes name (string) which is the lowercase function spelling, greatest or least.
//
// Returns *ast.FunctionResolution which is the resolution, or nil when there are no
// arguments.
func resolveGreatestLeast(argumentTypes []sqlmodel.SQLType, name string) *ast.FunctionResolution {
	kind := extremeLeast
	if name == functionGreatest {
		kind = extremeGreatest
	}
	var current sqlmodel.SQLType
	found := false
	for index := range argumentTypes {
		if argumentTypes[index].Category == sqlmodel.TypeCategoryUnknown {
			continue
		}
		if !found {
			current, found = argumentTypes[index], true
			continue
		}
		current = greatestLeastPair(current, argumentTypes[index], kind)
	}
	if !found {
		return nil
	}
	return newReadOnlyResolution(current)
}

// greatestLeastPair returns the type greatest or least gives two of its arguments.
//
// Takes left (sqlmodel.SQLType) which is the first type.
// Takes right (sqlmodel.SQLType) which is the second type.
// Takes kind (extremeKind) which says whether the call is greatest or least.
//
// Returns sqlmodel.SQLType which is the result type.
func greatestLeastPair(left, right sqlmodel.SQLType, kind extremeKind) sqlmodel.SQLType {
	switch {
	case left.Category == right.Category && left.EngineName == right.EngineName:
		return left
	case left.Category == sqlmodel.TypeCategoryInteger && right.Category == sqlmodel.TypeCategoryInteger:
		return greatestLeastInteger(left, right, kind)
	case left.Category == sqlmodel.TypeCategoryFloat && right.Category == sqlmodel.TypeCategoryFloat:
		return primitiveType(engineNameFloat64)
	case !isPromotableNumericCategory(left.Category) || !isPromotableNumericCategory(right.Category):
		return left
	case left.Category == sqlmodel.TypeCategoryFloat || right.Category == sqlmodel.TypeCategoryFloat:
		float, other := left, right
		if right.Category == sqlmodel.TypeCategoryFloat {
			float, other = right, left
		}
		if float.Width == widthWord && other.Category == sqlmodel.TypeCategoryInteger && integerRank(other.EngineName) <= integerRank16Bit {
			return float
		}
		return primitiveType(engineNameFloat64)
	case left.Category == sqlmodel.TypeCategoryDecimal:
		return left
	default:
		return right
	}
}

// greatestLeastInteger finds the result type of greatest or least on two integers.
//
// Inputs with the same signedness use the wider type. Mixed signs use a signed type twice
// as wide as the unsigned input. UInt64 and Int64 give UInt64 for greatest and Int64 for
// least.
//
// Takes left (sqlmodel.SQLType) which is the first integer type.
// Takes right (sqlmodel.SQLType) which is the second integer type.
// Takes kind (extremeKind) which says whether the call is greatest or least.
//
// Returns sqlmodel.SQLType which is the result type.
func greatestLeastInteger(left, right sqlmodel.SQLType, kind extremeKind) sqlmodel.SQLType {
	if isUnsignedInteger(left.EngineName) == isUnsignedInteger(right.EngineName) {
		if integerRank(right.EngineName) > integerRank(left.EngineName) {
			return right
		}
		return left
	}
	signed, unsigned := left, right
	if isUnsignedInteger(left.EngineName) {
		signed, unsigned = right, left
	}
	signedRank, unsignedRank := integerRank(signed.EngineName), integerRank(unsigned.EngineName)
	if signedRank == integerRank64Bit && unsignedRank == integerRank64Bit {
		if kind == extremeGreatest {
			return unsigned
		}
		return signed
	}
	rank := max(unsignedRank+1, signedRank)
	if widened, ok := signedIntegerOfRank(rank); ok {
		return widened
	}
	return signed
}

// signedIntegerOfRank returns the signed integer of a width rank.
//
// Takes rank (int) which is the width rank.
//
// Returns sqlmodel.SQLType which is the signed integer type.
// Returns bool which is false for a rank no signed integer has.
func signedIntegerOfRank(rank int) (sqlmodel.SQLType, bool) {
	if rank < integerRank8Bit || rank >= len(signedIntegerNames) {
		return sqlmodel.SQLType{}, false
	}
	return primitiveType(signedIntegerNames[rank]), true
}
