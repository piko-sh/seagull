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

package chvalues

import (
	"fmt"
	"go/ast"
	"reflect"
	"strconv"
	"strings"

	"piko.sh/goastutil"

	shapesource "seagull.sh/seagull/internal/emit/internal/chvalues/source"
	"seagull.sh/seagull/internal/gogen"
	"seagull.sh/seagull/internal/gogen/goast"
	"seagull.sh/seagull/internal/gogen/helpers"
	"seagull.sh/seagull/internal/gomodel"
	"seagull.sh/seagull/internal/sqlmodel"
)

// Shapes holds the encoded descriptors of one generated ClickHouse table in ordinal
// order. Files only reference entries, while the package compiles the collected keys.
type Shapes []string

// BindShape binds a named parameter using a descriptor compiled into the generated
// package.
//
// Takes vocabulary (helpers.Vocabulary) which names the generated helper identifiers.
// Takes tables (*gogen.TableReferences) which records the query's lookup table
// references.
// Takes access (ast.Expr) which reads the parameter value.
// Takes parameter (*sqlmodel.QueryParameter) which describes the parameter's SQL type.
// Takes resolver (gomodel.GoTypeResolver) which maps its concrete Go type.
//
// Returns ast.Expr which calls the generated value formatter with a compiled descriptor.
func BindShape(vocabulary helpers.Vocabulary, tables *gogen.TableReferences, access ast.Expr, parameter *sqlmodel.QueryParameter, resolver gomodel.GoTypeResolver) ast.Expr {
	if holdsFloatValue(&parameter.SQLType) {
		return bindFloat(vocabulary, tables, access, parameter, resolver, true)
	}
	return goastutil.CallExpr(goastutil.CachedIdent(vocabulary.Helper("ClickHouseShapedValue")),
		access, tables.Index(vocabulary.Helper("ClickHouseShapes"), ParameterShape(parameter)))
}

// nullablePrimitive binds a known nullable scalar through its concrete Go representation.
//
// Takes vocabulary (helpers.Vocabulary) which names the generated helpers.
// Takes access (ast.Expr) which reads the argument.
// Takes parameter (*sqlmodel.QueryParameter) which describes the SQL parameter.
// Takes resolver (gomodel.GoTypeResolver) which resolves SQL types to Go types.
//
// Returns ast.Expr which binds the nullable value, or is nil when its type needs another
// writer.
func nullablePrimitive(vocabulary helpers.Vocabulary, access ast.Expr, parameter *sqlmodel.QueryParameter, resolver gomodel.GoTypeResolver) ast.Expr {
	if !parameter.Nullable || parameter.IsOptional || parameter.IsSlice || parameter.Kind == sqlmodel.ParameterDirectiveSortable ||
		resolver == nil || gomodel.ParameterOverride(resolver, parameter) != nil {
		return nil
	}
	target := goast.ResolveGoType(parameter.SQLType, true, resolver)
	if gomodel.IsNullValue(target) && target.Name == "" {
		target = target.Composite.Arguments[0]
		access = goastutil.CallExpr(goastutil.SelectorExprFrom(access, "Ptr"))
	} else {
		var pointer bool
		target.Name, pointer = strings.CutPrefix(target.Name, "*")
		if !pointer {
			return nil
		}
	}
	writer, _ := primitiveWriters(parameter.SQLType.Category, gogen.BuiltinKind(target))
	if writer == "" {
		return nil
	}
	return goastutil.CallExpr(goastutil.CachedIdent(vocabulary.Helper("ClickHouseOptionalValue")),
		access, goastutil.CachedIdent(vocabulary.Helper(writer)))
}

// typedWriter selects a primitive formatter for the mapped Go parameter type.
//
// Takes parameter (*sqlmodel.QueryParameter) which describes the SQL parameter.
// Takes resolver (gomodel.GoTypeResolver) which resolves SQL types to Go types.
//
// Returns string which names the writer, or is empty when no typed writer applies.
// Returns bool which reports whether the writer appends one array element.
func typedWriter(parameter *sqlmodel.QueryParameter, resolver gomodel.GoTypeResolver) (string, bool) {
	if parameter.Nullable || parameter.IsOptional || parameter.Kind == sqlmodel.ParameterDirectiveSortable || resolver == nil || gomodel.ParameterOverride(resolver, parameter) != nil {
		return "", false
	}
	sqlType := &parameter.SQLType
	goType := goast.ResolveGoType(*sqlType, false, resolver)
	if parameter.IsPaginationBound() {
		goType = gomodel.GoType{Composite: nil, Package: "", Name: "int"}
	}
	if goType.Package != "" || goType.Composite != nil {
		return "", false
	}
	name, list := goType.Name, parameter.IsSlice
	if sqlType.Category == sqlmodel.TypeCategoryArray {
		var sliced bool
		name, sliced = strings.CutPrefix(name, "[]")
		if list || !sliced || sqlType.ElementType == nil || sqlType.ElementType.Nullable {
			return "", false
		}
		sqlType, list = sqlType.ElementType, true
	}
	goType.Name = name
	scalar, element := primitiveWriters(sqlType.Category, gogen.BuiltinKind(goType))
	if list {
		return element, element != ""
	}
	return scalar, false
}

// primitiveWriters pairs supported SQL categories with their concrete Go scalar.
//
// Takes category (sqlmodel.SQLTypeCategory) which is the column's SQL category.
// Takes kind (reflect.Kind) which is the Go scalar's kind.
//
// Returns scalar (string) which names the scalar value helper, or empty when the pair is
// unsupported.
// Returns element (string) which names the list append helper, or empty when the pair is
// unsupported.
func primitiveWriters(category sqlmodel.SQLTypeCategory, kind reflect.Kind) (scalar, element string) {
	switch kind {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if category == sqlmodel.TypeCategoryInteger {
			return "ClickHouseSignedValue", "ClickHouseAppendSigned"
		}
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		if category == sqlmodel.TypeCategoryInteger {
			return "ClickHouseUnsignedValue", "ClickHouseAppendUnsigned"
		}
	case reflect.Bool:
		if category == sqlmodel.TypeCategoryBoolean {
			return "ClickHouseBoolValue", "ClickHouseAppendBool"
		}
	case reflect.String:
		if category == sqlmodel.TypeCategoryText || category == sqlmodel.TypeCategoryUUID {
			return "ClickHouseTextValue", "ClickHouseAppendText"
		}
	default:
		return "", ""
	}
	return "", ""
}

// AppendShapedRow checks and converts a native row using its generated descriptor.
//
// Takes vocabulary (helpers.Vocabulary) which names the generated helper identifiers.
// Takes tables (*gogen.TableReferences) which records the query's lookup table
// references.
// Takes appendRow (ast.Expr) which is the native batch append method.
// Takes parameters ([]*sqlmodel.QueryParameter) which describes each row value in order.
// Takes values ([]ast.Expr) which reads the row values in append order.
//
// Returns ast.Expr which calls the generated row adapter with its compiled descriptor.
func AppendShapedRow(vocabulary helpers.Vocabulary, tables *gogen.TableReferences, appendRow ast.Expr, parameters []*sqlmodel.QueryParameter, values []ast.Expr) ast.Expr {
	shape := rowShape(parameters)
	arguments := append([]ast.Expr{appendRow, tables.Index(vocabulary.Helper("ClickHouseShapes"), shape), goastutil.StrLit(shape)}, values...)
	return goastutil.CallExpr(goastutil.CachedIdent(vocabulary.Helper("AppendNativeShapedRow")), arguments...)
}

// code writes the descriptors as composite literals, so none are parsed at runtime.
//
// Takes vocabulary (helpers.Vocabulary) which names the generated helper identifiers.
//
// Returns helpers.Code which declares the collected shape descriptors.
// Returns error when a collected shape could not be parsed.
func (shapes Shapes) code(vocabulary helpers.Vocabulary) (helpers.Code, error) {
	var text strings.Builder
	text.WriteString("[]" + vocabulary.Helper("ClickHouseShape") + "{")
	for _, key := range shapes {
		description, err := shapesource.DescribeShape(key)
		if err != nil {
			return helpers.Code{}, fmt.Errorf("compiling ClickHouse shape: %w", err)
		}
		writeShape(&text, description, vocabulary)
		text.WriteByte(',')
	}
	text.WriteByte('}')
	return helpers.Code{Text: text.String(), Imports: nil}, nil
}

// writeShape appends a descriptor and its children as Go composite literals.
//
// Takes text (*strings.Builder) which receives the Go composite literal.
// Takes shape (shapesource.ShapeDescription) which is the compiled descriptor to write.
// Takes vocabulary (helpers.Vocabulary) which names the generated helper identifiers.
func writeShape(text *strings.Builder, shape shapesource.ShapeDescription, vocabulary helpers.Vocabulary) {
	fmt.Fprintf(text, "{kind:%d,digits:%d,prepared:true,checked:%t,driverMap:%t,names:[]string{", shape.Kind, shape.Digits, shape.Checked, shape.DriverMap)
	for _, name := range shape.Names {
		text.WriteString(strconv.Quote(name))
		text.WriteByte(',')
	}
	text.WriteString("},elements:[]" + vocabulary.Helper("ClickHouseShape") + "{")
	for _, element := range shape.Elements {
		writeShape(text, element, vocabulary)
		text.WriteByte(',')
	}
	text.WriteString("}}")
}
