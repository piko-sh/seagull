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

package postgres

import (
	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/dialectkit"
	"seagull.sh/seagull/internal/sqlmodel"
)

// BinaryOperand gives a numeric marker the domain of the other operand of the arithmetic
// operator selected by PostgreSQL. A pair of unknowns selects no overload.
//
// Takes operator (string) which is the infix operator.
// Takes ordinal (int) which is the marker's zero-based operand position.
// Takes other (sqlmodel.SQLType) which is the other operand's type.
// Takes peer (dialect.PreparedPeer) which classifies the other operand.
//
// Returns dialect.PreparedInput which is the marker's input domain.
// Returns bool which is true when the other operand is a numeric value and the operator
// selects an overload from it.
func (engine *Dialect) BinaryOperand(operator string, ordinal int, other sqlmodel.SQLType, peer dialect.PreparedPeer) (dialect.PreparedInput, bool) {
	if peer != dialect.PreparedValue || !dialectkit.IsNumericCategory(other) {
		return dialect.PreparedInput{}, false
	}
	switch operator {
	case operatorShiftLeft, operatorShiftRight:
		if ordinal == 1 && other.Category == sqlmodel.TypeCategoryInteger {
			return dialect.PreparedInput{Type: engine.NormaliseTypeName("integer"), Open: false}, true
		}
	case operatorAdd, operatorSubtract, operatorMultiply, operatorDivide, operatorModulo:
		return dialect.PreparedInput{Type: other, Open: false}, true
	}
	return dialect.PreparedInput{}, false
}

// CastParameterType gives an otherwise untyped operand the declared cast target.
//
// Takes target (sqlmodel.SQLType) which is the cast's target type.
//
// Returns sqlmodel.SQLType which is the target itself.
// Returns bool which is true when the target's category is known.
func (*Dialect) CastParameterType(target sqlmodel.SQLType) (sqlmodel.SQLType, bool) {
	return target, target.Category != sqlmodel.TypeCategoryUnknown
}
