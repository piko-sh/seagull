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

package duckdb

import (
	"strings"

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/sqlmodel"
)

const (
	// operatorConcatenate joins text, lists or blobs.
	operatorConcatenate = "||"

	// operatorDivide is DuckDB's division, which is never an integer division.
	operatorDivide = "/"

	// operatorJSONExtract extracts a JSON value by path or key.
	operatorJSONExtract = "->"

	// operatorJSONText extracts a JSON value by path or key as text.
	operatorJSONText = "->>"

	// operatorColon separates a struct literal's key from its value, a lambda's parameters
	// from its body and the bounds of a slice.
	operatorColon = ":"
)

var (
	// operatorFeatures names the expression feature each DuckDB operator that needs one
	// requires. IS [NOT] DISTINCT FROM compares NULL as a value, so it is a NULL test.
	operatorFeatures = map[string]ast.ExpressionFeature{
		"IS DISTINCT FROM":     ast.SQLFeatureIsNull,
		"IS NOT DISTINCT FROM": ast.SQLFeatureIsNull,
		operatorConcatenate:    ast.SQLFeatureStringConcat,
		operatorJSONExtract:    ast.SQLFeatureJSONOp,
		operatorJSONText:       ast.SQLFeatureJSONOp,
		"&":                    ast.SQLFeatureBitwiseOp,
		"|":                    ast.SQLFeatureBitwiseOp,
		"#":                    ast.SQLFeatureBitwiseOp,
		"<<":                   ast.SQLFeatureBitwiseOp,
		">>":                   ast.SQLFeatureBitwiseOp,
		"LIKE":                 ast.SQLFeaturePatternMatch,
		"ILIKE":                ast.SQLFeaturePatternMatch,
		"GLOB":                 ast.SQLFeaturePatternMatch,
		"SIMILAR TO":           ast.SQLFeaturePatternMatch,
		"~":                    ast.SQLFeaturePatternMatch,
		"!~":                   ast.SQLFeaturePatternMatch,
		"~*":                   ast.SQLFeaturePatternMatch,
		"!~*":                  ast.SQLFeaturePatternMatch,
		"~~":                   ast.SQLFeaturePatternMatch,
		"!~~":                  ast.SQLFeaturePatternMatch,
		"~~*":                  ast.SQLFeaturePatternMatch,
		"!~~*":                 ast.SQLFeaturePatternMatch,
		"^@":                   ast.SQLFeaturePatternMatch,
	}

	// coreTypes holds DuckDB's core types. These are BOOLEAN, VARCHAR, BIGINT for counts,
	// JSON and INTEGER for a LIMIT or OFFSET parameter, with no implicit row identifier and
	// no void type.
	//
	// DuckDB binds a LIMIT or OFFSET parameter as BIGINT. INTEGER keeps the generated
	// signatures callers already use and is widened by the engine.
	coreTypes = dialect.CoreTypes{
		Boolean:  builtinTypeMap["boolean"],
		Text:     builtinTypeMap["varchar"],
		Count:    builtinTypeMap["bigint"],
		JSON:     builtinTypeMap["json"],
		RowCount: builtinTypeMap["integer"],
		RowID:    sqlmodel.NewSQLType(sqlmodel.TypeCategoryUnknown, ""),
		Void:     sqlmodel.NewSQLType(sqlmodel.TypeCategoryUnknown, ""),
	}
)

// binaryResult types DuckDB operators whose result differs from their operands' common
// type.
//
// Takes operator (string) which is the operator.
// Takes left (sqlmodel.SQLType) which is the left operand's type.
// Takes right (sqlmodel.SQLType) which is the right operand's type.
//
// Returns sqlmodel.SQLType which is the result's type.
// Returns sqlmodel.FunctionNullableBehaviour which says when the result is NULL.
// Returns bool which is false for an operator left to the structural default.
func binaryResult(operator string, left, right sqlmodel.SQLType) (sqlmodel.SQLType, sqlmodel.FunctionNullableBehaviour, bool) {
	if result, ok := temporalArithmeticResult(operator, left, right); ok {
		return result, sqlmodel.FunctionNullableReturnsNullOnNull, true
	}
	switch operator {
	case operatorConcatenate:
		if left.Category == sqlmodel.TypeCategoryArray || left.Category == sqlmodel.TypeCategoryBinary {
			return left, sqlmodel.FunctionNullableReturnsNullOnNull, true
		}
		return builtinTypeMap["varchar"], sqlmodel.FunctionNullableReturnsNullOnNull, true
	case operatorDivide:
		if left.Category == sqlmodel.TypeCategoryDecimal && right.Category == sqlmodel.TypeCategoryDecimal {
			return sqlmodel.SQLType{}, sqlmodel.FunctionNullableReturnsNullOnNull, false
		}
		if isNumeric(left) && isNumeric(right) {
			return divisionResult(left, right), sqlmodel.FunctionNullableReturnsNullOnNull, true
		}
		return sqlmodel.SQLType{}, sqlmodel.FunctionNullableReturnsNullOnNull, false
	case operatorJSONExtract:
		return builtinTypeMap["json"], sqlmodel.FunctionNullableCalledOnNull, true
	case operatorJSONText:
		return builtinTypeMap["varchar"], sqlmodel.FunctionNullableCalledOnNull, true
	}
	return sqlmodel.SQLType{}, sqlmodel.FunctionNullableReturnsNullOnNull, false
}

// OpenBinaryResult resolves arithmetic whose overload DuckDB selects at execution. The
// operand's position matters because only an interval dividend yields an interval.
//
// Takes operator (string) which is the infix operator.
// Takes left (sqlmodel.SQLType) which is the left operand's effective type.
// Takes right (sqlmodel.SQLType) which is the right operand's effective type.
// Takes first (dialect.PreparedPeer) which describes the left operand.
// Takes second (dialect.PreparedPeer) which describes the right operand.
//
// Returns sqlmodel.SQLType which is the result type, unknown when it depends on the
// values bound at execution.
// Returns bool which is true when the rule applies.
func (*Dialect) OpenBinaryResult(operator string, left, right sqlmodel.SQLType, first, second dialect.PreparedPeer) (sqlmodel.SQLType, bool) {
	if first != dialect.PreparedMarker && second != dialect.PreparedMarker {
		return sqlmodel.SQLType{}, false
	}
	switch operator {
	case "^", "**":
		return builtinTypeMap["double"], true
	case operatorAdd, operatorSubtract, operatorMultiply, operatorDivide, "%", "//", "<<", ">>", "&", "|":
	default:
		return sqlmodel.SQLType{}, false
	}
	if first == dialect.PreparedMarker && second == dialect.PreparedMarker {
		return sqlmodel.NewSQLType(sqlmodel.TypeCategoryUnknown, ""), true
	}
	peer := left
	markerOnLeft := first == dialect.PreparedMarker
	if markerOnLeft {
		peer = right
	}
	if result, fixed := fixedBoundArithmetic(operator, peer, markerOnLeft); fixed {
		return result, true
	}
	if isNumeric(peer) || peer.Category == sqlmodel.TypeCategoryTemporal {
		return sqlmodel.NewSQLType(sqlmodel.TypeCategoryUnknown, ""), true
	}
	return sqlmodel.SQLType{}, false
}

// fixedBoundArithmetic gives the domain shared by every applicable overload.
//
// Takes operator (string) which is the arithmetic operator.
// Takes peer (sqlmodel.SQLType) which is the type of the operand beside the marker.
// Takes markerOnLeft (bool) which is true when the marker is the left operand.
//
// Returns sqlmodel.SQLType which is the shared result type.
// Returns bool which is true when every applicable overload gives that type.
func fixedBoundArithmetic(operator string, peer sqlmodel.SQLType, markerOnLeft bool) (sqlmodel.SQLType, bool) {
	switch {
	case isDoubleFloat(peer):
		switch operator {
		case operatorAdd, operatorSubtract, "%", "//":
			return peer, true
		case operatorDivide:
			return peer, !markerOnLeft
		}
	case isInterval(peer):
		return peer, operator == operatorMultiply || !markerOnLeft && (operator == operatorDivide || operator == operatorSubtract)
	case peer.Temporal == sqlmodel.TemporalKindTimestamp:
		if operator == operatorSubtract && markerOnLeft {
			return builtinTypeMap["interval"], true
		}
		return peer, operator == operatorAdd
	case peer.Temporal == sqlmodel.TemporalKindTime:
		return peer, operator == operatorSubtract && !markerOnLeft
	}
	return sqlmodel.SQLType{}, false
}

// divisionResult types the quotient of two numbers that are not both decimals. DuckDB
// keeps single precision when a FLOAT meets an integer, a decimal or another FLOAT, and
// gives DOUBLE otherwise, a DOUBLE operand included (verified on DuckDB 2.0).
//
// Takes left (sqlmodel.SQLType) which is the dividend's type.
// Takes right (sqlmodel.SQLType) which is the divisor's type.
//
// Returns sqlmodel.SQLType which is FLOAT or DOUBLE.
func divisionResult(left, right sqlmodel.SQLType) sqlmodel.SQLType {
	double := isDoubleFloat(left) || isDoubleFloat(right)
	single := isSingleFloat(left) || isSingleFloat(right)
	if single && !double {
		return builtinTypeMap["float"]
	}
	return builtinTypeMap["double"]
}

// isSingleFloat reports whether a type is a single-precision float.
//
// Takes sqlType (sqlmodel.SQLType) which is the type.
//
// Returns bool which is true for FLOAT.
func isSingleFloat(sqlType sqlmodel.SQLType) bool {
	return sqlType.Category == sqlmodel.TypeCategoryFloat && sqlType.Width == widthFloat
}

// isDoubleFloat reports whether a type is a double-precision float, which a float of no
// recorded width is taken to be.
//
// Takes sqlType (sqlmodel.SQLType) which is the type.
//
// Returns bool which is true for DOUBLE.
func isDoubleFloat(sqlType sqlmodel.SQLType) bool {
	return sqlType.Category == sqlmodel.TypeCategoryFloat && sqlType.Width != widthFloat
}

// isNumeric reports whether a type is an integer, a float or a decimal.
//
// Takes sqlType (sqlmodel.SQLType) which is the type.
//
// Returns bool which is true for a number.
func isNumeric(sqlType sqlmodel.SQLType) bool {
	switch sqlType.Category {
	case sqlmodel.TypeCategoryInteger, sqlmodel.TypeCategoryFloat, sqlmodel.TypeCategoryDecimal:
		return true
	default:
		return false
	}
}

// unaryResult types NOT as a boolean that is NULL when its operand is, and leaves every
// other prefix operator to the structural default.
//
// Takes operator (string) which is the operator.
//
// Returns sqlmodel.SQLType which is the result's type.
// Returns sqlmodel.FunctionNullableBehaviour which says when the result is NULL.
// Returns bool which is true for NOT.
func unaryResult(operator string) (sqlmodel.SQLType, sqlmodel.FunctionNullableBehaviour, bool) {
	if strings.EqualFold(operator, keywordNOT) {
		return builtinTypeMap["boolean"], sqlmodel.FunctionNullableReturnsNullOnNull, true
	}
	return sqlmodel.SQLType{}, sqlmodel.FunctionNullableReturnsNullOnNull, false
}
