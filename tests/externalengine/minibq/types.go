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

package minibq

import (
	"strings"

	"seagull.sh/seagull/sdk/dialect"
	"seagull.sh/seagull/sdk/dialect/dialect_ast"
	"seagull.sh/seagull/sdk/dialect/dialect_kit"
)

const (
	// typeInt64 is the 64-bit integer type.
	typeInt64 = "INT64"

	// typeFloat64 is the 64-bit floating-point type.
	typeFloat64 = "FLOAT64"

	// typeNumeric is the exact decimal type.
	typeNumeric = "NUMERIC"

	// typeString is the text type.
	typeString = "STRING"

	// typeBool is the boolean type.
	typeBool = "BOOL"

	// typeBytes is the binary type.
	typeBytes = "BYTES"

	// typeTimestamp is the point-in-time type, always in UTC.
	typeTimestamp = "TIMESTAMP"

	// integerWidth is the width of INT64 in bits.
	integerWidth = 64
)

var (
	// promotion lists minibq's type promotion rules in precedence order.
	promotion = []dialect_kit.PromotionStep{
		dialect_kit.UnknownGivesWay,
		dialect_kit.WiderWithin(dialect.TypeCategoryInteger, dialect.TypeCategoryFloat),
		dialect_kit.PromoteAcrossNumericCategories,
	}
)

// builtinTypes returns the built-in types by name.
//
// Returns map[string]dialect.SQLType which holds a fresh type per name.
func builtinTypes() map[string]dialect.SQLType {
	return map[string]dialect.SQLType{
		typeInt64:     dialect.NewIntegerType(typeInt64, integerWidth, false),
		typeFloat64:   dialect.NewFloatType(typeFloat64, integerWidth),
		typeNumeric:   dialect.NewSQLType(dialect.TypeCategoryDecimal, typeNumeric),
		typeString:    dialect.NewSQLType(dialect.TypeCategoryText, typeString),
		typeBool:      dialect.NewSQLType(dialect.TypeCategoryBoolean, typeBool),
		typeBytes:     dialect.NewSQLType(dialect.TypeCategoryBinary, typeBytes),
		typeTimestamp: dialect.NewTemporalType(typeTimestamp, dialect.TemporalKindTimestamp, true),
	}
}

// normaliseTypeName turns a type name into its structured type.
//
// Takes name (string) which is the type's name in any case.
//
// Returns dialect.SQLType which is the type, of the unknown category for a name minibq
// does not have.
func normaliseTypeName(name string) dialect.SQLType {
	if known, found := builtinTypes()[strings.ToUpper(name)]; found {
		return known
	}
	return dialect.NewSQLType(dialect.TypeCategoryUnknown, name)
}

// coreTypes returns the types the analyser gives the values it types itself.
//
// Returns dialect_kit.CoreTypes which holds them.
func coreTypes() dialect_kit.CoreTypes {
	types := builtinTypes()
	return dialect_kit.CoreTypes{
		Boolean:  types[typeBool],
		Text:     types[typeString],
		Count:    types[typeInt64],
		JSON:     dialect.NewSQLType(dialect.TypeCategoryUnknown, ""),
		RowCount: types[typeInt64],
		RowID:    types[typeInt64],
		Void:     dialect.NewSQLType(dialect.TypeCategoryUnknown, ""),
	}
}

// functionCatalogue returns the built-in functions, which are LENGTH, UPPER and
// CURRENT_TIMESTAMP.
//
// Returns *dialect_ast.FunctionCatalogue which holds their signatures.
func functionCatalogue() *dialect_ast.FunctionCatalogue {
	types := builtinTypes()
	builder := dialect_kit.NewTypedCatalogueBuilder(types)
	text := dialect_kit.Arg{Name: "value", Type: types[typeString]}
	builder.NullOnNull("LENGTH", builder.Args(text), types[typeInt64])
	builder.NullOnNull("UPPER", builder.Args(text), types[typeString])
	builder.NeverNull("CURRENT_TIMESTAMP", nil, types[typeTimestamp])
	return builder.Catalogue
}

// canImplicitCast reports whether minibq converts one type to another without a cast,
// which it does within a category and from an integer to a floating-point number.
//
// Takes from (dialect.SQLType) which is the source type.
// Takes to (dialect.SQLType) which is the target type.
//
// Returns bool which is true when the conversion is implicit.
func canImplicitCast(from, to dialect.SQLType) bool {
	if from.Category == to.Category || from.Category == dialect.TypeCategoryUnknown {
		return true
	}
	return from.Category == dialect.TypeCategoryInteger && to.Category == dialect.TypeCategoryFloat
}
