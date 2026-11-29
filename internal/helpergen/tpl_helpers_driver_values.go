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

// helpersDriverValuesTemplate generates internal/gogen/helpers/source/driver_values.go.
var helpersDriverValuesTemplate = Template{
	Declarations: helpersDriverValuesDeclarations,
	Path:         "internal/gogen/helpers/source/driver_values.go",
	Package:      "source",
	Imports: []string{
		"database/sql/driver",
		"encoding",
		"errors",
		"math",
		"reflect",
		"strconv",
		"strings",
	},
	Ignored: false,
}

// helpersDriverValuesDeclarations builds the declarations of driver_values.go.
//
// Returns []ast.Decl which holds them in source order.
func helpersDriverValuesDeclarations() []ast.Decl {
	return []ast.Decl{
		helpersDriverValuesSglBinaryPointerBound(),
		helpersDriverValuesSglUnsignedDecimalBase(),
		helpersDriverValuesSglNativeBinary(),
		helpersDriverValuesSglFloat32Type(),
		helpersDriverValuesSglFloat32Constructor(),
		helpersDriverValuesSglDriverValue(),
		helpersDriverValuesSglDriverValueValue(),
		helpersDriverValuesSglDriverText(),
		helpersDriverValuesSglDriverTextValue(),
		helpersDriverValuesSglDriverBinary(),
		helpersDriverValuesSglDriverBinaryValue(),
		helpersDriverValuesSglDriverJSON(),
		helpersDriverValuesSglDriverJSONValue(),
		helpersDriverValuesSglDriverDecimalValue(),
		helpersDriverValuesSglDriverDecimalValueValue(),
		helpersDriverValuesSglDriverUnsigned(),
		helpersDriverValuesSglDriverUnsignedValue(),
		helpersDriverValuesSglDriverNullValue(),
		helpersDriverValuesSglUnsignedArguments(),
		helpersDriverValuesSglUnsignedScalar(),
		helpersDriverValuesSglBinaryArguments(),
		helpersDriverValuesSglNilBinary(),
		helpersDriverValuesSglDriverFloat32(),
		helpersDriverValuesSglDriverNullFloat32(),
		helpersDriverValuesSglDriverBindFloat32(),
	}
}

// helpersDriverValuesSglBinaryPointerBound builds the sglBinaryPointerBound declaration.
//
// Returns ast.Decl which declares it.
func helpersDriverValuesSglBinaryPointerBound() ast.Decl {
	return directed(
		single("const", value("sglBinaryPointerBound", nil, num("32"))),
		"when binaryArguments",
	)
}

// helpersDriverValuesSglUnsignedDecimalBase builds the sglUnsignedDecimalBase
// declaration.
//
// Returns ast.Decl which declares it.
func helpersDriverValuesSglUnsignedDecimalBase() ast.Decl {
	return directed(single("const", value("sglUnsignedDecimalBase", nil, num("10"))), "when unsigned")
}

// helpersDriverValuesSglNativeBinary builds the sglNativeBinary declaration.
//
// Returns ast.Decl which declares it.
func helpersDriverValuesSglNativeBinary() ast.Decl {
	return directed(single("const", value("sglNativeBinary", nil, id("false"))), "inline nativeBinary")
}

// helpersDriverValuesSglFloat32Type builds the sglFloat32Type declaration.
//
// Returns ast.Decl which declares it.
func helpersDriverValuesSglFloat32Type() ast.Decl {
	return directed(
		single("const", value("sglFloat32Type", nil, num("0"))),
		"when float32",
		"inline float32Type",
	)
}

// helpersDriverValuesSglFloat32Constructor builds the sglFloat32Constructor declaration.
//
// Returns ast.Decl which declares it.
func helpersDriverValuesSglFloat32Constructor() ast.Decl {
	return directed(
		single(
			"var",
			value(
				"sglFloat32Constructor",
				nil,
				inline(closure("func(value any, _ int) any", ret(id("value")))),
			),
		),
		"when float32",
		"inline float32Constructor",
	)
}

// helpersDriverValuesSglDriverValue builds the sglDriverValue declaration.
//
// Returns ast.Decl which declares it.
func helpersDriverValuesSglDriverValue() ast.Decl {
	return directed(
		single("type", named("sglDriverValue", "", structure(field("value", id("any"))))),
		"when value",
	)
}

// helpersDriverValuesSglDriverValueValue builds the sglDriverValue.Value declaration.
//
// Returns ast.Decl which declares it.
func helpersDriverValuesSglDriverValueValue() ast.Decl {
	return directed(
		method(
			"wrapped sglDriverValue",
			"Value",
			"func() (driver.Value, error)",
			ret(calls("driver.DefaultParameterConverter.ConvertValue", sel("wrapped.value"))),
		),
		"when value",
	)
}

// helpersDriverValuesSglDriverText builds the sglDriverText declaration.
//
// Returns ast.Decl which declares it.
func helpersDriverValuesSglDriverText() ast.Decl {
	return directed(
		single("type", named("sglDriverText", "", structure(field("value", id("any"))))),
		"when text",
	)
}

// helpersDriverValuesSglDriverTextValue builds the sglDriverText.Value declaration.
//
// Returns ast.Decl which declares it.
func helpersDriverValuesSglDriverTextValue() ast.Decl {
	return directed(
		method(
			"wrapped sglDriverText",
			"Value",
			"func() (driver.Value, error)",
			define(
				"converted, err",
				calls("driver.DefaultParameterConverter.ConvertValue", sel("wrapped.value")),
			),
			branch(
				define("text, isBytes", assert(id("converted"), typ("[]byte"))),
				op(id("isBytes"), "&&", op(id("err"), "==", id("nil"))),
				stmts(ret(calls("string", id("text")), id("nil"))),
				nil,
			),
			ret(id("converted"), id("err")),
		),
		"when text",
	)
}

// helpersDriverValuesSglDriverBinary builds the sglDriverBinary declaration.
//
// Returns ast.Decl which declares it.
func helpersDriverValuesSglDriverBinary() ast.Decl {
	return directed(
		single("type", named("sglDriverBinary", "", structure(field("value", id("any"))))),
		"when binary",
	)
}

// helpersDriverValuesSglDriverBinaryValue builds the sglDriverBinary.Value declaration.
//
// Returns ast.Decl which declares it.
func helpersDriverValuesSglDriverBinaryValue() ast.Decl {
	return directed(
		method(
			"wrapped sglDriverBinary",
			"Value",
			"func() (driver.Value, error)",
			when(op(sel("wrapped.value"), "==", id("nil")), ret(id("nil"), id("nil"))),
			branch(
				define("reflected", calls("reflect.ValueOf", sel("wrapped.value"))),
				op(op(calls("reflected.Kind"), "==", sel("reflect.Pointer")), "&&", calls("reflected.IsNil")),
				stmts(ret(id("nil"), id("nil"))),
				nil,
			),
			branch(
				define("marshaler, marshals", assert(sel("wrapped.value"), typ("encoding.BinaryMarshaler"))),
				id("marshals"),
				stmts(ret(calls("marshaler.MarshalBinary"))),
				nil,
			),
			when(id("sglNativeBinary"), ret(sel("wrapped.value"), id("nil"))),
			define(
				"converted, err",
				calls("driver.DefaultParameterConverter.ConvertValue", sel("wrapped.value")),
			),
			when(op(id("err"), "!=", id("nil")), ret(sel("wrapped.value"), id("nil"))),
			branch(
				define("bytes, ok", assert(id("converted"), typ("[]byte"))),
				op(id("ok"), "&&", op(id("bytes"), "==", id("nil"))),
				stmts(ret(id("nil"), id("nil"))),
				nil,
			),
			ret(id("converted"), id("nil")),
		),
		"when binary",
	)
}

// helpersDriverValuesSglDriverJSON builds the sglDriverJSON declaration.
//
// Returns ast.Decl which declares it.
func helpersDriverValuesSglDriverJSON() ast.Decl {
	return directed(
		single("type", named("sglDriverJSON", "", structure(field("value", id("any"))))),
		"when json",
	)
}

// helpersDriverValuesSglDriverJSONValue builds the sglDriverJSON.Value declaration.
//
// Returns ast.Decl which declares it.
func helpersDriverValuesSglDriverJSONValue() ast.Decl {
	return directed(
		method(
			"wrapped sglDriverJSON",
			"Value",
			"func() (driver.Value, error)",
			when(op(sel("wrapped.value"), "==", id("nil")), ret(id("nil"), id("nil"))),
			define("reflected", calls("reflect.ValueOf", sel("wrapped.value"))),
			choose(
				nil,
				calls("reflected.Kind"),
				match(
					exprs(
						sel("reflect.Pointer"),
						sel("reflect.Slice"),
						sel("reflect.Map"),
						sel("reflect.Interface"),
					),
					when(calls("reflected.IsNil"), ret(id("nil"), id("nil"))),
				),
			),
			branch(
				define("valuer, values", assert(sel("wrapped.value"), typ("driver.Valuer"))),
				id("values"),
				stmts(ret(calls("valuer.Value"))),
				nil,
			),
			define("encoded, err", calls("sglJSONMarshal", sel("wrapped.value"))),
			when(op(id("err"), "!=", id("nil")), ret(id("nil"), id("err"))),
			ret(calls("string", id("encoded")), id("nil")),
		),
		"when json",
	)
}

// helpersDriverValuesSglDriverDecimalValue builds the sglDriverDecimalValue declaration.
//
// Returns ast.Decl which declares it.
func helpersDriverValuesSglDriverDecimalValue() ast.Decl {
	return directed(
		single("type", named("sglDriverDecimalValue", "", structure(field("value", id("any"))))),
		"when decimal",
	)
}

// helpersDriverValuesSglDriverDecimalValueValue builds the sglDriverDecimalValue.Value
// declaration.
//
// Returns ast.Decl which declares it.
func helpersDriverValuesSglDriverDecimalValueValue() ast.Decl {
	return directed(
		method(
			"wrapped sglDriverDecimalValue",
			"Value",
			"func() (driver.Value, error)",
			define("reflected", calls("reflect.ValueOf", sel("wrapped.value"))),
			when(
				op(
					un("!", calls("reflected.IsValid")),
					"||",
					op(op(calls("reflected.Kind"), "==", sel("reflect.Pointer")), "&&", calls("reflected.IsNil")),
				),
				ret(id("nil"), id("nil")),
			),
			branch(
				define("valuer, values", assert(sel("wrapped.value"), typ("driver.Valuer"))),
				id("values"),
				stmts(ret(calls("valuer.Value"))),
				nil,
			),
			ret(calls("driver.DefaultParameterConverter.ConvertValue", sel("wrapped.value"))),
		),
		"when decimal",
	)
}

// helpersDriverValuesSglDriverUnsigned builds the sglDriverUnsigned declaration.
//
// Returns ast.Decl which declares it.
func helpersDriverValuesSglDriverUnsigned() ast.Decl {
	return directed(
		single("type", named("sglDriverUnsigned", "", structure(field("value", id("any"))))),
		"when unsigned",
	)
}

// helpersDriverValuesSglDriverUnsignedValue builds the sglDriverUnsigned.Value
// declaration.
//
// Returns ast.Decl which declares it.
func helpersDriverValuesSglDriverUnsignedValue() ast.Decl {
	return directed(
		method(
			"wrapped sglDriverUnsigned",
			"Value",
			"func() (driver.Value, error)",
			define(
				"value, held",
				calls(
					"sglUnsignedScalar",
					calls("sglDriverNullValue", calls("reflect.ValueOf", sel("wrapped.value"))),
				),
			),
			when(
				un("!", id("held")),
				ret(id("nil"), calls("errors.New", str("unsigned parameter is held through too many pointers"))),
			),
			when(un("!", calls("value.IsValid")), ret(id("nil"), id("nil"))),
			branch(
				define("valuer, ok", call(index(sel("reflect.TypeAssert"), sel("driver.Valuer")), id("value"))),
				id("ok"),
				stmts(ret(calls("valuer.Value"))),
				nil,
			),
			when(
				op(
					op(calls("value.Kind"), ">=", sel("reflect.Uint")),
					"&&",
					op(calls("value.Kind"), "<=", sel("reflect.Uintptr")),
				),
				ret(calls("strconv.FormatUint", calls("value.Uint"), id("sglUnsignedDecimalBase")), id("nil")),
			),
			ret(calls("driver.DefaultParameterConverter.ConvertValue", calls("value.Interface"))),
		),
		"when unsigned",
	)
}

// helpersDriverValuesSglDriverNullValue builds the sglDriverNullValue declaration.
//
// Returns ast.Decl which declares it.
func helpersDriverValuesSglDriverNullValue() ast.Decl {
	return directed(
		function(
			"sglDriverNullValue",
			"func(value reflect.Value) reflect.Value",
			local(single("const", value("nullFields", nil, num("2")))),
			when(
				op(
					op(
						op(calls("value.Kind"), "!=", sel("reflect.Struct")),
						"||",
						op(calls("value.NumField"), "!=", id("nullFields")),
					),
					"||",
					un("!", calls("strings.HasPrefix", call(dot(calls("value.Type"), "Name")), str("Null["))),
				),
				ret(id("value")),
			),
			define("held", call(dot(calls("value.Type"), "Field"), num("0"))),
			define("valid", call(dot(calls("value.Type"), "Field"), num("1"))),
			define("heldNamed", op(sel("held.Name"), "==", str("V"))),
			define(
				"validNamed",
				op(
					op(sel("valid.Name"), "==", str("Valid")),
					"&&",
					op(calls("valid.Type.Kind"), "==", sel("reflect.Bool")),
				),
			),
			when(op(un("!", id("heldNamed")), "||", un("!", id("validNamed"))), ret(id("value"))),
			when(
				un("!", call(dot(calls("value.Field", num("1")), "Bool"))),
				ret(composite(typ("reflect.Value"))),
			),
			ret(calls("value.Field", num("0"))),
		),
		"when unsigned",
	)
}

// helpersDriverValuesSglUnsignedArguments builds the sglUnsignedArguments declaration.
//
// Returns ast.Decl which declares it.
func helpersDriverValuesSglUnsignedArguments() ast.Decl {
	return directed(
		function(
			"sglUnsignedArguments",
			"func(values []any) []any",
			each(
				id("index"),
				id("value"),
				":=",
				id("values"),
				define("reached, held", calls("sglUnsignedScalar", calls("reflect.ValueOf", id("value")))),
				when(op(un("!", id("held")), "||", un("!", calls("reached.IsValid"))), jump("continue", "")),
				branch(
					define("_, valuer", call(index(sel("reflect.TypeAssert"), sel("driver.Valuer")), id("reached"))),
					id("valuer"),
					stmts(jump("continue", "")),
					nil,
				),
				when(
					op(
						op(calls("reached.Kind"), ">=", sel("reflect.Uint")),
						"&&",
						op(calls("reached.Kind"), "<=", sel("reflect.Uintptr")),
					),
					set(
						index(id("values"), id("index")),
						composite(id("sglDriverUnsigned"), kv(id("value"), id("value"))),
					),
				),
			),
			ret(id("values")),
		),
		"when unsigned",
	)
}

// helpersDriverValuesSglUnsignedScalar builds the sglUnsignedScalar declaration.
//
// Returns ast.Decl which declares it.
func helpersDriverValuesSglUnsignedScalar() ast.Decl {
	return directed(
		function(
			"sglUnsignedScalar",
			"func(value reflect.Value) (reflect.Value, bool)",
			local(single("const", value("pointerBound", nil, num("32")))),
			each(
				nil,
				nil,
				"",
				id("pointerBound"),
				when(un("!", calls("value.IsValid")), ret(id("value"), id("true"))),
				define(
					"indirect",
					op(
						op(calls("value.Kind"), "==", sel("reflect.Pointer")),
						"||",
						op(calls("value.Kind"), "==", sel("reflect.Interface")),
					),
				),
				when(
					op(id("indirect"), "&&", calls("value.IsNil")),
					ret(composite(typ("reflect.Value")), id("true")),
				),
				branch(
					define("_, ok", call(index(sel("reflect.TypeAssert"), sel("driver.Valuer")), id("value"))),
					op(id("ok"), "||", un("!", id("indirect"))),
					stmts(ret(id("value"), id("true"))),
					nil,
				),
				set(id("value"), calls("value.Elem")),
			),
			ret(composite(typ("reflect.Value")), id("false")),
		),
		"when unsigned",
	)
}

// helpersDriverValuesSglBinaryArguments builds the sglBinaryArguments declaration.
//
// Returns ast.Decl which declares it.
func helpersDriverValuesSglBinaryArguments() ast.Decl {
	return directed(
		function(
			"sglBinaryArguments",
			"func(values []any) []any",
			each(
				id("index"),
				id("value"),
				":=",
				id("values"),
				when(calls("sglNilBinary", id("value")), set(index(id("values"), id("index")), id("nil"))),
			),
			ret(id("values")),
		),
		"when binaryArguments",
	)
}

// helpersDriverValuesSglNilBinary builds the sglNilBinary declaration.
//
// Returns ast.Decl which declares it.
func helpersDriverValuesSglNilBinary() ast.Decl {
	return directed(
		function(
			"sglNilBinary",
			"func(value any) bool",
			define("reflected", calls("reflect.ValueOf", id("value"))),
			loop(
				define("depth", num("0")),
				op(calls("reflected.IsValid"), "&&", op(id("depth"), "<", id("sglBinaryPointerBound"))),
				step(id("depth"), "++"),
				branch(
					define("_, ok", call(index(sel("reflect.TypeAssert"), sel("driver.Valuer")), id("reflected"))),
					id("ok"),
					stmts(ret(id("false"))),
					nil,
				),
				choose(
					nil,
					calls("reflected.Kind"),
					match(
						exprs(sel("reflect.Pointer"), sel("reflect.Interface")),
						set(id("reflected"), calls("reflected.Elem")),
					),
					match(
						exprs(sel("reflect.Slice")),
						ret(
							op(
								op(call(dot(call(dot(calls("reflected.Type"), "Elem")), "Kind")), "==", sel("reflect.Uint8")),
								"&&",
								calls("reflected.IsNil"),
							),
						),
					),
					match(nil, ret(id("false"))),
				),
			),
			ret(id("false")),
		),
		"when binaryArguments",
	)
}

// helpersDriverValuesSglDriverFloat32 builds the sglDriverFloat32 declaration.
//
// Returns ast.Decl which declares it.
func helpersDriverValuesSglDriverFloat32() ast.Decl {
	return directed(
		inline(function(
			"sglDriverFloat32",
			"func(value any) any",
			ret(calls("sglDriverBindFloat32", id("value"), id("value"))),
		)),
		"when float32",
	)
}

// helpersDriverValuesSglDriverNullFloat32 builds the sglDriverNullFloat32 declaration.
//
// Returns ast.Decl which declares it.
func helpersDriverValuesSglDriverNullFloat32() ast.Decl {
	return directed(
		function(
			"sglDriverNullFloat32",
			"func[T any](value interface{ Get() (T, bool) }) any",
			branch(
				define("number, valid", calls("value.Get")),
				id("valid"),
				stmts(ret(calls("sglDriverBindFloat32", id("value"), id("number")))),
				nil,
			),
			ret(id("value")),
		),
		"when float32",
	)
}

// helpersDriverValuesSglDriverBindFloat32 builds the sglDriverBindFloat32 declaration.
//
// Returns ast.Decl which declares it.
func helpersDriverValuesSglDriverBindFloat32() ast.Decl {
	return directed(
		function(
			"sglDriverBindFloat32",
			"func(original, scalar any) any",
			define("number, plain", assert(id("scalar"), id("float32"))),
			when(
				un("!", id("plain")),
				define("v", calls("reflect.ValueOf", id("scalar"))),
				branch(
					define("_, custom", assert(id("scalar"), typ("driver.Valuer"))),
					id("custom"),
					stmts(ret(id("original"))),
					nil,
				),
				when(op(calls("v.Kind"), "==", sel("reflect.Pointer")), set(id("v"), calls("v.Elem"))),
				when(op(calls("v.Kind"), "!=", sel("reflect.Float32")), ret(id("original"))),
				branch(
					define("_, custom", call(index(sel("reflect.TypeAssert"), sel("driver.Valuer")), id("v"))),
					id("custom"),
					stmts(ret(id("original"))),
					nil,
				),
				assign(
					exprs(id("number"), id("_")),
					"=",
					call(
						index(sel("reflect.TypeAssert"), id("float32")),
						calls("v.Convert", call(index(sel("reflect.TypeFor"), id("float32")))),
					),
				),
			),
			local(single("const", value("exponent", nil, num("0x7f800000")))),
			local(single("const", value("quiet", nil, num("0x00400000")))),
			local(single("const", value("payload", nil, op(id("quiet"), "-", num("1"))))),
			define("bits", calls("math.Float32bits", id("number"))),
			when(
				op(
					op(op(id("bits"), "&", paren(op(id("exponent"), "|", id("quiet")))), "==", id("exponent")),
					"&&",
					op(op(id("bits"), "&", id("payload")), "!=", num("0")),
				),
				ret(calls("sglFloat32Constructor", id("number"), id("sglFloat32Type"))),
			),
			ret(id("original")),
		),
		"when float32",
	)
}
