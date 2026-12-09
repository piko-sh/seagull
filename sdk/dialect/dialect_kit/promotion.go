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

package dialect_kit

import (
	"seagull.sh/seagull/internal/dialect/dialectkit"
	"seagull.sh/seagull/sdk/dialect"
)

type (
	// PromotionStep finds a common type for two types or passes the pair to the next rule.
	//
	// Takes left (dialect.SQLType) which is the first type.
	// Takes right (dialect.SQLType) which is the second type.
	//
	// Returns dialect.SQLType which is the common type.
	// Returns bool which is false when the step leaves the pair to the next.
	PromotionStep = dialectkit.PromotionStep

	// IntegerRung is a signed integer type a dialect's mixed-sign integers can meet in.
	IntegerRung = dialectkit.IntegerRung

	// IntegerLadder is a dialect's signed integer types from narrowest to widest, and the
	// type a signed and an unsigned integer meet in when none of them holds both.
	IntegerLadder = dialectkit.IntegerLadder
)

// Promote gives the type two types meet in by the first step that decides, or the left
// type when every step declines.
//
// Takes left (dialect.SQLType) which is the first type.
// Takes right (dialect.SQLType) which is the second type.
// Takes steps (...PromotionStep) which is the dialect's ladder, in order.
//
// Returns dialect.SQLType which is the common type.
func Promote(left dialect.SQLType, right dialect.SQLType, steps ...PromotionStep) dialect.SQLType {
	return dialectkit.Promote(left, right, steps...)
}

// UnknownGivesWay chooses the other operand's type when one is unknown.
//
// Takes left (dialect.SQLType) which is the first type.
// Takes right (dialect.SQLType) which is the second type.
//
// Returns dialect.SQLType which is right when left is unknown, left when only right is
// unknown, or the zero type when both are known.
// Returns bool which reports whether either operand is unknown.
func UnknownGivesWay(left dialect.SQLType, right dialect.SQLType) (dialect.SQLType, bool) {
	return dialectkit.UnknownGivesWay(left, right)
}

// KeepLeftAcrossCategories keeps the left type for a pair of two categories.
//
// Takes left (dialect.SQLType) which is the first type.
// Takes right (dialect.SQLType) which is the second type.
//
// Returns dialect.SQLType which is the left type.
// Returns bool which is false for a pair of one category.
func KeepLeftAcrossCategories(left dialect.SQLType, right dialect.SQLType) (dialect.SQLType, bool) {
	return dialectkit.KeepLeftAcrossCategories(left, right)
}

// WiderWithin returns a step that gives the wider of two types of one of the categories,
// the left one on a tie.
//
// Takes categories (...dialect.SQLTypeCategory) which are the categories compared by
// width.
//
// Returns PromotionStep which compares them.
func WiderWithin(categories ...dialect.SQLTypeCategory) PromotionStep {
	return dialectkit.WiderWithin(categories...)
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
	return dialectkit.IntegersBy(ladder)
}

// IntegerPromotionRank orders integer types for promotion by width, an unsigned type one
// step above the signed type of its width, so it promotes to the next wider signed type.
//
// Takes sqlType (dialect.SQLType) which is an integer type.
//
// Returns int which is the rank.
func IntegerPromotionRank(sqlType dialect.SQLType) int {
	return dialectkit.IntegerPromotionRank(sqlType)
}

// Converting returns a step that converts both types and decides by the steps it wraps,
// the converted left type where they all decline.
//
// Takes convert (func(dialect.SQLType) dialect.SQLType) which converts a type.
// Takes steps (...PromotionStep) which decide the converted pair.
//
// Returns PromotionStep which always decides.
func Converting(convert func(dialect.SQLType) dialect.SQLType, steps ...PromotionStep) PromotionStep {
	return dialectkit.Converting(convert, steps...)
}
