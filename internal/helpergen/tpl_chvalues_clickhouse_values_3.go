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

// chvaluesClickhouseValuesSglClickHouseNumber builds the sglClickHouseNumber declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseNumber() ast.Decl {
	return function(
		"sglClickHouseNumber",
		"func(value reflect.Value) string",
		local(single("const", value("decimalBase", nil, num("10")))),
		choose(
			nil,
			calls("value.Kind"),
			match(exprs(sel("reflect.Bool")), ret(calls("strconv.FormatBool", calls("value.Bool")))),
			match(
				exprs(
					sel("reflect.Int"),
					sel("reflect.Int8"),
					sel("reflect.Int16"),
					sel("reflect.Int32"),
					sel("reflect.Int64"),
				),
				ret(calls("strconv.FormatInt", calls("value.Int"), id("decimalBase"))),
			),
			match(
				exprs(
					sel("reflect.Uint"),
					sel("reflect.Uint8"),
					sel("reflect.Uint16"),
					sel("reflect.Uint32"),
					sel("reflect.Uint64"),
					sel("reflect.Uintptr"),
				),
				ret(calls("strconv.FormatUint", calls("value.Uint"), id("decimalBase"))),
			),
		),
		define("number", calls("value.Float")),
		choose(
			nil,
			nil,
			match(exprs(calls("math.IsNaN", id("number"))), ret(str("nan"))),
			match(exprs(calls("math.IsInf", id("number"), num("1"))), ret(str("inf"))),
			match(exprs(calls("math.IsInf", id("number"), un("-", num("1")))), ret(str("-inf"))),
		),
		ret(
			calls(
				"strconv.FormatFloat",
				id("number"),
				char("'g'"),
				un("-", num("1")),
				call(dot(calls("value.Type"), "Bits")),
			),
		),
	)
}

// chvaluesClickhouseValuesSglClickHouseMethods builds the sglClickHouseMethods
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseMethods() ast.Decl {
	return function(
		"sglClickHouseMethods",
		"func(value reflect.Value) []any",
		when(
			calls("value.CanAddr"),
			ret(
				composite(typ("[]any"), calls("value.Interface"), call(dot(calls("value.Addr"), "Interface"))),
			),
		),
		ret(composite(typ("[]any"), calls("value.Interface"))),
	)
}

// chvaluesClickhouseValuesSglClickHouseHasText builds the sglClickHouseHasText
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseHasText() ast.Decl {
	return function(
		"sglClickHouseHasText",
		"func(value reflect.Value) bool",
		each(
			id("_"),
			id("candidate"),
			":=",
			calls("sglClickHouseMethods", id("value")),
			chooseType(
				nil,
				do(assert(id("candidate"), nil)),
				match(
					exprs(sel("fmt.Stringer"), typ("interface{ String() (string, error) }"), id("error")),
					ret(id("true")),
				),
			),
		),
		ret(id("false")),
	)
}

// chvaluesClickhouseValuesSglClickHouseText builds the sglClickHouseText declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseText() ast.Decl {
	return function(
		"sglClickHouseText",
		"func(value reflect.Value) (string, error)",
		each(
			id("_"),
			id("candidate"),
			":=",
			calls("sglClickHouseMethods", id("value")),
			chooseType(
				nil,
				define("typed", assert(id("candidate"), nil)),
				match(exprs(sel("fmt.Stringer")), ret(calls("typed.String"), id("nil"))),
				match(
					exprs(typ("interface{ String() (string, error) }")),
					define("text, err", calls("typed.String")),
					when(
						op(id("err"), "!=", id("nil")),
						ret(
							str(""),
							calls(
								"fmt.Errorf",
								str("%w: its String method failed: %w"),
								id("errSglClickHouseValue"),
								id("err"),
							),
						),
					),
					ret(id("text"), id("nil")),
				),
				match(
					exprs(id("error")),
					ret(
						str(""),
						calls("fmt.Errorf", str("%w: an error is not a value"), id("errSglClickHouseValue")),
					),
				),
			),
		),
		choose(
			nil,
			calls("value.Kind"),
			match(exprs(sel("reflect.String")), ret(calls("value.String"), id("nil"))),
			match(
				exprs(sel("reflect.Slice"), sel("reflect.Array")),
				when(
					op(call(dot(call(dot(calls("value.Type"), "Elem")), "Kind")), "==", sel("reflect.Uint8")),
					define("bytes", calls("make", typ("[]byte"), calls("value.Len"))),
					do(calls("reflect.Copy", calls("reflect.ValueOf", id("bytes")), id("value"))),
					ret(calls("string", id("bytes")), id("nil")),
				),
			),
		),
		when(
			calls("sglClickHouseIsNumber", id("value")),
			ret(calls("sglClickHouseNumber", id("value")), id("nil")),
		),
		ret(
			str(""),
			calls(
				"fmt.Errorf",
				str("%w: a %s cannot be written as text"),
				id("errSglClickHouseValue"),
				calls("value.Type"),
			),
		),
	)
}

// chvaluesClickhouseValuesSglClickHouseIsNumberText builds the sglClickHouseIsNumberText
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseIsNumberText() ast.Decl {
	return function(
		"sglClickHouseIsNumberText",
		"func(text string) bool",
		when(
			op(op(id("text"), "==", str("true")), "||", op(id("text"), "==", str("false"))),
			ret(id("true")),
		),
		define("lower", calls("strings.ToLower", calls("sglClickHouseUnsigned", id("text")))),
		when(
			op(op(id("lower"), "==", str("nan")), "||", op(id("lower"), "==", str("inf"))),
			ret(id("true")),
		),
		define("mantissa, exponent, scientific", calls("strings.Cut", id("lower"), str("e"))),
		when(
			id("scientific"),
			set(id("exponent"), calls("sglClickHouseUnsigned", id("exponent"))),
			when(
				op(
					op(id("exponent"), "==", str("")),
					"||",
					op(calls("strings.Trim", id("exponent"), str("0123456789")), "!=", str("")),
				),
				ret(id("false")),
			),
		),
		define("whole, fraction, _", calls("strings.Cut", id("mantissa"), str("."))),
		ret(
			op(
				op(op(id("whole"), "+", id("fraction")), "!=", str("")),
				"&&",
				op(
					calls("strings.Trim", op(id("whole"), "+", id("fraction")), str("0123456789")),
					"==",
					str(""),
				),
			),
		),
	)
}

// chvaluesClickhouseValuesSglClickHouseUnsigned builds the sglClickHouseUnsigned
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseUnsigned() ast.Decl {
	return function(
		"sglClickHouseUnsigned",
		"func(text string) string",
		when(
			op(
				calls("strings.HasPrefix", id("text"), str("+")),
				"||",
				calls("strings.HasPrefix", id("text"), str("-")),
			),
			ret(slice(id("text"), num("1"), nil, nil)),
		),
		ret(id("text")),
	)
}

// chvaluesClickhouseValuesSglClickHouseParseShape builds the sglClickHouseParseShape
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseParseShape() ast.Decl {
	return function(
		"sglClickHouseParseShape",
		"func(text string) (sglClickHouseShape, error)",
		define("shape, rest, err", calls("sglClickHouseReadShape", id("text"), num("0"))),
		when(
			op(op(id("err"), "==", id("nil")), "&&", op(id("rest"), "!=", str(""))),
			set(
				id("err"),
				calls(
					"fmt.Errorf",
					str("%w: %q has %q left over"),
					id("errSglClickHouseShape"),
					id("text"),
					id("rest"),
				),
			),
		),
		ret(id("shape"), id("err")),
	)
}

// chvaluesClickhouseValuesSglClickHouseReadShape builds the sglClickHouseReadShape
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseReadShape() ast.Decl {
	return function(
		"sglClickHouseReadShape",
		"func(text string, depth int) (sglClickHouseShape, string, error)",
		define(
			"shape",
			composite(
				id("sglClickHouseShape"),
				kv(id("names"), id("nil")),
				kv(id("elements"), id("nil")),
				kv(id("digits"), un("-", num("1"))),
				kv(id("kind"), num("0")),
				kv(id("checked"), id("false")),
				kv(id("driverMap"), id("false")),
				kv(id("prepared"), id("false")),
			),
		),
		when(
			op(op(id("text"), "==", str("")), "||", op(id("depth"), ">", id("sglClickHouseMaxDepth"))),
			ret(
				id("shape"),
				str(""),
				calls(
					"fmt.Errorf",
					str("%w: a shape is missing or nests too deeply"),
					id("errSglClickHouseShape"),
				),
			),
		),
		assign(
			exprs(sel("shape.kind"), id("text")),
			"=",
			index(id("text"), num("0")),
			slice(id("text"), num("1"), nil, nil),
		),
		choose(
			nil,
			sel("shape.kind"),
			match(
				exprs(
					char("'q'"),
					char("'n'"),
					char("'d'"),
					char("'a'"),
					char("'4'"),
					char("'6'"),
					char("'f'"),
					char("'F'"),
				),
				ret(id("shape"), id("text"), id("nil")),
			),
			match(
				exprs(char("'t'")),
				set(sel("shape.digits"), num("0")),
				when(
					op(
						op(op(id("text"), "!=", str("")), "&&", op(index(id("text"), num("0")), ">=", char("'0'"))),
						"&&",
						op(index(id("text"), num("0")), "<=", char("'9'")),
					),
					assign(
						exprs(sel("shape.digits"), id("text")),
						"=",
						calls("int", op(index(id("text"), num("0")), "-", char("'0'"))),
						slice(id("text"), num("1"), nil, nil),
					),
				),
				ret(id("shape"), id("text"), id("nil")),
			),
			match(
				exprs(char("'['")),
				ret(calls("sglClickHouseReadElements", id("shape"), id("text"), id("depth"), char("']'"))),
			),
			match(
				exprs(char("'{'")),
				ret(calls("sglClickHouseReadElements", id("shape"), id("text"), id("depth"), char("'}'"))),
			),
			match(
				exprs(char("'('")),
				ret(calls("sglClickHouseReadElements", id("shape"), id("text"), id("depth"), char("')'"))),
			),
		),
		ret(
			id("shape"),
			str(""),
			calls(
				"fmt.Errorf",
				str("%w: %q is not a shape"),
				id("errSglClickHouseShape"),
				sel("shape.kind"),
			),
		),
	)
}

// chvaluesClickhouseValuesSglClickHouseReadElements builds the sglClickHouseReadElements
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseReadElements() ast.Decl {
	return function(
		"sglClickHouseReadElements",
		"func(shape sglClickHouseShape, text string, depth int, closing byte) (sglClickHouseShape, string, error)",
		loop(
			nil,
			nil,
			nil,
			local(single("var", value("err", id("error")))),
			branch(
				assign(
					exprs(id("shape"), id("text"), id("err")),
					"=",
					calls("sglClickHouseReadElement", id("shape"), id("text"), id("depth")),
				),
				op(id("err"), "!=", id("nil")),
				stmts(ret(id("shape"), str(""), id("err"))),
				nil,
			),
			when(
				op(id("text"), "==", str("")),
				ret(
					id("shape"),
					str(""),
					calls(
						"fmt.Errorf",
						str("%w: %q is not closed"),
						id("errSglClickHouseShape"),
						calls("string", sel("shape.kind")),
					),
				),
			),
			choose(
				nil,
				nil,
				match(
					exprs(
						op(
							op(index(id("text"), num("0")), "==", id("closing")),
							"&&",
							paren(
								op(
									op(sel("shape.kind"), "!=", char("'{'")),
									"||",
									op(calls("len", sel("shape.elements")), "==", num("2")),
								),
							),
						),
					),
					ret(id("shape"), slice(id("text"), num("1"), nil, nil), id("nil")),
				),
				match(
					exprs(
						op(
							op(sel("shape.kind"), "==", char("'('")),
							"&&",
							op(index(id("text"), num("0")), "==", char("','")),
						),
						op(
							op(
								op(sel("shape.kind"), "==", char("'{'")),
								"&&",
								op(index(id("text"), num("0")), "==", char("':'")),
							),
							"&&",
							op(calls("len", sel("shape.elements")), "==", num("1")),
						),
					),
					set(id("text"), slice(id("text"), num("1"), nil, nil)),
				),
				match(
					nil,
					ret(
						id("shape"),
						str(""),
						calls(
							"fmt.Errorf",
							str("%w: %q is out of place"),
							id("errSglClickHouseShape"),
							slice(id("text"), nil, num("1"), nil),
						),
					),
				),
			),
		),
	)
}

// chvaluesClickhouseValuesSglClickHouseReadElement builds the sglClickHouseReadElement
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseReadElement() ast.Decl {
	return function(
		"sglClickHouseReadElement",
		"func(shape sglClickHouseShape, text string, depth int) (sglClickHouseShape, string, error)",
		define("name", str("")),
		when(
			op(
				op(sel("shape.kind"), "==", char("'('")),
				"&&",
				calls("strings.HasPrefix", id("text"), str("'")),
			),
			local(single("var", value("err", id("error")))),
			branch(
				assign(
					exprs(id("name"), id("text"), id("err")),
					"=",
					calls("sglClickHouseReadName", id("text")),
				),
				op(id("err"), "!=", id("nil")),
				stmts(ret(id("shape"), str(""), id("err"))),
				nil,
			),
		),
		define(
			"element, rest, err",
			calls("sglClickHouseReadShape", id("text"), op(id("depth"), "+", num("1"))),
		),
		when(op(id("err"), "!=", id("nil")), ret(id("shape"), str(""), id("err"))),
		set(sel("shape.elements"), calls("append", sel("shape.elements"), id("element"))),
		set(sel("shape.names"), calls("append", sel("shape.names"), id("name"))),
		ret(id("shape"), id("rest"), id("nil")),
	)
}

// chvaluesClickhouseValuesSglClickHouseReadName builds the sglClickHouseReadName
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseReadName() ast.Decl {
	return function(
		"sglClickHouseReadName",
		"func(text string) (name string, rest string, err error)",
		local(single("var", value("written", typ("strings.Builder")))),
		define("index", num("1")),
		loop(
			nil,
			op(id("index"), "<", calls("len", id("text"))),
			nil,
			when(
				op(index(id("text"), id("index")), "!=", char("'\\''")),
				do(calls("written.WriteByte", index(id("text"), id("index")))),
				step(id("index"), "++"),
				jump("continue", ""),
			),
			when(
				op(
					op(op(id("index"), "+", num("1")), "<", calls("len", id("text"))),
					"&&",
					op(index(id("text"), op(id("index"), "+", num("1"))), "==", char("'\\''")),
				),
				do(calls("written.WriteByte", char("'\\''"))),
				assign(exprs(id("index")), "+=", num("2")),
				jump("continue", ""),
			),
			when(
				op(
					op(op(id("index"), "+", num("1")), "<", calls("len", id("text"))),
					"&&",
					op(index(id("text"), op(id("index"), "+", num("1"))), "==", char("'='")),
				),
				ret(
					calls("written.String"),
					slice(id("text"), op(id("index"), "+", num("2")), nil, nil),
					id("nil"),
				),
			),
			jump("break", ""),
		),
		ret(
			str(""),
			str(""),
			calls(
				"fmt.Errorf",
				str("%w: a tuple field's name is not closed by '="),
				id("errSglClickHouseShape"),
			),
		),
	)
}

// chvaluesClickhouseValuesSglClickHouseNumberText builds the sglClickHouseNumberText
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseNumberText() ast.Decl {
	return function(
		"sglClickHouseNumberText",
		"func(value reflect.Value) (string, error)",
		when(
			calls("sglClickHouseIsNumber", id("value")),
			ret(calls("sglClickHouseNumber", id("value")), id("nil")),
		),
		ret(calls("sglClickHouseText", id("value"))),
	)
}

// chvaluesClickhouseValuesSglClickHouseFloat32Text builds the sglClickHouseFloat32Text
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseFloat32Text() ast.Decl {
	return function(
		"sglClickHouseFloat32Text",
		"func(value float32) string",
		ret(
			calls("strconv.FormatUint", calls("uint64", calls("math.Float32bits", id("value"))), num("10")),
		),
	)
}

// chvaluesClickhouseValuesSglClickHouseFloat64Text builds the sglClickHouseFloat64Text
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseFloat64Text() ast.Decl {
	return function(
		"sglClickHouseFloat64Text",
		"func(value float64) string",
		ret(calls("strconv.FormatUint", calls("math.Float64bits", id("value")), num("10"))),
	)
}

// chvaluesClickhouseValuesSglClickHouseFloatBits builds the sglClickHouseFloatBits
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseFloatBits() ast.Decl {
	return function(
		"sglClickHouseFloatBits",
		"func(value reflect.Value, narrow bool) (string, error)",
		local(single("const", value("floatBits", nil, num("64")))),
		when(
			op(id("narrow"), "&&", op(calls("value.Kind"), "==", sel("reflect.Float32"))),
			define(
				"single, _",
				call(
					index(sel("reflect.TypeAssert"), id("float32")),
					calls("value.Convert", call(index(sel("reflect.TypeFor"), id("float32")))),
				),
			),
			ret(calls("sglClickHouseFloat32Text", id("single")), id("nil")),
		),
		local(single("var", value("number", id("float64")))),
		branch(
			nil,
			op(
				op(calls("value.Kind"), "==", sel("reflect.Float32")),
				"||",
				op(calls("value.Kind"), "==", sel("reflect.Float64")),
			),
			stmts(set(id("number"), calls("value.Float"))),
			block(
				define("text, err", calls("sglClickHouseNumberText", id("value"))),
				when(op(id("err"), "!=", id("nil")), ret(str(""), id("err"))),
				define("parsed, err", calls("strconv.ParseFloat", id("text"), id("floatBits"))),
				when(
					op(id("err"), "!=", id("nil")),
					ret(str(""), calls("fmt.Errorf", str("%w: %w"), id("errSglClickHouseValue"), id("err"))),
				),
				set(id("number"), id("parsed")),
			),
		),
		when(
			id("narrow"),
			ret(calls("sglClickHouseFloat32Text", calls("float32", id("number"))), id("nil")),
		),
		ret(calls("sglClickHouseFloat64Text", id("number")), id("nil")),
	)
}

// chvaluesClickhouseValuesSglClickHouseWriters builds the sglClickHouseWriters
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseWriters() ast.Decl {
	return directed(
		single(
			"var",
			value(
				"sglClickHouseWriters",
				nil,
				lines(composite(
					typ("[]func(any) sglClickHouseVerbatim"),
					nl(),
					inline(closure(
						"func(value any) sglClickHouseVerbatim",
						ret(calls("sglClickHouseTextValue", assert(id("value"), id("string")))),
					)),
				)),
			),
		),
		"data writers",
	)
}

// chvaluesClickhouseValuesSglClickHouseAppendList builds the sglClickHouseAppendList
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseAppendList() ast.Decl {
	return function(
		"sglClickHouseAppendList",
		"func[T any](out []byte, values []T, item func([]byte, T) []byte) []byte",
		set(id("out"), calls("append", id("out"), char("'['"))),
		each(
			id("i"),
			id("value"),
			":=",
			id("values"),
			when(op(id("i"), "!=", num("0")), set(id("out"), calls("append", id("out"), char("','")))),
			set(id("out"), calls("item", id("out"), id("value"))),
		),
		ret(calls("append", id("out"), char("']'"))),
	)
}

// chvaluesClickhouseValuesSglClickHouseAppendPairs builds the sglClickHouseAppendPairs
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseAppendPairs() ast.Decl {
	return function(
		"sglClickHouseAppendPairs",
		"func[K comparable, V any](out []byte, values map[K]V, key func([]byte, K) []byte, item func([]byte, V) []byte) []byte",
		define("entries", calls("make", typ("[]string"), num("0"), calls("len", id("values")))),
		each(
			id("k"),
			id("v"),
			":=",
			id("values"),
			define("entry", calls("append", calls("key", id("nil"), id("k")), char("':'"))),
			set(
				id("entries"),
				calls("append", id("entries"), calls("string", calls("item", id("entry"), id("v")))),
			),
		),
		do(calls("slices.Sort", id("entries"))),
		ret(
			calls(
				"append",
				spread(calls(
					"append",
					calls("append", id("out"), char("'{'")),
					calls("strings.Join", id("entries"), str(",")),
				)),
				char("'}'"),
			),
		),
	)
}

// chvaluesClickhouseValuesSglClickHouseAppendPointer builds the
// sglClickHouseAppendPointer declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseAppendPointer() ast.Decl {
	return function(
		"sglClickHouseAppendPointer",
		"func[T any](out []byte, value *T, item func([]byte, T) []byte) []byte",
		when(op(id("value"), "==", id("nil")), ret(spread(calls("append", id("out"), str("NULL"))))),
		ret(calls("item", id("out"), star(id("value")))),
	)
}
