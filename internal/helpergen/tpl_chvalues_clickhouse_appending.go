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

package helpergen

import (
	"go/ast"
)

// chvaluesClickhouseAppendingTemplate generates
// internal/emit/internal/chvalues/source/clickhouse_appending.go.
var chvaluesClickhouseAppendingTemplate = Template{
	Declarations: chvaluesClickhouseAppendingDeclarations,
	Path:         "internal/emit/internal/chvalues/source/clickhouse_appending.go",
	Package:      "source",
	Imports: []string{
		"database/sql/driver",
		"encoding",
		"errors",
		"fmt",
		"net",
		"net/netip",
		"reflect",
		"slices",
		"strings",
	},
	Ignored: false,
}

// chvaluesClickhouseAppendingDeclarations builds the declarations of
// clickhouse_appending.go.
//
// Returns []ast.Decl which holds them in source order.
func chvaluesClickhouseAppendingDeclarations() []ast.Decl {
	return []ast.Decl{
		chvaluesClickhouseAppendingErrSglClickHouseAppend(),
		chvaluesClickhouseAppendingSglAppendNativeRow(),
		chvaluesClickhouseAppendingSglAppendNativeShapedRow(),
		chvaluesClickhouseAppendingSglAppendNativeValue(),
		chvaluesClickhouseAppendingSglAppendNativeHolds(),
		chvaluesClickhouseAppendingSglAppendNativeChecked(),
		chvaluesClickhouseAppendingSglAppendNativeDriverMap(),
		chvaluesClickhouseAppendingSglAppendNative(),
		chvaluesClickhouseAppendingSglAppendNativeBasic(),
		chvaluesClickhouseAppendingSglAppendNativeKindType(),
		chvaluesClickhouseAppendingSglAppendNativeAddressKind(),
		chvaluesClickhouseAppendingSglAppendNativeAddress(),
		chvaluesClickhouseAppendingSglAppendNativeType(),
		chvaluesClickhouseAppendingSglAppendNativeTarget(),
		chvaluesClickhouseAppendingSglAppendNativeConverted(),
		chvaluesClickhouseAppendingSglAppendNativeConvertedAt(),
		chvaluesClickhouseAppendingSglAppendNativeContainer(),
		chvaluesClickhouseAppendingSglAppendNativeFieldsChange(),
		chvaluesClickhouseAppendingSglAppendNativeTuple(),
		chvaluesClickhouseAppendingSglAppendNativePointer(),
		chvaluesClickhouseAppendingSglAppendNativeList(),
		chvaluesClickhouseAppendingSglAppendNativeMap(),
		chvaluesClickhouseAppendingSglAppendNativeFields(),
		chvaluesClickhouseAppendingSglAppendNativeItem(),
		chvaluesClickhouseAppendingSglAppendNativeEntry(),
		chvaluesClickhouseAppendingSglAppendNativeFieldName(),
	}
}

// chvaluesClickhouseAppendingErrSglClickHouseAppend builds the errSglClickHouseAppend var
// group declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseAppendingErrSglClickHouseAppend() ast.Decl {
	return group(
		"var",
		value(
			"errSglClickHouseAppend",
			nil,
			calls("errors.New", str("sgl: cannot append the value of ClickHouse parameter")),
		),
		value(
			"sglAppendNativeUnknown",
			nil,
			composite(
				id("sglClickHouseShape"),
				kv(id("names"), id("nil")),
				kv(id("elements"), id("nil")),
				kv(id("digits"), un("-", num("1"))),
				kv(id("kind"), char("'a'")),
				kv(id("checked"), id("false")),
				kv(id("driverMap"), id("false")),
				kv(id("prepared"), id("false")),
			),
		),
	)
}

// chvaluesClickhouseAppendingSglAppendNativeRow builds the sglAppendNativeRow
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseAppendingSglAppendNativeRow() ast.Decl {
	return function(
		"sglAppendNativeRow",
		"func(appendRow func(...any) error, shape string, values ...any) error",
		define("row, err", calls("sglClickHouseParseShape", id("shape"))),
		when(op(id("err"), "!=", id("nil")), ret(id("err"))),
		ret(
			spread(calls("sglAppendNativeShapedRow", id("appendRow"), id("row"), id("shape"), id("values"))),
		),
	)
}

// chvaluesClickhouseAppendingSglAppendNativeShapedRow builds the sglAppendNativeShapedRow
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseAppendingSglAppendNativeShapedRow() ast.Decl {
	return function(
		"sglAppendNativeShapedRow",
		"func(appendRow func(...any) error, row sglClickHouseShape, shape string, values ...any) error",
		when(
			op(
				op(sel("row.kind"), "!=", char("'('")),
				"||",
				op(calls("len", sel("row.elements")), "!=", calls("len", id("values"))),
			),
			ret(
				calls(
					"fmt.Errorf",
					str("%w: %q does not describe a row of %d values"),
					id("errSglClickHouseShape"),
					id("shape"),
					calls("len", id("values")),
				),
			),
		),
		each(
			id("index"),
			id("value"),
			":=",
			id("values"),
			define(
				"converted, failure",
				calls("sglAppendNativeValue", id("value"), index(sel("row.elements"), id("index"))),
			),
			when(
				op(id("failure"), "!=", str("")),
				ret(
					calls(
						"fmt.Errorf",
						str("%w %s: %s"),
						id("errSglClickHouseAppend"),
						index(sel("row.names"), id("index")),
						id("failure"),
					),
				),
			),
			set(index(id("values"), id("index")), id("converted")),
		),
		ret(spread(calls("appendRow", id("values")))),
	)
}

// chvaluesClickhouseAppendingSglAppendNativeValue builds the sglAppendNativeValue
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseAppendingSglAppendNativeValue() ast.Decl {
	return function(
		"sglAppendNativeValue",
		"func(value any, shape sglClickHouseShape) (any, string)",
		when(op(id("value"), "==", id("nil")), ret(id("nil"), str(""))),
		define("source", calls("reflect.TypeOf", id("value"))),
		define("checked, driverMap", sel("shape.checked"), sel("shape.driverMap")),
		when(
			un("!", sel("shape.prepared")),
			set(id("checked"), calls("sglAppendNativeHolds", id("shape"), id("sglAppendNativeChecked"))),
			set(id("driverMap"), calls("sglAppendNativeHolds", id("shape"), id("sglAppendNativeDriverMap"))),
		),
		when(
			op(
				un("!", id("checked")),
				"&&",
				op(calls("sglAppendNativeConverted", id("source"), id("false")), "==", id("source")),
			),
			ret(id("value"), str("")),
		),
		define(
			"converted, changed, failure",
			calls(
				"sglAppendNative",
				calls("reflect.ValueOf", id("value")),
				id("shape"),
				id("driverMap"),
				num("0"),
			),
		),
		when(
			op(op(id("failure"), "!=", str("")), "||", un("!", id("changed"))),
			ret(id("value"), id("failure")),
		),
		ret(calls("converted.Interface"), str("")),
	)
}

// chvaluesClickhouseAppendingSglAppendNativeHolds builds the sglAppendNativeHolds
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseAppendingSglAppendNativeHolds() ast.Decl {
	return function(
		"sglAppendNativeHolds",
		"func(shape sglClickHouseShape, part func(sglClickHouseShape) bool) bool",
		ret(
			op(
				calls("part", id("shape")),
				"||",
				calls(
					"slices.ContainsFunc",
					sel("shape.elements"),
					closure(
						"func(element sglClickHouseShape) bool",
						ret(calls("sglAppendNativeHolds", id("element"), id("part"))),
					),
				),
			),
		),
	)
}

// chvaluesClickhouseAppendingSglAppendNativeChecked builds the sglAppendNativeChecked
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseAppendingSglAppendNativeChecked() ast.Decl {
	return function(
		"sglAppendNativeChecked",
		"func(shape sglClickHouseShape) bool",
		ret(
			op(
				op(op(sel("shape.kind"), "==", char("'4'")), "||", op(sel("shape.kind"), "==", char("'6'"))),
				"||",
				calls("sglAppendNativeDriverMap", id("shape")),
			),
		),
	)
}

// chvaluesClickhouseAppendingSglAppendNativeDriverMap builds the sglAppendNativeDriverMap
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseAppendingSglAppendNativeDriverMap() ast.Decl {
	return function(
		"sglAppendNativeDriverMap",
		"func(shape sglClickHouseShape) bool",
		ret(
			op(
				op(
					op(sel("shape.kind"), "==", char("'{'")),
					"&&",
					op(calls("len", sel("shape.elements")), "==", num("2")),
				),
				"&&",
				calls(
					"sglAppendNativeHolds",
					index(sel("shape.elements"), num("1")),
					closure(
						"func(element sglClickHouseShape) bool",
						ret(
							op(
								op(op(sel("element.kind"), "==", char("'4'")), "||", op(sel("element.kind"), "==", char("'6'"))),
								"||",
								op(sel("element.kind"), "==", char("'('")),
							),
						),
					),
				),
			),
		),
	)
}

// chvaluesClickhouseAppendingSglAppendNative builds the sglAppendNative declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseAppendingSglAppendNative() ast.Decl {
	return function(
		"sglAppendNative",
		"func(value reflect.Value, shape sglClickHouseShape, forms bool, depth int) (reflect.Value, bool, string)",
		when(
			op(id("depth"), ">", id("sglClickHouseMaxDepth")),
			ret(
				id("value"),
				id("false"),
				calls(
					"fmt.Sprintf",
					str("it nests more than %d levels deep or refers to itself"),
					id("sglClickHouseMaxDepth"),
				),
			),
		),
		branch(
			define("kind, isAddress", calls("sglAppendNativeAddressKind", calls("value.Type"), id("shape"))),
			id("isAddress"),
			stmts(ret(calls("sglAppendNativeAddress", id("value"), id("kind"), id("forms")))),
			nil,
		),
		when(
			calls("sglAppendNativeTuple", calls("value.Type")),
			ret(
				calls(
					"sglAppendNativeFields",
					id("value"),
					id("shape"),
					id("forms"),
					op(id("forms"), "||", calls("sglAppendNativeFieldsChange", calls("value.Type"), id("depth"))),
					id("depth"),
				),
			),
		),
		branch(
			define("basic", calls("sglAppendNativeBasic", calls("value.Type"))),
			op(id("basic"), "!=", id("nil")),
			stmts(ret(calls("value.Convert", id("basic")), id("true"), str(""))),
			nil,
		),
		choose(
			nil,
			calls("value.Kind"),
			match(
				exprs(sel("reflect.Interface")),
				when(calls("value.IsNil"), ret(id("value"), id("false"), str(""))),
				ret(
					calls(
						"sglAppendNative",
						calls("value.Elem"),
						id("shape"),
						id("forms"),
						op(id("depth"), "+", num("1")),
					),
				),
			),
			match(
				exprs(sel("reflect.Pointer")),
				ret(calls("sglAppendNativePointer", id("value"), id("shape"), id("forms"), id("depth"))),
			),
			match(
				exprs(sel("reflect.Slice")),
				when(
					op(call(dot(call(dot(calls("value.Type"), "Elem")), "Kind")), "==", sel("reflect.Uint8")),
					ret(id("value"), id("false"), str("")),
				),
				ret(calls("sglAppendNativeList", id("value"), id("shape"), id("forms"), id("depth"))),
			),
			match(
				exprs(sel("reflect.Map")),
				ret(calls("sglAppendNativeMap", id("value"), id("shape"), id("forms"), id("depth"))),
			),
			match(nil, ret(id("value"), id("false"), str(""))),
		),
	)
}

// chvaluesClickhouseAppendingSglAppendNativeBasic builds the sglAppendNativeBasic
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseAppendingSglAppendNativeBasic() ast.Decl {
	return function(
		"sglAppendNativeBasic",
		"func(source reflect.Type) reflect.Type",
		when(
			calls("source.Implements", call(index(sel("reflect.TypeFor"), sel("driver.Valuer")))),
			ret(id("nil")),
		),
		local(single("var", value("basic", typ("reflect.Type")))),
		choose(
			nil,
			calls("source.Kind"),
			match(
				exprs(sel("reflect.String")),
				set(id("basic"), call(index(sel("reflect.TypeFor"), id("string")))),
			),
			match(
				exprs(sel("reflect.Bool")),
				set(id("basic"), call(index(sel("reflect.TypeFor"), id("bool")))),
			),
			match(
				exprs(
					sel("reflect.Int"),
					sel("reflect.Int8"),
					sel("reflect.Int16"),
					sel("reflect.Int32"),
					sel("reflect.Int64"),
					nl(),
					sel("reflect.Uint"),
					sel("reflect.Uint8"),
					sel("reflect.Uint16"),
					sel("reflect.Uint32"),
					sel("reflect.Uint64"),
					nl(),
					sel("reflect.Float32"),
					sel("reflect.Float64"),
				),
				set(id("basic"), calls("sglAppendNativeKindType", calls("source.Kind"))),
			),
			match(
				exprs(sel("reflect.Slice")),
				when(
					op(
						op(call(dot(calls("source.Elem"), "Kind")), "!=", sel("reflect.Uint8")),
						"||",
						calls("source.Implements", call(index(sel("reflect.TypeFor"), sel("encoding.TextMarshaler")))),
					),
					ret(id("nil")),
				),
				set(id("basic"), call(index(sel("reflect.TypeFor"), typ("[]byte")))),
			),
			match(nil, ret(id("nil"))),
		),
		when(op(id("basic"), "==", id("source")), ret(id("nil"))),
		ret(id("basic")),
	)
}

// chvaluesClickhouseAppendingSglAppendNativeKindType builds the sglAppendNativeKindType
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseAppendingSglAppendNativeKindType() ast.Decl {
	return function(
		"sglAppendNativeKindType",
		"func(kind reflect.Kind) reflect.Type",
		choose(
			nil,
			id("kind"),
			match(exprs(sel("reflect.Int")), ret(call(index(sel("reflect.TypeFor"), id("int"))))),
			match(exprs(sel("reflect.Int8")), ret(call(index(sel("reflect.TypeFor"), id("int8"))))),
			match(exprs(sel("reflect.Int16")), ret(call(index(sel("reflect.TypeFor"), id("int16"))))),
			match(exprs(sel("reflect.Int32")), ret(call(index(sel("reflect.TypeFor"), id("int32"))))),
			match(exprs(sel("reflect.Uint")), ret(call(index(sel("reflect.TypeFor"), id("uint"))))),
			match(exprs(sel("reflect.Uint8")), ret(call(index(sel("reflect.TypeFor"), id("uint8"))))),
			match(exprs(sel("reflect.Uint16")), ret(call(index(sel("reflect.TypeFor"), id("uint16"))))),
			match(exprs(sel("reflect.Uint32")), ret(call(index(sel("reflect.TypeFor"), id("uint32"))))),
			match(exprs(sel("reflect.Uint64")), ret(call(index(sel("reflect.TypeFor"), id("uint64"))))),
			match(exprs(sel("reflect.Float32")), ret(call(index(sel("reflect.TypeFor"), id("float32"))))),
			match(exprs(sel("reflect.Float64")), ret(call(index(sel("reflect.TypeFor"), id("float64"))))),
			match(nil, ret(call(index(sel("reflect.TypeFor"), id("int64"))))),
		),
	)
}

// chvaluesClickhouseAppendingSglAppendNativeAddressKind builds the
// sglAppendNativeAddressKind declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseAppendingSglAppendNativeAddressKind() ast.Decl {
	return function(
		"sglAppendNativeAddressKind",
		"func(source reflect.Type, shape sglClickHouseShape) (byte, bool)",
		define(
			"address",
			op(id("source"), "==", call(index(sel("reflect.TypeFor"), sel("netip.Addr")))),
		),
		when(
			op(op(sel("shape.kind"), "==", char("'4'")), "||", op(sel("shape.kind"), "==", char("'6'"))),
			ret(
				sel("shape.kind"),
				op(
					op(
						id("address"),
						"||",
						op(id("source"), "==", call(index(sel("reflect.TypeFor"), sel("net.IP")))),
					),
					"||",
					op(calls("source.Kind"), "==", sel("reflect.String")),
				),
			),
		),
		ret(char("'6'"), id("address")),
	)
}

// chvaluesClickhouseAppendingSglAppendNativeAddress builds the sglAppendNativeAddress
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseAppendingSglAppendNativeAddress() ast.Decl {
	return function(
		"sglAppendNativeAddress",
		"func(value reflect.Value, kind byte, forms bool) (reflect.Value, bool, string)",
		define("read", id("value")),
		when(
			op(calls("value.Kind"), "==", sel("reflect.String")),
			define("parsed, err", calls("netip.ParseAddr", calls("value.String"))),
			when(
				op(id("err"), "!=", id("nil")),
				ret(
					id("value"),
					id("false"),
					calls("fmt.Sprintf", str("%q is not an IP address"), calls("value.String")),
				),
			),
			set(id("read"), calls("reflect.ValueOf", id("parsed"))),
		),
		define("address, _, failure", calls("sglClickHouseAddress", id("read"), id("kind"))),
		choose(
			nil,
			nil,
			match(exprs(op(id("failure"), "!=", str(""))), ret(id("value"), id("false"), id("failure"))),
			match(
				exprs(
					op(
						op(calls("value.Kind"), "==", sel("reflect.String")),
						"&&",
						op(calls("value.Type"), "!=", call(index(sel("reflect.TypeFor"), id("string")))),
					),
				),
				ret(
					calls("value.Convert", call(index(sel("reflect.TypeFor"), id("string")))),
					id("true"),
					str(""),
				),
			),
			match(
				exprs(
					op(
						un("!", id("forms")),
						"||",
						op(calls("value.Type"), "!=", call(index(sel("reflect.TypeFor"), sel("netip.Addr")))),
					),
				),
				ret(id("value"), id("false"), str("")),
			),
			match(
				nil,
				ret(calls("reflect.ValueOf", calls("net.IP", calls("address.AsSlice"))), id("true"), str("")),
			),
		),
	)
}

// chvaluesClickhouseAppendingSglAppendNativeType builds the sglAppendNativeType
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseAppendingSglAppendNativeType() ast.Decl {
	return function(
		"sglAppendNativeType",
		"func(source reflect.Type) reflect.Type",
		ret(calls("sglAppendNativeConverted", id("source"), id("true"))),
	)
}

// chvaluesClickhouseAppendingSglAppendNativeTarget builds the sglAppendNativeTarget
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseAppendingSglAppendNativeTarget() ast.Decl {
	return function(
		"sglAppendNativeTarget",
		"func(source reflect.Type, forms bool) reflect.Type",
		ret(calls("sglAppendNativeConverted", id("source"), id("forms"))),
	)
}

// chvaluesClickhouseAppendingSglAppendNativeConverted builds the sglAppendNativeConverted
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseAppendingSglAppendNativeConverted() ast.Decl {
	return function(
		"sglAppendNativeConverted",
		"func(source reflect.Type, forms bool) reflect.Type",
		ret(calls("sglAppendNativeConvertedAt", id("source"), id("forms"), num("0"))),
	)
}

// chvaluesClickhouseAppendingSglAppendNativeConvertedAt builds the
// sglAppendNativeConvertedAt declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseAppendingSglAppendNativeConvertedAt() ast.Decl {
	return function(
		"sglAppendNativeConvertedAt",
		"func(source reflect.Type, forms bool, depth int) reflect.Type",
		when(op(id("depth"), ">", id("sglClickHouseMaxDepth")), ret(id("source"))),
		when(
			op(
				id("forms"),
				"&&",
				op(id("source"), "==", call(index(sel("reflect.TypeFor"), sel("netip.Addr")))),
			),
			ret(call(index(sel("reflect.TypeFor"), sel("net.IP")))),
		),
		when(
			op(
				calls("sglAppendNativeTuple", id("source")),
				"&&",
				paren(op(id("forms"), "||", calls("sglAppendNativeFieldsChange", id("source"), id("depth")))),
			),
			ret(call(index(sel("reflect.TypeFor"), typ("map[string]any")))),
		),
		branch(
			define("basic", calls("sglAppendNativeBasic", id("source"))),
			op(id("basic"), "!=", id("nil")),
			stmts(ret(id("basic"))),
			nil,
		),
		ret(calls("sglAppendNativeContainer", id("source"), id("forms"), id("depth"))),
	)
}

// chvaluesClickhouseAppendingSglAppendNativeContainer builds the sglAppendNativeContainer
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseAppendingSglAppendNativeContainer() ast.Decl {
	return function(
		"sglAppendNativeContainer",
		"func(source reflect.Type, forms bool, depth int) reflect.Type",
		choose(
			nil,
			calls("source.Kind"),
			match(
				exprs(sel("reflect.Pointer")),
				branch(
					define(
						"element",
						calls(
							"sglAppendNativeConvertedAt",
							calls("source.Elem"),
							id("forms"),
							op(id("depth"), "+", num("1")),
						),
					),
					op(id("element"), "!=", calls("source.Elem")),
					stmts(ret(calls("reflect.PointerTo", id("element")))),
					nil,
				),
			),
			match(
				exprs(sel("reflect.Slice")),
				branch(
					define(
						"element",
						calls(
							"sglAppendNativeConvertedAt",
							calls("source.Elem"),
							id("forms"),
							op(id("depth"), "+", num("1")),
						),
					),
					op(id("element"), "!=", calls("source.Elem")),
					stmts(ret(calls("reflect.SliceOf", id("element")))),
					nil,
				),
			),
			match(
				exprs(sel("reflect.Map")),
				define("key", calls("source.Key")),
				branch(
					define("basic", calls("sglAppendNativeBasic", id("key"))),
					op(id("basic"), "!=", id("nil")),
					stmts(set(id("key"), id("basic"))),
					nil,
				),
				branch(
					define(
						"element",
						calls(
							"sglAppendNativeConvertedAt",
							calls("source.Elem"),
							id("forms"),
							op(id("depth"), "+", num("1")),
						),
					),
					op(
						op(id("element"), "!=", calls("source.Elem")),
						"||",
						op(id("key"), "!=", calls("source.Key")),
					),
					stmts(ret(calls("reflect.MapOf", id("key"), id("element")))),
					nil,
				),
			),
			match(nil),
		),
		ret(id("source")),
	)
}

// chvaluesClickhouseAppendingSglAppendNativeFieldsChange builds the
// sglAppendNativeFieldsChange declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseAppendingSglAppendNativeFieldsChange() ast.Decl {
	return function(
		"sglAppendNativeFieldsChange",
		"func(source reflect.Type, depth int) bool",
		each(
			id("field"),
			nil,
			":=",
			calls("source.Fields"),
			branch(
				define("_, kept", calls("sglAppendNativeFieldName", id("field"))),
				op(
					id("kept"),
					"&&",
					op(
						calls(
							"sglAppendNativeConvertedAt",
							sel("field.Type"),
							id("false"),
							op(id("depth"), "+", num("1")),
						),
						"!=",
						sel("field.Type"),
					),
				),
				stmts(ret(id("true"))),
				nil,
			),
		),
		ret(id("false")),
	)
}

// chvaluesClickhouseAppendingSglAppendNativeTuple builds the sglAppendNativeTuple
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseAppendingSglAppendNativeTuple() ast.Decl {
	return function(
		"sglAppendNativeTuple",
		"func(source reflect.Type) bool",
		define("valuer", call(index(sel("reflect.TypeFor"), sel("driver.Valuer")))),
		when(
			op(
				op(
					op(calls("source.Kind"), "!=", sel("reflect.Struct")),
					"||",
					calls("source.Implements", id("valuer")),
				),
				"||",
				call(dot(calls("reflect.PointerTo", id("source")), "Implements"), id("valuer")),
			),
			ret(id("false")),
		),
		ret(
			calls(
				"slices.ContainsFunc",
				calls("reflect.VisibleFields", id("source")),
				closure("func(field reflect.StructField) bool", ret(calls("field.IsExported"))),
			),
		),
	)
}

// chvaluesClickhouseAppendingSglAppendNativePointer builds the sglAppendNativePointer
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseAppendingSglAppendNativePointer() ast.Decl {
	return function(
		"sglAppendNativePointer",
		"func(value reflect.Value, shape sglClickHouseShape, forms bool, depth int) (reflect.Value, bool, string)",
		define("target", calls("sglAppendNativeTarget", calls("value.Type"), id("forms"))),
		when(
			calls("value.IsNil"),
			ret(calls("reflect.Zero", id("target")), op(id("target"), "!=", calls("value.Type")), str("")),
		),
		define(
			"element, changed, failure",
			calls(
				"sglAppendNative",
				calls("value.Elem"),
				id("shape"),
				id("forms"),
				op(id("depth"), "+", num("1")),
			),
		),
		when(
			op(op(id("failure"), "!=", str("")), "||", un("!", id("changed"))),
			ret(id("value"), id("false"), id("failure")),
		),
		define("pointer", calls("reflect.New", calls("target.Elem"))),
		do(call(dot(calls("pointer.Elem"), "Set"), id("element"))),
		ret(id("pointer"), id("true"), str("")),
	)
}
