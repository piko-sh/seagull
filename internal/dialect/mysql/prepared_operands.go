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

package mysql

import (
	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/sqlmodel"
)

// BinaryOperand describes the input MySQL requests during statement preparation.
//
// Arithmetic adopts the peer's domain, widens numeric inputs, and takes DOUBLE when both
// operands need a type. A literal NULL supplies a binary string domain.
//
// Takes operator (string) which is the infix operator.
// Takes ordinal (int) which is the marker's zero-based operand position.
// Takes other (sqlmodel.SQLType) which is the other operand's type.
// Takes peer (dialect.PreparedPeer) which classifies the other operand.
//
// Returns dialect.PreparedInput which is the marker's input domain.
// Returns bool which is true when MySQL assigns a domain for this operator and peer.
func (engine *Dialect) BinaryOperand(operator string, ordinal int, other sqlmodel.SQLType, peer dialect.PreparedPeer) (dialect.PreparedInput, bool) {
	if engine.settings.BindParametersAtExecution {
		return dialect.PreparedInput{}, false
	}
	if operator == "<<" || operator == ">>" {
		name := bigintTypeName
		if ordinal == 0 {
			name = "varbinary"
		}
		return dialect.PreparedInput{Type: engine.NormaliseTypeName(name), Open: false}, true
	}
	switch operator {
	case operatorAdd, operatorSubtract, operatorMultiply, operatorDivide, "%", keywordDIV, keywordMOD:
	default:
		return dialect.PreparedInput{}, false
	}
	switch peer {
	case dialect.PreparedNull:
		return dialect.PreparedInput{Type: engine.NormaliseTypeName("varbinary"), Open: false}, true
	case dialect.PreparedMarker:
		return dialect.PreparedInput{Type: engine.NormaliseTypeName(doubleTypeName), Open: true}, true
	case dialect.PreparedValue:
		typ, ok := engine.preparedNumericPeer(other)
		return dialect.PreparedInput{Type: typ, Open: false}, ok
	}
	return dialect.PreparedInput{}, false
}

// preparedNumericPeer converts a typed operand to the domain of a marker beside it.
//
// Takes other (sqlmodel.SQLType) which is the typed operand's type.
//
// Returns sqlmodel.SQLType which is the marker's domain.
// Returns bool which is false when the operand's category has no marker domain.
func (engine *Dialect) preparedNumericPeer(other sqlmodel.SQLType) (sqlmodel.SQLType, bool) {
	if countsAsInteger(other) {
		return engine.integerArithmeticResult(other, other), true
	}
	if other.Category == sqlmodel.TypeCategoryFloat {
		return engine.NormaliseTypeName(doubleTypeName), true
	}
	if other.Category == sqlmodel.TypeCategoryDecimal {
		return engine.NormaliseTypeName("decimal"), true
	}
	if other.Category == sqlmodel.TypeCategoryText {
		return engine.NormaliseTypeName("varchar"), true
	}
	if other.Category == sqlmodel.TypeCategoryBinary {
		return engine.NormaliseTypeName("varbinary"), true
	}
	if isTemporalValue(other) {
		if other.Temporal != sqlmodel.TemporalKindDate {
			other.Precision = new(maxFractionalSeconds)
		}
		return other, true
	}
	return sqlmodel.SQLType{}, false
}

// CastParameterType gives a prepared marker's input domain for a cast.
//
// Takes target (sqlmodel.SQLType) which is the cast's target type.
//
// Returns sqlmodel.SQLType which is the marker's input domain.
// Returns bool which is false when parameters bind at execution or the target is unknown.
func (engine *Dialect) CastParameterType(target sqlmodel.SQLType) (sqlmodel.SQLType, bool) {
	if engine.settings.BindParametersAtExecution || target.Category == sqlmodel.TypeCategoryUnknown {
		return sqlmodel.SQLType{}, false
	}
	return engine.typeResolver.preparedCastInput(target), true
}

// preparedCastInput describes the value MySQL requests before applying the cast.
//
// Takes target (sqlmodel.SQLType) which is the cast's target type.
//
// Returns sqlmodel.SQLType which is BIGINT for unsigned integers, DATETIME for TIME, and
// the target itself otherwise.
func (r *typeResolver) preparedCastInput(target sqlmodel.SQLType) sqlmodel.SQLType {
	if target.Category == sqlmodel.TypeCategoryInteger && target.Unsigned {
		return r.normalise(bigintTypeName)
	}
	if target.Category == sqlmodel.TypeCategoryTemporal && target.Temporal == sqlmodel.TemporalKindTime {
		return r.normalise("datetime")
	}
	return target
}

// OpenBinaryResult types arithmetic whose operands include the SQL NULL literal or a
// marker on a server that chooses the numeric domain when the marker is bound.
//
// Takes operator (string) which is the infix operator.
// Takes left (sqlmodel.SQLType) which is the left operand's effective type.
// Takes right (sqlmodel.SQLType) which is the right operand's effective type.
// Takes first (dialect.PreparedPeer) which classifies the left operand.
// Takes second (dialect.PreparedPeer) which classifies the right operand.
//
// Returns sqlmodel.SQLType which is the result type, unknown when it depends on the
// values bound at execution.
// Returns bool which is true when this rule applies.
func (engine *Dialect) OpenBinaryResult(operator string, left, right sqlmodel.SQLType, first, second dialect.PreparedPeer) (sqlmodel.SQLType, bool) {
	switch operator {
	case operatorAdd, operatorSubtract, operatorMultiply, operatorDivide, "%", keywordMOD:
	default:
		return sqlmodel.SQLType{}, false
	}
	if isIntervalShift(operator, left, right) {
		if first == dialect.PreparedNull || second == dialect.PreparedNull {
			return engine.NormaliseTypeName("varchar"), true
		}
		return sqlmodel.SQLType{}, false
	}
	if first == dialect.PreparedNull || second == dialect.PreparedNull {
		return engine.NormaliseTypeName(doubleTypeName), true
	}
	if !engine.settings.BindParametersAtExecution || first != dialect.PreparedMarker && second != dialect.PreparedMarker {
		return sqlmodel.SQLType{}, false
	}
	if realArithmeticOperand(left) || realArithmeticOperand(right) {
		return engine.NormaliseTypeName(doubleTypeName), true
	}
	return sqlmodel.NewSQLType(sqlmodel.TypeCategoryUnknown, ""), true
}
