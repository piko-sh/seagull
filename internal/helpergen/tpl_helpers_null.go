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

// helpersNullTemplate generates internal/gogen/helpers/source/null.go.
var helpersNullTemplate = Template{
	Declarations: helpersNullDeclarations,
	Path:         "internal/gogen/helpers/source/null.go",
	Package:      "source",
	Imports: []string{
		"database/sql",
		"database/sql/driver",
		"math",
		"strconv",
	},
	Ignored: false,
}

// helpersNullDeclarations builds the declarations of null.go.
//
// Returns []ast.Decl which holds them in source order.
func helpersNullDeclarations() []ast.Decl {
	return []ast.Decl{
		helpersNullSglTextBits8(),
		helpersNullSglNullRawValue(),
		helpersNullSglReadsTextNumbers(),
		helpersNullNull(),
		helpersNullNullOf(),
		helpersNullNullFrom(),
		helpersNullNullGet(),
		helpersNullNullPtr(),
		helpersNullNullIsZero(),
		helpersNullNullScan(),
		helpersNullNullValue(),
		helpersNullNullMarshalJSON(),
		helpersNullNullUnmarshalJSON(),
		helpersNullSglNullStoreInteger(),
		helpersNullSglNullStoreFloat(),
		helpersNullSglStoreExact(),
		helpersNullSglStoreTextValue(),
		helpersNullSglStoreTextInteger(),
		helpersNullSglParseTextInt(),
		helpersNullSglParseTextUint(),
		helpersNullSglParseTextFloat(),
	}
}

// helpersNullSglTextBits8 builds the sglTextBits8 const group declaration.
//
// Returns ast.Decl which declares it.
func helpersNullSglTextBits8() ast.Decl {
	return group(
		"const",
		value("sglTextBits8", nil, num("8")),
		value("sglTextBits16", nil, num("16")),
		value("sglTextBits32", nil, num("32")),
		value("sglTextBits64", nil, num("64")),
	)
}

// helpersNullSglNullRawValue builds the sglNullRawValue declaration.
//
// Returns ast.Decl which declares it.
func helpersNullSglNullRawValue() ast.Decl {
	return directed(single("const", value("sglNullRawValue", nil, id("false"))), "inline rawValue")
}

// helpersNullSglReadsTextNumbers builds the sglReadsTextNumbers declaration.
//
// Returns ast.Decl which declares it.
func helpersNullSglReadsTextNumbers() ast.Decl {
	return directed(
		single("const", value("sglReadsTextNumbers", nil, id("true"))),
		"inline readsTextNumbers",
	)
}

// helpersNullNull builds the Null declaration.
//
// Returns ast.Decl which declares it.
func helpersNullNull() ast.Decl {
	return single(
		"type",
		named("Null", "T any", structure(field("V", id("T")), field("Valid", id("bool")))),
	)
}

// helpersNullNullOf builds the NullOf declaration.
//
// Returns ast.Decl which declares it.
func helpersNullNullOf() ast.Decl {
	return function(
		"NullOf",
		"func[T any](value T) Null[T]",
		ret(composite(typ("Null[T]"), kv(id("V"), id("value")), kv(id("Valid"), id("true")))),
	)
}

// helpersNullNullFrom builds the NullFrom declaration.
//
// Returns ast.Decl which declares it.
func helpersNullNullFrom() ast.Decl {
	return function(
		"NullFrom",
		"func[T any](pointer *T) Null[T]",
		when(op(id("pointer"), "==", id("nil")), ret(composite(typ("Null[T]")))),
		ret(composite(typ("Null[T]"), kv(id("V"), star(id("pointer"))), kv(id("Valid"), id("true")))),
	)
}

// helpersNullNullGet builds the Null.Get declaration.
//
// Returns ast.Decl which declares it.
func helpersNullNullGet() ast.Decl {
	return method("n Null[T]", "Get", "func() (T, bool)", ret(sel("n.V"), sel("n.Valid")))
}

// helpersNullNullPtr builds the Null.Ptr declaration.
//
// Returns ast.Decl which declares it.
func helpersNullNullPtr() ast.Decl {
	return method(
		"n Null[T]",
		"Ptr",
		"func() *T",
		when(un("!", sel("n.Valid")), ret(id("nil"))),
		define("value", sel("n.V")),
		ret(un("&", id("value"))),
	)
}

// helpersNullNullIsZero builds the Null.IsZero declaration.
//
// Returns ast.Decl which declares it.
func helpersNullNullIsZero() ast.Decl {
	return method("n Null[T]", "IsZero", "func() bool", ret(un("!", sel("n.Valid"))))
}

// helpersNullNullScan builds the Null.Scan declaration.
//
// Returns ast.Decl which declares it.
func helpersNullNullScan() ast.Decl {
	return method(
		"n *Null[T]",
		"Scan",
		"func(source any) error",
		when(
			id("sglReadsTextNumbers"),
			branch(
				define("data, ok", assert(id("source"), typ("[]byte"))),
				op(id("ok"), "&&", calls("sglStoreTextValue", un("&", sel("n.V")), id("data"))),
				stmts(set(sel("n.Valid"), id("true")), ret(id("nil"))),
				nil,
			),
		),
		chooseType(
			nil,
			define("value", assert(id("source"), nil)),
			match(exprs(id("nil")), set(star(id("n")), composite(typ("Null[T]"))), ret(id("nil"))),
			match(
				exprs(id("int64")),
				when(
					calls("sglNullStoreInteger", calls("any", un("&", sel("n.V"))), id("value")),
					set(sel("n.Valid"), id("true")),
					ret(id("nil")),
				),
			),
			match(
				exprs(id("float64")),
				when(
					calls("sglNullStoreFloat", calls("any", un("&", sel("n.V"))), id("value")),
					set(sel("n.Valid"), id("true")),
					ret(id("nil")),
				),
			),
			match(
				exprs(star(id("T"))),
				when(
					op(id("value"), "==", id("nil")),
					set(star(id("n")), composite(typ("Null[T]"))),
					ret(id("nil")),
				),
				assign(exprs(sel("n.V"), sel("n.Valid")), "=", star(id("value")), id("true")),
				ret(id("nil")),
			),
			match(
				exprs(id("T")),
				assign(exprs(sel("n.V"), sel("n.Valid")), "=", id("value"), id("true")),
				ret(id("nil")),
			),
		),
		local(single("var", value("read", typ("sql.Null[T]")))),
		branch(
			define("err", calls("read.Scan", id("source"))),
			op(id("err"), "!=", id("nil")),
			stmts(ret(id("err"))),
			nil,
		),
		assign(exprs(sel("n.V"), sel("n.Valid")), "=", sel("read.V"), sel("read.Valid")),
		ret(id("nil")),
	)
}

// helpersNullNullValue builds the Null.Value declaration.
//
// Returns ast.Decl which declares it.
func helpersNullNullValue() ast.Decl {
	return method(
		"n Null[T]",
		"Value",
		"func() (driver.Value, error)",
		when(
			id("sglNullRawValue"),
			when(un("!", sel("n.Valid")), ret(id("nil"), id("nil"))),
			ret(sel("n.V"), id("nil")),
		),
		branch(
			define("wide, ok", assert(calls("any", sel("n.V")), id("uint64"))),
			op(op(id("ok"), "&&", sel("n.Valid")), "&&", op(id("wide"), ">", sel("math.MaxInt64"))),
			stmts(ret(id("wide"), id("nil"))),
			nil,
		),
		ret(
			call(
				dot(
					composite(typ("sql.Null[T]"), kv(id("V"), sel("n.V")), kv(id("Valid"), sel("n.Valid"))),
					"Value",
				),
			),
		),
	)
}

// helpersNullNullMarshalJSON builds the Null.MarshalJSON declaration.
//
// Returns ast.Decl which declares it.
func helpersNullNullMarshalJSON() ast.Decl {
	return method(
		"n Null[T]",
		"MarshalJSON",
		"func() ([]byte, error)",
		when(un("!", sel("n.Valid")), ret(call(typ("[]byte"), str("null")), id("nil"))),
		ret(calls("sglJSONMarshal", un("&", sel("n.V")))),
	)
}

// helpersNullNullUnmarshalJSON builds the Null.UnmarshalJSON declaration.
//
// Returns ast.Decl which declares it.
func helpersNullNullUnmarshalJSON() ast.Decl {
	return method(
		"n *Null[T]",
		"UnmarshalJSON",
		"func(data []byte) error",
		when(
			op(calls("string", id("data")), "==", str("null")),
			set(star(id("n")), composite(typ("Null[T]"))),
			ret(id("nil")),
		),
		branch(
			define("err", calls("sglJSONUnmarshal", id("data"), un("&", sel("n.V")))),
			op(id("err"), "!=", id("nil")),
			stmts(ret(id("err"))),
			nil,
		),
		set(sel("n.Valid"), id("true")),
		ret(id("nil")),
	)
}

// helpersNullSglNullStoreInteger builds the sglNullStoreInteger declaration.
//
// Returns ast.Decl which declares it.
func helpersNullSglNullStoreInteger() ast.Decl {
	return function(
		"sglNullStoreInteger",
		"func(target any, value int64) bool",
		chooseType(
			nil,
			define("pointer", assert(id("target"), nil)),
			match(exprs(star(id("int64"))), set(star(id("pointer")), id("value")), ret(id("true"))),
			match(exprs(star(id("int"))), ret(calls("sglStoreExact", id("pointer"), id("value")))),
			match(exprs(star(id("int32"))), ret(calls("sglStoreExact", id("pointer"), id("value")))),
			match(exprs(star(id("int16"))), ret(calls("sglStoreExact", id("pointer"), id("value")))),
			match(exprs(star(id("int8"))), ret(calls("sglStoreExact", id("pointer"), id("value")))),
			match(exprs(star(id("uint32"))), ret(calls("sglStoreExact", id("pointer"), id("value")))),
			match(exprs(star(id("uint16"))), ret(calls("sglStoreExact", id("pointer"), id("value")))),
			match(exprs(star(id("uint8"))), ret(calls("sglStoreExact", id("pointer"), id("value")))),
			match(nil, ret(id("false"))),
		),
	)
}

// helpersNullSglNullStoreFloat builds the sglNullStoreFloat declaration.
//
// Returns ast.Decl which declares it.
func helpersNullSglNullStoreFloat() ast.Decl {
	return function(
		"sglNullStoreFloat",
		"func(target any, value float64) bool",
		chooseType(
			nil,
			define("pointer", assert(id("target"), nil)),
			match(exprs(star(id("float64"))), set(star(id("pointer")), id("value")), ret(id("true"))),
			match(
				exprs(star(id("float32"))),
				when(op(calls("float64", calls("float32", id("value"))), "!=", id("value")), ret(id("false"))),
				set(star(id("pointer")), calls("float32", id("value"))),
				ret(id("true")),
			),
			match(nil, ret(id("false"))),
		),
	)
}

// helpersNullSglStoreExact builds the sglStoreExact declaration.
//
// Returns ast.Decl which declares it.
func helpersNullSglStoreExact() ast.Decl {
	return function(
		"sglStoreExact",
		"func[T ~int | ~int32 | ~int16 | ~int8 | ~uint32 | ~uint16 | ~uint8](pointer *T, value int64) bool",
		define("converted", calls("T", id("value"))),
		when(op(calls("int64", id("converted")), "!=", id("value")), ret(id("false"))),
		set(star(id("pointer")), id("converted")),
		ret(id("true")),
	)
}

// helpersNullSglStoreTextValue builds the sglStoreTextValue declaration.
//
// Returns ast.Decl which declares it.
func helpersNullSglStoreTextValue() ast.Decl {
	return function(
		"sglStoreTextValue",
		"func(target any, data []byte) bool",
		chooseType(
			nil,
			define("dest", assert(id("target"), nil)),
			match(
				exprs(star(id("string"))),
				set(star(id("dest")), calls("string", id("data"))),
				ret(id("true")),
			),
			match(
				exprs(star(id("bool"))),
				define("value, err", calls("strconv.ParseBool", calls("string", id("data")))),
				when(op(id("err"), "!=", id("nil")), ret(id("false"))),
				set(star(id("dest")), id("value")),
				ret(id("true")),
			),
			match(
				exprs(star(id("float32"))),
				ret(calls("sglParseTextFloat", id("dest"), id("data"), id("sglTextBits32"))),
			),
			match(
				exprs(star(id("float64"))),
				ret(calls("sglParseTextFloat", id("dest"), id("data"), id("sglTextBits64"))),
			),
			match(nil, ret(calls("sglStoreTextInteger", id("target"), id("data")))),
		),
	)
}

// helpersNullSglStoreTextInteger builds the sglStoreTextInteger declaration.
//
// Returns ast.Decl which declares it.
func helpersNullSglStoreTextInteger() ast.Decl {
	return function(
		"sglStoreTextInteger",
		"func(target any, data []byte) bool",
		chooseType(
			nil,
			define("dest", assert(id("target"), nil)),
			match(
				exprs(star(id("int"))),
				ret(calls("sglParseTextInt", id("dest"), id("data"), sel("strconv.IntSize"))),
			),
			match(
				exprs(star(id("int8"))),
				ret(calls("sglParseTextInt", id("dest"), id("data"), id("sglTextBits8"))),
			),
			match(
				exprs(star(id("int16"))),
				ret(calls("sglParseTextInt", id("dest"), id("data"), id("sglTextBits16"))),
			),
			match(
				exprs(star(id("int32"))),
				ret(calls("sglParseTextInt", id("dest"), id("data"), id("sglTextBits32"))),
			),
			match(
				exprs(star(id("int64"))),
				ret(calls("sglParseTextInt", id("dest"), id("data"), id("sglTextBits64"))),
			),
			match(
				exprs(star(id("uint"))),
				ret(calls("sglParseTextUint", id("dest"), id("data"), sel("strconv.IntSize"))),
			),
			match(
				exprs(star(id("uint8"))),
				ret(calls("sglParseTextUint", id("dest"), id("data"), id("sglTextBits8"))),
			),
			match(
				exprs(star(id("uint16"))),
				ret(calls("sglParseTextUint", id("dest"), id("data"), id("sglTextBits16"))),
			),
			match(
				exprs(star(id("uint32"))),
				ret(calls("sglParseTextUint", id("dest"), id("data"), id("sglTextBits32"))),
			),
			match(
				exprs(star(id("uint64"))),
				ret(calls("sglParseTextUint", id("dest"), id("data"), id("sglTextBits64"))),
			),
			match(nil, ret(id("false"))),
		),
	)
}

// helpersNullSglParseTextInt builds the sglParseTextInt declaration.
//
// Returns ast.Decl which declares it.
func helpersNullSglParseTextInt() ast.Decl {
	return function(
		"sglParseTextInt",
		"func[T int | int8 | int16 | int32 | int64](dest *T, data []byte, bits int) bool",
		define(
			"value, err",
			calls("strconv.ParseInt", calls("string", id("data")), num("10"), id("bits")),
		),
		when(op(id("err"), "!=", id("nil")), ret(id("false"))),
		set(star(id("dest")), calls("T", id("value"))),
		ret(id("true")),
	)
}

// helpersNullSglParseTextUint builds the sglParseTextUint declaration.
//
// Returns ast.Decl which declares it.
func helpersNullSglParseTextUint() ast.Decl {
	return function(
		"sglParseTextUint",
		"func[T uint | uint8 | uint16 | uint32 | uint64](dest *T, data []byte, bits int) bool",
		define(
			"value, err",
			calls("strconv.ParseUint", calls("string", id("data")), num("10"), id("bits")),
		),
		when(op(id("err"), "!=", id("nil")), ret(id("false"))),
		set(star(id("dest")), calls("T", id("value"))),
		ret(id("true")),
	)
}

// helpersNullSglParseTextFloat builds the sglParseTextFloat declaration.
//
// Returns ast.Decl which declares it.
func helpersNullSglParseTextFloat() ast.Decl {
	return function(
		"sglParseTextFloat",
		"func[T float32 | float64](dest *T, data []byte, bits int) bool",
		define("value, err", calls("strconv.ParseFloat", calls("string", id("data")), id("bits"))),
		when(op(id("err"), "!=", id("nil")), ret(id("false"))),
		set(star(id("dest")), calls("T", id("value"))),
		ret(id("true")),
	)
}
