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

// helpersArrayLiteralsTemplate generates internal/gogen/helpers/source/array_literals.go.
var helpersArrayLiteralsTemplate = Template{
	Declarations: helpersArrayLiteralsDeclarations,
	Path:         "internal/gogen/helpers/source/array_literals.go",
	Package:      "source",
	Imports: []string{
		"strconv",
		"strings",
	},
	Ignored: false,
}

// helpersArrayLiteralsDeclarations builds the declarations of array_literals.go.
//
// Returns []ast.Decl which holds them in source order.
func helpersArrayLiteralsDeclarations() []ast.Decl {
	return []ast.Decl{
		helpersArrayLiteralsSglArrayLiteralBase(),
		helpersArrayLiteralsSglArrayLiteralDigits(),
		helpersArrayLiteralsSglLiteralElement(),
		helpersArrayLiteralsSglArrayLiteral(),
		helpersArrayLiteralsSglArrayLiteralSize(),
		helpersArrayLiteralsSglWriteArrayElement(),
		helpersArrayLiteralsSglWriteArrayPointer(),
		helpersArrayLiteralsSglWriteArrayDereferenced(),
		helpersArrayLiteralsSglWriteArrayText(),
	}
}

// helpersArrayLiteralsSglArrayLiteralBase builds the sglArrayLiteralBase declaration.
//
// Returns ast.Decl which declares it.
func helpersArrayLiteralsSglArrayLiteralBase() ast.Decl {
	return single("const", value("sglArrayLiteralBase", nil, num("10")))
}

// helpersArrayLiteralsSglArrayLiteralDigits builds the sglArrayLiteralDigits declaration.
//
// Returns ast.Decl which declares it.
func helpersArrayLiteralsSglArrayLiteralDigits() ast.Decl {
	return single("const", value("sglArrayLiteralDigits", nil, calls("len", str("-9223372036854775808"))))
}

// helpersArrayLiteralsSglLiteralElement builds the sglLiteralElement declaration.
//
// Returns ast.Decl which declares it.
func helpersArrayLiteralsSglLiteralElement() ast.Decl {
	return single(
		"type",
		named(
			"sglLiteralElement",
			"",
			iface(
				field(
					"",
					typ("string | *string | int64 | *int64 | int32 | *int32 | int16 | *int16 | int | *int | bool | *bool"),
				),
			),
		),
	)
}

// helpersArrayLiteralsSglArrayLiteral builds the sglArrayLiteral declaration.
//
// Returns ast.Decl which declares it.
func helpersArrayLiteralsSglArrayLiteral() ast.Decl {
	return function(
		"sglArrayLiteral",
		"func[E sglLiteralElement](values []E) string",
		local(single("var", value("builder", typ("strings.Builder")))),
		do(calls("builder.Grow", calls("sglArrayLiteralSize", id("values")))),
		do(calls("builder.WriteByte", char("'{'"))),
		each(
			id("index"),
			nil,
			":=",
			id("values"),
			when(op(id("index"), ">", num("0")), do(calls("builder.WriteByte", char("','")))),
			do(
				calls("sglWriteArrayElement", un("&", id("builder")), un("&", index(id("values"), id("index")))),
			),
		),
		do(calls("builder.WriteByte", char("'}'"))),
		ret(calls("builder.String")),
	)
}

// helpersArrayLiteralsSglArrayLiteralSize builds the sglArrayLiteralSize declaration.
//
// Returns ast.Decl which declares it.
func helpersArrayLiteralsSglArrayLiteralSize() ast.Decl {
	return function(
		"sglArrayLiteralSize",
		"func[E sglLiteralElement](values []E) int",
		define("size", op(calls("len", str("{}")), "+", calls("len", id("values")))),
		each(
			id("index"),
			nil,
			":=",
			id("values"),
			chooseType(
				nil,
				define("value", assert(calls("any", un("&", index(id("values"), id("index")))), nil)),
				match(
					exprs(star(id("string"))),
					assign(
						exprs(id("size")),
						"+=",
						op(calls("len", star(id("value"))), "+", calls("len", lit(token.STRING, "`\"\"`"))),
					),
				),
				match(
					exprs(star(star(id("string")))),
					when(
						op(star(id("value")), "!=", id("nil")),
						assign(
							exprs(id("size")),
							"+=",
							op(calls("len", star(star(id("value")))), "+", calls("len", lit(token.STRING, "`\"\"`"))),
						),
					),
				),
				match(nil, assign(exprs(id("size")), "+=", id("sglArrayLiteralDigits"))),
			),
		),
		ret(id("size")),
	)
}

// helpersArrayLiteralsSglWriteArrayElement builds the sglWriteArrayElement declaration.
//
// Returns ast.Decl which declares it.
func helpersArrayLiteralsSglWriteArrayElement() ast.Decl {
	return function(
		"sglWriteArrayElement",
		"func[E sglLiteralElement](builder *strings.Builder, element *E)",
		local(single("var", value("integer", id("int64")))),
		chooseType(
			nil,
			define("value", assert(calls("any", id("element")), nil)),
			match(
				exprs(star(id("string"))),
				do(calls("sglWriteArrayText", id("builder"), star(id("value")))),
				ret(),
			),
			match(
				exprs(star(id("bool"))),
				do(calls("builder.WriteString", calls("strconv.FormatBool", star(id("value"))))),
				ret(),
			),
			match(exprs(star(id("int64"))), set(id("integer"), star(id("value")))),
			match(exprs(star(id("int32"))), set(id("integer"), calls("int64", star(id("value"))))),
			match(exprs(star(id("int16"))), set(id("integer"), calls("int64", star(id("value"))))),
			match(exprs(star(id("int"))), set(id("integer"), calls("int64", star(id("value"))))),
			match(nil, do(calls("sglWriteArrayPointer", id("builder"), id("element"))), ret()),
		),
		local(single("var", value("digits", typ("[sglArrayLiteralDigits]byte")))),
		do(
			calls(
				"builder.Write",
				calls(
					"strconv.AppendInt",
					slice(id("digits"), nil, num("0"), nil),
					id("integer"),
					id("sglArrayLiteralBase"),
				),
			),
		),
	)
}

// helpersArrayLiteralsSglWriteArrayPointer builds the sglWriteArrayPointer declaration.
//
// Returns ast.Decl which declares it.
func helpersArrayLiteralsSglWriteArrayPointer() ast.Decl {
	return function(
		"sglWriteArrayPointer",
		"func[E sglLiteralElement](builder *strings.Builder, element *E)",
		chooseType(
			nil,
			define("value", assert(calls("any", id("element")), nil)),
			match(
				exprs(star(star(id("string")))),
				do(calls("sglWriteArrayDereferenced", id("builder"), star(id("value")))),
			),
			match(
				exprs(star(star(id("int64")))),
				do(calls("sglWriteArrayDereferenced", id("builder"), star(id("value")))),
			),
			match(
				exprs(star(star(id("int32")))),
				do(calls("sglWriteArrayDereferenced", id("builder"), star(id("value")))),
			),
			match(
				exprs(star(star(id("int16")))),
				do(calls("sglWriteArrayDereferenced", id("builder"), star(id("value")))),
			),
			match(
				exprs(star(star(id("int")))),
				do(calls("sglWriteArrayDereferenced", id("builder"), star(id("value")))),
			),
			match(
				exprs(star(star(id("bool")))),
				do(calls("sglWriteArrayDereferenced", id("builder"), star(id("value")))),
			),
		),
	)
}

// helpersArrayLiteralsSglWriteArrayDereferenced builds the sglWriteArrayDereferenced
// declaration.
//
// Returns ast.Decl which declares it.
func helpersArrayLiteralsSglWriteArrayDereferenced() ast.Decl {
	return function(
		"sglWriteArrayDereferenced",
		"func[T string | int64 | int32 | int16 | int | bool](builder *strings.Builder, value *T)",
		when(op(id("value"), "==", id("nil")), do(calls("builder.WriteString", str("NULL"))), ret()),
		do(calls("sglWriteArrayElement", id("builder"), id("value"))),
	)
}

// helpersArrayLiteralsSglWriteArrayText builds the sglWriteArrayText declaration.
//
// Returns ast.Decl which declares it.
func helpersArrayLiteralsSglWriteArrayText() ast.Decl {
	return function(
		"sglWriteArrayText",
		"func(builder *strings.Builder, text string)",
		do(calls("builder.WriteByte", char("'\"'"))),
		loop(
			define("start", num("0")),
			nil,
			nil,
			define(
				"next",
				calls("strings.IndexAny", slice(id("text"), id("start"), nil, nil), lit(token.STRING, "`\"\\`")),
			),
			when(
				op(id("next"), "<", num("0")),
				do(calls("builder.WriteString", slice(id("text"), id("start"), nil, nil))),
				jump("break", ""),
			),
			do(
				calls(
					"builder.WriteString",
					slice(id("text"), id("start"), op(id("start"), "+", id("next")), nil),
				),
			),
			do(calls("builder.WriteByte", char("'\\\\'"))),
			do(calls("builder.WriteByte", index(id("text"), op(id("start"), "+", id("next"))))),
			assign(exprs(id("start")), "+=", op(id("next"), "+", num("1"))),
		),
		do(calls("builder.WriteByte", char("'\"'"))),
	)
}
