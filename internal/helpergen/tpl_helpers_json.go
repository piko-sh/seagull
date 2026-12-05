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

// helpersJSONTemplate generates internal/gogen/helpers/source/json.go.
var helpersJSONTemplate = Template{
	Declarations: helpersJSONDeclarations,
	Path:         "internal/gogen/helpers/source/json.go",
	Package:      "source",
	Imports: []string{
		"bytes",
		"database/sql",
		"database/sql/driver",
		"encoding",
		"encoding/hex",
		"encoding/json",
		"fmt",
		"reflect",
		"slices",
		"strings",
		"sync",
		"time",
	},
	Ignored: false,
}

// helpersJSONDeclarations builds the declarations of json.go.
//
// Returns []ast.Decl which holds them in source order.
func helpersJSONDeclarations() []ast.Decl {
	return []ast.Decl{
		helpersJSONSglJSONRefusals(),
		helpersJSONJSON(),
		helpersJSONJSONScan(),
		helpersJSONJSONValue(),
		helpersJSONJSONMarshalJSON(),
		helpersJSONJSONUnmarshalJSON(),
		helpersJSONSglJSONScanner(),
		helpersJSONSglJSONScannerScan(),
		helpersJSONSglScanInto(),
		helpersJSONSglDecodeJSONColumn(),
		helpersJSONSglJSONDocument(),
		helpersJSONSglDecodeEngineJSON(),
		helpersJSONSglEngineJSONValue(),
		helpersJSONSglEngineJSONElements(),
		helpersJSONSglEngineJSONText(),
		helpersJSONSglUnmarshalsText(),
		helpersJSONSglUnmarshalsJSON(),
		helpersJSONSglJSONNulls(),
		helpersJSONSglJSONElementNulls(),
		helpersJSONSglJSONValueNulls(),
		helpersJSONSglJSONNull(),
		helpersJSONSglJSONRefusesNulls(),
		helpersJSONSglJSONRefusesNullsIn(),
	}
}

// helpersJSONSglJSONRefusals builds the sglJSONRefusals declaration.
//
// Returns ast.Decl which declares it.
func helpersJSONSglJSONRefusals() ast.Decl {
	return directed(single("var", value("sglJSONRefusals", typ("sync.Map"))), "when scanInto")
}

// helpersJSONJSON builds the JSON declaration.
//
// Returns ast.Decl which declares it.
func helpersJSONJSON() ast.Decl {
	return directed(single("type", named("JSON", "", typ("[]byte"))), "when jsonType")
}

// helpersJSONJSONScan builds the JSON.Scan declaration.
//
// Returns ast.Decl which declares it.
func helpersJSONJSONScan() ast.Decl {
	return directed(
		method(
			"j *JSON",
			"Scan",
			"func(source any) error",
			chooseType(
				nil,
				define("value", assert(id("source"), nil)),
				match(exprs(id("nil")), set(star(id("j")), id("nil")), ret(id("nil"))),
				match(
					exprs(typ("[]byte")),
					define("clone", calls("make", id("JSON"), calls("len", id("value")))),
					do(calls("copy", id("clone"), id("value"))),
					set(star(id("j")), id("clone")),
					ret(id("nil")),
				),
				match(exprs(id("string")), set(star(id("j")), calls("JSON", id("value"))), ret(id("nil"))),
				match(
					nil,
					define("encoded, err", calls("sglJSONMarshal", id("value"))),
					when(
						op(id("err"), "!=", id("nil")),
						ret(calls("fmt.Errorf", str("sgl: encode %T to JSON: %w"), id("source"), id("err"))),
					),
					set(star(id("j")), id("encoded")),
					ret(id("nil")),
				),
			),
		),
		"when jsonType",
	)
}

// helpersJSONJSONValue builds the JSON.Value declaration.
//
// Returns ast.Decl which declares it.
func helpersJSONJSONValue() ast.Decl {
	return directed(
		method(
			"j JSON",
			"Value",
			"func() (driver.Value, error)",
			when(op(id("j"), "==", id("nil")), ret(id("nil"), id("nil"))),
			ret(calls("string", id("j")), id("nil")),
		),
		"when jsonType",
	)
}

// helpersJSONJSONMarshalJSON builds the JSON.MarshalJSON declaration.
//
// Returns ast.Decl which declares it.
func helpersJSONJSONMarshalJSON() ast.Decl {
	return directed(
		method(
			"j JSON",
			"MarshalJSON",
			"func() ([]byte, error)",
			when(op(id("j"), "==", id("nil")), ret(call(typ("[]byte"), str("null")), id("nil"))),
			ret(id("j"), id("nil")),
		),
		"when jsonType",
	)
}

// helpersJSONJSONUnmarshalJSON builds the JSON.UnmarshalJSON declaration.
//
// Returns ast.Decl which declares it.
func helpersJSONJSONUnmarshalJSON() ast.Decl {
	return directed(
		method(
			"j *JSON",
			"UnmarshalJSON",
			"func(data []byte) error",
			define("clone", calls("make", id("JSON"), calls("len", id("data")))),
			do(calls("copy", id("clone"), id("data"))),
			set(star(id("j")), id("clone")),
			ret(id("nil")),
		),
		"when jsonType",
	)
}

// helpersJSONSglJSONScanner builds the sglJSONScanner declaration.
//
// Returns ast.Decl which declares it.
func helpersJSONSglJSONScanner() ast.Decl {
	return directed(
		single("type", named("sglJSONScanner", "T any", structure(field("dest", typ("*T"))))),
		"when scanInto",
	)
}

// helpersJSONSglJSONScannerScan builds the sglJSONScanner.Scan declaration.
//
// Returns ast.Decl which declares it.
func helpersJSONSglJSONScannerScan() ast.Decl {
	return directed(
		method(
			"s sglJSONScanner[T]",
			"Scan",
			"func(source any) error",
			local(single("var", value("raw", typ("[]byte")))),
			chooseType(
				nil,
				define("value", assert(id("source"), nil)),
				match(
					exprs(id("nil")),
					local(single("var", value("zero", id("T")))),
					set(star(sel("s.dest")), id("zero")),
					ret(id("nil")),
				),
				match(exprs(typ("[]byte")), set(id("raw"), id("value"))),
				match(exprs(id("string")), set(id("raw"), call(typ("[]byte"), id("value")))),
				match(
					nil,
					define("encoded, err", calls("sglJSONMarshal", id("value"))),
					when(
						op(id("err"), "!=", id("nil")),
						ret(calls("fmt.Errorf", str("sgl: re-encode %T to JSON: %w"), id("source"), id("err"))),
					),
					set(id("raw"), id("encoded")),
				),
			),
			when(
				op(calls("len", id("raw")), "==", num("0")),
				local(single("var", value("zero", id("T")))),
				set(star(sel("s.dest")), id("zero")),
				ret(id("nil")),
			),
			branch(
				define("err", calls("sglDecodeJSONColumn", id("raw"), sel("s.dest"))),
				op(id("err"), "!=", id("nil")),
				stmts(
					local(single("var", value("zero", id("T")))),
					set(star(sel("s.dest")), id("zero")),
					ret(calls("fmt.Errorf", str("sgl: decode JSON column: %w"), id("err"))),
				),
				nil,
			),
			ret(id("nil")),
		),
		"when scanInto",
	)
}

// helpersJSONSglScanInto builds the sglScanInto declaration.
//
// Returns ast.Decl which declares it.
func helpersJSONSglScanInto() ast.Decl {
	return directed(
		function(
			"sglScanInto",
			"func[T any](dest *T) sql.Scanner",
			ret(composite(typ("sglJSONScanner[T]"), kv(id("dest"), id("dest")))),
		),
		"when scanInto",
	)
}

// helpersJSONSglDecodeJSONColumn builds the sglDecodeJSONColumn declaration.
//
// Returns ast.Decl which declares it.
func helpersJSONSglDecodeJSONColumn() ast.Decl {
	return directed(
		function(
			"sglDecodeJSONColumn",
			"func[T any](raw []byte, dest *T) error",
			define(
				"fast",
				op(
					un("!", calls("sglJSONRefusesNulls", call(index(sel("reflect.TypeFor"), id("T"))))),
					"||",
					un("!", calls("bytes.Contains", id("raw"), call(typ("[]byte"), str("null")))),
				),
			),
			local(single("var", value("decodeErr", id("error")))),
			when(
				id("fast"),
				set(id("decodeErr"), calls("sglJSONUnmarshal", id("raw"), id("dest"))),
				when(op(id("decodeErr"), "==", id("nil")), ret(id("nil"))),
			),
			define("document, err", calls("sglJSONDocument", id("raw"))),
			when(op(id("err"), "!=", id("nil")), ret(id("err"))),
			when(
				un("!", id("fast")),
				set(id("decodeErr"), calls("sglJSONUnmarshal", id("raw"), id("dest"))),
			),
			when(
				op(
					op(id("decodeErr"), "!=", id("nil")),
					"&&",
					un("!", calls("sglDecodeEngineJSON", id("document"), id("dest"))),
				),
				ret(id("decodeErr")),
			),
			ret(calls("sglJSONNulls", id("document"), call(index(sel("reflect.TypeFor"), id("T"))))),
		),
		"when scanInto",
	)
}

// helpersJSONSglJSONDocument builds the sglJSONDocument declaration.
//
// Returns ast.Decl which declares it.
func helpersJSONSglJSONDocument() ast.Decl {
	return directed(
		function(
			"sglJSONDocument",
			"func(raw []byte) (any, error)",
			local(single("var", value("document", id("any")))),
			when(
				un("!", calls("json.Valid", id("raw"))),
				ret(id("nil"), calls("json.Unmarshal", id("raw"), un("&", id("document")))),
			),
			define("decoder", calls("json.NewDecoder", calls("bytes.NewReader", id("raw")))),
			do(calls("decoder.UseNumber")),
			branch(
				define("err", calls("decoder.Decode", un("&", id("document")))),
				op(id("err"), "!=", id("nil")),
				stmts(ret(id("nil"), id("err"))),
				nil,
			),
			ret(id("document"), id("nil")),
		),
		"when scanInto",
	)
}

// helpersJSONSglDecodeEngineJSON builds the sglDecodeEngineJSON declaration.
//
// Returns ast.Decl which declares it.
func helpersJSONSglDecodeEngineJSON() ast.Decl {
	return directed(
		function(
			"sglDecodeEngineJSON",
			"func[T any](document any, dest *T) bool",
			define(
				"rewritten, err",
				calls(
					"json.Marshal",
					calls("sglEngineJSONValue", id("document"), call(index(sel("reflect.TypeFor"), id("T")))),
				),
			),
			when(op(id("err"), "!=", id("nil")), ret(id("false"))),
			local(single("var", value("zero", id("T")))),
			set(star(id("dest")), id("zero")),
			ret(op(calls("sglJSONUnmarshal", id("rewritten"), id("dest")), "==", id("nil"))),
		),
		"when scanInto",
	)
}

// helpersJSONSglEngineJSONValue builds the sglEngineJSONValue declaration.
//
// Returns ast.Decl which declares it.
func helpersJSONSglEngineJSONValue() ast.Decl {
	return directed(
		function(
			"sglEngineJSONValue",
			"func(value any, target reflect.Type) any",
			loop(
				nil,
				op(calls("target.Kind"), "==", sel("reflect.Pointer")),
				nil,
				set(id("target"), calls("target.Elem")),
			),
			chooseType(
				nil,
				define("typed", assert(id("value"), nil)),
				match(
					exprs(typ("[]any")),
					when(
						op(
							op(calls("target.Kind"), "==", sel("reflect.Slice")),
							"||",
							op(calls("target.Kind"), "==", sel("reflect.Array")),
						),
						ret(calls("sglEngineJSONElements", id("typed"), calls("target.Elem"))),
					),
				),
				match(
					exprs(typ("map[string]any")),
					when(
						op(calls("target.Kind"), "==", sel("reflect.Map")),
						define("rewritten", calls("make", typ("map[string]any"), calls("len", id("typed")))),
						each(
							id("key"),
							id("element"),
							":=",
							id("typed"),
							set(
								index(id("rewritten"), id("key")),
								calls("sglEngineJSONValue", id("element"), calls("target.Elem")),
							),
						),
						ret(id("rewritten")),
					),
				),
				match(
					exprs(sel("json.Number")),
					when(
						op(
							op(calls("target.Kind"), "==", sel("reflect.String")),
							"||",
							calls("sglUnmarshalsText", id("target")),
						),
						ret(calls("string", id("typed"))),
					),
				),
				match(exprs(id("string")), ret(calls("sglEngineJSONText", id("typed"), id("target")))),
			),
			ret(id("value")),
		),
		"when scanInto",
	)
}

// helpersJSONSglEngineJSONElements builds the sglEngineJSONElements declaration.
//
// Returns ast.Decl which declares it.
func helpersJSONSglEngineJSONElements() ast.Decl {
	return directed(
		function(
			"sglEngineJSONElements",
			"func(elements []any, target reflect.Type) []any",
			define("rewritten", calls("make", typ("[]any"), calls("len", id("elements")))),
			each(
				id("index"),
				id("element"),
				":=",
				id("elements"),
				set(
					index(id("rewritten"), id("index")),
					calls("sglEngineJSONValue", id("element"), id("target")),
				),
			),
			ret(id("rewritten")),
		),
		"when scanInto",
	)
}

// helpersJSONSglEngineJSONText builds the sglEngineJSONText declaration.
//
// Returns ast.Decl which declares it.
func helpersJSONSglEngineJSONText() ast.Decl {
	return directed(
		function(
			"sglEngineJSONText",
			"func(text string, target reflect.Type) any",
			choose(
				nil,
				nil,
				match(
					exprs(op(id("target"), "==", call(index(sel("reflect.TypeFor"), sel("time.Time"))))),
					each(
						id("_"),
						id("layout"),
						":=",
						composite(typ("[]string"), str("2006-01-02T15:04:05.999999999"), sel("time.DateOnly")),
						branch(
							define("moment, err", calls("time.ParseInLocation", id("layout"), id("text"), sel("time.UTC"))),
							op(id("err"), "==", id("nil")),
							stmts(ret(calls("moment.Format", sel("time.RFC3339Nano")))),
							nil,
						),
					),
				),
				match(
					exprs(
						op(
							op(
								op(calls("target.Kind"), "==", sel("reflect.Slice")),
								"&&",
								op(call(dot(calls("target.Elem"), "Kind")), "==", sel("reflect.Uint8")),
							),
							"&&",
							un("!", calls("sglUnmarshalsJSON", id("target"))),
						),
					),
					branch(
						define("digits, found", calls("strings.CutPrefix", id("text"), lit(token.STRING, "`\\x`"))),
						id("found"),
						stmts(
							branch(
								define("decoded, err", calls("hex.DecodeString", id("digits"))),
								op(id("err"), "==", id("nil")),
								stmts(ret(id("decoded"))),
								nil,
							),
						),
						nil,
					),
				),
			),
			ret(id("text")),
		),
		"when scanInto",
	)
}

// helpersJSONSglUnmarshalsText builds the sglUnmarshalsText declaration.
//
// Returns ast.Decl which declares it.
func helpersJSONSglUnmarshalsText() ast.Decl {
	return directed(
		function(
			"sglUnmarshalsText",
			"func(target reflect.Type) bool",
			ret(
				op(
					call(
						dot(calls("reflect.PointerTo", id("target")), "Implements"),
						call(index(sel("reflect.TypeFor"), sel("encoding.TextUnmarshaler"))),
					),
					"&&",
					un("!", calls("sglUnmarshalsJSON", id("target"))),
				),
			),
		),
		"when scanInto",
	)
}

// helpersJSONSglUnmarshalsJSON builds the sglUnmarshalsJSON declaration.
//
// Returns ast.Decl which declares it.
func helpersJSONSglUnmarshalsJSON() ast.Decl {
	return directed(
		function(
			"sglUnmarshalsJSON",
			"func(target reflect.Type) bool",
			ret(
				call(
					dot(calls("reflect.PointerTo", id("target")), "Implements"),
					call(index(sel("reflect.TypeFor"), sel("json.Unmarshaler"))),
				),
			),
		),
		"when scanInto",
	)
}

// helpersJSONSglJSONNulls builds the sglJSONNulls declaration.
//
// Returns ast.Decl which declares it.
func helpersJSONSglJSONNulls() ast.Decl {
	return directed(
		function(
			"sglJSONNulls",
			"func(document any, target reflect.Type) error",
			loop(
				nil,
				op(calls("target.Kind"), "==", sel("reflect.Pointer")),
				nil,
				set(id("target"), calls("target.Elem")),
			),
			chooseType(
				nil,
				define("typed", assert(id("document"), nil)),
				match(
					exprs(typ("[]any")),
					when(
						op(
							op(calls("target.Kind"), "==", sel("reflect.Slice")),
							"||",
							op(calls("target.Kind"), "==", sel("reflect.Array")),
						),
						ret(calls("sglJSONElementNulls", id("typed"), calls("target.Elem"))),
					),
				),
				match(
					exprs(typ("map[string]any")),
					when(
						op(calls("target.Kind"), "==", sel("reflect.Map")),
						ret(calls("sglJSONValueNulls", id("typed"), calls("target.Elem"))),
					),
				),
			),
			ret(id("nil")),
		),
		"when scanInto",
	)
}

// helpersJSONSglJSONElementNulls builds the sglJSONElementNulls declaration.
//
// Returns ast.Decl which declares it.
func helpersJSONSglJSONElementNulls() ast.Decl {
	return directed(
		function(
			"sglJSONElementNulls",
			"func(elements []any, element reflect.Type) error",
			each(
				id("index"),
				id("value"),
				":=",
				id("elements"),
				branch(
					define("err", calls("sglJSONNull", id("value"), id("element"))),
					op(id("err"), "!=", id("nil")),
					stmts(ret(calls("fmt.Errorf", str("element %d: %w"), id("index"), id("err")))),
					nil,
				),
			),
			ret(id("nil")),
		),
		"when scanInto",
	)
}

// helpersJSONSglJSONValueNulls builds the sglJSONValueNulls declaration.
//
// Returns ast.Decl which declares it.
func helpersJSONSglJSONValueNulls() ast.Decl {
	return directed(
		function(
			"sglJSONValueNulls",
			"func(values map[string]any, element reflect.Type) error",
			define("keys", calls("make", typ("[]string"), num("0"), calls("len", id("values")))),
			each(
				id("key"),
				nil,
				":=",
				id("values"),
				set(id("keys"), calls("append", id("keys"), id("key"))),
			),
			do(calls("slices.Sort", id("keys"))),
			each(
				id("_"),
				id("key"),
				":=",
				id("keys"),
				branch(
					define("err", calls("sglJSONNull", index(id("values"), id("key")), id("element"))),
					op(id("err"), "!=", id("nil")),
					stmts(ret(calls("fmt.Errorf", str("value of key %s: %w"), id("key"), id("err")))),
					nil,
				),
			),
			ret(id("nil")),
		),
		"when scanInto",
	)
}

// helpersJSONSglJSONNull builds the sglJSONNull declaration.
//
// Returns ast.Decl which declares it.
func helpersJSONSglJSONNull() ast.Decl {
	return directed(
		function(
			"sglJSONNull",
			"func(value any, target reflect.Type) error",
			when(op(id("value"), "!=", id("nil")), ret(calls("sglJSONNulls", id("value"), id("target")))),
			choose(
				nil,
				calls("target.Kind"),
				match(
					exprs(
						sel("reflect.Pointer"),
						sel("reflect.Interface"),
						sel("reflect.Slice"),
						sel("reflect.Map"),
					),
					ret(id("nil")),
				),
			),
			when(
				call(
					dot(calls("reflect.PointerTo", id("target")), "Implements"),
					call(index(sel("reflect.TypeFor"), sel("json.Unmarshaler"))),
				),
				ret(id("nil")),
			),
			ret(calls("fmt.Errorf", str("converting NULL to %s is unsupported"), id("target"))),
		),
		"when scanInto",
	)
}

// helpersJSONSglJSONRefusesNulls builds the sglJSONRefusesNulls declaration.
//
// Returns ast.Decl which declares it.
func helpersJSONSglJSONRefusesNulls() ast.Decl {
	return directed(
		function(
			"sglJSONRefusesNulls",
			"func(target reflect.Type) bool",
			branch(
				define("cached, found", calls("sglJSONRefusals.Load", id("target"))),
				id("found"),
				stmts(
					branch(
						define("refuses, ok", assert(id("cached"), id("bool"))),
						id("ok"),
						stmts(ret(id("refuses"))),
						nil,
					),
				),
				nil,
			),
			define(
				"refuses",
				calls("sglJSONRefusesNullsIn", id("target"), composite(typ("map[reflect.Type]bool"))),
			),
			do(calls("sglJSONRefusals.Store", id("target"), id("refuses"))),
			ret(id("refuses")),
		),
		"when scanInto",
	)
}

// helpersJSONSglJSONRefusesNullsIn builds the sglJSONRefusesNullsIn declaration.
//
// Returns ast.Decl which declares it.
func helpersJSONSglJSONRefusesNullsIn() ast.Decl {
	return directed(
		function(
			"sglJSONRefusesNullsIn",
			"func(target reflect.Type, seen map[reflect.Type]bool) bool",
			loop(
				nil,
				op(calls("target.Kind"), "==", sel("reflect.Pointer")),
				nil,
				set(id("target"), calls("target.Elem")),
			),
			choose(
				nil,
				calls("target.Kind"),
				match(exprs(sel("reflect.Slice"), sel("reflect.Array"), sel("reflect.Map"))),
				match(nil, ret(id("false"))),
			),
			when(index(id("seen"), id("target")), ret(id("false"))),
			set(index(id("seen"), id("target")), id("true")),
			define("element", calls("target.Elem")),
			choose(
				nil,
				calls("element.Kind"),
				match(
					exprs(
						sel("reflect.Pointer"),
						sel("reflect.Interface"),
						sel("reflect.Slice"),
						sel("reflect.Map"),
					),
				),
				match(nil, when(un("!", calls("sglUnmarshalsJSON", id("element"))), ret(id("true")))),
			),
			ret(calls("sglJSONRefusesNullsIn", id("element"), id("seen"))),
		),
		"when scanInto",
	)
}
