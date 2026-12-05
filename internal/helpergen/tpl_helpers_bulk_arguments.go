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

// helpersBulkArgumentsTemplate generates internal/gogen/helpers/source/bulk_arguments.go.
var helpersBulkArgumentsTemplate = Template{
	Declarations: helpersBulkArgumentsDeclarations,
	Path:         "internal/gogen/helpers/source/bulk_arguments.go",
	Package:      "source",
	Imports: []string{
		"math",
		"reflect",
		"slices",
		"bulkUnsafe unsafe",
	},
	Ignored: false,
}

// helpersBulkArgumentsDeclarations builds the declarations of bulk_arguments.go.
//
// Returns []ast.Decl which holds them in source order.
func helpersBulkArgumentsDeclarations() []ast.Decl {
	return []ast.Decl{
		helpersBulkArgumentsSglBulkBlockSize(),
		helpersBulkArgumentsSglBulkPageWidth(),
		helpersBulkArgumentsSglBulkColumn(),
		helpersBulkArgumentsSglBulkStoreSharedText(),
		helpersBulkArgumentsSglBulkWriteStatic(),
		helpersBulkArgumentsSglBulkInt64Block(),
		helpersBulkArgumentsSglBulkStoreBlock(),
		helpersBulkArgumentsSglBulkOwned(),
		helpersBulkArgumentsSglBulkStaticValues(),
		helpersBulkArgumentsSglBulkPair(),
		helpersBulkArgumentsSglBulkOwnedPair(),
		helpersBulkArgumentsSglBulkText(),
		helpersBulkArgumentsSglBulkIntegerText(),
		helpersBulkArgumentsSglBulkPageValues(),
		helpersBulkArgumentsSglBulkInt64Page(),
		helpersBulkArgumentsSglBulkBindPage(),
		helpersBulkArgumentsSglBulkPageText(),
		helpersBulkArgumentsSglBulkStartsNewRun(),
	}
}

// helpersBulkArgumentsSglBulkBlockSize builds the sglBulkBlockSize const group
// declaration.
//
// Returns ast.Decl which declares it.
func helpersBulkArgumentsSglBulkBlockSize() ast.Decl {
	return group(
		"const",
		value("sglBulkBlockSize", nil, num("8")),
		value("sglBulkInt64BlockSize", nil, num("32")),
	)
}

// helpersBulkArgumentsSglBulkPageWidth builds the sglBulkPageWidth const group
// declaration.
//
// Returns ast.Decl which declares it.
func helpersBulkArgumentsSglBulkPageWidth() ast.Decl {
	return group(
		"const",
		value("sglBulkPageWidth", nil, num("1024")),
		value("sglBulkPageWarm", nil, num("32")),
		value("sglBulkPageObservation", nil, num("92")),
	)
}

// helpersBulkArgumentsSglBulkColumn builds the sglBulkColumn declaration.
//
// Returns ast.Decl which declares it.
func helpersBulkArgumentsSglBulkColumn() ast.Decl {
	return function(
		"sglBulkColumn",
		"func[R, T any](args []any, rows []R, slot, width int, read func(R) T)",
		branch(
			define("readInt64, ok", assert(calls("any", id("read")), typ("func(R) int64"))),
			id("ok"),
			stmts(
				loop(
					nil,
					op(calls("len", id("rows")), ">=", id("sglBulkInt64BlockSize")),
					nil,
					do(calls("sglBulkInt64Block", id("args"), id("rows"), id("slot"), id("width"), id("readInt64"))),
					set(id("rows"), slice(id("rows"), id("sglBulkInt64BlockSize"), nil, nil)),
					assign(exprs(id("slot")), "+=", op(id("sglBulkInt64BlockSize"), "*", id("width"))),
				),
			),
			nil,
		),
		loop(
			nil,
			op(calls("len", id("rows")), ">=", id("sglBulkBlockSize")),
			nil,
			local(single("var", value("block", typ("[sglBulkBlockSize]T")))),
			each(
				id("index"),
				nil,
				":=",
				id("block"),
				set(index(id("block"), id("index")), calls("read", index(id("rows"), id("index")))),
			),
			set(id("rows"), slice(id("rows"), id("sglBulkBlockSize"), nil, nil)),
			branch(
				define(
					"texts, ok",
					assert(calls("any", un("&", id("block"))), typ("*[sglBulkBlockSize]string")),
				),
				op(
					id("ok"),
					"&&",
					calls("sglBulkStoreSharedText", id("args"), id("slot"), id("width"), id("texts")),
				),
				stmts(
					assign(exprs(id("slot")), "+=", op(id("sglBulkBlockSize"), "*", id("width"))),
					jump("continue", ""),
				),
				nil,
			),
			when(
				calls("sglBulkStaticValues", slice(id("block"), nil, nil, nil)),
				do(calls("sglBulkWriteStatic", id("args"), id("slot"), id("width"), un("&", id("block")))),
				assign(exprs(id("slot")), "+=", op(id("sglBulkBlockSize"), "*", id("width"))),
				jump("continue", ""),
			),
			define("owned", calls("reflect.ValueOf", id("block"))),
			each(
				id("index"),
				nil,
				":=",
				id("block"),
				set(index(id("args"), id("slot")), call(dot(calls("owned.Index", id("index")), "Interface"))),
				assign(exprs(id("slot")), "+=", id("width")),
			),
		),
		each(
			id("_"),
			id("row"),
			":=",
			id("rows"),
			set(index(id("args"), id("slot")), calls("read", id("row"))),
			assign(exprs(id("slot")), "+=", id("width")),
		),
	)
}

// helpersBulkArgumentsSglBulkStoreSharedText builds the sglBulkStoreSharedText
// declaration.
//
// Returns ast.Decl which declares it.
func helpersBulkArgumentsSglBulkStoreSharedText() ast.Decl {
	return function(
		"sglBulkStoreSharedText",
		"func(args []any, slot, width int, texts *[sglBulkBlockSize]string) bool",
		define("first", index(id("texts"), num("0"))),
		when(
			op(
				op(id("first"), "==", str("")),
				"||",
				calls(
					"slices.ContainsFunc",
					slice(id("texts"), num("1"), nil, nil),
					closure(
						"func(text string) bool",
						ret(
							op(
								op(calls("len", id("text")), "!=", calls("len", id("first"))),
								"||",
								op(
									calls("bulkUnsafe.StringData", id("text")),
									"!=",
									calls("bulkUnsafe.StringData", id("first")),
								),
							),
						),
					),
				),
			),
			ret(id("false")),
		),
		define("boxed", calls("any", id("first"))),
		each(
			nil,
			nil,
			"",
			id("texts"),
			set(index(id("args"), id("slot")), id("boxed")),
			assign(exprs(id("slot")), "+=", id("width")),
		),
		ret(id("true")),
	)
}

// helpersBulkArgumentsSglBulkWriteStatic builds the sglBulkWriteStatic declaration.
//
// Returns ast.Decl which declares it.
func helpersBulkArgumentsSglBulkWriteStatic() ast.Decl {
	return function(
		"sglBulkWriteStatic",
		"func[T any](args []any, slot, width int, block *[sglBulkBlockSize]T)",
		each(
			id("_"),
			id("value"),
			":=",
			id("block"),
			set(index(id("args"), id("slot")), id("value")),
			assign(exprs(id("slot")), "+=", id("width")),
		),
	)
}

// helpersBulkArgumentsSglBulkInt64Block builds the sglBulkInt64Block declaration.
//
// Returns ast.Decl which declares it.
func helpersBulkArgumentsSglBulkInt64Block() ast.Decl {
	return function(
		"sglBulkInt64Block",
		"func[R any](args []any, rows []R, slot, width int, read func(R) int64)",
		local(single("var", value("block", typ("[sglBulkInt64BlockSize]int64")))),
		define("allBoxed", id("true")),
		each(
			id("index"),
			nil,
			":=",
			id("block"),
			define("value", calls("read", index(id("rows"), id("index")))),
			set(index(id("block"), id("index")), id("value")),
			when(
				op(op(id("value"), ">=", num("0")), "&&", op(id("value"), "<=", sel("math.MaxUint8"))),
				set(id("allBoxed"), id("false")),
			),
		),
		when(
			id("allBoxed"),
			do(
				calls(
					"sglBulkOwned",
					id("args"),
					id("slot"),
					id("width"),
					calls("reflect.ValueOf", id("block")),
				),
			),
			ret(),
		),
		loop(
			define("start", num("0")),
			op(id("start"), "<", calls("len", id("block"))),
			assign(exprs(id("start")), "+=", id("sglBulkBlockSize")),
			do(
				calls(
					"sglBulkStoreBlock",
					id("args"),
					op(id("slot"), "+", op(id("start"), "*", id("width"))),
					id("width"),
					call(typ("[sglBulkBlockSize]int64"), slice(id("block"), id("start"), nil, nil)),
				),
			),
		),
	)
}

// helpersBulkArgumentsSglBulkStoreBlock builds the sglBulkStoreBlock declaration.
//
// Returns ast.Decl which declares it.
func helpersBulkArgumentsSglBulkStoreBlock() ast.Decl {
	return function(
		"sglBulkStoreBlock",
		"func(args []any, slot, width int, block [sglBulkBlockSize]int64)",
		when(
			un("!", calls("sglBulkStaticValues", slice(id("block"), nil, nil, nil))),
			do(
				calls(
					"sglBulkOwned",
					id("args"),
					id("slot"),
					id("width"),
					calls("reflect.ValueOf", id("block")),
				),
			),
			ret(),
		),
		do(calls("sglBulkWriteStatic", id("args"), id("slot"), id("width"), un("&", id("block")))),
	)
}

// helpersBulkArgumentsSglBulkOwned builds the sglBulkOwned declaration.
//
// Returns ast.Decl which declares it.
func helpersBulkArgumentsSglBulkOwned() ast.Decl {
	return function(
		"sglBulkOwned",
		"func(args []any, slot, width int, owned reflect.Value)",
		each(
			id("index"),
			nil,
			":=",
			calls("owned.Len"),
			set(index(id("args"), id("slot")), call(dot(calls("owned.Index", id("index")), "Interface"))),
			assign(exprs(id("slot")), "+=", id("width")),
		),
	)
}

// helpersBulkArgumentsSglBulkStaticValues builds the sglBulkStaticValues declaration.
//
// Returns ast.Decl which declares it.
func helpersBulkArgumentsSglBulkStaticValues() ast.Decl {
	return function(
		"sglBulkStaticValues",
		"func[T any](values []T) bool",
		choose(
			nil,
			call(dot(call(index(sel("reflect.TypeFor"), id("T"))), "Kind")),
			match(
				exprs(sel("reflect.Bool"), sel("reflect.Int8"), sel("reflect.Uint8"), sel("reflect.Pointer")),
				ret(id("true")),
			),
			match(
				exprs(sel("reflect.Int"), sel("reflect.Int16"), sel("reflect.Int32"), sel("reflect.Int64")),
				chooseType(
					nil,
					define("integers", assert(calls("any", id("values")), nil)),
					match(
						exprs(typ("[]int32")),
						ret(
							un(
								"!",
								calls(
									"slices.ContainsFunc",
									id("integers"),
									inline(closure(
										"func(v int32) bool",
										ret(op(op(id("v"), "<", num("0")), "||", op(id("v"), ">", sel("math.MaxUint8")))),
									)),
								),
							),
						),
					),
					match(
						exprs(typ("[]int64")),
						ret(
							un(
								"!",
								calls(
									"slices.ContainsFunc",
									id("integers"),
									inline(closure(
										"func(v int64) bool",
										ret(op(op(id("v"), "<", num("0")), "||", op(id("v"), ">", sel("math.MaxUint8")))),
									)),
								),
							),
						),
					),
				),
				ret(
					un(
						"!",
						calls(
							"slices.ContainsFunc",
							id("values"),
							closure(
								"func(v T) bool",
								define("n", call(dot(calls("reflect.ValueOf", id("v")), "Int"))),
								ret(op(op(id("n"), "<", num("0")), "||", op(id("n"), ">", sel("math.MaxUint8")))),
							),
						),
					),
				),
			),
			match(
				exprs(
					sel("reflect.Uint"),
					sel("reflect.Uint16"),
					sel("reflect.Uint32"),
					sel("reflect.Uint64"),
					sel("reflect.Uintptr"),
				),
				ret(
					un(
						"!",
						calls(
							"slices.ContainsFunc",
							id("values"),
							inline(closure(
								"func(v T) bool",
								ret(op(call(dot(calls("reflect.ValueOf", id("v")), "Uint")), ">", sel("math.MaxUint8"))),
							)),
						),
					),
				),
			),
			match(
				exprs(sel("reflect.Float32")),
				ret(
					un(
						"!",
						calls(
							"slices.ContainsFunc",
							id("values"),
							inline(closure(
								"func(v T) bool",
								ret(
									op(
										calls(
											"math.Float32bits",
											calls("float32", call(dot(calls("reflect.ValueOf", id("v")), "Float"))),
										),
										">",
										sel("math.MaxUint8"),
									),
								),
							)),
						),
					),
				),
			),
			match(
				exprs(sel("reflect.Float64")),
				ret(
					un(
						"!",
						calls(
							"slices.ContainsFunc",
							id("values"),
							inline(closure(
								"func(v T) bool",
								ret(
									op(
										calls("math.Float64bits", call(dot(calls("reflect.ValueOf", id("v")), "Float"))),
										">",
										sel("math.MaxUint8"),
									),
								),
							)),
						),
					),
				),
			),
			match(
				exprs(sel("reflect.String")),
				ret(
					un(
						"!",
						calls(
							"slices.ContainsFunc",
							id("values"),
							inline(closure(
								"func(v T) bool",
								ret(op(call(dot(calls("reflect.ValueOf", id("v")), "Len")), "!=", num("0"))),
							)),
						),
					),
				),
			),
			match(nil, ret(id("false"))),
		),
	)
}

// helpersBulkArgumentsSglBulkPair builds the sglBulkPair declaration.
//
// Returns ast.Decl which declares it.
func helpersBulkArgumentsSglBulkPair() ast.Decl {
	return function(
		"sglBulkPair",
		"func[A, B any](first A, second B) (left, right any)",
		when(
			op(
				calls("sglBulkStaticValues", composite(typ("[]A"), id("first"))),
				"||",
				calls("sglBulkStaticValues", composite(typ("[]B"), id("second"))),
			),
			ret(id("first"), id("second")),
		),
		ret(calls("sglBulkOwnedPair", id("first"), id("second"))),
	)
}

// helpersBulkArgumentsSglBulkOwnedPair builds the sglBulkOwnedPair declaration.
//
// Returns ast.Decl which declares it.
func helpersBulkArgumentsSglBulkOwnedPair() ast.Decl {
	return function(
		"sglBulkOwnedPair",
		"func[A, B any](first A, second B) (left, right any)",
		define(
			"pair",
			calls(
				"reflect.ValueOf",
				composite(
					structure(field("First", id("A")), field("Second", id("B"))),
					id("first"),
					id("second"),
				),
			),
		),
		ret(
			call(dot(calls("pair.Field", num("0")), "Interface")),
			call(dot(calls("pair.Field", num("1")), "Interface")),
		),
	)
}

// helpersBulkArgumentsSglBulkText builds the sglBulkText declaration.
//
// Returns ast.Decl which declares it.
func helpersBulkArgumentsSglBulkText() ast.Decl {
	return single(
		"type",
		named("sglBulkText", "", structure(field("boxed", id("any")), field("text", id("string")))),
	)
}

// helpersBulkArgumentsSglBulkIntegerText builds the sglBulkIntegerText declaration.
//
// Returns ast.Decl which declares it.
func helpersBulkArgumentsSglBulkIntegerText() ast.Decl {
	return function(
		"sglBulkIntegerText",
		"func[I ~int | ~int16 | ~int32 | ~int64 | ~uint | ~uint16 | ~uint32 | ~uint64 | ~uintptr, S ~string](previous *sglBulkText, id I, text S) (number, value any)",
		when(
			op(
				op(
					op(sel("previous.boxed"), "!=", id("nil")),
					"&&",
					op(calls("len", sel("previous.text")), "==", calls("len", id("text"))),
				),
				"&&",
				op(
					calls("bulkUnsafe.StringData", sel("previous.text")),
					"==",
					calls("bulkUnsafe.StringData", calls("string", id("text"))),
				),
			),
			ret(id("id"), sel("previous.boxed")),
		),
		set(sel("previous.text"), calls("string", id("text"))),
		when(
			op(
				op(calls("uint64", id("id")), "<=", sel("math.MaxUint8")),
				"||",
				op(id("text"), "==", str("")),
			),
			set(sel("previous.boxed"), id("text")),
			ret(id("id"), sel("previous.boxed")),
		),
		assign(
			exprs(id("number"), sel("previous.boxed")),
			"=",
			calls("sglBulkOwnedPair", id("id"), id("text")),
		),
		ret(id("number"), sel("previous.boxed")),
	)
}

// helpersBulkArgumentsSglBulkPageValues builds the sglBulkPageValues declaration.
//
// Returns ast.Decl which declares it.
func helpersBulkArgumentsSglBulkPageValues() ast.Decl {
	return single("type", named("sglBulkPageValues", "", typ("[sglBulkPageWidth]int64")))
}

// helpersBulkArgumentsSglBulkInt64Page builds the sglBulkInt64Page declaration.
//
// Returns ast.Decl which declares it.
func helpersBulkArgumentsSglBulkInt64Page() ast.Decl {
	return single(
		"type",
		named(
			"sglBulkInt64Page",
			"",
			structure(
				field("owned", typ("reflect.Value")),
				field("base, last", id("uint64")),
				field("total, next, deadline, uses, streak", id("int")),
				field("reverse, off", id("bool")),
			),
		),
	)
}

// helpersBulkArgumentsSglBulkBindPage builds the sglBulkBindPage declaration.
//
// Returns ast.Decl which declares it.
func helpersBulkArgumentsSglBulkBindPage() ast.Decl {
	return function(
		"sglBulkBindPage",
		"func(p *sglBulkInt64Page, memo *sglBulkText, index int, id int64, text string) (number, value any)",
		define("key", calls("uint64", id("id"))),
		define("last", sel("p.last")),
		set(sel("p.last"), id("key")),
		when(
			calls("p.owned.IsValid"),
			branch(
				define("at", op(id("key"), "-", sel("p.base"))),
				op(id("at"), "<", id("sglBulkPageWidth")),
				stmts(
					step(sel("p.uses"), "++"),
					ret(
						call(dot(calls("p.owned.Index", calls("int", id("at"))), "Interface")),
						calls("sglBulkPageText", id("memo"), id("text")),
					),
				),
				nil,
			),
			when(
				op(sel("p.uses"), "<", op(id("sglBulkPageWidth"), "/", num("2"))),
				set(sel("p.off"), id("true")),
				ret(calls("sglBulkIntegerText", id("memo"), id("id"), id("text"))),
			),
			set(sel("p.owned"), composite(typ("reflect.Value"))),
			set(sel("p.deadline"), op(id("index"), "+", id("sglBulkPageObservation"))),
			set(sel("p.streak"), num("1")),
		),
		when(
			op(
				op(id("index"), ">=", sel("p.deadline")),
				"||",
				op(op(sel("p.total"), "-", id("index")), "<", op(id("sglBulkPageWidth"), "/", num("2"))),
			),
			set(sel("p.off"), id("true")),
			ret(calls("sglBulkIntegerText", id("memo"), id("id"), id("text"))),
		),
		define("backwards", op(op(id("last"), "-", id("key")), "==", num("1"))),
		when(
			calls("sglBulkStartsNewRun", id("index"), id("key"), id("last"), id("backwards")),
			set(sel("p.streak"), num("1")),
			ret(calls("sglBulkIntegerText", id("memo"), id("id"), id("text"))),
		),
		branch(
			nil,
			op(op(sel("p.streak"), "<", num("2")), "||", op(sel("p.reverse"), "!=", id("backwards"))),
			stmts(assign(exprs(sel("p.streak"), sel("p.reverse")), "=", num("2"), id("backwards"))),
			block(step(sel("p.streak"), "++")),
		),
		when(
			op(op(sel("p.streak"), "<", id("sglBulkPageWarm")), "||", op(id("index"), "<", sel("p.next"))),
			ret(calls("sglBulkIntegerText", id("memo"), id("id"), id("text"))),
		),
		set(sel("p.base"), id("key")),
		when(
			id("backwards"),
			assign(exprs(sel("p.base")), "-=", op(id("sglBulkPageWidth"), "-", num("1"))),
		),
		local(single("var", value("values", id("sglBulkPageValues")))),
		each(
			id("i"),
			nil,
			":=",
			id("values"),
			set(
				index(id("values"), id("i")),
				calls("int64", op(sel("p.base"), "+", calls("uint64", id("i")))),
			),
		),
		set(sel("p.owned"), calls("reflect.ValueOf", id("values"))),
		assign(
			exprs(sel("p.next"), sel("p.uses")),
			"=",
			op(id("index"), "+", id("sglBulkPageWidth")),
			num("1"),
		),
		ret(
			call(dot(calls("p.owned.Index", calls("int", op(id("key"), "-", sel("p.base")))), "Interface")),
			calls("sglBulkPageText", id("memo"), id("text")),
		),
	)
}

// helpersBulkArgumentsSglBulkPageText builds the sglBulkPageText declaration.
//
// Returns ast.Decl which declares it.
func helpersBulkArgumentsSglBulkPageText() ast.Decl {
	return function(
		"sglBulkPageText",
		"func(memo *sglBulkText, text string) any",
		when(
			op(
				op(
					op(sel("memo.boxed"), "==", id("nil")),
					"||",
					op(calls("len", sel("memo.text")), "!=", calls("len", id("text"))),
				),
				"||",
				op(
					calls("bulkUnsafe.StringData", sel("memo.text")),
					"!=",
					calls("bulkUnsafe.StringData", id("text")),
				),
			),
			assign(exprs(sel("memo.text"), sel("memo.boxed")), "=", id("text"), id("text")),
		),
		ret(sel("memo.boxed")),
	)
}

// helpersBulkArgumentsSglBulkStartsNewRun builds the sglBulkStartsNewRun declaration.
//
// Returns ast.Decl which declares it.
func helpersBulkArgumentsSglBulkStartsNewRun() ast.Decl {
	return function(
		"sglBulkStartsNewRun",
		"func(index int, key, last uint64, backwards bool) bool",
		ret(
			op(
				op(
					op(op(id("index"), "==", num("0")), "||", op(id("key"), "<=", sel("math.MaxUint8"))),
					"||",
					op(id("last"), "<=", sel("math.MaxUint8")),
				),
				"||",
				paren(op(un("!", id("backwards")), "&&", op(op(id("key"), "-", id("last")), "!=", num("1")))),
			),
		),
	)
}
