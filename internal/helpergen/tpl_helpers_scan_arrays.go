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

// helpersScanArraysTemplate generates internal/gogen/helpers/source/scan_arrays.go.
var helpersScanArraysTemplate = Template{
	Declarations: helpersScanArraysDeclarations,
	Path:         "internal/gogen/helpers/source/scan_arrays.go",
	Package:      "source",
	Imports: []string{
		"errors",
		"fmt",
		"strconv",
		"strings",
	},
	Ignored: false,
}

// helpersScanArraysDeclarations builds the declarations of scan_arrays.go.
//
// Returns []ast.Decl which holds them in source order.
func helpersScanArraysDeclarations() []ast.Decl {
	return []ast.Decl{
		helpersScanArraysSglArrayElement(),
		helpersScanArraysSglArrayItem(),
		helpersScanArraysSglArrayWideBits(),
		helpersScanArraysErrSglArrayText(),
		helpersScanArraysSglArrayScanner(),
		helpersScanArraysSglScanArray(),
		helpersScanArraysSglArrayScannerScan(),
		helpersScanArraysSglArrayItems(),
		helpersScanArraysSglArrayNextItem(),
		helpersScanArraysSglArrayQuotedItem(),
		helpersScanArraysSglArrayAfterItem(),
		helpersScanArraysSglArraySpace(),
		helpersScanArraysSglFillArray(),
		helpersScanArraysSglFillArrayValues(),
		helpersScanArraysSglFillArrayPointers(),
		helpersScanArraysSglArrayText(),
		helpersScanArraysSglArrayInteger(),
		helpersScanArraysSglArrayFloat(),
		helpersScanArraysSglArrayBool(),
	}
}

// helpersScanArraysSglArrayElement builds the sglArrayElement declaration.
//
// Returns ast.Decl which declares it.
func helpersScanArraysSglArrayElement() ast.Decl {
	return single(
		"type",
		named(
			"sglArrayElement",
			"",
			iface(
				field(
					"",
					typ("string | *string | int64 | *int64 | int32 | *int32 | int16 | *int16 | int | *int |\nfloat64 | *float64 | float32 | *float32 | bool | *bool"),
				),
			),
		),
	)
}

// helpersScanArraysSglArrayItem builds the sglArrayItem declaration.
//
// Returns ast.Decl which declares it.
func helpersScanArraysSglArrayItem() ast.Decl {
	return single(
		"type",
		named("sglArrayItem", "", structure(field("text", id("string")), field("null", id("bool")))),
	)
}

// helpersScanArraysSglArrayWideBits builds the sglArrayWideBits const group declaration.
//
// Returns ast.Decl which declares it.
func helpersScanArraysSglArrayWideBits() ast.Decl {
	return group(
		"const",
		value("sglArrayWideBits", nil, num("64")),
		value("sglArrayNarrowBits", nil, num("32")),
	)
}

// helpersScanArraysErrSglArrayText builds the errSglArrayText declaration.
//
// Returns ast.Decl which declares it.
func helpersScanArraysErrSglArrayText() ast.Decl {
	return single(
		"var",
		value(
			"errSglArrayText",
			nil,
			calls("errors.New", str("sgl: not the text form of a one-dimensional array")),
		),
	)
}

// helpersScanArraysSglArrayScanner builds the sglArrayScanner declaration.
//
// Returns ast.Decl which declares it.
func helpersScanArraysSglArrayScanner() ast.Decl {
	return single(
		"type",
		named("sglArrayScanner", "E sglArrayElement", structure(field("dest", typ("*[]E")))),
	)
}

// helpersScanArraysSglScanArray builds the sglScanArray declaration.
//
// Returns ast.Decl which declares it.
func helpersScanArraysSglScanArray() ast.Decl {
	return function(
		"sglScanArray",
		"func[E sglArrayElement](dest *[]E) sglArrayScanner[E]",
		ret(composite(typ("sglArrayScanner[E]"), kv(id("dest"), id("dest")))),
	)
}

// helpersScanArraysSglArrayScannerScan builds the sglArrayScanner.Scan declaration.
//
// Returns ast.Decl which declares it.
func helpersScanArraysSglArrayScannerScan() ast.Decl {
	return method(
		"scanner sglArrayScanner[E]",
		"Scan",
		"func(source any) error",
		local(single("var", value("text", id("string")))),
		chooseType(
			nil,
			define("value", assert(id("source"), nil)),
			match(exprs(id("nil")), set(star(sel("scanner.dest")), id("nil")), ret(id("nil"))),
			match(exprs(id("string")), set(id("text"), id("value"))),
			match(exprs(typ("[]byte")), set(id("text"), calls("string", id("value")))),
			match(
				nil,
				set(star(sel("scanner.dest")), id("nil")),
				ret(
					calls(
						"fmt.Errorf",
						str("sgl: read array column: cannot read %T as an array's text"),
						id("source"),
					),
				),
			),
		),
		define("items, err", calls("sglArrayItems", id("text"))),
		when(
			op(id("err"), "==", id("nil")),
			set(id("err"), calls("sglFillArray", sel("scanner.dest"), id("items"))),
		),
		when(
			op(id("err"), "!=", id("nil")),
			set(star(sel("scanner.dest")), id("nil")),
			ret(calls("fmt.Errorf", str("sgl: read array column: %w"), id("err"))),
		),
		ret(id("nil")),
	)
}

// helpersScanArraysSglArrayItems builds the sglArrayItems declaration.
//
// Returns ast.Decl which declares it.
func helpersScanArraysSglArrayItems() ast.Decl {
	return function(
		"sglArrayItems",
		"func(text string) ([]sglArrayItem, error)",
		when(
			calls("strings.HasPrefix", id("text"), str("[")),
			define("_, after, found", calls("strings.Cut", id("text"), str("="))),
			when(un("!", id("found")), ret(id("nil"), id("errSglArrayText"))),
			set(id("text"), id("after")),
		),
		when(
			op(
				op(
					op(calls("len", id("text")), "<", num("2")),
					"||",
					op(index(id("text"), num("0")), "!=", char("'{'")),
				),
				"||",
				op(index(id("text"), op(calls("len", id("text")), "-", num("1"))), "!=", char("'}'")),
			),
			ret(id("nil"), id("errSglArrayText")),
		),
		define("body", slice(id("text"), num("1"), op(calls("len", id("text")), "-", num("1")), nil)),
		when(
			op(calls("strings.TrimSpace", id("body")), "==", str("")),
			ret(composite(typ("[]sglArrayItem")), id("nil")),
		),
		define(
			"items",
			calls(
				"make",
				typ("[]sglArrayItem"),
				num("0"),
				op(calls("strings.Count", id("body"), str(",")), "+", num("1")),
			),
		),
		loop(
			define("position", num("0")),
			nil,
			nil,
			define("item, next, err", calls("sglArrayNextItem", id("body"), id("position"))),
			when(op(id("err"), "!=", id("nil")), ret(id("nil"), id("err"))),
			set(id("items"), calls("append", id("items"), id("item"))),
			when(op(id("next"), "==", calls("len", id("body"))), ret(id("items"), id("nil"))),
			set(id("position"), op(id("next"), "+", num("1"))),
		),
	)
}

// helpersScanArraysSglArrayNextItem builds the sglArrayNextItem declaration.
//
// Returns ast.Decl which declares it.
func helpersScanArraysSglArrayNextItem() ast.Decl {
	return function(
		"sglArrayNextItem",
		"func(body string, position int) (sglArrayItem, int, error)",
		loop(
			nil,
			op(
				op(id("position"), "<", calls("len", id("body"))),
				"&&",
				calls("sglArraySpace", index(id("body"), id("position"))),
			),
			nil,
			step(id("position"), "++"),
		),
		when(
			op(
				op(id("position"), "<", calls("len", id("body"))),
				"&&",
				op(index(id("body"), id("position")), "==", char("'\"'")),
			),
			ret(calls("sglArrayQuotedItem", id("body"), op(id("position"), "+", num("1")))),
		),
		define("end", id("position")),
		loop(
			nil,
			op(
				op(id("end"), "<", calls("len", id("body"))),
				"&&",
				op(index(id("body"), id("end")), "!=", char("','")),
			),
			nil,
			when(
				op(
					op(
						op(
							op(index(id("body"), id("end")), "==", char("'{'")),
							"||",
							op(index(id("body"), id("end")), "==", char("'}'")),
						),
						"||",
						op(index(id("body"), id("end")), "==", char("'\"'")),
					),
					"||",
					op(index(id("body"), id("end")), "==", char("'\\\\'")),
				),
				ret(composite(id("sglArrayItem")), num("0"), id("errSglArrayText")),
			),
			step(id("end"), "++"),
		),
		define("last", id("end")),
		loop(
			nil,
			op(
				op(id("last"), ">", id("position")),
				"&&",
				calls("sglArraySpace", index(id("body"), op(id("last"), "-", num("1")))),
			),
			nil,
			step(id("last"), "--"),
		),
		define("element", slice(id("body"), id("position"), id("last"), nil)),
		when(
			op(id("element"), "==", str("")),
			ret(composite(id("sglArrayItem")), num("0"), id("errSglArrayText")),
		),
		ret(
			composite(
				id("sglArrayItem"),
				kv(id("text"), id("element")),
				kv(id("null"), calls("strings.EqualFold", id("element"), str("NULL"))),
			),
			id("end"),
			id("nil"),
		),
	)
}

// helpersScanArraysSglArrayQuotedItem builds the sglArrayQuotedItem declaration.
//
// Returns ast.Decl which declares it.
func helpersScanArraysSglArrayQuotedItem() ast.Decl {
	return function(
		"sglArrayQuotedItem",
		"func(body string, position int) (sglArrayItem, int, error)",
		define("start", id("position")),
		local(single("var", value("unescaped", typ("*strings.Builder")))),
		loop(
			nil,
			op(
				op(id("position"), "<", calls("len", id("body"))),
				"&&",
				op(index(id("body"), id("position")), "!=", char("'\"'")),
			),
			nil,
			when(
				op(index(id("body"), id("position")), "==", char("'\\\\'")),
				when(
					op(id("unescaped"), "==", id("nil")),
					set(id("unescaped"), un("&", composite(typ("strings.Builder")))),
				),
				do(calls("unescaped.WriteString", slice(id("body"), id("start"), id("position"), nil))),
				step(id("position"), "++"),
				when(
					op(id("position"), "==", calls("len", id("body"))),
					ret(composite(id("sglArrayItem")), num("0"), id("errSglArrayText")),
				),
				set(id("start"), id("position")),
			),
			step(id("position"), "++"),
		),
		when(
			op(id("position"), "==", calls("len", id("body"))),
			ret(composite(id("sglArrayItem")), num("0"), id("errSglArrayText")),
		),
		define("element", slice(id("body"), id("start"), id("position"), nil)),
		when(
			op(id("unescaped"), "!=", id("nil")),
			do(calls("unescaped.WriteString", id("element"))),
			set(id("element"), calls("unescaped.String")),
		),
		define("next, err", calls("sglArrayAfterItem", id("body"), op(id("position"), "+", num("1")))),
		ret(
			composite(id("sglArrayItem"), kv(id("text"), id("element")), kv(id("null"), id("false"))),
			id("next"),
			id("err"),
		),
	)
}

// helpersScanArraysSglArrayAfterItem builds the sglArrayAfterItem declaration.
//
// Returns ast.Decl which declares it.
func helpersScanArraysSglArrayAfterItem() ast.Decl {
	return function(
		"sglArrayAfterItem",
		"func(body string, position int) (int, error)",
		loop(
			nil,
			op(
				op(id("position"), "<", calls("len", id("body"))),
				"&&",
				calls("sglArraySpace", index(id("body"), id("position"))),
			),
			nil,
			step(id("position"), "++"),
		),
		when(
			op(
				op(id("position"), "<", calls("len", id("body"))),
				"&&",
				op(index(id("body"), id("position")), "!=", char("','")),
			),
			ret(num("0"), id("errSglArrayText")),
		),
		ret(id("position"), id("nil")),
	)
}

// helpersScanArraysSglArraySpace builds the sglArraySpace declaration.
//
// Returns ast.Decl which declares it.
func helpersScanArraysSglArraySpace() ast.Decl {
	return function(
		"sglArraySpace",
		"func(character byte) bool",
		choose(
			nil,
			id("character"),
			match(
				exprs(char("' '"), char("'\\t'"), char("'\\n'"), char("'\\r'"), char("'\\v'"), char("'\\f'")),
				ret(id("true")),
			),
			match(nil, ret(id("false"))),
		),
	)
}

// helpersScanArraysSglFillArray builds the sglFillArray declaration.
//
// Returns ast.Decl which declares it.
func helpersScanArraysSglFillArray() ast.Decl {
	return function(
		"sglFillArray",
		"func[E sglArrayElement](dest *[]E, items []sglArrayItem) error",
		chooseType(
			nil,
			define("typed", assert(calls("any", id("dest")), nil)),
			match(
				exprs(star(typ("[]string"))),
				ret(calls("sglFillArrayValues", id("typed"), id("items"), id("sglArrayText"))),
			),
			match(
				exprs(star(typ("[]*string"))),
				ret(calls("sglFillArrayPointers", id("typed"), id("items"), id("sglArrayText"))),
			),
			match(
				exprs(star(typ("[]int64"))),
				ret(
					calls("sglFillArrayValues", id("typed"), id("items"), index(id("sglArrayInteger"), id("int64"))),
				),
			),
			match(
				exprs(star(typ("[]*int64"))),
				ret(
					calls(
						"sglFillArrayPointers",
						id("typed"),
						id("items"),
						index(id("sglArrayInteger"), id("int64")),
					),
				),
			),
			match(
				exprs(star(typ("[]int32"))),
				ret(
					calls("sglFillArrayValues", id("typed"), id("items"), index(id("sglArrayInteger"), id("int32"))),
				),
			),
			match(
				exprs(star(typ("[]*int32"))),
				ret(
					calls(
						"sglFillArrayPointers",
						id("typed"),
						id("items"),
						index(id("sglArrayInteger"), id("int32")),
					),
				),
			),
			match(
				exprs(star(typ("[]int16"))),
				ret(
					calls("sglFillArrayValues", id("typed"), id("items"), index(id("sglArrayInteger"), id("int16"))),
				),
			),
			match(
				exprs(star(typ("[]*int16"))),
				ret(
					calls(
						"sglFillArrayPointers",
						id("typed"),
						id("items"),
						index(id("sglArrayInteger"), id("int16")),
					),
				),
			),
			match(
				exprs(star(typ("[]int"))),
				ret(
					calls("sglFillArrayValues", id("typed"), id("items"), index(id("sglArrayInteger"), id("int"))),
				),
			),
			match(
				exprs(star(typ("[]*int"))),
				ret(
					calls("sglFillArrayPointers", id("typed"), id("items"), index(id("sglArrayInteger"), id("int"))),
				),
			),
			match(
				exprs(star(typ("[]float64"))),
				ret(
					calls("sglFillArrayValues", id("typed"), id("items"), index(id("sglArrayFloat"), id("float64"))),
				),
			),
			match(
				exprs(star(typ("[]*float64"))),
				ret(
					calls(
						"sglFillArrayPointers",
						id("typed"),
						id("items"),
						index(id("sglArrayFloat"), id("float64")),
					),
				),
			),
			match(
				exprs(star(typ("[]float32"))),
				ret(
					calls("sglFillArrayValues", id("typed"), id("items"), index(id("sglArrayFloat"), id("float32"))),
				),
			),
			match(
				exprs(star(typ("[]*float32"))),
				ret(
					calls(
						"sglFillArrayPointers",
						id("typed"),
						id("items"),
						index(id("sglArrayFloat"), id("float32")),
					),
				),
			),
			match(
				exprs(star(typ("[]bool"))),
				ret(calls("sglFillArrayValues", id("typed"), id("items"), id("sglArrayBool"))),
			),
			match(
				exprs(star(typ("[]*bool"))),
				ret(calls("sglFillArrayPointers", id("typed"), id("items"), id("sglArrayBool"))),
			),
			match(nil, ret(calls("fmt.Errorf", str("cannot read an array into %T"), star(id("dest"))))),
		),
	)
}

// helpersScanArraysSglFillArrayValues builds the sglFillArrayValues declaration.
//
// Returns ast.Decl which declares it.
func helpersScanArraysSglFillArrayValues() ast.Decl {
	return function(
		"sglFillArrayValues",
		"func[T any](dest *[]T, items []sglArrayItem, parse func(string) (T, error)) error",
		define("values", calls("make", typ("[]T"), calls("len", id("items")))),
		each(
			id("index"),
			id("item"),
			":=",
			id("items"),
			when(
				sel("item.null"),
				ret(
					calls(
						"fmt.Errorf",
						str("element %d: converting NULL to %T is unsupported"),
						id("index"),
						index(id("values"), id("index")),
					),
				),
			),
			define("value, err", calls("parse", sel("item.text"))),
			when(
				op(id("err"), "!=", id("nil")),
				ret(calls("fmt.Errorf", str("element %d: %w"), id("index"), id("err"))),
			),
			set(index(id("values"), id("index")), id("value")),
		),
		set(star(id("dest")), id("values")),
		ret(id("nil")),
	)
}

// helpersScanArraysSglFillArrayPointers builds the sglFillArrayPointers declaration.
//
// Returns ast.Decl which declares it.
func helpersScanArraysSglFillArrayPointers() ast.Decl {
	return function(
		"sglFillArrayPointers",
		"func[T any](dest *[]*T, items []sglArrayItem, parse func(string) (T, error)) error",
		define("pointers", calls("make", typ("[]*T"), calls("len", id("items")))),
		define("values", calls("make", typ("[]T"), calls("len", id("items")))),
		each(
			id("index"),
			id("item"),
			":=",
			id("items"),
			when(sel("item.null"), jump("continue", "")),
			define("value, err", calls("parse", sel("item.text"))),
			when(
				op(id("err"), "!=", id("nil")),
				ret(calls("fmt.Errorf", str("element %d: %w"), id("index"), id("err"))),
			),
			set(index(id("values"), id("index")), id("value")),
			set(index(id("pointers"), id("index")), un("&", index(id("values"), id("index")))),
		),
		set(star(id("dest")), id("pointers")),
		ret(id("nil")),
	)
}

// helpersScanArraysSglArrayText builds the sglArrayText declaration.
//
// Returns ast.Decl which declares it.
func helpersScanArraysSglArrayText() ast.Decl {
	return function("sglArrayText", "func(text string) (string, error)", ret(id("text"), id("nil")))
}

// helpersScanArraysSglArrayInteger builds the sglArrayInteger declaration.
//
// Returns ast.Decl which declares it.
func helpersScanArraysSglArrayInteger() ast.Decl {
	return function(
		"sglArrayInteger",
		"func[T int64 | int32 | int16 | int](text string) (T, error)",
		define("value, err", calls("strconv.ParseInt", id("text"), num("10"), id("sglArrayWideBits"))),
		when(op(id("err"), "!=", id("nil")), ret(num("0"), id("err"))),
		branch(
			define("converted", calls("T", id("value"))),
			op(calls("int64", id("converted")), "==", id("value")),
			stmts(ret(id("converted"), id("nil"))),
			nil,
		),
		ret(
			num("0"),
			un(
				"&",
				composite(
					typ("strconv.NumError"),
					kv(id("Func"), str("ParseInt")),
					kv(id("Num"), id("text")),
					kv(id("Err"), sel("strconv.ErrRange")),
				),
			),
		),
	)
}

// helpersScanArraysSglArrayFloat builds the sglArrayFloat declaration.
//
// Returns ast.Decl which declares it.
func helpersScanArraysSglArrayFloat() ast.Decl {
	return function(
		"sglArrayFloat",
		"func[T float64 | float32](text string) (T, error)",
		local(single("var", value("zero", id("T")))),
		define("bits", id("sglArrayWideBits")),
		branch(
			define("_, single", assert(calls("any", id("zero")), id("float32"))),
			id("single"),
			stmts(set(id("bits"), id("sglArrayNarrowBits"))),
			nil,
		),
		define("value, err", calls("strconv.ParseFloat", id("text"), id("bits"))),
		ret(calls("T", id("value")), id("err")),
	)
}

// helpersScanArraysSglArrayBool builds the sglArrayBool declaration.
//
// Returns ast.Decl which declares it.
func helpersScanArraysSglArrayBool() ast.Decl {
	return function(
		"sglArrayBool",
		"func(text string) (bool, error)",
		choose(
			nil,
			id("text"),
			match(exprs(str("t")), ret(id("true"), id("nil"))),
			match(exprs(str("f")), ret(id("false"), id("nil"))),
			match(nil, ret(id("false"), calls("fmt.Errorf", str("invalid boolean %q"), id("text")))),
		),
	)
}
