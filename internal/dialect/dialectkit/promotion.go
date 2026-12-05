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

package dialectkit

import (
	"slices"

	"seagull.sh/seagull/internal/sqlmodel"
)

// PromotionStep is one rung of a dialect's promotion ladder. It gives the type two types
// meet in, as in a UNION, a CASE or a function such as GREATEST, or declines so the next
// step decides.
//
// Takes left (sqlmodel.SQLType) which is the first type.
// Takes right (sqlmodel.SQLType) which is the second type.
//
// Returns sqlmodel.SQLType which is the common type.
// Returns bool which is false when the step leaves the pair to the next.
type PromotionStep func(left, right sqlmodel.SQLType) (sqlmodel.SQLType, bool)

// IntegerRung is a signed integer type a dialect's mixed-sign integers can meet in.
type IntegerRung struct {
	// Name is the type's engine name.
	Name string

	// Width is the type's width in bits.
	Width int
}

// IntegerLadder is a dialect's signed integer types from narrowest to widest, and the
// type a signed and an unsigned integer meet in when none of them holds both.
type IntegerLadder struct {
	// Beyond builds the type for a pair no rung holds.
	Beyond func() sqlmodel.SQLType

	// Signed lists the signed integer types from narrowest to widest.
	Signed []IntegerRung
}

// Promote gives the type two types meet in by the first step that decides, or the left
// type when every step declines.
//
// Takes left (sqlmodel.SQLType) which is the first type.
// Takes right (sqlmodel.SQLType) which is the second type.
// Takes steps (...PromotionStep) which is the dialect's ladder, in order.
//
// Returns sqlmodel.SQLType which is the common type.
func Promote(left, right sqlmodel.SQLType, steps ...PromotionStep) sqlmodel.SQLType {
	for _, step := range steps {
		if promoted, decided := step(left, right); decided {
			return promoted
		}
	}
	return left
}

// PromotionHooks returns a step that asks the hooks a caller registered, most recent
// first, and decides by the first that answers.
//
// Takes hooks ([]func(left, right sqlmodel.SQLType) *sqlmodel.SQLType) which are the
// hooks.
//
// Returns PromotionStep which asks them.
func PromotionHooks(hooks []func(left, right sqlmodel.SQLType) *sqlmodel.SQLType) PromotionStep {
	return func(left, right sqlmodel.SQLType) (sqlmodel.SQLType, bool) {
		return FirstHookAnswer(hooks, func(hook func(left, right sqlmodel.SQLType) *sqlmodel.SQLType) *sqlmodel.SQLType {
			return hook(left, right)
		})
	}
}

// UnknownGivesWay gives the other type where one side is of unknown type, as a bare NULL
// is.
//
// Takes left (sqlmodel.SQLType) which is the first type.
// Takes right (sqlmodel.SQLType) which is the second type.
//
// Returns sqlmodel.SQLType which is the known type.
// Returns bool which is false unless one side is unknown.
func UnknownGivesWay(left, right sqlmodel.SQLType) (sqlmodel.SQLType, bool) {
	switch {
	case left.Category == sqlmodel.TypeCategoryUnknown:
		return right, true
	case right.Category == sqlmodel.TypeCategoryUnknown:
		return left, true
	default:
		return sqlmodel.SQLType{}, false
	}
}

// KeepLeftAcrossCategories keeps the left type for a pair of two categories.
//
// Takes left (sqlmodel.SQLType) which is the first type.
// Takes right (sqlmodel.SQLType) which is the second type.
//
// Returns sqlmodel.SQLType which is the left type.
// Returns bool which is false for a pair of one category.
func KeepLeftAcrossCategories(left, right sqlmodel.SQLType) (sqlmodel.SQLType, bool) {
	return left, left.Category != right.Category
}

// WiderWithin returns a step that gives the wider of two types of one of the categories,
// the left one on a tie.
//
// Takes categories (...sqlmodel.SQLTypeCategory) which are the categories compared by
// width.
//
// Returns PromotionStep which compares them.
func WiderWithin(categories ...sqlmodel.SQLTypeCategory) PromotionStep {
	return func(left, right sqlmodel.SQLType) (sqlmodel.SQLType, bool) {
		if left.Category != right.Category || !slices.Contains(categories, left.Category) {
			return sqlmodel.SQLType{}, false
		}
		if right.Width > left.Width {
			return right, true
		}
		return left, true
	}
}

// IntegersBy promotes two integers on the supplied ladder.
//
// For equal signedness the higher rank wins, with ties going to the left operand. For
// mixed signedness the result must be wider than the unsigned operand and at least as
// wide as the signed one. The narrowest such rung wins, or Beyond if there is none.
//
// Takes ladder (IntegerLadder) which is the dialect's signed integer types.
//
// Returns PromotionStep which promotes integers.
func IntegersBy(ladder IntegerLadder) PromotionStep {
	return func(left, right sqlmodel.SQLType) (sqlmodel.SQLType, bool) {
		if left.Category != sqlmodel.TypeCategoryInteger || right.Category != sqlmodel.TypeCategoryInteger {
			return sqlmodel.SQLType{}, false
		}
		if left.Unsigned != right.Unsigned {
			return ladder.mixedSign(left, right), true
		}
		if IntegerPromotionRank(right) > IntegerPromotionRank(left) {
			return right, true
		}
		return left, true
	}
}

// IntegerPromotionRank orders integer types for promotion by width, an unsigned type one
// step above the signed type of its width, so it promotes to the next wider signed type.
//
// Takes sqlType (sqlmodel.SQLType) which is an integer type.
//
// Returns int which is the rank.
func IntegerPromotionRank(sqlType sqlmodel.SQLType) int {
	rank := sqlType.Width * 2
	if sqlType.Unsigned {
		rank++
	}
	return rank
}

// Converting returns a step that converts both types and decides by the steps it wraps,
// the converted left type where they all decline.
//
// Takes convert (func(sqlmodel.SQLType) sqlmodel.SQLType) which converts a type.
// Takes steps (...PromotionStep) which decide the converted pair.
//
// Returns PromotionStep which always decides.
func Converting(convert func(sqlmodel.SQLType) sqlmodel.SQLType, steps ...PromotionStep) PromotionStep {
	return func(left, right sqlmodel.SQLType) (sqlmodel.SQLType, bool) {
		return Promote(convert(left), convert(right), steps...), true
	}
}

// mixedSign gives the type a signed and an unsigned integer meet in.
//
// Takes left (sqlmodel.SQLType) which is the first integer type.
// Takes right (sqlmodel.SQLType) which is the second, of the other signedness.
//
// Returns sqlmodel.SQLType which is the common type.
func (ladder IntegerLadder) mixedSign(left, right sqlmodel.SQLType) sqlmodel.SQLType {
	signed, unsigned := left, right
	if left.Unsigned {
		signed, unsigned = right, left
	}
	for _, rung := range ladder.Signed {
		if rung.Width > unsigned.Width && rung.Width >= signed.Width {
			return sqlmodel.NewIntegerType(rung.Name, rung.Width, false)
		}
	}
	return ladder.Beyond()
}
