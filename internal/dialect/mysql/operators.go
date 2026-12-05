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
	"slices"
	"strings"

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/sqlmodel"
)

const (
	// operatorDivide is MySQL's division, whose result is exact for exact operands.
	operatorDivide = "/"

	// operatorSubtract subtracts numbers, and dates, times and datetimes read as numbers.
	operatorSubtract = "-"

	// operatorAdd adds numbers, or an INTERVAL to a date and time.
	operatorAdd = "+"

	// operatorMultiply multiplies numbers.
	operatorMultiply = "*"

	// unsignedBigintTypeName is the 64-bit unsigned integer type.
	unsignedBigintTypeName = "bigint unsigned"

	// operatorJSONExtract extracts a JSON value by path.
	operatorJSONExtract = "->"

	// operatorJSONUnquote extracts a JSON value by path and unquotes it to text.
	operatorJSONUnquote = "->>"

	// divisionScaleIncrement is the number of decimal places MySQL adds to the scale of a
	// division's left operand, its div_precision_increment default.
	divisionScaleIncrement = 4
)

var (
	// operatorFeatures names the expression feature each MySQL operator that needs one
	// requires. The NULL-safe equality <=> compares NULL as a value, so it is a NULL test.
	operatorFeatures = map[string]ast.ExpressionFeature{
		"<=>":               ast.SQLFeatureIsNull,
		operatorJSONExtract: ast.SQLFeatureJSONOp,
		operatorJSONUnquote: ast.SQLFeatureJSONOp,
		"&":                 ast.SQLFeatureBitwiseOp,
		"|":                 ast.SQLFeatureBitwiseOp,
		"^":                 ast.SQLFeatureBitwiseOp,
		"<<":                ast.SQLFeatureBitwiseOp,
		">>":                ast.SQLFeatureBitwiseOp,
		"LIKE":              ast.SQLFeaturePatternMatch,
		"REGEXP":            ast.SQLFeaturePatternMatch,
		"SOUNDS LIKE":       ast.SQLFeaturePatternMatch,
	}

	// bitOperators are MySQL's bit operators, which yield a 64-bit unsigned integer for
	// numeric operands.
	bitOperators = []string{"&", "|", "^", "<<", ">>"}
)

// coreTypes returns MySQL's core types, each through the dialect's normaliser. These are
// BOOLEAN, TEXT, BIGINT for counts (what COUNT returns), JSON and INT for a LIMIT or
// OFFSET parameter, with no implicit row identifier and no void type.
//
// Returns dialect.CoreTypes which holds the core types.
func (engine *Dialect) coreTypes() dialect.CoreTypes {
	return dialect.CoreTypes{
		Boolean:  engine.NormaliseTypeName("boolean"),
		Text:     engine.NormaliseTypeName("text"),
		Count:    engine.NormaliseTypeName("bigint"),
		JSON:     engine.NormaliseTypeName("json"),
		RowCount: engine.NormaliseTypeName("int"),
		RowID:    sqlmodel.NewSQLType(sqlmodel.TypeCategoryUnknown, ""),
		Void:     sqlmodel.NewSQLType(sqlmodel.TypeCategoryUnknown, ""),
	}
}

// binaryResult types MySQL operators whose result differs from their operands' common
// type.
//
// Takes operator (string) which is the operator.
// Takes left (sqlmodel.SQLType) which is the left operand's type.
// Takes right (sqlmodel.SQLType) which is the right operand's type.
//
// Returns sqlmodel.SQLType which is the result's type.
// Returns sqlmodel.FunctionNullableBehaviour which says when the result is NULL.
// Returns bool which is false for an operator left to the structural default.
func (engine *Dialect) binaryResult(operator string, left, right sqlmodel.SQLType) (sqlmodel.SQLType, sqlmodel.FunctionNullableBehaviour, bool) {
	if isIntervalShift(operator, left, right) {
		return engine.intervalShiftResult(left, right), sqlmodel.FunctionNullableCalledOnNull, true
	}
	if result, typed := engine.numericOperatorResult(operator, left, right); typed {
		return result, sqlmodel.FunctionNullableReturnsNullOnNull, true
	}
	switch {
	case operator == operatorSubtract && isTemporalValue(left) && isTemporalValue(right):
		return engine.temporalNumberResult(left, right), sqlmodel.FunctionNullableReturnsNullOnNull, true
	case isIntegerArithmetic(operator, left, right):
		return engine.integerArithmeticResult(left, right), sqlmodel.FunctionNullableReturnsNullOnNull, true
	case operator == operatorDivide:
		return engine.divisionResult(left, right), sqlmodel.FunctionNullableReturnsNullOnNull, true
	case strings.EqualFold(operator, keywordDIV):
		return engine.integerDivisionResult(left, right), sqlmodel.FunctionNullableReturnsNullOnNull, true
	case slices.Contains(bitOperators, operator):
		if left.Category == sqlmodel.TypeCategoryBinary {
			return left, sqlmodel.FunctionNullableReturnsNullOnNull, true
		}
		return engine.NormaliseTypeName(unsignedBigintTypeName), sqlmodel.FunctionNullableReturnsNullOnNull, true
	case operator == operatorJSONExtract:
		return engine.NormaliseTypeName("json"), sqlmodel.FunctionNullableCalledOnNull, true
	case operator == operatorJSONUnquote:
		return engine.NormaliseTypeName("longtext"), sqlmodel.FunctionNullableCalledOnNull, true
	default:
		return sqlmodel.SQLType{}, sqlmodel.FunctionNullableReturnsNullOnNull, false
	}
}

// numericOperatorResult types an arithmetic operation in its numeric context.
//
// Takes operator (string) which is the arithmetic operator.
// Takes left (sqlmodel.SQLType) which is the left operand's type.
// Takes right (sqlmodel.SQLType) which is the right operand's type.
//
// Returns sqlmodel.SQLType which is the numeric result type.
// Returns bool which is true when the operator and operands have a numeric result here.
func (engine *Dialect) numericOperatorResult(operator string, left, right sqlmodel.SQLType) (sqlmodel.SQLType, bool) {
	switch operator {
	case operatorAdd, operatorSubtract, operatorMultiply, "%", keywordMOD:
	default:
		return sqlmodel.SQLType{}, false
	}
	if realArithmeticOperand(left) || realArithmeticOperand(right) {
		return engine.NormaliseTypeName("double"), true
	}
	if !engine.settings.BindParametersAtExecution && (operator == "%" || operator == keywordMOD) && countsAsInteger(left) && countsAsInteger(right) {
		return engine.integerArithmeticResult(left, left), true
	}
	if isTemporalValue(left) || isTemporalValue(right) {
		if (isTemporalValue(left) || countsAsInteger(left)) && (isTemporalValue(right) || countsAsInteger(right)) {
			return engine.temporalNumberResult(left, right), true
		}
	}
	return sqlmodel.SQLType{}, false
}

// realArithmeticOperand reports strings and approximate numeric operands.
//
// Takes operand (sqlmodel.SQLType) which is the operand's type.
//
// Returns bool which is true for text, binary and floating-point operands.
func realArithmeticOperand(operand sqlmodel.SQLType) bool {
	return operand.Category == sqlmodel.TypeCategoryText || operand.Category == sqlmodel.TypeCategoryBinary ||
		operand.Category == sqlmodel.TypeCategoryFloat
}

// isIntegerArithmetic reports whether an operator adds, subtracts or multiplies two
// integers, a comparison or other truth value counting as the integer 0 or 1.
//
// Takes operator (string) which is the operator.
// Takes left (sqlmodel.SQLType) which is the left operand's type.
// Takes right (sqlmodel.SQLType) which is the right operand's type.
//
// Returns bool which is true for +, - or * between integers or truth values.
func isIntegerArithmetic(operator string, left, right sqlmodel.SQLType) bool {
	if operator != operatorAdd && operator != operatorSubtract && operator != operatorMultiply {
		return false
	}
	return countsAsInteger(left) && countsAsInteger(right)
}

// countsAsInteger reports whether MySQL computes with a type as a 64-bit integer.
//
// Takes sqlType (sqlmodel.SQLType) which is the type to test.
//
// Returns bool which is true for an integer or a truth value.
func countsAsInteger(sqlType sqlmodel.SQLType) bool {
	return sqlType.Category == sqlmodel.TypeCategoryInteger || sqlType.Category == sqlmodel.TypeCategoryBoolean
}

// integerArithmeticResult types +, - or * between integers. MySQL computes them in 64
// bits whatever the operands' widths, so TINYINT 100 + 100 is 200, and the result is
// unsigned when either operand is.
//
// Takes left (sqlmodel.SQLType) which is the left operand's type.
// Takes right (sqlmodel.SQLType) which is the right operand's type.
//
// Returns sqlmodel.SQLType which is BIGINT or BIGINT UNSIGNED.
func (engine *Dialect) integerArithmeticResult(left, right sqlmodel.SQLType) sqlmodel.SQLType {
	if left.Unsigned || right.Unsigned {
		return engine.NormaliseTypeName(unsignedBigintTypeName)
	}
	return engine.NormaliseTypeName(bigintTypeName)
}

// isIntervalShift reports whether an operator shifts a value by an INTERVAL, as in due_on
// + INTERVAL 1 DAY, INTERVAL 1 DAY + due_on or due_at - INTERVAL 1 HOUR. MySQL reads each
// as DATE_ADD or DATE_SUB of the value.
//
// Takes operator (string) which is the operator.
// Takes left (sqlmodel.SQLType) which is the left operand's type.
// Takes right (sqlmodel.SQLType) which is the right operand's type.
//
// Returns bool which is true for + with one INTERVAL operand and for - of an INTERVAL.
func isIntervalShift(operator string, left, right sqlmodel.SQLType) bool {
	switch operator {
	case operatorAdd:
		return isInterval(left) != isInterval(right)
	case operatorSubtract:
		return isInterval(right) && !isInterval(left)
	default:
		return false
	}
}

// intervalShiftResult types a value shifted by an INTERVAL as DATE_ADD of the value.
//
// A date or time keeps its type, except that a DATE shifted by a unit shorter than a day
// gives a DATETIME, and a string or a number gives a string. The result may be NULL
// whatever the operands, since a string may hold no date and a value shifted past the
// range of its type, such as 9999-12-31 plus a day, is NULL.
//
// Takes left (sqlmodel.SQLType) which is the left operand's type.
// Takes right (sqlmodel.SQLType) which is the right operand's type.
//
// Returns sqlmodel.SQLType which is the shifted value's type.
func (engine *Dialect) intervalShiftResult(left, right sqlmodel.SQLType) sqlmodel.SQLType {
	value := left
	if isInterval(left) {
		value = right
	}
	if isTemporalValue(value) {
		if value.Temporal == sqlmodel.TemporalKindDate && !isDayInterval(left) && !isDayInterval(right) {
			return engine.NormaliseTypeName("datetime")
		}
		value.Nullable = false
		return value
	}
	resolution, err := engine.resolveBuiltinCall(nil, "date_add", "", []sqlmodel.SQLType{value, right})
	if err != nil || resolution == nil {
		return engine.NormaliseTypeName("varchar")
	}
	return resolution.ReturnType
}

// isInterval reports whether a type is the INTERVAL an INTERVAL expr unit expression
// gives.
//
// Takes sqlType (sqlmodel.SQLType) which is the type to test.
//
// Returns bool which is true for an interval.
func isInterval(sqlType sqlmodel.SQLType) bool {
	return sqlType.EngineName == intervalTypeName || isDayInterval(sqlType) ||
		(sqlType.Category == sqlmodel.TypeCategoryTemporal && sqlType.Temporal == sqlmodel.TemporalKindInterval)
}

// isDayInterval reports whether a type is the INTERVAL of an INTERVAL expression counted
// in days or longer units, such as INTERVAL 1 MONTH.
//
// Takes sqlType (sqlmodel.SQLType) which is the type to test.
//
// Returns bool which is true for such an interval.
func isDayInterval(sqlType sqlmodel.SQLType) bool {
	return sqlType.EngineName == dayIntervalTypeName
}

// temporalNumberResult types dates or times in numeric arithmetic. A fractional temporal
// operand contributes its precision to the resulting DECIMAL.
//
// Takes left (sqlmodel.SQLType) which is the left numeric operand.
// Takes right (sqlmodel.SQLType) which is the right numeric operand.
//
// Returns sqlmodel.SQLType which is BIGINT or a scaled DECIMAL.
func (engine *Dialect) temporalNumberResult(left, right sqlmodel.SQLType) sqlmodel.SQLType {
	scale := max(fractionalSeconds(left), fractionalSeconds(right))
	if scale == 0 {
		return engine.NormaliseTypeName(bigintTypeName)
	}
	result := engine.NormaliseTypeName("decimal")
	result.Scale = &scale
	return result
}

// divisionResult types / as DOUBLE when either operand is a float or of unknown kind
// treated as a string, and otherwise DECIMAL, whose scale is the left operand's scale
// plus MySQL's division precision increment.
//
// Takes left (sqlmodel.SQLType) which is the dividend's type.
// Takes right (sqlmodel.SQLType) which is the divisor's type.
//
// Returns sqlmodel.SQLType which is the quotient's type.
func (engine *Dialect) divisionResult(left, right sqlmodel.SQLType) sqlmodel.SQLType {
	if realArithmeticOperand(left) || realArithmeticOperand(right) {
		return engine.NormaliseTypeName("double")
	}
	scale := divisionScaleIncrement
	if left.Scale != nil {
		scale += *left.Scale
	}
	quotient := engine.NormaliseTypeName("decimal")
	quotient.Scale = &scale
	return quotient
}

// integerDivisionResult types DIV as BIGINT UNSIGNED when either operand is unsigned, and
// as BIGINT otherwise.
//
// Takes left (sqlmodel.SQLType) which is the dividend's type.
// Takes right (sqlmodel.SQLType) which is the divisor's type.
//
// Returns sqlmodel.SQLType which is the quotient's type.
func (engine *Dialect) integerDivisionResult(left, right sqlmodel.SQLType) sqlmodel.SQLType {
	if left.Unsigned || right.Unsigned {
		return engine.NormaliseTypeName(unsignedBigintTypeName)
	}
	return engine.NormaliseTypeName(bigintTypeName)
}

// unaryResult types Boolean, bitwise and integer negation operators.
//
// Takes operator (string) which is the operator.
// Takes operand (sqlmodel.SQLType) which is the operand's type.
//
// Returns sqlmodel.SQLType which is the result's type.
// Returns sqlmodel.FunctionNullableBehaviour which says when the result is NULL.
// Returns bool which is false for an operator left to the structural default.
func (engine *Dialect) unaryResult(operator string, operand sqlmodel.SQLType) (sqlmodel.SQLType, sqlmodel.FunctionNullableBehaviour, bool) {
	switch {
	case strings.EqualFold(operator, keywordNOT):
		return engine.NormaliseTypeName("boolean"), sqlmodel.FunctionNullableReturnsNullOnNull, true
	case operator == "~":
		return engine.NormaliseTypeName(unsignedBigintTypeName), sqlmodel.FunctionNullableReturnsNullOnNull, true
	case operator == "-" && operand.Category == sqlmodel.TypeCategoryInteger:
		return engine.NormaliseTypeName(bigintTypeName), sqlmodel.FunctionNullableReturnsNullOnNull, true
	default:
		return sqlmodel.SQLType{}, sqlmodel.FunctionNullableReturnsNullOnNull, false
	}
}

// isTemporalValue reports whether a type holds a date, a time or a datetime, which MySQL
// reads as a number in arithmetic.
//
// Takes sqlType (sqlmodel.SQLType) which is the type to test.
//
// Returns bool which is true for a temporal type other than an interval.
func isTemporalValue(sqlType sqlmodel.SQLType) bool {
	return sqlType.Category == sqlmodel.TypeCategoryTemporal && sqlType.Temporal != sqlmodel.TemporalKindInterval
}

// fractionalSeconds returns the fractional-seconds precision of a temporal type.
//
// Takes sqlType (sqlmodel.SQLType) which is the type.
//
// Returns int which is the precision, zero when the type has none.
func fractionalSeconds(sqlType sqlmodel.SQLType) int {
	if sqlType.Precision == nil {
		return 0
	}
	return *sqlType.Precision
}
