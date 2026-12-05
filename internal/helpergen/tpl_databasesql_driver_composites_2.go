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

// databasesqlDriverCompositesSglDriverInferredList builds the sglDriverInferredList
// declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglDriverInferredList() ast.Decl {
	return directed(
		function(
			"sglDriverInferredList",
			"func(value any) any",
			define("reflected", calls("reflect.ValueOf", id("value"))),
			define("depth", num("0")),
			loop(
				nil,
				op(
					op(calls("reflected.Kind"), "==", sel("reflect.Pointer")),
					"&&",
					un("!", calls("reflected.IsNil")),
				),
				nil,
				branch(
					define("_, ok", assert(id("value"), typ("driver.Valuer"))),
					id("ok"),
					stmts(jump("break", "")),
					nil,
				),
				step(id("depth"), "++"),
				when(
					op(id("depth"), ">", id("sglDriverMaxDepth")),
					ret(composite(id("sglDriverRefusal"), kv(id("err"), calls("sglDriverTooDeep")))),
				),
				set(id("value"), call(dot(calls("reflected.Elem"), "Interface"))),
				set(id("reflected"), calls("reflect.ValueOf", id("value"))),
			),
			branch(
				define("_, ok", assert(id("value"), typ("driver.Valuer"))),
				op(id("ok"), "||", op(calls("reflected.Kind"), "!=", sel("reflect.Slice"))),
				stmts(ret(calls("sglDriverComposite", id("value")))),
				nil,
			),
			when(calls("reflected.IsNil"), ret(id("nil"))),
			define("elements", calls("make", typ("[]any"), calls("reflected.Len"))),
			each(
				id("index"),
				nil,
				":=",
				calls("reflected.Len"),
				define(
					"element, err",
					calls(
						"sglDriverConvert",
						call(dot(calls("reflected.Index", id("index")), "Interface")),
						op(id("depth"), "+", num("1")),
					),
				),
				when(
					op(id("err"), "!=", id("nil")),
					ret(composite(id("sglDriverRefusal"), kv(id("err"), id("err")))),
				),
				set(index(id("elements"), id("index")), id("element")),
			),
			ret(calls("sglDriverList", id("elements"))),
		),
		"when bind lists",
	)
}

// databasesqlDriverCompositesSglDriverConvert builds the sglDriverConvert declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglDriverConvert() ast.Decl {
	return directed(
		function(
			"sglDriverConvert",
			"func(value any, depth int) (any, error)",
			when(op(id("value"), "==", id("nil")), ret(id("nil"), id("nil"))),
			when(op(id("depth"), ">", id("sglDriverMaxDepth")), ret(id("nil"), calls("sglDriverTooDeep"))),
			define("reflected", calls("reflect.ValueOf", id("value"))),
			when(
				op(op(calls("reflected.Kind"), "==", sel("reflect.Pointer")), "&&", calls("reflected.IsNil")),
				ret(id("nil"), id("nil")),
			),
			branch(
				define("valuer, ok", assert(id("value"), typ("driver.Valuer"))),
				id("ok"),
				stmts(ret(calls("valuer.Value"))),
				nil,
			),
			when(
				op(calls("reflected.Kind"), "==", sel("reflect.Pointer")),
				ret(
					calls(
						"sglDriverConvert",
						call(dot(calls("reflected.Elem"), "Interface")),
						op(id("depth"), "+", num("1")),
					),
				),
			),
			when(
				op(
					call(dot(calls("reflected.Type"), "PkgPath")),
					"==",
					call(dot(call(index(sel("reflect.TypeFor"), id("sglDriverMap"))), "PkgPath")),
				),
				ret(id("value"), id("nil")),
			),
			choose(
				nil,
				calls("reflected.Kind"),
				match(
					exprs(sel("reflect.Map")),
					ret(calls("sglDriverCompositeMap", id("reflected"), id("depth"))),
				),
				match(
					exprs(sel("reflect.Slice")),
					ret(calls("sglDriverCompositeSlice", id("reflected"), id("depth"))),
				),
				match(
					exprs(sel("reflect.Struct")),
					ret(calls("sglDriverCompositeStruct", id("reflected"), id("value"), id("depth"))),
				),
				match(nil, ret(calls("sglDriverBasic", id("reflected")), id("nil"))),
			),
		),
		"when bind",
	)
}

// databasesqlDriverCompositesSglDriverTooDeep builds the sglDriverTooDeep declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglDriverTooDeep() ast.Decl {
	return directed(
		function(
			"sglDriverTooDeep",
			"func() error",
			ret(
				calls(
					"fmt.Errorf",
					str("sgl: a parameter nests more than %d levels deep or refers to itself"),
					id("sglDriverMaxDepth"),
				),
			),
		),
		"when bind",
	)
}

// databasesqlDriverCompositesSglDriverBasic builds the sglDriverBasic declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglDriverBasic() ast.Decl {
	return directed(
		function(
			"sglDriverBasic",
			"func(reflected reflect.Value) any",
			when(
				op(call(dot(calls("reflected.Type"), "PkgPath")), "==", str("")),
				ret(calls("reflected.Interface")),
			),
			choose(
				nil,
				calls("reflected.Kind"),
				match(exprs(sel("reflect.String")), ret(calls("reflected.String"))),
				match(exprs(sel("reflect.Bool")), ret(calls("reflected.Bool"))),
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
					ret(
						call(
							dot(
								calls("reflected.Convert", calls("sglDriverNumberType", calls("reflected.Kind"))),
								"Interface",
							),
						),
					),
				),
				match(nil, ret(calls("reflected.Interface"))),
			),
		),
		"when bind",
	)
}

// databasesqlDriverCompositesSglDriverNumberType builds the sglDriverNumberType
// declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglDriverNumberType() ast.Decl {
	return directed(
		function(
			"sglDriverNumberType",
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
		),
		"when bind",
	)
}

// databasesqlDriverCompositesSglDriverCompositeMap builds the sglDriverCompositeMap
// declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglDriverCompositeMap() ast.Decl {
	return directed(
		function(
			"sglDriverCompositeMap",
			"func(reflected reflect.Value, depth int) (any, error)",
			when(calls("reflected.IsNil"), ret(id("nil"), id("nil"))),
			define("converted", calls("make", id("sglDriverMap"), calls("reflected.Len"))),
			define("entries", calls("reflected.MapRange")),
			loop(
				nil,
				calls("entries.Next"),
				nil,
				define(
					"element, err",
					calls(
						"sglDriverConvert",
						call(dot(calls("entries.Value"), "Interface")),
						op(id("depth"), "+", num("1")),
					),
				),
				when(op(id("err"), "!=", id("nil")), ret(id("nil"), id("err"))),
				set(index(id("converted"), calls("sglDriverBasic", calls("entries.Key"))), id("element")),
			),
			ret(id("converted"), id("nil")),
		),
		"when bind",
	)
}

// databasesqlDriverCompositesSglDriverCompositeSlice builds the sglDriverCompositeSlice
// declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglDriverCompositeSlice() ast.Decl {
	return directed(
		function(
			"sglDriverCompositeSlice",
			"func(reflected reflect.Value, depth int) (any, error)",
			when(calls("reflected.IsNil"), ret(id("nil"), id("nil"))),
			when(
				op(call(dot(call(dot(calls("reflected.Type"), "Elem")), "Kind")), "==", sel("reflect.Uint8")),
				ret(calls("reflected.Bytes"), id("nil")),
			),
			define("converted", calls("make", typ("[]any"), calls("reflected.Len"))),
			each(
				id("index"),
				nil,
				":=",
				calls("reflected.Len"),
				define(
					"element, err",
					calls(
						"sglDriverConvert",
						call(dot(calls("reflected.Index", id("index")), "Interface")),
						op(id("depth"), "+", num("1")),
					),
				),
				when(op(id("err"), "!=", id("nil")), ret(id("nil"), id("err"))),
				set(index(id("converted"), id("index")), id("element")),
			),
			ret(id("converted"), id("nil")),
		),
		"when bind",
	)
}

// databasesqlDriverCompositesSglDriverCompositeStruct builds the sglDriverCompositeStruct
// declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglDriverCompositeStruct() ast.Decl {
	return directed(
		function(
			"sglDriverCompositeStruct",
			"func(reflected reflect.Value, value any, depth int) (any, error)",
			define("structType", calls("reflected.Type")),
			define("fields", calls("make", typ("map[string]any"), calls("structType.NumField"))),
			each(
				id("index"),
				nil,
				":=",
				calls("structType.NumField"),
				define("field", calls("structType.Field", id("index"))),
				when(un("!", calls("field.IsExported")), ret(id("value"), id("nil"))),
				define("name, _, _", calls("strings.Cut", calls("field.Tag.Get", str("json")), str(","))),
				when(op(id("name"), "==", str("-")), jump("continue", "")),
				when(op(id("name"), "==", str("")), set(id("name"), sel("field.Name"))),
				define(
					"element, err",
					calls(
						"sglDriverConvert",
						call(dot(calls("reflected.Field", id("index")), "Interface")),
						op(id("depth"), "+", num("1")),
					),
				),
				when(op(id("err"), "!=", id("nil")), ret(id("nil"), id("err"))),
				set(index(id("fields"), id("name")), id("element")),
			),
			ret(id("fields"), id("nil")),
		),
		"when bind",
	)
}

// databasesqlDriverCompositesSglScanDriverComposite builds the sglScanDriverComposite
// declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglScanDriverComposite() ast.Decl {
	return directed(
		function(
			"sglScanDriverComposite",
			"func[T any](dest *T) sql.Scanner",
			ret(composite(typ("sglDriverCompositeScanner[T]"), kv(id("dest"), id("dest")))),
		),
		"when scan",
	)
}

// databasesqlDriverCompositesSglScanOverride builds the sglScanOverride declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglScanOverride() ast.Decl {
	return directed(
		function(
			"sglScanOverride",
			"func[T any](dest *T) sql.Scanner",
			ret(composite(typ("sglOverrideScanner[T]"), kv(id("dest"), id("dest")))),
		),
		"when override",
	)
}

// databasesqlDriverCompositesSglScanOverrideJSON builds the sglScanOverrideJSON
// declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglScanOverrideJSON() ast.Decl {
	return directed(
		function(
			"sglScanOverrideJSON",
			"func[T any](dest *T) sql.Scanner",
			ret(composite(typ("sglOverrideJSONScanner[T]"), kv(id("dest"), id("dest")))),
		),
		"when overrideJSON",
	)
}

// databasesqlDriverCompositesSglReadOverrideJSON builds the sglReadOverrideJSON
// declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglReadOverrideJSON() ast.Decl {
	return directed(
		function(
			"sglReadOverrideJSON",
			"func(target reflect.Value, source any) error",
			branch(
				define(
					"scanner, scans",
					call(index(sel("reflect.TypeAssert"), sel("sql.Scanner")), calls("target.Addr")),
				),
				id("scans"),
				stmts(ret(calls("scanner.Scan", id("source")))),
				nil,
			),
			when(op(id("source"), "==", id("nil")), ret(calls("sglReadDriverNull", id("target")))),
			when(
				op(calls("target.Kind"), "==", sel("reflect.Pointer")),
				define("element", calls("reflect.New", call(dot(calls("target.Type"), "Elem")))),
				branch(
					define("err", calls("sglReadOverrideJSON", calls("element.Elem"), id("source"))),
					op(id("err"), "!=", id("nil")),
					stmts(ret(id("err"))),
					nil,
				),
				do(calls("target.Set", id("element"))),
				ret(id("nil")),
			),
			local(single("var", value("document", typ("[]byte")))),
			chooseType(
				nil,
				define("typed", assert(id("source"), nil)),
				match(exprs(typ("[]byte")), set(id("document"), id("typed"))),
				match(exprs(id("string")), set(id("document"), call(typ("[]byte"), id("typed")))),
				match(
					nil,
					define("encoded, err", calls("sglJSONMarshal", id("typed"))),
					when(op(id("err"), "!=", id("nil")), ret(id("err"))),
					set(id("document"), id("encoded")),
				),
			),
			ret(calls("sglJSONUnmarshal", id("document"), call(dot(calls("target.Addr"), "Interface")))),
		),
		"when overrideJSON",
	)
}

// databasesqlDriverCompositesSglReadOverride builds the sglReadOverride declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglReadOverride() ast.Decl {
	return directed(
		function(
			"sglReadOverride",
			"func(target reflect.Value, source any) error",
			when(
				op(calls("target.Kind"), "==", sel("reflect.Pointer")),
				define("element", calls("reflect.New", call(dot(calls("target.Type"), "Elem")))),
				branch(
					define("err", calls("sglReadOverride", calls("element.Elem"), id("source"))),
					op(id("err"), "!=", id("nil")),
					stmts(ret(id("err"))),
					nil,
				),
				do(calls("target.Set", id("element"))),
				ret(id("nil")),
			),
			branch(
				define("read, err", calls("sglReadOverrideText", id("target"), id("source"))),
				id("read"),
				stmts(ret(id("err"))),
				nil,
			),
			when(
				op(calls("target.Kind"), "==", sel("reflect.Bool")),
				define("converted, err", calls("driver.Bool.ConvertValue", id("source"))),
				when(op(id("err"), "!=", id("nil")), ret(id("err"))),
				define("isTrue, isBool", assert(id("converted"), id("bool"))),
				do(calls("target.SetBool", op(id("isBool"), "&&", id("isTrue")))),
				ret(id("nil")),
			),
			ret(calls("sglReadDriverValue", id("target"), id("source"))),
		),
		"when override",
	)
}

// databasesqlDriverCompositesSglReadOverrideText builds the sglReadOverrideText
// declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglReadOverrideText() ast.Decl {
	return directed(
		function(
			"sglReadOverrideText",
			"func(target reflect.Value, source any) (bool, error)",
			local(single("var", value("text", typ("[]byte")))),
			chooseType(
				nil,
				define("typed", assert(id("source"), nil)),
				match(
					exprs(sel("encoding.TextMarshaler")),
					define("marshalled, err", calls("typed.MarshalText")),
					when(op(id("err"), "!=", id("nil")), ret(id("false"), id("nil"))),
					set(id("text"), id("marshalled")),
				),
				match(exprs(id("string")), set(id("text"), call(typ("[]byte"), id("typed")))),
				match(exprs(typ("[]byte")), set(id("text"), id("typed"))),
				match(nil, ret(id("false"), id("nil"))),
			),
			branch(
				define(
					"unmarshaler, unmarshals",
					call(index(sel("reflect.TypeAssert"), sel("encoding.TextUnmarshaler")), calls("target.Addr")),
				),
				id("unmarshals"),
				stmts(ret(id("true"), calls("unmarshaler.UnmarshalText", id("text")))),
				nil,
			),
			choose(
				nil,
				nil,
				match(
					exprs(op(calls("target.Kind"), "==", sel("reflect.String"))),
					do(calls("target.SetString", calls("string", id("text")))),
					ret(id("true"), id("nil")),
				),
				match(
					exprs(
						op(
							op(calls("target.Kind"), "==", sel("reflect.Slice")),
							"&&",
							op(call(dot(call(dot(calls("target.Type"), "Elem")), "Kind")), "==", sel("reflect.Uint8")),
						),
					),
					do(
						calls("target.SetBytes", spread(calls("append", call(typ("[]byte"), id("nil")), id("text")))),
					),
					ret(id("true"), id("nil")),
				),
				match(nil, ret(id("false"), id("nil"))),
			),
		),
		"when override",
	)
}

// databasesqlDriverCompositesSglReadDriverValue builds the sglReadDriverValue
// declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglReadDriverValue() ast.Decl {
	return directed(
		function(
			"sglReadDriverValue",
			"func(target reflect.Value, source any) error",
			when(op(id("source"), "==", id("nil")), ret(calls("sglReadDriverNull", id("target")))),
			define("value", calls("reflect.ValueOf", id("source"))),
			when(
				id("sglDriverReadsDocuments"),
				when(
					op(op(calls("value.Kind"), "==", sel("reflect.Pointer")), "&&", calls("value.IsNil")),
					do(calls("target.SetZero")),
					ret(id("nil")),
				),
				branch(
					define("read, err", calls("sglReadClickHouseDocuments", id("target"), id("source"))),
					id("read"),
					stmts(ret(id("err"))),
					nil,
				),
			),
			when(
				call(dot(calls("value.Type"), "AssignableTo"), calls("target.Type")),
				do(calls("target.Set", id("value"))),
				ret(id("nil")),
			),
			when(
				op(calls("target.Kind"), "==", sel("reflect.Pointer")),
				define("element", calls("reflect.New", call(dot(calls("target.Type"), "Elem")))),
				branch(
					define("err", calls("sglReadDriverValue", calls("element.Elem"), id("source"))),
					op(id("err"), "!=", id("nil")),
					stmts(ret(id("err"))),
					nil,
				),
				do(calls("target.Set", id("element"))),
				ret(id("nil")),
			),
			when(
				calls("sglDriverHoldsNull", id("target")),
				branch(
					define("err", calls("sglReadDriverValue", calls("target.Field", num("0")), id("source"))),
					op(id("err"), "!=", id("nil")),
					stmts(ret(id("err"))),
					nil,
				),
				do(call(dot(calls("target.Field", num("1")), "SetBool"), id("true"))),
				ret(id("nil")),
			),
			branch(
				define("read, err", calls("sglReadDriverLeaf", id("target"), id("source"))),
				id("read"),
				stmts(ret(id("err"))),
				nil,
			),
			ret(calls("sglReadDriverShape", id("target"), id("value"))),
		),
		"when reads",
	)
}

// databasesqlDriverCompositesSglDriverHoldsNull builds the sglDriverHoldsNull
// declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglDriverHoldsNull() ast.Decl {
	return directed(
		function(
			"sglDriverHoldsNull",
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
		),
		"when reads",
	)
}

// databasesqlDriverCompositesSglReadDriverNull builds the sglReadDriverNull declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglReadDriverNull() ast.Decl {
	return directed(
		function(
			"sglReadDriverNull",
			"func(target reflect.Value) error",
			choose(
				nil,
				calls("target.Kind"),
				match(
					exprs(
						sel("reflect.Pointer"),
						sel("reflect.Slice"),
						sel("reflect.Map"),
						sel("reflect.Interface"),
					),
					do(calls("target.SetZero")),
					ret(id("nil")),
				),
			),
			branch(
				define(
					"scanner, scans",
					call(index(sel("reflect.TypeAssert"), sel("sql.Scanner")), calls("target.Addr")),
				),
				id("scans"),
				stmts(ret(calls("scanner.Scan", id("nil")))),
				nil,
			),
			ret(calls("fmt.Errorf", str("converting NULL to %s is unsupported"), calls("target.Type"))),
		),
		"when reads",
	)
}

// databasesqlDriverCompositesSglReadDriverShape builds the sglReadDriverShape
// declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglReadDriverShape() ast.Decl {
	return directed(
		function(
			"sglReadDriverShape",
			"func(target reflect.Value, value reflect.Value) error",
			choose(
				nil,
				calls("target.Kind"),
				match(
					exprs(sel("reflect.Slice")),
					ret(calls("sglReadList", id("target"), id("value"), id("sglReadDriverValue"))),
				),
				match(
					exprs(sel("reflect.Map")),
					ret(calls("sglReadMap", id("target"), id("value"), id("sglReadDriverValue"))),
				),
				match(
					exprs(sel("reflect.Struct")),
					ret(calls("sglReadDriverStruct", id("target"), id("value"))),
				),
				match(nil, ret(calls("sglReadScalar", id("target"), id("value")))),
			),
		),
		"when reads",
	)
}

// databasesqlDriverCompositesSglReadDriverLeaf builds the sglReadDriverLeaf declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglReadDriverLeaf() ast.Decl {
	return directed(
		function(
			"sglReadDriverLeaf",
			"func(target reflect.Value, source any) (bool, error)",
			when(
				id("sglDriverReadsOwnTypes"),
				chooseType(
					nil,
					define("typed", assert(id("source"), nil)),
					match(
						exprs(id("sglDriverDecimal")),
						ret(id("true"), calls("sglReadDriverDecimal", id("target"), id("typed"))),
					),
					match(
						exprs(id("sglDriverInterval")),
						when(
							op(calls("target.Kind"), "==", sel("reflect.String")),
							do(calls("target.SetString", calls("sglDriverIntervalText", id("typed")))),
							ret(id("true"), id("nil")),
						),
						ret(
							id("true"),
							calls("sglUnreadable", calls("reflect.TypeOf", id("source")), calls("target.Type")),
						),
					),
				),
			),
			define("address", call(dot(calls("target.Addr"), "Interface"))),
			branch(
				define("unmarshaler, ok", assert(id("address"), typ("json.Unmarshaler"))),
				id("ok"),
				stmts(
					define("encoded, err", calls("sglJSONMarshal", id("source"))),
					when(op(id("err"), "!=", id("nil")), ret(id("true"), id("err"))),
					ret(id("true"), calls("unmarshaler.UnmarshalJSON", id("encoded"))),
				),
				nil,
			),
			branch(
				define("scanner, ok", assert(id("address"), typ("sql.Scanner"))),
				id("ok"),
				stmts(ret(id("true"), calls("scanner.Scan", id("source")))),
				nil,
			),
			ret(id("false"), id("nil")),
		),
		"when reads",
	)
}

// databasesqlDriverCompositesSglReadDriverDecimal builds the sglReadDriverDecimal
// declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglReadDriverDecimal() ast.Decl {
	return directed(
		function(
			"sglReadDriverDecimal",
			"func(target reflect.Value, number sglDriverDecimal) error",
			define("text", calls("sglDriverDecimalText", id("number"))),
			define("address", call(dot(calls("target.Addr"), "Interface"))),
			branch(
				define("unmarshaler, ok", assert(id("address"), typ("encoding.TextUnmarshaler"))),
				id("ok"),
				stmts(ret(calls("unmarshaler.UnmarshalText", call(typ("[]byte"), id("text"))))),
				nil,
			),
			branch(
				define("scanner, ok", assert(id("address"), typ("sql.Scanner"))),
				id("ok"),
				stmts(ret(calls("scanner.Scan", id("text")))),
				nil,
			),
			choose(
				nil,
				calls("target.Kind"),
				match(exprs(sel("reflect.String")), do(calls("target.SetString", id("text"))), ret(id("nil"))),
				match(
					exprs(sel("reflect.Float32"), sel("reflect.Float64")),
					define(
						"parsed, err",
						calls("strconv.ParseFloat", id("text"), call(dot(calls("target.Type"), "Bits"))),
					),
					when(op(id("err"), "!=", id("nil")), ret(id("err"))),
					do(calls("target.SetFloat", id("parsed"))),
					ret(id("nil")),
				),
				match(nil, ret(calls("fmt.Errorf", str("cannot read a decimal into %s"), calls("target.Type")))),
			),
		),
		"when reads ownTypes",
	)
}

// databasesqlDriverCompositesSglDriverDecimalText builds the sglDriverDecimalText
// declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglDriverDecimalText() ast.Decl {
	return directed(
		function(
			"sglDriverDecimalText",
			"func(number sglDriverDecimal) string",
			when(op(sel("number.Value"), "==", id("nil")), ret(str("0"))),
			define(
				"digits",
				call(dot(call(dot(calls("new", sel("big.Int")), "Abs"), sel("number.Value")), "String")),
			),
			define("scale", calls("int", sel("number.Scale"))),
			when(op(id("scale"), "==", num("0")), ret(calls("number.Value.String"))),
			when(
				op(calls("len", id("digits")), "<=", id("scale")),
				set(
					id("digits"),
					op(
						calls(
							"strings.Repeat",
							str("0"),
							op(op(id("scale"), "-", calls("len", id("digits"))), "+", num("1")),
						),
						"+",
						id("digits"),
					),
				),
			),
			define("sign", str("")),
			when(op(calls("number.Value.Sign"), "<", num("0")), set(id("sign"), id("sglMinus"))),
			ret(
				op(
					op(
						op(
							id("sign"),
							"+",
							slice(id("digits"), nil, op(calls("len", id("digits")), "-", id("scale")), nil),
						),
						"+",
						str("."),
					),
					"+",
					slice(id("digits"), op(calls("len", id("digits")), "-", id("scale")), nil, nil),
				),
			),
		),
		"when reads ownTypes",
	)
}
