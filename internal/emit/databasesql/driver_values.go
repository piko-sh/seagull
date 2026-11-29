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

package databasesql

import (
	"go/ast"
	"slices"
	"strings"

	"piko.sh/goastutil"

	"seagull.sh/seagull/internal/gogen"
	"seagull.sh/seagull/internal/gomodel"
	"seagull.sh/seagull/internal/sqlmodel"
)

const (
	// suffixDriverValue is the helper-prefix suffix of the driver-value wrapper type.
	suffixDriverValue = "DriverValue"

	// identWrappedValue is the wrapper's field holding the parameter.
	identWrappedValue = "value"

	// suffixDriverUnsigned is the helper-prefix suffix of the wrapper keeping a wide
	// unsigned integer exact.
	suffixDriverUnsigned = "DriverUnsigned"

	// suffixDriverText is the helper-prefix suffix of the driver-text wrapper type.
	suffixDriverText = "DriverText"

	// suffixDriverBinary is the helper-prefix suffix of the driver-binary wrapper type.
	suffixDriverBinary = "DriverBinary"

	// suffixDriverDecimal is the helper-prefix suffix of the driver-decimal wrapper type.
	suffixDriverDecimal = "DriverDecimalValue"

	// suffixScanOverride is the helper-prefix suffix of the override scan adapter.
	suffixScanOverride = "ScanOverride"

	// suffixScanOverrideJSON is the helper-prefix suffix of the scan adapter decoding a JSON
	// column's document into the Go type an override chose.
	suffixScanOverrideJSON = "ScanOverrideJSON"

	// suffixDriverJSON is the helper-prefix suffix of the wrapper binding a JSON parameter
	// as the document it encodes to.
	suffixDriverJSON = "DriverJSON"

	// driverCompositeHelperFile is the generated file holding the driver-composite
	// conversion.
	driverCompositeHelperFile = "driver_composites.go"

	// suffixDriverComposite is the helper-prefix suffix of the driver-composite conversion.
	suffixDriverComposite = "DriverComposite"

	// suffixScanDriverComposite is the helper-prefix suffix of the driver-composite scan
	// adapter.
	suffixScanDriverComposite = "ScanDriverComposite"

	// suffixDriverInferredList is the helper-prefix suffix of the list-inference wrapper.
	suffixDriverInferredList = "DriverInferredList"

	// byteWidth is the width in bits of an integer whose Go slice database/sql takes for
	// bytes.
	byteWidth = 8
)

// decomposedDecimals lists the decimal types whose pointer database/sql hands a driver as
// it is, because the pointer has a Decompose method, which database/sql takes for a value
// the driver binds itself, though only pgx does.
//
// apd's Decimal is the default decimal slot's type.
var decomposedDecimals = []gomodel.GoType{
	{Composite: nil, Package: "github.com/cockroachdb/apd/v3", Name: "Decimal"},
}

// bindsAsDriverDecimal reports decimal parameters that need a driver.Valuer wrapper. It
// wraps optional or pointer-held decomposable decimals when the driver cannot bind them
// itself, so nil binds NULL.
//
// Takes profile (*driverProfile) which is the driver's profile.
// Takes parameter (*sqlmodel.QueryParameter) which is the parameter.
// Takes types (gomodel.GoTypeResolver) which maps the request's SQL types.
//
// Returns bool which is true when the parameter is wrapped.
func bindsAsDriverDecimal(profile *driverProfile, parameter *sqlmodel.QueryParameter, types gomodel.GoTypeResolver) bool {
	switch {
	case profile.bindsDecomposedDecimals || parameter.IsSlice:
		return false
	case parameter.IsOptional:
		return decomposesItself(gogen.ChosenGoType(types, gomodel.ParameterOverride(types, parameter), parameter.SQLType, false))
	case parameter.Nullable:
		bound := gogen.ChosenGoType(types, gomodel.ParameterOverride(types, parameter), parameter.SQLType, true)
		return strings.HasPrefix(bound.Name, "*") && decomposesItself(bound)
	default:
		return false
	}
}

// decomposesItself reports whether a Go type, or the type a pointer type points to, is
// one of decomposedDecimals.
//
// Takes goType (gomodel.GoType) which is the Go type.
//
// Returns bool which is true for a listed decimal type or a pointer to one.
func decomposesItself(goType gomodel.GoType) bool {
	return goType.Composite == nil && slices.ContainsFunc(decomposedDecimals, func(decimal gomodel.GoType) bool {
		return goType.Package == decimal.Package && strings.TrimPrefix(goType.Name, "*") == decimal.Name
	})
}

// bindsThroughValuer reports whether a parameter is one the driver's profile hands over
// through the driver-value wrapper. Such a parameter is a JSON value on a driver that
// binds a named slice type as it is rather than through its driver.Valuer.
//
// Takes profile (*driverProfile) which is the driver's profile.
// Takes parameter (*sqlmodel.QueryParameter) which is the parameter.
//
// Returns bool which is true when the parameter is wrapped.
func bindsThroughValuer(profile *driverProfile, parameter *sqlmodel.QueryParameter) bool {
	if !profile.bindsJSONThroughValuer || parameter.IsSlice {
		return false
	}
	category := parameter.SQLType.Category
	return category == sqlmodel.TypeCategoryJSON || category == sqlmodel.TypeCategoryUnion
}

// bindsAsJSONDocument reports a JSON parameter the driver-JSON wrapper binds as the
// document it encodes to, as gogen.EncodesJSONDocument says.
//
// Takes parameter (*sqlmodel.QueryParameter) which is the parameter.
// Takes types (gomodel.GoTypeResolver) which maps the request's SQL types.
//
// Returns bool which is true when the parameter is wrapped.
func bindsAsJSONDocument(parameter *sqlmodel.QueryParameter, types gomodel.GoTypeResolver) bool {
	return gogen.EncodesJSONDocument(types, parameter)
}

// bindsAsDriverComposite reports parameters requiring conversion to the driver's
// composite forms.
//
// This covers driver-specific Maps and Structs, nullable lists, JSON list elements and
// selected defined-type overrides.
//
// Takes profile (*driverProfile) which is the driver's profile.
// Takes parameter (*sqlmodel.QueryParameter) which is the parameter.
// Takes types (gomodel.GoTypeResolver) which maps the request's SQL types.
//
// Returns bool which is true when the parameter is converted.
func bindsAsDriverComposite(profile *driverProfile, parameter *sqlmodel.QueryParameter, types gomodel.GoTypeResolver) bool {
	if parameter.IsSlice {
		return false
	}
	nullableList := parameter.Nullable && parameter.SQLType.Category == sqlmodel.TypeCategoryArray
	if profile.bindsCompositesAsDriverValues && holdsMapOrStruct(&parameter.SQLType) || profile.bindsNilSlicesAsEmpty && nullableList {
		return true
	}
	if profile.bindsJSONThroughValuer && listsJSON(&parameter.SQLType) {
		return true
	}
	return profile.bindsDefinedTypesAsIs && slices.Contains(convertedOverrides, parameter.SQLType.Category) &&
		gogen.OverrideChosen(types, gomodel.ParameterOverride(types, parameter), parameter.SQLType) &&
		!gogen.PredeclaredGoType(gogen.ChosenGoType(types, gomodel.ParameterOverride(types, parameter), parameter.SQLType, parameter.Nullable))
}

// bindsAsDriverText reports overridden text or JSON parameters requiring a text wrapper.
//
// The wrapper converts byte-backed values, including json.RawMessage, to text before
// binding. A slice parameter's elements are wrapped one by one through BindElement.
//
// Takes profile (*driverProfile) which is the driver's profile.
// Takes parameter (*sqlmodel.QueryParameter) which is the parameter.
// Takes types (gomodel.GoTypeResolver) which maps the request's SQL types.
//
// Returns bool which is true when the parameter is wrapped.
func bindsAsDriverText(profile *driverProfile, parameter *sqlmodel.QueryParameter, types gomodel.GoTypeResolver) bool {
	return !parameter.IsSlice && overrideBindsAsText(profile, parameter, types)
}

// overrideBindsAsText reports a text or JSON value whose Go type an override chose, which
// a driver binding bytes as binary would otherwise bind as binary.
//
// Takes profile (*driverProfile) which is the driver's profile.
// Takes parameter (*sqlmodel.QueryParameter) which is the parameter, or the slice whose
// elements are bound.
// Takes types (gomodel.GoTypeResolver) which maps the request's SQL types.
//
// Returns bool which is true when the value, or each element, needs the text wrapper.
func overrideBindsAsText(profile *driverProfile, parameter *sqlmodel.QueryParameter, types gomodel.GoTypeResolver) bool {
	category := parameter.SQLType.Category
	if !profile.bindsBytesAsBinary || category != sqlmodel.TypeCategoryText && category != sqlmodel.TypeCategoryJSON {
		return false
	}
	if !gogen.OverrideChosen(types, gomodel.ParameterOverride(types, parameter), parameter.SQLType) {
		return false
	}
	goType := gogen.ChosenGoType(types, gomodel.ParameterOverride(types, parameter), parameter.SQLType, parameter.Nullable)
	return !gogen.PredeclaredGoType(goType) || holdsBytes(goType)
}

// bindsAsDriverBinary reports a binary parameter whose Go type an override chose, which
// the driver-binary wrapper binds as the bytes the value marshals itself to. A type of
// Go's own binds as it is, and so does a parameter a driver binding named values formats
// itself.
//
// Takes profile (*driverProfile) which is the driver's profile.
// Takes parameter (*sqlmodel.QueryParameter) which is the parameter.
// Takes types (gomodel.GoTypeResolver) which maps the request's SQL types.
//
// Returns bool which is true when the parameter is wrapped.
func bindsAsDriverBinary(profile *driverProfile, parameter *sqlmodel.QueryParameter, types gomodel.GoTypeResolver) bool {
	if bindsNullableBinary(profile, parameter) {
		return true
	}
	if profile.bindsNamedValues || parameter.IsSlice || parameter.SQLType.Category != sqlmodel.TypeCategoryBinary {
		return false
	}
	return gogen.OverrideChosen(types, gomodel.ParameterOverride(types, parameter), parameter.SQLType) &&
		!gogen.PredeclaredGoType(gogen.ChosenGoType(types, gomodel.ParameterOverride(types, parameter), parameter.SQLType, parameter.Nullable))
}

// holdsBytes reports whether a predeclared Go type is a byte slice or a pointer to one.
//
// Takes goType (gomodel.GoType) which is the Go type.
//
// Returns bool which is true for []byte and *[]byte.
func holdsBytes(goType gomodel.GoType) bool {
	name := strings.TrimPrefix(goType.Name, "*")
	return name == "[]byte" || name == "[]uint8"
}

// holdsMapOrStruct reports whether a type is a MAP or a STRUCT, or a list whose elements,
// at any depth, are.
//
// Takes sqlType (*sqlmodel.SQLType) which is the type.
//
// Returns bool which is true when the SQL type contains a MAP or a STRUCT.
func holdsMapOrStruct(sqlType *sqlmodel.SQLType) bool {
	switch sqlType.Category {
	case sqlmodel.TypeCategoryMap, sqlmodel.TypeCategoryStruct:
		return true
	case sqlmodel.TypeCategoryArray:
		return sqlType.ElementType != nil && holdsMapOrStruct(sqlType.ElementType)
	default:
		return false
	}
}

// listsJSON reports whether a type is a list whose elements, at any depth, are JSON
// values or unions, which the generated code holds in its JSON type.
//
// Takes sqlType (*sqlmodel.SQLType) which is the type.
//
// Returns bool which is true when the type is a list of JSON values.
func listsJSON(sqlType *sqlmodel.SQLType) bool {
	if sqlType.Category != sqlmodel.TypeCategoryArray || sqlType.ElementType == nil {
		return false
	}
	switch element := sqlType.ElementType; element.Category {
	case sqlmodel.TypeCategoryJSON, sqlmodel.TypeCategoryUnion:
		return true
	default:
		return listsJSON(element)
	}
}

// bindsAsInferredList reports list parameters needing element conversion and type
// inference. These include nested lists of unsupported elements and uint8 lists that the
// driver would otherwise bind as binary data.
//
// Takes profile (*driverProfile) which is the driver's profile.
// Takes parameter (*sqlmodel.QueryParameter) which is the parameter.
//
// Returns bool which is true when the parameter is wrapped.
func bindsAsInferredList(profile *driverProfile, parameter *sqlmodel.QueryParameter) bool {
	if profile.buildsElement == nil || parameter.IsSlice || parameter.SQLType.Category != sqlmodel.TypeCategoryArray ||
		parameter.SQLType.ElementType == nil {
		return false
	}
	if profile.bindsBytesAsBinary && holdsByteIntegers(parameter.SQLType.ElementType) {
		return true
	}
	leaf := listLeaf(&parameter.SQLType)
	return leaf != nil && !profile.buildsElement(leaf)
}

// holdsByteIntegers reports whether a type is an unsigned 8-bit integer, which a Go
// []uint8 holds.
//
// Takes sqlType (*sqlmodel.SQLType) which is the type.
//
// Returns bool which is true for an unsigned 8-bit integer.
func holdsByteIntegers(sqlType *sqlmodel.SQLType) bool {
	return sqlType.Category == sqlmodel.TypeCategoryInteger && sqlType.Unsigned && sqlType.Width == byteWidth
}

// listLeaf returns the type of the elements a list holds through lists alone. That is its
// element type, or, for a list of lists, the innermost list's.
//
// Takes sqlType (*sqlmodel.SQLType) which is the list's type.
//
// Returns *sqlmodel.SQLType which is the elements' type, or nil when the walk ends
// without one.
func listLeaf(sqlType *sqlmodel.SQLType) *sqlmodel.SQLType {
	element := sqlType.ElementType
	for depth := 0; element != nil && element.Category == sqlmodel.TypeCategoryArray; depth++ {
		if depth >= sqlmodel.MaxTypeDepth {
			return nil
		}
		element = element.ElementType
	}
	return element
}

// wrappedAccess wraps a parameter access in one of the generated wrapper types, as
// `sglDriverText{value: access}`.
//
// Takes vocabulary (gogen.Vocabulary) which names the wrapper.
// Takes suffix (string) which is the wrapper's helper-prefix suffix.
// Takes access (ast.Expr) which reads the parameter.
//
// Returns ast.Expr which is the wrapped access.
func wrappedAccess(vocabulary gogen.Vocabulary, suffix string, access ast.Expr) ast.Expr {
	return &ast.CompositeLit{
		Type: goastutil.CachedIdent(vocabulary.Helper(suffix)),
		Elts: []ast.Expr{&ast.KeyValueExpr{Key: goastutil.CachedIdent(identWrappedValue), Value: access}},
	}
}

// calledAccess passes a parameter access to one of the generated conversions, as
// `sglDriverComposite(access)`.
//
// Takes vocabulary (gogen.Vocabulary) which names the conversion.
// Takes suffix (string) which is the conversion's helper-prefix suffix.
// Takes access (ast.Expr) which reads the parameter.
//
// Returns ast.Expr which is the converted access.
func calledAccess(vocabulary gogen.Vocabulary, suffix string, access ast.Expr) ast.Expr {
	return goastutil.CallExpr(goastutil.CachedIdent(vocabulary.Helper(suffix)), access)
}

// bindsNullableBinary selects byte slices whose driver loses their NULL state.
//
// Takes profile (*driverProfile) which describes native slice binding.
// Takes parameter (*sqlmodel.QueryParameter) which supplies the binary type and shape.
//
// Returns bool which includes nullable, optional and expanded binary parameters.
func bindsNullableBinary(profile *driverProfile, parameter *sqlmodel.QueryParameter) bool {
	return profile.bindsNilSlicesAsEmpty && parameter.SQLType.Category == sqlmodel.TypeCategoryBinary &&
		(parameter.Nullable || parameter.IsOptional || parameter.IsSlice)
}
