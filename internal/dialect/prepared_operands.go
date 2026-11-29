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

package dialect

import "seagull.sh/seagull/internal/sqlmodel"

// PreparedPeer describes the expression beside an operand that needs a parameter type.
type PreparedPeer uint8

const (
	// PreparedValue is an expression with its own type, which may be unknown.
	PreparedValue PreparedPeer = iota

	// PreparedMarker is an expression whose markers can take a type from their context.
	PreparedMarker

	// PreparedNull is a literal SQL NULL.
	PreparedNull
)

// PreparedInput records the domain an operator assigns to a marker operand.
type PreparedInput struct {
	// Type is the input domain.
	Type sqlmodel.SQLType

	// Open permits a surrounding expression to specialise the domain.
	Open bool
}

// PreparedOperandsPort describes how a dialect types the inputs of operators and casts.
// The result type of an operator or cast is a separate fact.
type PreparedOperandsPort interface {
	// BinaryOperand gives a marker's input domain at this operator.
	//
	// Takes operator (string) which identifies the operation.
	// Takes ordinal (int) which is the marker's zero-based operand position.
	// Takes other (sqlmodel.SQLType) which is the other operand's type.
	// Takes peer (PreparedPeer) which describes how the other operand is bound.
	//
	// Returns PreparedInput which is the marker's input domain.
	// Returns bool which is true when the rule applies.
	BinaryOperand(operator string, ordinal int, other sqlmodel.SQLType, peer PreparedPeer) (PreparedInput, bool)

	// CastParameterType gives the domain a directly cast or still-untyped operand takes.
	//
	// Takes target (sqlmodel.SQLType) which is the cast result.
	//
	// Returns sqlmodel.SQLType which is the operand's domain.
	// Returns bool which is true when the engine fixes the domain.
	CastParameterType(target sqlmodel.SQLType) (sqlmodel.SQLType, bool)
}

// OpenBinaryResultPort types a binary expression containing a literal NULL or
// placeholders whose runtime types have yet to be selected.
type OpenBinaryResultPort interface {
	// OpenBinaryResult gives the SQL result before either operand is bound.
	//
	// Takes operator (string) which is the infix operator.
	// Takes left (sqlmodel.SQLType) which is the left operand's effective type.
	// Takes right (sqlmodel.SQLType) which is the right operand's effective type.
	// Takes first (PreparedPeer) which says whether the left operand is an open input or SQL
	// NULL.
	// Takes second (PreparedPeer) which says whether the right operand is an open input or
	// SQL NULL.
	//
	// Returns sqlmodel.SQLType which is the result type, or an unknown type when the result
	// depends on the values bound at execution.
	// Returns bool which is true when this rule applies.
	OpenBinaryResult(operator string, left, right sqlmodel.SQLType, first, second PreparedPeer) (sqlmodel.SQLType, bool)
}
