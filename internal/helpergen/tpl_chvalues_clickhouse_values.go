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
	"go/token"
)

// chvaluesClickhouseValuesTemplate generates
// internal/emit/internal/chvalues/source/clickhouse_values.go.
var chvaluesClickhouseValuesTemplate = Template{
	Declarations: chvaluesClickhouseValuesDeclarations,
	Path:         "internal/emit/internal/chvalues/source/clickhouse_values.go",
	Package:      "source",
	Imports: []string{
		"errors",
		"fmt",
		"math",
		"net",
		"net/netip",
		"reflect",
		"slices",
		"strconv",
		"strings",
		"time",
	},
	Ignored: false,
}

// chvaluesClickhouseValuesDeclarations builds the declarations of clickhouse_values.go.
//
// Returns []ast.Decl which holds them in source order.
func chvaluesClickhouseValuesDeclarations() []ast.Decl {
	return []ast.Decl{
		chvaluesClickhouseValuesSglClickHouseMaxDepth(),
		chvaluesClickhouseValuesSglClickHouseTextEscaper(),
		chvaluesClickhouseValuesSglClickHouseVerbatim(),
		chvaluesClickhouseValuesSglClickHouseVerbatimString(),
		chvaluesClickhouseValuesSglClickHouseOptionalValue(),
		chvaluesClickhouseValuesSglClickHouseSignedValue(),
		chvaluesClickhouseValuesSglClickHouseUnsignedValue(),
		chvaluesClickhouseValuesSglClickHouseBoolValue(),
		chvaluesClickhouseValuesSglClickHouseTextValue(),
		chvaluesClickhouseValuesSglClickHouseArray(),
		chvaluesClickhouseValuesSglClickHouseAppendSigned(),
		chvaluesClickhouseValuesSglClickHouseAppendUnsigned(),
		chvaluesClickhouseValuesSglClickHouseAppendBool(),
		chvaluesClickhouseValuesSglClickHouseAppendText(),
		chvaluesClickhouseValuesSglClickHouseShape(),
		chvaluesClickhouseValuesSglClickHouseShapes(),
		chvaluesClickhouseValuesSglClickHouseEncodedDocument(),
		chvaluesClickhouseValuesSglClickHouseEncodedDocumentString(),
		chvaluesClickhouseValuesSglClickHouseValue(),
		chvaluesClickhouseValuesSglClickHouseShapedValue(),
		chvaluesClickhouseValuesSglClickHouseFloatValue(),
		chvaluesClickhouseValuesSglClickHouseEncoded(),
		chvaluesClickhouseValuesSglClickHouseNullable(),
		chvaluesClickhouseValuesSglClickHouseWhole(),
		chvaluesClickhouseValuesSglClickHouseAppendElement(),
		chvaluesClickhouseValuesSglClickHouseAppendNumber(),
		chvaluesClickhouseValuesSglClickHouseFollow(),
		chvaluesClickhouseValuesSglClickHouseHoldsNull(),
		chvaluesClickhouseValuesSglClickHouseResolve(),
		chvaluesClickhouseValuesSglClickHouseComposite(),
		chvaluesClickhouseValuesSglClickHouseAppendComposite(),
		chvaluesClickhouseValuesSglClickHouseAppendArray(),
		chvaluesClickhouseValuesSglClickHouseAppendMap(),
		chvaluesClickhouseValuesSglClickHouseAppendTuple(),
		chvaluesClickhouseValuesSglClickHouseTupleElements(),
		chvaluesClickhouseValuesSglClickHouseScalar(),
		chvaluesClickhouseValuesSglClickHouseAddress(),
		chvaluesClickhouseValuesSglClickHouseMoment(),
		chvaluesClickhouseValuesSglClickHouseTime(),
		chvaluesClickhouseValuesSglClickHouseDuration(),
		chvaluesClickhouseValuesSglClickHouseEpoch(),
		chvaluesClickhouseValuesSglClickHouseIsNumber(),
		chvaluesClickhouseValuesSglClickHouseNumber(),
		chvaluesClickhouseValuesSglClickHouseMethods(),
		chvaluesClickhouseValuesSglClickHouseHasText(),
		chvaluesClickhouseValuesSglClickHouseText(),
		chvaluesClickhouseValuesSglClickHouseIsNumberText(),
		chvaluesClickhouseValuesSglClickHouseUnsigned(),
		chvaluesClickhouseValuesSglClickHouseParseShape(),
		chvaluesClickhouseValuesSglClickHouseReadShape(),
		chvaluesClickhouseValuesSglClickHouseReadElements(),
		chvaluesClickhouseValuesSglClickHouseReadElement(),
		chvaluesClickhouseValuesSglClickHouseReadName(),
		chvaluesClickhouseValuesSglClickHouseNumberText(),
		chvaluesClickhouseValuesSglClickHouseFloat32Text(),
		chvaluesClickhouseValuesSglClickHouseFloat64Text(),
		chvaluesClickhouseValuesSglClickHouseFloatBits(),
		chvaluesClickhouseValuesSglClickHouseWriters(),
		chvaluesClickhouseValuesSglClickHouseAppendList(),
		chvaluesClickhouseValuesSglClickHouseAppendPairs(),
		chvaluesClickhouseValuesSglClickHouseAppendPointer(),
	}
}

// chvaluesClickhouseValuesSglClickHouseMaxDepth builds the sglClickHouseMaxDepth const
// group declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseMaxDepth() ast.Decl {
	return group(
		"const",
		value("sglClickHouseMaxDepth", nil, num("32")),
		value("sglClickHouseNanosecondDigits", nil, num("9")),
		value("sglClickHouseDigitGroup", nil, num("3")),
		directed(value("sglClickHouseWritesDurations", nil, id("true")), "inline writesDurations"),
	)
}

// chvaluesClickhouseValuesSglClickHouseTextEscaper builds the sglClickHouseTextEscaper
// var group declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseTextEscaper() ast.Decl {
	return group(
		"var",
		value(
			"sglClickHouseTextEscaper",
			nil,
			calls(
				"strings.NewReplacer",
				str("\\"),
				str("\\\\"),
				str("\t"),
				str("\\t"),
				str("\n"),
				str("\\n"),
				str("\r"),
				str("\\r"),
				str("\x00"),
				str("\\0"),
			),
		),
		value(
			"sglClickHouseQuotedEscaper",
			nil,
			calls(
				"strings.NewReplacer",
				str("\\"),
				str("\\\\"),
				str("'"),
				str("\\'"),
				str("\t"),
				str("\\t"),
				str("\n"),
				str("\\n"),
				str("\r"),
				str("\\r"),
				str("\x00"),
				str("\\0"),
			),
		),
		value(
			"sglClickHouseRefusalCleaner",
			nil,
			calls("strings.NewReplacer", str("\t"), str(" "), str("\n"), str(" "), str("\r"), str(" ")),
		),
		value(
			"errSglClickHouseShape",
			nil,
			calls("errors.New", str("sgl: malformed ClickHouse parameter shape")),
		),
		value(
			"errSglClickHouseValue",
			nil,
			calls("errors.New", str("sgl: cannot write the value of a ClickHouse parameter")),
		),
	)
}

// chvaluesClickhouseValuesSglClickHouseVerbatim builds the sglClickHouseVerbatim
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseVerbatim() ast.Decl {
	return single("type", named("sglClickHouseVerbatim", "", id("string")))
}

// chvaluesClickhouseValuesSglClickHouseVerbatimString builds the
// sglClickHouseVerbatim.String declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseVerbatimString() ast.Decl {
	return method(
		"text sglClickHouseVerbatim",
		"String",
		"func() string",
		ret(calls("string", id("text"))),
	)
}

// chvaluesClickhouseValuesSglClickHouseOptionalValue builds the
// sglClickHouseOptionalValue declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseOptionalValue() ast.Decl {
	return function(
		"sglClickHouseOptionalValue",
		"func[T any](value *T, write func(T) sglClickHouseVerbatim) sglClickHouseVerbatim",
		when(op(id("value"), "==", id("nil")), ret(lit(token.STRING, "`\\N`"))),
		ret(calls("write", star(id("value")))),
	)
}

// chvaluesClickhouseValuesSglClickHouseSignedValue builds the sglClickHouseSignedValue
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseSignedValue() ast.Decl {
	return function(
		"sglClickHouseSignedValue",
		"func[T int | int8 | int16 | int32 | int64](value T) sglClickHouseVerbatim",
		ret(
			calls(
				"sglClickHouseVerbatim",
				calls("strconv.FormatInt", calls("int64", id("value")), num("10")),
			),
		),
	)
}

// chvaluesClickhouseValuesSglClickHouseUnsignedValue builds the
// sglClickHouseUnsignedValue declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseUnsignedValue() ast.Decl {
	return function(
		"sglClickHouseUnsignedValue",
		"func[T uint | uint8 | uint16 | uint32 | uint64](value T) sglClickHouseVerbatim",
		ret(
			calls(
				"sglClickHouseVerbatim",
				calls("strconv.FormatUint", calls("uint64", id("value")), num("10")),
			),
		),
	)
}

// chvaluesClickhouseValuesSglClickHouseBoolValue builds the sglClickHouseBoolValue
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseBoolValue() ast.Decl {
	return function(
		"sglClickHouseBoolValue",
		"func(value bool) sglClickHouseVerbatim",
		ret(calls("sglClickHouseVerbatim", calls("strconv.FormatBool", id("value")))),
	)
}

// chvaluesClickhouseValuesSglClickHouseTextValue builds the sglClickHouseTextValue
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseTextValue() ast.Decl {
	return function(
		"sglClickHouseTextValue",
		"func(value string) sglClickHouseVerbatim",
		ret(calls("sglClickHouseVerbatim", calls("sglClickHouseTextEscaper.Replace", id("value")))),
	)
}

// chvaluesClickhouseValuesSglClickHouseArray builds the sglClickHouseArray declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseArray() ast.Decl {
	return function(
		"sglClickHouseArray",
		"func[T any](values []T, appendElement func([]byte, T) []byte) sglClickHouseVerbatim",
		local(single("const", value("initialElements", nil, num("1024")))),
		define(
			"text",
			calls(
				"make",
				typ("[]byte"),
				num("1"),
				op(
					num("2"),
					"+",
					op(num("2"), "*", calls("min", calls("len", id("values")), id("initialElements"))),
				),
			),
		),
		set(index(id("text"), num("0")), char("'['")),
		each(
			id("index"),
			id("value"),
			":=",
			id("values"),
			when(op(id("index"), ">", num("0")), set(id("text"), calls("append", id("text"), char("','")))),
			set(id("text"), calls("appendElement", id("text"), id("value"))),
		),
		ret(calls("sglClickHouseVerbatim", calls("append", id("text"), char("']'")))),
	)
}

// chvaluesClickhouseValuesSglClickHouseAppendSigned builds the sglClickHouseAppendSigned
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseAppendSigned() ast.Decl {
	return function(
		"sglClickHouseAppendSigned",
		"func[T int | int8 | int16 | int32 | int64](text []byte, value T) []byte",
		local(single("const", value("decimalBase", nil, num("10")))),
		ret(calls("strconv.AppendInt", id("text"), calls("int64", id("value")), id("decimalBase"))),
	)
}

// chvaluesClickhouseValuesSglClickHouseAppendUnsigned builds the
// sglClickHouseAppendUnsigned declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseAppendUnsigned() ast.Decl {
	return function(
		"sglClickHouseAppendUnsigned",
		"func[T uint | uint8 | uint16 | uint32 | uint64](text []byte, value T) []byte",
		local(single("const", value("decimalBase", nil, num("10")))),
		ret(calls("strconv.AppendUint", id("text"), calls("uint64", id("value")), id("decimalBase"))),
	)
}

// chvaluesClickhouseValuesSglClickHouseAppendBool builds the sglClickHouseAppendBool
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseAppendBool() ast.Decl {
	return function(
		"sglClickHouseAppendBool",
		"func(text []byte, value bool) []byte",
		ret(calls("strconv.AppendBool", id("text"), id("value"))),
	)
}

// chvaluesClickhouseValuesSglClickHouseAppendText builds the sglClickHouseAppendText
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseAppendText() ast.Decl {
	return function(
		"sglClickHouseAppendText",
		"func(text []byte, value string) []byte",
		set(id("text"), calls("append", id("text"), char("'\\''"))),
		set(
			id("text"),
			spread(calls("append", id("text"), calls("sglClickHouseQuotedEscaper.Replace", id("value")))),
		),
		ret(calls("append", id("text"), char("'\\''"))),
	)
}

// chvaluesClickhouseValuesSglClickHouseShape builds the sglClickHouseShape declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseShape() ast.Decl {
	return single(
		"type",
		named(
			"sglClickHouseShape",
			"",
			structure(
				field("names", typ("[]string")),
				field("elements", typ("[]sglClickHouseShape")),
				field("digits", id("int")),
				field("prepared", id("bool")),
				field("checked", id("bool")),
				field("driverMap", id("bool")),
				field("kind", id("byte")),
			),
		),
	)
}

// chvaluesClickhouseValuesSglClickHouseShapes builds the sglClickHouseShapes declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseShapes() ast.Decl {
	return directed(
		single("var", value("sglClickHouseShapes", nil, composite(typ("[]sglClickHouseShape")))),
		"data shapes",
	)
}

// chvaluesClickhouseValuesSglClickHouseEncodedDocument builds the
// sglClickHouseEncodedDocument declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseEncodedDocument() ast.Decl {
	return directed(
		single("type", named("sglClickHouseEncodedDocument", "", structure(field("value", id("any"))))),
		"when json",
	)
}

// chvaluesClickhouseValuesSglClickHouseEncodedDocumentString builds the
// sglClickHouseEncodedDocument.String declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseEncodedDocumentString() ast.Decl {
	return directed(
		method(
			"document sglClickHouseEncodedDocument",
			"String",
			"func() (string, error)",
			define("encoded, err", calls("sglJSONMarshal", sel("document.value"))),
			when(op(id("err"), "!=", id("nil")), ret(str(""), id("err"))),
			ret(calls("string", id("encoded")), id("nil")),
		),
		"when json",
	)
}

// chvaluesClickhouseValuesSglClickHouseValue builds the sglClickHouseValue declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseValue() ast.Decl {
	return function(
		"sglClickHouseValue",
		"func(value any, shape string) sglClickHouseVerbatim",
		define("parsed, err", calls("sglClickHouseParseShape", id("shape"))),
		when(
			op(id("err"), "==", id("nil")),
			ret(calls("sglClickHouseShapedValue", id("value"), id("parsed"))),
		),
		ret(
			calls(
				"sglClickHouseVerbatim",
				op(calls("sglClickHouseRefusalCleaner.Replace", calls("err.Error")), "+", str("\t")),
			),
		),
	)
}

// chvaluesClickhouseValuesSglClickHouseShapedValue builds the sglClickHouseShapedValue
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseShapedValue() ast.Decl {
	return function(
		"sglClickHouseShapedValue",
		"func(value any, shape sglClickHouseShape) sglClickHouseVerbatim",
		define(
			"text, err",
			calls("sglClickHouseWhole", calls("reflect.ValueOf", id("value")), id("shape")),
		),
		when(
			op(id("err"), "!=", id("nil")),
			ret(
				calls(
					"sglClickHouseVerbatim",
					op(calls("sglClickHouseRefusalCleaner.Replace", calls("err.Error")), "+", str("\t")),
				),
			),
		),
		ret(calls("sglClickHouseVerbatim", id("text"))),
	)
}

// chvaluesClickhouseValuesSglClickHouseFloatValue builds the sglClickHouseFloatValue
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseFloatValue() ast.Decl {
	return function(
		"sglClickHouseFloatValue",
		"func(value any, shape sglClickHouseShape, named bool) any",
		define(
			"current, err",
			calls("sglClickHouseFollow", calls("reflect.ValueOf", id("value")), num("0")),
		),
		when(
			op(op(id("err"), "==", id("nil")), "&&", un("!", calls("current.IsValid"))),
			ret(str("NULL")),
		),
		define("text", calls("string", calls("sglClickHouseShapedValue", id("value"), id("shape")))),
		when(
			id("named"),
			ret(calls("sglClickHouseVerbatim", calls("sglClickHouseTextEscaper.Replace", id("text")))),
		),
		ret(id("text")),
	)
}

// chvaluesClickhouseValuesSglClickHouseEncoded builds the sglClickHouseEncoded
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseEncoded() ast.Decl {
	return directed(
		function(
			"sglClickHouseEncoded",
			"func(value any) any",
			when(op(id("value"), "==", id("nil")), ret(id("nil"))),
			define("reflected", calls("reflect.ValueOf", id("value"))),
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
					when(calls("reflected.IsNil"), ret(id("nil"))),
				),
			),
			ret(composite(id("sglClickHouseEncodedDocument"), kv(id("value"), id("value")))),
		),
		"when json",
	)
}

// chvaluesClickhouseValuesSglClickHouseNullable builds the sglClickHouseNullable
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseNullable() ast.Decl {
	return directed(
		function(
			"sglClickHouseNullable",
			"func(value any) any",
			branch(
				define("reflected", calls("reflect.ValueOf", id("value"))),
				op(op(calls("reflected.Kind"), "==", sel("reflect.Pointer")), "&&", calls("reflected.IsNil")),
				stmts(ret(id("nil"))),
				nil,
			),
			ret(id("value")),
		),
		"when positional",
	)
}

// chvaluesClickhouseValuesSglClickHouseWhole builds the sglClickHouseWhole declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseWhole() ast.Decl {
	return function(
		"sglClickHouseWhole",
		"func(value reflect.Value, shape sglClickHouseShape) (string, error)",
		define("current, err", calls("sglClickHouseFollow", id("value"), num("0"))),
		when(op(id("err"), "!=", id("nil")), ret(str(""), id("err"))),
		when(un("!", calls("current.IsValid")), ret(str("\\N"), id("nil"))),
		set(id("shape"), calls("sglClickHouseResolve", id("current"), id("shape"))),
		choose(
			nil,
			sel("shape.kind"),
			match(
				exprs(char("'['"), char("'{'"), char("'('")),
				ret(calls("sglClickHouseComposite", id("current"), id("shape"), num("0"))),
			),
		),
		define("text, err", calls("sglClickHouseScalar", id("current"), id("shape"))),
		when(op(id("err"), "!=", id("nil")), ret(str(""), id("err"))),
		ret(calls("sglClickHouseTextEscaper.Replace", id("text")), id("nil")),
	)
}

// chvaluesClickhouseValuesSglClickHouseAppendElement builds the
// sglClickHouseAppendElement declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseAppendElement() ast.Decl {
	return function(
		"sglClickHouseAppendElement",
		"func(text []byte, value reflect.Value, shape sglClickHouseShape, depth int) ([]byte, error)",
		define("current, err", calls("sglClickHouseFollow", id("value"), id("depth"))),
		when(op(id("err"), "!=", id("nil")), ret(id("nil"), id("err"))),
		when(
			un("!", calls("current.IsValid")),
			ret(spread(calls("append", id("text"), str("NULL"))), id("nil")),
		),
		set(id("shape"), calls("sglClickHouseResolve", id("current"), id("shape"))),
		choose(
			nil,
			sel("shape.kind"),
			match(
				exprs(char("'['"), char("'{'"), char("'('")),
				ret(calls("sglClickHouseAppendComposite", id("text"), id("current"), id("shape"), id("depth"))),
			),
		),
		when(
			op(
				op(sel("shape.kind"), "==", char("'n'")),
				"&&",
				calls("sglClickHouseIsNumber", id("current")),
			),
			ret(calls("sglClickHouseAppendNumber", id("text"), id("current")), id("nil")),
		),
		define("scalar, err", calls("sglClickHouseScalar", id("current"), id("shape"))),
		when(op(id("err"), "!=", id("nil")), ret(id("nil"), id("err"))),
		when(
			op(
				op(op(sel("shape.kind"), "==", char("'n'")), "||", op(sel("shape.kind"), "==", char("'f'"))),
				"||",
				op(sel("shape.kind"), "==", char("'F'")),
			),
			ret(spread(calls("append", id("text"), id("scalar"))), id("nil")),
		),
		set(id("text"), calls("append", id("text"), char("'\\''"))),
		set(
			id("text"),
			spread(calls("append", id("text"), calls("sglClickHouseQuotedEscaper.Replace", id("scalar")))),
		),
		ret(calls("append", id("text"), char("'\\''")), id("nil")),
	)
}

// chvaluesClickhouseValuesSglClickHouseAppendNumber builds the sglClickHouseAppendNumber
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseAppendNumber() ast.Decl {
	return function(
		"sglClickHouseAppendNumber",
		"func(text []byte, value reflect.Value) []byte",
		local(single("const", value("decimalBase", nil, num("10")))),
		choose(
			nil,
			calls("value.Kind"),
			match(
				exprs(sel("reflect.Bool")),
				ret(calls("strconv.AppendBool", id("text"), calls("value.Bool"))),
			),
			match(
				exprs(
					sel("reflect.Int"),
					sel("reflect.Int8"),
					sel("reflect.Int16"),
					sel("reflect.Int32"),
					sel("reflect.Int64"),
				),
				ret(calls("strconv.AppendInt", id("text"), calls("value.Int"), id("decimalBase"))),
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
				ret(calls("strconv.AppendUint", id("text"), calls("value.Uint"), id("decimalBase"))),
			),
		),
		define("number", calls("value.Float")),
		choose(
			nil,
			nil,
			match(
				exprs(calls("math.IsNaN", id("number"))),
				ret(spread(calls("append", id("text"), str("nan")))),
			),
			match(
				exprs(calls("math.IsInf", id("number"), num("1"))),
				ret(spread(calls("append", id("text"), str("inf")))),
			),
			match(
				exprs(calls("math.IsInf", id("number"), un("-", num("1")))),
				ret(spread(calls("append", id("text"), str("-inf")))),
			),
		),
		ret(
			calls(
				"strconv.AppendFloat",
				id("text"),
				id("number"),
				char("'g'"),
				un("-", num("1")),
				call(dot(calls("value.Type"), "Bits")),
			),
		),
	)
}

// chvaluesClickhouseValuesSglClickHouseFollow builds the sglClickHouseFollow declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseFollow() ast.Decl {
	return function(
		"sglClickHouseFollow",
		"func(value reflect.Value, depth int) (reflect.Value, error)",
		loop(
			nil,
			calls("value.IsValid"),
			nil,
			choose(
				nil,
				nil,
				match(
					exprs(
						op(
							op(calls("value.Kind"), "==", sel("reflect.Pointer")),
							"||",
							op(calls("value.Kind"), "==", sel("reflect.Interface")),
						),
					),
					when(calls("value.IsNil"), ret(composite(typ("reflect.Value")), id("nil"))),
					set(id("value"), calls("value.Elem")),
				),
				match(
					exprs(calls("sglClickHouseHoldsNull", id("value"))),
					when(
						un("!", call(dot(calls("value.FieldByName", str("Valid")), "Bool"))),
						ret(composite(typ("reflect.Value")), id("nil")),
					),
					set(id("value"), calls("value.Field", num("0"))),
				),
				match(nil, ret(id("value"), id("nil"))),
			),
			step(id("depth"), "++"),
			when(
				op(id("depth"), ">", id("sglClickHouseMaxDepth")),
				ret(
					composite(typ("reflect.Value")),
					calls(
						"fmt.Errorf",
						str("%w: it nests more than %d levels deep or refers to itself"),
						id("errSglClickHouseValue"),
						id("sglClickHouseMaxDepth"),
					),
				),
			),
		),
		ret(id("value"), id("nil")),
	)
}

// chvaluesClickhouseValuesSglClickHouseHoldsNull builds the sglClickHouseHoldsNull
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseHoldsNull() ast.Decl {
	return function(
		"sglClickHouseHoldsNull",
		"func(value reflect.Value) bool",
		when(
			op(
				op(
					op(calls("value.Kind"), "!=", sel("reflect.Struct")),
					"||",
					op(calls("value.NumField"), "!=", num("2")),
				),
				"||",
				un("!", calls("strings.HasPrefix", call(dot(calls("value.Type"), "Name")), str("Null["))),
			),
			ret(id("false")),
		),
		define("valid", call(dot(calls("value.Type"), "Field"), num("1"))),
		define("held", dot(call(dot(calls("value.Type"), "Field"), num("0")), "Name")),
		ret(
			op(
				op(op(id("held"), "==", str("V")), "&&", op(sel("valid.Name"), "==", str("Valid"))),
				"&&",
				op(calls("valid.Type.Kind"), "==", sel("reflect.Bool")),
			),
		),
	)
}
