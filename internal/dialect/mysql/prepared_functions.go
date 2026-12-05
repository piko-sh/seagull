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
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/sqlmodel"
)

// functionPreparation selects the prepared-statement rule of the resolved built-in.
//
// Takes name (string) which is the unqualified, lower-cased built-in name.
//
// Returns ast.FunctionPreparation which is nil when the signature determines it.
func (engine *Dialect) functionPreparation(name string) ast.FunctionPreparation {
	switch name {
	case "abs":
		return prepareAbsolute
	case "round", "truncate":
		return engine.prepareRounding
	case "mod":
		return engine.prepareModulo
	case "greatest", "least":
		return engine.prepareExtrema
	default:
		return nil
	}
}

// prepareAbsolute types a call during MySQL statement preparation. ABS leaves an untyped
// input open to a surrounding numeric expression.
//
// Takes arguments ([]ast.PreparedArgument) which describes its operands.
// Takes result (sqlmodel.SQLType) which is its ordinary result type.
//
// Returns ast.PreparedCall which holds the input and result domains.
func prepareAbsolute(arguments []ast.PreparedArgument, result sqlmodel.SQLType) ast.PreparedCall {
	open := len(arguments) == 1 && arguments[0].Open
	prepared := ast.PreparedCall{Inputs: nil, Result: result, Open: open}
	if open {
		prepared.Inputs = []sqlmodel.SQLType{builtinTypeMap[doubleTypeName]}
	}
	return prepared
}

// prepareRounding types a call during MySQL statement preparation. ROUND and TRUNCATE
// impose DECIMAL on an open value and BIGINT on an open scale.
//
// Takes arguments ([]ast.PreparedArgument) which describes its operands.
// Takes result (sqlmodel.SQLType) which is its ordinary result type.
//
// Returns ast.PreparedCall which holds the input and result domains.
func (engine *Dialect) prepareRounding(arguments []ast.PreparedArgument, result sqlmodel.SQLType) ast.PreparedCall {
	prepared := ast.PreparedCall{Inputs: nil, Result: result, Open: false}
	if len(arguments) == 0 {
		return prepared
	}
	decimal := builtinTypeMap["decimal"]
	if arguments[0].Open {
		prepared.Result = decimal
	} else if arguments[0].Type.Category == sqlmodel.TypeCategoryInteger {
		prepared.Result = engine.integerArithmeticResult(arguments[0].Type, arguments[0].Type)
	}
	if len(arguments) == 1 {
		prepared.Inputs = []sqlmodel.SQLType{decimal}
	} else {
		prepared.Inputs = []sqlmodel.SQLType{decimal, builtinTypeMap[bigintTypeName]}
	}
	return prepared
}

// preparedPeer describes how MySQL prepares a marker beside an operand.
//
// Takes partner (ast.PreparedArgument) which is the partner operand.
//
// Returns dialect.PreparedPeer which identifies its preparation state.
func preparedPeer(partner ast.PreparedArgument) dialect.PreparedPeer {
	switch {
	case partner.NullLiteral:
		return dialect.PreparedNull
	case partner.Open:
		return dialect.PreparedMarker
	default:
		return dialect.PreparedValue
	}
}

// prepareModulo types a call during MySQL statement preparation.
//
// MOD derives an open operand's domain from its partner. An integer remainder takes the
// signedness of the dividend.
//
// Takes arguments ([]ast.PreparedArgument) which describes its operands.
// Takes result (sqlmodel.SQLType) which is its ordinary result type.
//
// Returns ast.PreparedCall which holds the input and result domains.
func (engine *Dialect) prepareModulo(arguments []ast.PreparedArgument, result sqlmodel.SQLType) ast.PreparedCall {
	prepared := ast.PreparedCall{Inputs: nil, Result: result, Open: false}
	if len(arguments) != 2 {
		return prepared
	}
	left, right := arguments[0], arguments[1]
	prepared.Open = left.Open && right.Open
	a, b := left.Type, right.Type
	if left.Open || right.Open {
		a = engine.moduloOperand(0, left, right)
		b = engine.moduloOperand(1, right, left)
		prepared.Inputs = []sqlmodel.SQLType{a, b}
	}
	switch {
	case a.Category == sqlmodel.TypeCategoryInteger && b.Category == sqlmodel.TypeCategoryInteger:
		prepared.Result = engine.integerArithmeticResult(a, a)
	case (left.Open || right.Open) && moduloDecimal(a, b):
		prepared.Result = builtinTypeMap["decimal"]
	}
	return prepared
}

// moduloOperand gives an open operand the same prepared type as the infix remainder.
//
// Takes ordinal (int) which is the operand position.
// Takes operand (ast.PreparedArgument) which supplies its current type.
// Takes partner (ast.PreparedArgument) which may constrain the operand.
//
// Returns sqlmodel.SQLType which is the effective SQL input.
func (engine *Dialect) moduloOperand(ordinal int, operand, partner ast.PreparedArgument) sqlmodel.SQLType {
	if operand.Open {
		if input, typed := engine.BinaryOperand("%", ordinal, partner.Type, preparedPeer(partner)); typed {
			return input.Type
		}
	}
	return operand.Type
}

// moduloDecimal reports whether two numeric inputs calculate an exact decimal remainder.
//
// Takes a (sqlmodel.SQLType) which is the first effective input.
// Takes b (sqlmodel.SQLType) which is the second effective input.
//
// Returns bool which is true when a decimal and no floating-point operand participates.
func moduloDecimal(a, b sqlmodel.SQLType) bool {
	return (a.Category == sqlmodel.TypeCategoryDecimal || b.Category == sqlmodel.TypeCategoryDecimal) &&
		isNumericCategory(a.Category) && isNumericCategory(b.Category) &&
		a.Category != sqlmodel.TypeCategoryFloat && b.Category != sqlmodel.TypeCategoryFloat
}

// prepareExtrema types a call during MySQL statement preparation. GREATEST and LEAST
// widen an integer comparison that contains a prepared input.
//
// Takes arguments ([]ast.PreparedArgument) which describes its operands.
// Takes result (sqlmodel.SQLType) which is its ordinary result type.
//
// Returns ast.PreparedCall which holds the input and result domains.
func (engine *Dialect) prepareExtrema(arguments []ast.PreparedArgument, result sqlmodel.SQLType) ast.PreparedCall {
	prepared := ast.PreparedCall{Inputs: nil, Result: result, Open: false}
	peer := sqlmodel.NewSQLType(sqlmodel.TypeCategoryUnknown, "")
	open := false
	for i := range arguments {
		operand := &arguments[i]
		switch {
		case operand.Open:
			open = true
		case operand.Type.Category == sqlmodel.TypeCategoryUnknown:
		case peer.Category == sqlmodel.TypeCategoryUnknown:
			peer = operand.Type
		default:
			peer = promote(peer, operand.Type)
		}
	}
	if !open {
		return prepared
	}
	if peer.Category == sqlmodel.TypeCategoryUnknown {
		peer = engine.NormaliseTypeName("varchar")
	}
	domain, ok := engine.preparedNumericPeer(peer)
	if !ok {
		return prepared
	}
	prepared.Result = domain
	prepared.Inputs = make([]sqlmodel.SQLType, len(arguments))
	for i := range prepared.Inputs {
		prepared.Inputs[i] = domain
	}
	return prepared
}
