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
	"seagull.sh/seagull/internal/dialect/dialectkit"
	"seagull.sh/seagull/internal/sqlmodel"
)

const (
	// minArgumentsIf is the minimum argument count for the IF function.
	minArgumentsIf = 3

	// minArgumentsIfNull is the minimum argument count for IFNULL.
	minArgumentsIfNull = 2

	// minArgumentsSingleArgumentFunction caps single-argument resolver entry.
	minArgumentsSingleArgumentFunction = 1

	// doubleTypeName names DOUBLE in the type table, the type MySQL reads a value of no
	// numeric type as in a numeric function.
	doubleTypeName = "double"

	// bigintTypeName names BIGINT in the type table.
	bigintTypeName = "bigint"

	// maxBigintRoundedDigits is the most digits FLOOR or CEIL of a DECIMAL may need for
	// MySQL to give a BIGINT rather than a DECIMAL.
	maxBigintRoundedDigits = 18

	// timestampAddShiftedArgument is the position of the value TIMESTAMPADD shifts, after
	// its unit and interval.
	timestampAddShiftedArgument = 2

	// minArgumentsTimeDifference is the argument count of TIMEDIFF.
	minArgumentsTimeDifference = 2
)

// doubleSummedCategories lists the argument categories SUM and AVG add up as a DOUBLE.
var doubleSummedCategories = []sqlmodel.SQLTypeCategory{
	sqlmodel.TypeCategoryFloat, sqlmodel.TypeCategoryText, sqlmodel.TypeCategoryUnknown,
}

// shiftedDateArguments maps each function that shifts a date and time to the position of
// the value it shifts. That is the first argument, or for TIMESTAMPADD the one after its
// unit and interval.
var shiftedDateArguments = map[string]int{
	"date_add": 0, "date_sub": 0, "adddate": 0, "subdate": 0, "addtime": 0, "subtime": 0,
	"timestampadd": timestampAddShiftedArgument,
}

// functionResolver implements dialect.FunctionResolverPort for polymorphic MySQL
// functions whose return types depend on their argument types.
type functionResolver struct {
	// nullsPastTimeRange reports that MySQL 9's rules for values past a range apply.
	//
	// ADDTIME and SUBTIME of a TIME give NULL there, FROM_DAYS of a day number past
	// 9999-12-31 gives NULL, and TIMEDIFF takes a DATE beside a DATETIME. MySQL 8.4 and
	// MariaDB clip the TIME, give the zero date and make that TIMEDIFF NULL instead.
	nullsPastTimeRange bool

	// widensRoundedIntegers reports MySQL's typing of FLOOR and CEIL of an integer as a
	// BIGINT of the same signedness. MariaDB keeps the integer's own type.
	widensRoundedIntegers bool
}

// newFunctionResolver creates a new MySQL function resolver.
//
// Takes release (dialect.ServerVersion) which is the MySQL release whose rules the
// resolver follows, or the zero version for a flavour such as MariaDB.
//
// Returns *functionResolver which resolves polymorphic call sites.
func newFunctionResolver(release dialect.ServerVersion) *functionResolver {
	return &functionResolver{nullsPastTimeRange: fromMySQL9(release), widensRoundedIntegers: !release.IsZero()}
}

// ResolveFunctionCall resolves a polymorphic MySQL function call.
//
// Inspects argument types to compute return types for conditional, aggregate, JSON, and
// string functions. Returns nil for non-polymorphic functions so the caller falls back to
// the standard catalogue lookup.
//
// Takes _ (*sqlmodel.Catalogue) which is the catalogue context (unused).
// Takes name (string) which is the function name to resolve.
// Takes argumentTypes ([]sqlmodel.SQLType) which carries the actual argument types
// provided at the call site.
//
// Returns *ast.FunctionResolution which describes the chosen signature, or nil when no
// polymorphic rule applies.
// Returns error when resolution fails.
func (r *functionResolver) ResolveFunctionCall(
	_ *sqlmodel.Catalogue,
	name string,
	_ string,
	argumentTypes []sqlmodel.SQLType,
) (*ast.FunctionResolution, error) {
	switch strings.ToLower(name) {
	case "if":
		return resolveIf(argumentTypes)
	case "ifnull", "nvl":
		return resolveIfNull(argumentTypes)
	case "nvl2":
		return resolveNvl2(argumentTypes)
	case "decode_oracle":
		return resolveDecodeOracle(argumentTypes)
	case "abs":
		return resolveAbs(argumentTypes)
	case "round", "truncate":
		return resolveRound(argumentTypes)
	case "coalesce":
		return resolveCoalesce(argumentTypes)
	case "greatest", "least":
		return resolveGreatestLeast(argumentTypes)
	case "group_concat":
		return resolveGroupConcat()
	case "json_extract":
		return resolveJSONExtract()
	case "json_unquote", "concat", "concat_ws":
		return resolveTextReturn()
	case "floor", "ceil", "ceiling":
		return r.resolveFloorCeil(argumentTypes)
	case "mod":
		return resolveMod(argumentTypes)
	case "sum", "avg":
		return resolveSumOrAvg(argumentTypes)
	case "count":
		return resolveCount()
	case "nullif", "nth_value":
		return resolveIdentityFunction(argumentTypes)
	case "lag", "lead":
		return resolveShiftedValue(argumentTypes)
	default:
		return r.resolveTemporalFunction(strings.ToLower(name), argumentTypes)
	}
}

// ShiftedDateArgument reports the position of the date and time value a date arithmetic
// function shifts, such as 0 for DATE_ADD and ADDTIME and 2 for TIMESTAMPADD, whose
// result follows that value's type. A flavour such as MariaDB reads it to type the same
// calls its own way.
//
// Takes name (string) which is the lower-cased function name.
//
// Returns position (int) which is the zero-based argument the function shifts.
// Returns shifts (bool) which is false for a function that shifts no date and time.
func ShiftedDateArgument(name string) (position int, shifts bool) {
	position, shifts = shiftedDateArguments[name]
	return position, shifts
}

// resolveTemporalFunction types date and time calls whose result depends on their
// arguments or on the release.
//
// Takes name (string) which is the lower-cased function name.
// Takes argumentTypes ([]sqlmodel.SQLType) which carries the actual argument types at the
// call site.
//
// Returns *ast.FunctionResolution which describes the result, or nil for a function it
// does not type.
// Returns error which is always nil.
func (r *functionResolver) resolveTemporalFunction(name string, argumentTypes []sqlmodel.SQLType) (*ast.FunctionResolution, error) {
	if shifted, shifts := ShiftedDateArgument(name); shifts {
		return r.resolveDateArithmetic(name, argumentTypes, shifted)
	}
	switch name {
	case "unix_timestamp":
		return resolveUnixTimestamp(argumentTypes)
	case "extract":
		return resolveExtract(argumentTypes)
	case "from_days":
		return r.resolveFromDays(argumentTypes)
	case "timediff":
		return r.resolveTimeDifference(argumentTypes)
	default:
		return nil, nil
	}
}

// resolveFromDays types FROM_DAYS as a DATE.
//
// MySQL 9 gives NULL for a day number before 0000-01-01 or after 9999-12-31, so the
// result may be NULL over any argument there. MySQL 8.4 and MariaDB give the zero date
// instead, which is NULL only for a NULL argument.
//
// Takes argumentTypes ([]sqlmodel.SQLType) which carries the day number's type.
//
// Returns *ast.FunctionResolution which describes the DATE result, or nil when the call
// has no argument.
// Returns error which is always nil.
func (r *functionResolver) resolveFromDays(argumentTypes []sqlmodel.SQLType) (*ast.FunctionResolution, error) {
	if len(argumentTypes) < minArgumentsSingleArgumentFunction {
		return nil, nil
	}
	behaviour := sqlmodel.FunctionNullableReturnsNullOnNull
	if r.nullsPastTimeRange {
		behaviour = sqlmodel.FunctionNullableCalledOnNull
	}
	return &ast.FunctionResolution{
		ReturnType:        sqlmodel.NewTemporalType("date", sqlmodel.TemporalKindDate, false),
		NullableBehaviour: behaviour,
		NullingArgument:   0,
		DataAccess:        sqlmodel.DataAccessReadOnly,
		IsAggregate:       false,
		ReturnsSet:        false,
		ElementsKnown:     false,
	}, nil
}

// resolveTimeDifference types TIMEDIFF as a TIME.
//
// The engine gives NULL when its two values are of different kinds, such as a DATETIME
// and a TIME, or a string that holds no time, so the result is NULL only for a NULL
// argument when both values are dates and times of the same kind. MySQL 9 also takes a
// DATE beside a DATETIME.
//
// Takes argumentTypes ([]sqlmodel.SQLType) which carries the two values' types.
//
// Returns *ast.FunctionResolution which describes the TIME result, or nil when the call
// does not pass two values.
// Returns error which is always nil.
func (r *functionResolver) resolveTimeDifference(argumentTypes []sqlmodel.SQLType) (*ast.FunctionResolution, error) {
	if len(argumentTypes) != minArgumentsTimeDifference {
		return nil, nil
	}
	behaviour := sqlmodel.FunctionNullableCalledOnNull
	if r.sameTemporalKind(argumentTypes[0], argumentTypes[1]) {
		behaviour = sqlmodel.FunctionNullableReturnsNullOnNull
	}
	return &ast.FunctionResolution{
		ReturnType:        sqlmodel.NewTemporalType("time", sqlmodel.TemporalKindTime, false),
		NullableBehaviour: behaviour,
		NullingArgument:   0,
		DataAccess:        sqlmodel.DataAccessReadOnly,
		IsAggregate:       false,
		ReturnsSet:        false,
		ElementsKnown:     false,
	}, nil
}

// sameTemporalKind reports whether TIMEDIFF takes two values together. It does for two
// dates and times of one kind, or on MySQL 9 for a DATE and a DATETIME.
//
// Takes left (sqlmodel.SQLType) which is the first value's type.
// Takes right (sqlmodel.SQLType) which is the second value's type.
//
// Returns bool which is true when the engine subtracts the two values.
func (r *functionResolver) sameTemporalKind(left, right sqlmodel.SQLType) bool {
	if !isTemporalValue(left) || !isTemporalValue(right) {
		return false
	}
	if left.Temporal == right.Temporal {
		return true
	}
	return r.nullsPastTimeRange && left.Temporal != sqlmodel.TemporalKindTime && right.Temporal != sqlmodel.TemporalKindTime
}

// resolveExtract types EXTRACT(unit FROM value) as a BIGINT, which holds every unit. It
// is NULL when the value is, and may be NULL whatever its value when that is a string or
// a number, which MySQL reads as a date and time and which may hold none.
//
// Takes argumentTypes ([]sqlmodel.SQLType) which carries the value's type, as the parser
// leaves the unit out of the arguments.
//
// Returns *ast.FunctionResolution which describes the BIGINT result, or nil when the call
// has no value.
// Returns error which is always nil.
func resolveExtract(argumentTypes []sqlmodel.SQLType) (*ast.FunctionResolution, error) {
	if len(argumentTypes) < minArgumentsSingleArgumentFunction {
		return nil, nil
	}
	behaviour := sqlmodel.FunctionNullableReturnsNullOnNull
	if category := argumentTypes[0].Category; category != sqlmodel.TypeCategoryTemporal && category != sqlmodel.TypeCategoryUnknown {
		behaviour = sqlmodel.FunctionNullableCalledOnNull
	}
	return &ast.FunctionResolution{
		ReturnType:        sqlmodel.NewIntegerType(bigintTypeName, widthBigint, false),
		NullableBehaviour: behaviour,
		NullingArgument:   0,
		DataAccess:        sqlmodel.DataAccessReadOnly,
		IsAggregate:       false,
		ReturnsSet:        false,
		ElementsKnown:     false,
	}, nil
}

// resolveIf computes the return type for the IF conditional function as the promoted type
// of its two results, NULL only when either result may be. A NULL condition picks the
// second result.
//
// Takes argumentTypes ([]sqlmodel.SQLType) which carries the actual argument types at the
// call site, each marked nullable when the argument may be NULL.
//
// Returns *ast.FunctionResolution which describes the promoted branch type, or nil when
// too few arguments are present.
// Returns error when resolution fails.
func resolveIf(argumentTypes []sqlmodel.SQLType) (*ast.FunctionResolution, error) {
	if len(argumentTypes) < minArgumentsIf {
		return nil, nil
	}

	returnType := promote(argumentTypes[1], argumentTypes[2])

	return &ast.FunctionResolution{
		ReturnType:        returnType,
		NullableBehaviour: nullableUnless(argumentTypes[1].Nullable || argumentTypes[2].Nullable),
		NullingArgument:   0,
		DataAccess:        sqlmodel.DataAccessReadOnly,
		IsAggregate:       false,
		ReturnsSet:        false,
		ElementsKnown:     false,
	}, nil
}

// resolveIfNull computes the return type for IFNULL, which is NULL only when both of its
// arguments are, as MySQL and MariaDB report for IFNULL(nullable, 0).
//
// Takes argumentTypes ([]sqlmodel.SQLType) which carries the actual argument types at the
// call site, each marked nullable when the argument may be NULL.
//
// Returns *ast.FunctionResolution which describes the promoted type, or nil when too few
// arguments are present.
// Returns error when resolution fails.
func resolveIfNull(argumentTypes []sqlmodel.SQLType) (*ast.FunctionResolution, error) {
	if len(argumentTypes) < minArgumentsIfNull {
		return nil, nil
	}

	returnType := promote(argumentTypes[0], argumentTypes[1])
	returnType.Nullable = argumentTypes[0].Nullable && argumentTypes[1].Nullable

	return &ast.FunctionResolution{
		ReturnType:        returnType,
		NullableBehaviour: nullableUnless(returnType.Nullable),
		NullingArgument:   0,
		DataAccess:        sqlmodel.DataAccessReadOnly,
		IsAggregate:       false,
		ReturnsSet:        false,
		ElementsKnown:     false,
	}, nil
}

// resolveNvl2 computes the return type for MariaDB's NVL2(test, if_not_null, if_null),
// which is the promoted type of the two results. MariaDB reports it as NULL when any
// argument may be, its test included.
//
// Takes argumentTypes ([]sqlmodel.SQLType) which carries the actual argument types at the
// call site, each marked nullable when the argument may be NULL.
//
// Returns *ast.FunctionResolution which describes the promoted type, or nil when fewer
// than three arguments are present.
// Returns error when resolution fails.
func resolveNvl2(argumentTypes []sqlmodel.SQLType) (*ast.FunctionResolution, error) {
	if len(argumentTypes) < minArgumentsIf {
		return nil, nil
	}

	returnType := promote(argumentTypes[1], argumentTypes[2])
	returnType.Nullable = argumentTypes[0].Nullable || argumentTypes[1].Nullable || argumentTypes[2].Nullable

	return &ast.FunctionResolution{
		ReturnType:        returnType,
		NullableBehaviour: nullableUnless(returnType.Nullable),
		NullingArgument:   0,
		DataAccess:        sqlmodel.DataAccessReadOnly,
		IsAggregate:       false,
		ReturnsSet:        false,
		ElementsKnown:     false,
	}, nil
}

// resolveDecodeOracle computes the return type for MariaDB's DECODE_ORACLE(value, search,
// result [, search, result ...] [, default]) as the promoted type of its results and
// default.
//
// Without a default it is NULL when no search matches, and with one it is NULL only when
// a result or the default may be.
//
// Takes argumentTypes ([]sqlmodel.SQLType) which carries the actual argument types at the
// call site, each marked nullable when the argument may be NULL.
//
// Returns *ast.FunctionResolution which describes the promoted type, or nil when fewer
// than three arguments are present.
// Returns error when resolution fails.
func resolveDecodeOracle(argumentTypes []sqlmodel.SQLType) (*ast.FunctionResolution, error) {
	if len(argumentTypes) < minArgumentsIf {
		return nil, nil
	}

	results := make([]sqlmodel.SQLType, 0, len(argumentTypes)/2)
	for index := 2; index < len(argumentTypes); index += 2 {
		results = append(results, argumentTypes[index])
	}
	hasDefault := len(argumentTypes)%2 == 0
	if hasDefault {
		results = append(results, argumentTypes[len(argumentTypes)-1])
	}
	returnType := promoteArgumentTypes(results)
	returnType.Nullable = !hasDefault
	for index := range results {
		returnType.Nullable = returnType.Nullable || results[index].Nullable
	}

	return &ast.FunctionResolution{
		ReturnType:        returnType,
		NullableBehaviour: nullableUnless(returnType.Nullable),
		NullingArgument:   0,
		DataAccess:        sqlmodel.DataAccessReadOnly,
		IsAggregate:       false,
		ReturnsSet:        false,
		ElementsKnown:     false,
	}, nil
}

// nullableUnless returns the NULL behaviour of a result whose nullability its arguments
// decide. The result is never NULL when they make it so, and otherwise the behaviour is
// left to the call.
//
// Takes nullable (bool) which is true when the result may be NULL.
//
// Returns sqlmodel.FunctionNullableBehaviour which is FunctionNullableNeverNull for a
// result that is never NULL and FunctionNullableCalledOnNull otherwise.
func nullableUnless(nullable bool) sqlmodel.FunctionNullableBehaviour {
	if nullable {
		return sqlmodel.FunctionNullableCalledOnNull
	}
	return sqlmodel.FunctionNullableNeverNull
}

// promoteArgumentTypes promotes all non-unknown argument types to a single common type.
//
// Takes argumentTypes ([]sqlmodel.SQLType) which carries the actual argument types at the
// call site.
//
// Returns sqlmodel.SQLType which is the promoted type, or an unknown type when every
// argument is unknown.
func promoteArgumentTypes(argumentTypes []sqlmodel.SQLType) sqlmodel.SQLType {
	var result sqlmodel.SQLType
	initialised := false

	for index := range argumentTypes {
		if argumentTypes[index].Category == sqlmodel.TypeCategoryUnknown {
			continue
		}

		if !initialised {
			result = argumentTypes[index]
			initialised = true

			continue
		}

		result = promote(result, argumentTypes[index])
	}

	if !initialised {
		return sqlmodel.NewSQLType(sqlmodel.TypeCategoryUnknown, "")
	}

	return result
}

// resolveCoalesce computes the return type for COALESCE.
//
// COALESCE returns its first non-NULL argument, so it is called even when arguments are
// NULL.
//
// Takes argumentTypes ([]sqlmodel.SQLType) which carries the actual argument types at the
// call site.
//
// Returns *ast.FunctionResolution which describes the promoted type across all
// non-unknown arguments.
// Returns error when resolution fails.
func resolveCoalesce(argumentTypes []sqlmodel.SQLType) (*ast.FunctionResolution, error) {
	return &ast.FunctionResolution{
		ReturnType:        promoteArgumentTypes(argumentTypes),
		NullableBehaviour: sqlmodel.FunctionNullableCalledOnNull,
		NullingArgument:   0,
		DataAccess:        sqlmodel.DataAccessReadOnly,
		IsAggregate:       false,
		ReturnsSet:        false,
		ElementsKnown:     false,
	}, nil
}

// resolveGreatestLeast computes the return type for GREATEST/LEAST.
//
// Unlike COALESCE, GREATEST and LEAST return NULL whenever any argument is NULL, so the
// resolution is modelled as returns-null-on-null.
//
// Takes argumentTypes ([]sqlmodel.SQLType) which carries the actual argument types at the
// call site.
//
// Returns *ast.FunctionResolution which describes the promoted type across all
// non-unknown arguments.
// Returns error when resolution fails.
func resolveGreatestLeast(argumentTypes []sqlmodel.SQLType) (*ast.FunctionResolution, error) {
	return &ast.FunctionResolution{
		ReturnType:        promoteArgumentTypes(argumentTypes),
		NullableBehaviour: sqlmodel.FunctionNullableReturnsNullOnNull,
		NullingArgument:   0,
		DataAccess:        sqlmodel.DataAccessReadOnly,
		IsAggregate:       false,
		ReturnsSet:        false,
		ElementsKnown:     false,
	}, nil
}

// resolveGroupConcat computes the return type for GROUP_CONCAT.
//
// Returns *ast.FunctionResolution which describes the text-typed aggregate result.
// Returns error when resolution fails.
func resolveGroupConcat() (*ast.FunctionResolution, error) {
	return &ast.FunctionResolution{
		ReturnType:        sqlmodel.NewSQLType(sqlmodel.TypeCategoryText, "text"),
		NullableBehaviour: sqlmodel.FunctionNullableCalledOnNull,
		NullingArgument:   0,
		DataAccess:        sqlmodel.DataAccessReadOnly,
		IsAggregate:       true,
		ReturnsSet:        false,
		ElementsKnown:     false,
	}, nil
}

// resolveJSONExtract computes the return type for JSON_EXTRACT, which is NULL whenever no
// path matches the document, so it may be NULL even over a non-null document.
//
// Returns *ast.FunctionResolution which describes the JSON-typed result.
// Returns error when resolution fails.
func resolveJSONExtract() (*ast.FunctionResolution, error) {
	return &ast.FunctionResolution{
		ReturnType:        sqlmodel.NewSQLType(sqlmodel.TypeCategoryJSON, "json"),
		NullableBehaviour: sqlmodel.FunctionNullableCalledOnNull,
		NullingArgument:   0,
		DataAccess:        sqlmodel.DataAccessReadOnly,
		IsAggregate:       false,
		ReturnsSet:        false,
		ElementsKnown:     false,
	}, nil
}

// resolveTextReturn yields a text-typed resolution used by string builders.
//
// Returns *ast.FunctionResolution which describes the text-typed result.
// Returns error when resolution fails.
func resolveTextReturn() (*ast.FunctionResolution, error) {
	return &ast.FunctionResolution{
		ReturnType:        sqlmodel.NewSQLType(sqlmodel.TypeCategoryText, "text"),
		NullableBehaviour: sqlmodel.FunctionNullableReturnsNullOnNull,
		NullingArgument:   0,
		DataAccess:        sqlmodel.DataAccessReadOnly,
		IsAggregate:       false,
		ReturnsSet:        false,
		ElementsKnown:     false,
	}, nil
}

// resolveFloorCeil determines the result type of MySQL's rounding functions.
//
// MySQL types an integer argument as a BIGINT of the same signedness, and MariaDB keeps
// the integer's type. Both type a floating-point argument as a DOUBLE. A DECIMAL produces
// BIGINT when its whole part, with one more digit for the rounding, fits in 18 digits,
// and otherwise a DECIMAL of that many digits and no scale, as CEIL of a DECIMAL(30, 2)
// is a DECIMAL(29, 0). Other arguments produce DOUBLE.
//
// Takes argumentTypes ([]sqlmodel.SQLType) which carries the actual argument types at the
// call site.
//
// Returns *ast.FunctionResolution which describes the result, or nil when no argument is
// present.
// Returns error when resolution fails.
func (r *functionResolver) resolveFloorCeil(argumentTypes []sqlmodel.SQLType) (*ast.FunctionResolution, error) {
	if len(argumentTypes) < minArgumentsSingleArgumentFunction {
		return nil, nil
	}

	returnType := builtinTypeMap[doubleTypeName]
	switch argument := argumentTypes[0]; {
	case argument.Category == sqlmodel.TypeCategoryInteger && r.widensRoundedIntegers:
		returnType = sqlmodel.NewIntegerType(bigintTypeName, widthBigint, argument.Unsigned)
	case argument.Category == sqlmodel.TypeCategoryInteger:
		returnType = argument
	case argument.Category == sqlmodel.TypeCategoryDecimal:
		returnType = roundedDecimalType(argument)
	}

	return numericResolution(returnType, sqlmodel.FunctionNullableReturnsNullOnNull), nil
}

// roundedDecimalType types FLOOR or CEIL of a DECIMAL as a BIGINT while the whole part
// and a digit for the rounding fit in maxBigintRoundedDigits, and a DECIMAL of no scale
// past it. A DECIMAL of unknown precision gives a BIGINT.
//
// Takes decimal (sqlmodel.SQLType) which is the argument's type.
//
// Returns sqlmodel.SQLType which is the rounded value's type.
func roundedDecimalType(decimal sqlmodel.SQLType) sqlmodel.SQLType {
	if decimal.Precision == nil {
		return builtinTypeMap[bigintTypeName]
	}
	digits := *decimal.Precision + 1
	if decimal.Scale != nil {
		digits -= *decimal.Scale
	}
	if digits <= maxBigintRoundedDigits {
		return builtinTypeMap[bigintTypeName]
	}
	rounded := builtinTypeMap["decimal"]
	rounded.Precision = &digits
	rounded.Scale = new(0)
	return rounded
}

// resolveAbs computes the return type for ABS, which MySQL types as its argument's
// numeric type, except that a signed integer gives a BIGINT, as the absolute value of the
// smallest TINYINT or INT, such as 128, is past its type. Any other argument, read as a
// number, gives a DOUBLE.
//
// Takes argumentTypes ([]sqlmodel.SQLType) which carries the actual argument types at the
// call site.
//
// Returns *ast.FunctionResolution which describes the result, or nil when no argument is
// present.
// Returns error when resolution fails.
func resolveAbs(argumentTypes []sqlmodel.SQLType) (*ast.FunctionResolution, error) {
	if len(argumentTypes) < minArgumentsSingleArgumentFunction {
		return nil, nil
	}

	returnType := builtinTypeMap[doubleTypeName]
	switch {
	case argumentTypes[0].Category == sqlmodel.TypeCategoryInteger && !argumentTypes[0].Unsigned:
		returnType = builtinTypeMap[bigintTypeName]
	case isNumericCategory(argumentTypes[0].Category):
		returnType = argumentTypes[0]
	}

	return numericResolution(returnType, sqlmodel.FunctionNullableReturnsNullOnNull), nil
}

// resolveRound computes the return type for ROUND and TRUNCATE. A DECIMAL argument keeps
// its DECIMAL type, as MySQL rounds it exactly, an integer gives a BIGINT, and any other
// argument gives a DOUBLE.
//
// Takes argumentTypes ([]sqlmodel.SQLType) which carries the actual argument types at the
// call site.
//
// Returns *ast.FunctionResolution which describes the result, or nil when no argument is
// present.
// Returns error when resolution fails.
func resolveRound(argumentTypes []sqlmodel.SQLType) (*ast.FunctionResolution, error) {
	if len(argumentTypes) < minArgumentsSingleArgumentFunction {
		return nil, nil
	}

	returnType := builtinTypeMap[doubleTypeName]
	switch argumentTypes[0].Category {
	case sqlmodel.TypeCategoryDecimal:
		returnType = argumentTypes[0]
	case sqlmodel.TypeCategoryInteger:
		returnType = builtinTypeMap[bigintTypeName]
	default:
	}

	return numericResolution(returnType, sqlmodel.FunctionNullableReturnsNullOnNull), nil
}

// isNumericCategory reports whether a category holds integers, decimals or floating-point
// values.
//
// Takes category (sqlmodel.SQLTypeCategory) which is the category.
//
// Returns bool which is true for a numeric category.
func isNumericCategory(category sqlmodel.SQLTypeCategory) bool {
	return category == sqlmodel.TypeCategoryInteger || category == sqlmodel.TypeCategoryDecimal ||
		category == sqlmodel.TypeCategoryFloat
}

// numericResolution builds the resolution of a read-only scalar function.
//
// Takes returnType (sqlmodel.SQLType) which is the result's type, whose nullability is
// cleared, as the behaviour decides it.
// Takes behaviour (sqlmodel.FunctionNullableBehaviour) which says when the result is
// NULL.
//
// Returns *ast.FunctionResolution which is the resolution.
func numericResolution(returnType sqlmodel.SQLType, behaviour sqlmodel.FunctionNullableBehaviour) *ast.FunctionResolution {
	returnType.Nullable = false
	return &ast.FunctionResolution{
		ReturnType:        returnType,
		NullableBehaviour: behaviour,
		NullingArgument:   0,
		DataAccess:        sqlmodel.DataAccessReadOnly,
		IsAggregate:       false,
		ReturnsSet:        false,
		ElementsKnown:     false,
	}
}

// resolveMod determines the type and nullability of MySQL's MOD result.
//
// Numeric operands retain an appropriate numeric type. The result is nullable because
// division by zero yields NULL.
//
// Takes argumentTypes ([]sqlmodel.SQLType) which carries the actual argument types at the
// call site.
//
// Returns *ast.FunctionResolution which describes the result, or nil when fewer than two
// arguments are present.
// Returns error when resolution fails.
func resolveMod(argumentTypes []sqlmodel.SQLType) (*ast.FunctionResolution, error) {
	if len(argumentTypes) < minArgumentsIfNull {
		return nil, nil
	}

	left, right := argumentTypes[0], argumentTypes[1]
	var returnType sqlmodel.SQLType
	switch {
	case left.Category == sqlmodel.TypeCategoryFloat || right.Category == sqlmodel.TypeCategoryFloat:
		returnType = widerFloat(left, right)
	case left.Category == sqlmodel.TypeCategoryDecimal:
		returnType = left
	case right.Category == sqlmodel.TypeCategoryDecimal:
		returnType = right
	case left.Category == sqlmodel.TypeCategoryInteger && right.Category == sqlmodel.TypeCategoryInteger:
		returnType = widerInteger(left, right)
	default:
		returnType = builtinTypeMap[doubleTypeName]
	}

	return numericResolution(returnType, sqlmodel.FunctionNullableCalledOnNull), nil
}

// widerInteger returns the wider of two integer types, the left on a tie.
//
// Takes left (sqlmodel.SQLType) which is the left operand type.
// Takes right (sqlmodel.SQLType) which is the right operand type.
//
// Returns sqlmodel.SQLType which is the wider type.
func widerInteger(left sqlmodel.SQLType, right sqlmodel.SQLType) sqlmodel.SQLType {
	if right.Width > left.Width {
		return right
	}
	return left
}

// widerFloat returns the wider float result for a MOD whose operands include at least one
// float. Any non-float operand contributes the DOUBLE width MySQL uses when mixing a
// float with an integer, so the result is the wider of the two float widths (DOUBLE
// unless both floats are FLOAT).
//
// Takes left (sqlmodel.SQLType) which is the left operand type.
// Takes right (sqlmodel.SQLType) which is the right operand type.
//
// Returns sqlmodel.SQLType which is the float type to use for the result.
func widerFloat(left sqlmodel.SQLType, right sqlmodel.SQLType) sqlmodel.SQLType {
	bothFloat := left.Category == sqlmodel.TypeCategoryFloat &&
		right.Category == sqlmodel.TypeCategoryFloat
	if bothFloat && left.EngineName == "float" && right.EngineName == "float" {
		return sqlmodel.NewFloatType("float", widthFloat)
	}
	return sqlmodel.NewFloatType("double", widthDouble)
}

// resolveSumOrAvg types SUM and AVG as MySQL and MariaDB do. A float, text or untyped
// argument is summed as a DOUBLE, and every other argument, such as an integer, a
// DECIMAL, a YEAR, a BIT or a temporal value, is summed exactly as a DECIMAL.
//
// Takes argumentTypes ([]sqlmodel.SQLType) which carries the actual argument types at the
// call site.
//
// Returns *ast.FunctionResolution which describes the aggregate, or nil when no argument
// is present.
// Returns error which is always nil.
func resolveSumOrAvg(argumentTypes []sqlmodel.SQLType) (*ast.FunctionResolution, error) {
	if len(argumentTypes) < minArgumentsSingleArgumentFunction {
		return nil, nil
	}
	returnType := sqlmodel.NewSQLType(sqlmodel.TypeCategoryDecimal, "decimal")
	if slices.Contains(doubleSummedCategories, argumentTypes[0].Category) {
		returnType = sqlmodel.NewFloatType("double", widthDouble)
	}
	return &ast.FunctionResolution{
		ReturnType:        returnType,
		NullableBehaviour: sqlmodel.FunctionNullableCalledOnNull,
		NullingArgument:   0,
		DataAccess:        sqlmodel.DataAccessReadOnly,
		IsAggregate:       true,
		ReturnsSet:        false,
		ElementsKnown:     false,
	}, nil
}

// resolveIdentityFunction returns the first argument type for non-aggregate identity
// functions such as NULLIF and the value window functions FIRST_VALUE, LAST_VALUE, LAG,
// and LEAD.
//
// Takes argumentTypes ([]sqlmodel.SQLType) which carries the actual argument types at the
// call site.
//
// Returns *ast.FunctionResolution which echoes the first argument type as the result, or
// nil when no argument is present.
// Returns error when resolution fails.
func resolveIdentityFunction(argumentTypes []sqlmodel.SQLType) (*ast.FunctionResolution, error) {
	if len(argumentTypes) < minArgumentsSingleArgumentFunction {
		return nil, nil
	}

	return &ast.FunctionResolution{
		ReturnType:        argumentTypes[0],
		NullableBehaviour: sqlmodel.FunctionNullableCalledOnNull,
		NullingArgument:   0,
		DataAccess:        sqlmodel.DataAccessReadOnly,
		IsAggregate:       false,
		ReturnsSet:        false,
		ElementsKnown:     false,
	}, nil
}

// resolveShiftedValue infers the type and nullability of LAG and LEAD from their
// arguments.
//
// A missing default makes the result nullable beyond the partition boundary. With a
// default the result is nullable when an argument is nullable. MariaDB accepts no
// default.
//
// Takes argumentTypes ([]sqlmodel.SQLType) which describes the call argument types.
//
// Returns *ast.FunctionResolution which types the call, or nil without arguments.
// Returns error which is always nil.
func resolveShiftedValue(argumentTypes []sqlmodel.SQLType) (*ast.FunctionResolution, error) {
	resolution, err := resolveIdentityFunction(argumentTypes)
	if resolution != nil {
		resolution.NullableBehaviour = sqlmodel.FunctionNullableNullWithoutArgument
		resolution.NullingArgument = dialectkit.ShiftedValueDefaultArgument
	}
	return resolution, err
}

// resolveDateArithmetic determines the result type of date and time arithmetic.
//
// It follows the input's temporal type. String or numeric inputs produce strings. The
// result may be NULL whatever the arguments, because a string may hold no valid date or
// time, and a value shifted past the range of its type, such as 9999-12-31 plus a day, is
// NULL on every release. Only ADDTIME and SUBTIME of a TIME by a TIME on MySQL 8.4 and
// MariaDB clip the result to the range instead, so they are NULL only for a NULL
// argument.
//
// Takes name (string) which is the lower-cased function name.
// Takes argumentTypes ([]sqlmodel.SQLType) which carries the actual argument types at the
// call site.
// Takes shifted (int) which is the position of the value the call shifts.
//
// Returns *ast.FunctionResolution which describes the shifted value's type, or nil when
// the call has no value at that position.
// Returns error which is always nil.
func (r *functionResolver) resolveDateArithmetic(name string, argumentTypes []sqlmodel.SQLType, shifted int) (*ast.FunctionResolution, error) {
	if len(argumentTypes) <= shifted {
		return nil, nil
	}
	value := argumentTypes[shifted]
	returnType := sqlmodel.NewTemporalType("datetime", sqlmodel.TemporalKindTimestamp, false)
	behaviour := sqlmodel.FunctionNullableCalledOnNull
	switch {
	case value.Category == sqlmodel.TypeCategoryTemporal && value.Temporal == sqlmodel.TemporalKindTime:
		returnType = value
		returnType.Nullable = false
		if r.clipsTime(name, argumentTypes) {
			behaviour = sqlmodel.FunctionNullableReturnsNullOnNull
		}
	case value.Category == sqlmodel.TypeCategoryTemporal && value.Temporal == sqlmodel.TemporalKindDate && shiftsByDays(name, argumentTypes):
		returnType = value
		returnType.Nullable = false
	case value.Category != sqlmodel.TypeCategoryTemporal && value.Category != sqlmodel.TypeCategoryUnknown:
		returnType = sqlmodel.NewSQLType(sqlmodel.TypeCategoryText, "varchar")
	}
	return &ast.FunctionResolution{
		ReturnType:        returnType,
		NullableBehaviour: behaviour,
		NullingArgument:   0,
		DataAccess:        sqlmodel.DataAccessReadOnly,
		IsAggregate:       false,
		ReturnsSet:        false,
		ElementsKnown:     false,
	}, nil
}

// shiftsByDays reports whether a call shifts its date by whole days or longer units, by
// an INTERVAL such as INTERVAL 1 MONTH, by a number of days given to ADDDATE or SUBDATE,
// or by a TIMESTAMPADD unit such as DAY. A DATE shifted so stays a DATE.
//
// Takes name (string) which is the lower-cased function name.
// Takes argumentTypes ([]sqlmodel.SQLType) which carries the call's argument types.
//
// Returns bool which is true when the shift counts whole days.
func shiftsByDays(name string, argumentTypes []sqlmodel.SQLType) bool {
	if len(argumentTypes) < minArgumentsTimeDifference {
		return false
	}
	amount := argumentTypes[1]
	switch name {
	case "date_add", "date_sub":
		return isDayInterval(amount)
	case "adddate", "subdate":
		return isDayInterval(amount) || amount.Category == sqlmodel.TypeCategoryInteger
	case "timestampadd":
		return isDayInterval(argumentTypes[0])
	default:
		return false
	}
}

// clipsTime reports whether a call shifting a TIME clips its result to the TIME range
// rather than giving NULL past it, as ADDTIME and SUBTIME of a TIME by a TIME do on MySQL
// 8.4 and MariaDB.
//
// Takes name (string) which is the lower-cased function name.
// Takes argumentTypes ([]sqlmodel.SQLType) which carries the call's argument types.
//
// Returns bool which is true when the result is NULL only for a NULL argument.
func (r *functionResolver) clipsTime(name string, argumentTypes []sqlmodel.SQLType) bool {
	if r.nullsPastTimeRange || (name != "addtime" && name != "subtime") || len(argumentTypes) < minArgumentsTimeDifference {
		return false
	}
	amount := argumentTypes[1]
	return amount.Category == sqlmodel.TypeCategoryTemporal && amount.Temporal == sqlmodel.TemporalKindTime
}

// resolveUnixTimestamp types UNIX_TIMESTAMP from the argument's fractional-second
// precision.
//
// Whole seconds yield BIGINT, and possible fractional seconds yield DECIMAL. The result
// may be NULL for out-of-range dates.
//
// Takes argumentTypes ([]sqlmodel.SQLType) which carries the actual argument types at the
// call site.
//
// Returns *ast.FunctionResolution which describes the result type, or nil when the call
// has no argument.
// Returns error which is always nil.
func resolveUnixTimestamp(argumentTypes []sqlmodel.SQLType) (*ast.FunctionResolution, error) {
	if len(argumentTypes) < minArgumentsSingleArgumentFunction {
		return nil, nil
	}
	value := argumentTypes[0]
	returnType := sqlmodel.NewSQLType(sqlmodel.TypeCategoryDecimal, "decimal")
	if value.Category == sqlmodel.TypeCategoryTemporal && (value.Precision == nil || *value.Precision == 0) {
		returnType = sqlmodel.NewIntegerType(bigintTypeName, widthBigint, false)
	}
	return &ast.FunctionResolution{
		ReturnType:        returnType,
		NullableBehaviour: sqlmodel.FunctionNullableCalledOnNull,
		NullingArgument:   0,
		DataAccess:        sqlmodel.DataAccessReadOnly,
		IsAggregate:       false,
		ReturnsSet:        false,
		ElementsKnown:     false,
	}, nil
}

// resolveCount returns the BIGINT non-null resolution used by COUNT.
//
// Returns *ast.FunctionResolution which describes the bigint aggregate result.
// Returns error when resolution fails.
func resolveCount() (*ast.FunctionResolution, error) {
	return &ast.FunctionResolution{
		ReturnType:        sqlmodel.NewIntegerType("bigint", widthBigint, false),
		NullableBehaviour: sqlmodel.FunctionNullableNeverNull,
		NullingArgument:   0,
		DataAccess:        sqlmodel.DataAccessReadOnly,
		IsAggregate:       true,
		ReturnsSet:        false,
		ElementsKnown:     false,
	}, nil
}

// promote gives the type MySQL gives two types together, without the hooks.
//
// Takes left (sqlmodel.SQLType) which is the first type.
// Takes right (sqlmodel.SQLType) which is the second type.
//
// Returns sqlmodel.SQLType which is the common type.
func promote(left, right sqlmodel.SQLType) sqlmodel.SQLType {
	return dialectkit.Promote(left, right, promotionLadder...)
}
