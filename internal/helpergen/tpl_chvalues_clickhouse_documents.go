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

// chvaluesClickhouseDocumentsTemplate generates
// internal/emit/internal/chvalues/source/clickhouse_documents.go.
var chvaluesClickhouseDocumentsTemplate = Template{
	Declarations: chvaluesClickhouseDocumentsDeclarations,
	Path:         "internal/emit/internal/chvalues/source/clickhouse_documents.go",
	Package:      "source",
	Imports: []string{
		"bytes",
		"database/sql",
		"encoding/json",
		"fmt",
		"reflect",
		"slices",
		"strconv",
		"strings",
		"unicode",
	},
	Ignored: false,
}

// chvaluesClickhouseDocumentsDeclarations builds the declarations of
// clickhouse_documents.go.
//
// Returns []ast.Decl which holds them in source order.
func chvaluesClickhouseDocumentsDeclarations() []ast.Decl {
	return []ast.Decl{
		chvaluesClickhouseDocumentsSglClickHouseDocumentDepth(),
		chvaluesClickhouseDocumentsSglClickHouseLocalMembers(),
		chvaluesClickhouseDocumentsSglClickHouseDocument(),
		chvaluesClickhouseDocumentsSglClickHouseDocumentValuesByPath(),
		chvaluesClickhouseDocumentsSglClickHouseVariant(),
		chvaluesClickhouseDocumentsSglClickHouseVariantAny(),
		chvaluesClickhouseDocumentsSglClickHouseDocumentMarshalJSON(),
		chvaluesClickhouseDocumentsSglClickHouseJSON(),
		chvaluesClickhouseDocumentsSglReadClickHouseDocuments(),
		chvaluesClickhouseDocumentsSglClickHouseDocumentText(),
		chvaluesClickhouseDocumentsSglReadClickHouseText(),
		chvaluesClickhouseDocumentsSglClickHouseDocumentHoldsNull(),
		chvaluesClickhouseDocumentsSglReadClickHouseLooseText(),
		chvaluesClickhouseDocumentsSglClickHouseMayHold(),
		chvaluesClickhouseDocumentsSglClickHouseLooseType(),
		chvaluesClickhouseDocumentsSglClickHouseLoose(),
		chvaluesClickhouseDocumentsSglClickHouseLooseInterface(),
		chvaluesClickhouseDocumentsSglClickHouseLooseList(),
		chvaluesClickhouseDocumentsSglClickHouseLooseMap(),
		chvaluesClickhouseDocumentsSglClickHouseLooseDocument(),
		chvaluesClickhouseDocumentsSglClickHouseMember(),
		chvaluesClickhouseDocumentsSglClickHouseMarshal(),
		chvaluesClickhouseDocumentsSglClickHouseComparePaths(),
		chvaluesClickhouseDocumentsSglClickHouseObject(),
		chvaluesClickhouseDocumentsSglClickHouseMemberGroup(),
		chvaluesClickhouseDocumentsSglClickHouseJSONString(),
		chvaluesClickhouseDocumentsSglClickHouseJSONLeaf(),
	}
}

// chvaluesClickhouseDocumentsSglClickHouseDocumentDepth builds the
// sglClickHouseDocumentDepth declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseDocumentsSglClickHouseDocumentDepth() ast.Decl {
	return single("const", value("sglClickHouseDocumentDepth", nil, num("32")))
}

// chvaluesClickhouseDocumentsSglClickHouseLocalMembers builds the
// sglClickHouseLocalMembers const group declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseDocumentsSglClickHouseLocalMembers() ast.Decl {
	return group(
		"const",
		value("sglClickHouseLocalMembers", nil, num("8")),
		value("sglClickHouseInitialDocumentBytes", nil, num("64")),
	)
}

// chvaluesClickhouseDocumentsSglClickHouseDocument builds the sglClickHouseDocument
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseDocumentsSglClickHouseDocument() ast.Decl {
	return directed(
		single(
			"type",
			named(
				"sglClickHouseDocument",
				"",
				structure(field("paths", typ("map[string]any")), field("text", id("string"))),
			),
		),
		"inline documentType",
	)
}

// chvaluesClickhouseDocumentsSglClickHouseDocumentValuesByPath builds the
// sglClickHouseDocument.ValuesByPath declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseDocumentsSglClickHouseDocumentValuesByPath() ast.Decl {
	return directed(
		inline(method(
			"document *sglClickHouseDocument",
			"ValuesByPath",
			"func() map[string]any",
			ret(sel("document.paths")),
		)),
		"when standIns",
	)
}

// chvaluesClickhouseDocumentsSglClickHouseVariant builds the sglClickHouseVariant
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseDocumentsSglClickHouseVariant() ast.Decl {
	return directed(
		single("type", named("sglClickHouseVariant", "", structure(field("value", id("any"))))),
		"inline variantType",
	)
}

// chvaluesClickhouseDocumentsSglClickHouseVariantAny builds the sglClickHouseVariant.Any
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseDocumentsSglClickHouseVariantAny() ast.Decl {
	return directed(
		inline(method("variant sglClickHouseVariant", "Any", "func() any", ret(sel("variant.value")))),
		"when standIns",
	)
}

// chvaluesClickhouseDocumentsSglClickHouseDocumentMarshalJSON builds the
// sglClickHouseDocument.MarshalJSON declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseDocumentsSglClickHouseDocumentMarshalJSON() ast.Decl {
	return directed(
		method(
			"document *sglClickHouseDocument",
			"MarshalJSON",
			"func() ([]byte, error)",
			ret(call(typ("[]byte"), sel("document.text")), id("nil")),
		),
		"when standIns",
	)
}

// chvaluesClickhouseDocumentsSglClickHouseJSON builds the sglClickHouseJSON declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseDocumentsSglClickHouseJSON() ast.Decl {
	return directed(single("type", named("sglClickHouseJSON", "", typ("[]byte"))), "inline jsonType")
}

// chvaluesClickhouseDocumentsSglReadClickHouseDocuments builds the
// sglReadClickHouseDocuments declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseDocumentsSglReadClickHouseDocuments() ast.Decl {
	return function(
		"sglReadClickHouseDocuments",
		"func(target reflect.Value, source any) (bool, error)",
		branch(
			define("text, isDocument, err", calls("sglClickHouseDocumentText", id("source"))),
			id("isDocument"),
			stmts(
				when(op(id("err"), "!=", id("nil")), ret(id("true"), id("err"))),
				ret(id("true"), calls("sglReadClickHouseText", id("target"), id("text"))),
			),
			nil,
		),
		define("value", calls("reflect.ValueOf", id("source"))),
		when(
			op(
				op(
					op(id("source"), "==", id("nil")),
					"||",
					un("!", call(dot(calls("value.Type"), "AssignableTo"), calls("target.Type"))),
				),
				"||",
				un("!", calls("sglClickHouseMayHold", calls("value.Type"), num("0"))),
			),
			ret(id("false"), id("nil")),
		),
		define("loose, err", calls("sglClickHouseLoose", id("value"), num("0"))),
		when(op(id("err"), "!=", id("nil")), ret(id("true"), id("err"))),
		do(calls("target.Set", id("loose"))),
		ret(id("true"), id("nil")),
	)
}

// chvaluesClickhouseDocumentsSglClickHouseDocumentText builds the
// sglClickHouseDocumentText declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseDocumentsSglClickHouseDocumentText() ast.Decl {
	return function(
		"sglClickHouseDocumentText",
		"func(source any) ([]byte, bool, error)",
		chooseType(
			nil,
			define("typed", assert(id("source"), nil)),
			match(
				exprs(star(id("sglClickHouseDocument"))),
				when(op(id("typed"), "==", id("nil")), ret(id("nil"), id("false"), id("nil"))),
				define("text, err", calls("sglJSONMarshal", id("typed"))),
				ret(id("text"), id("true"), id("err")),
			),
			match(
				exprs(id("sglClickHouseDocument")),
				define("text, err", calls("sglJSONMarshal", un("&", id("typed")))),
				ret(id("text"), id("true"), id("err")),
			),
			match(nil, ret(id("nil"), id("false"), id("nil"))),
		),
	)
}

// chvaluesClickhouseDocumentsSglClickHouseDocumentHoldsNull builds the
// sglClickHouseDocumentHoldsNull declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseDocumentsSglClickHouseDocumentHoldsNull() ast.Decl {
	return function(
		"sglClickHouseDocumentHoldsNull",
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

// chvaluesClickhouseDocumentsSglReadClickHouseText builds the sglReadClickHouseText
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseDocumentsSglReadClickHouseText() ast.Decl {
	return function(
		"sglReadClickHouseText",
		"func(target reflect.Value, text []byte) error",
		choose(
			nil,
			calls("target.Kind"),
			match(
				exprs(sel("reflect.Pointer")),
				define("element", calls("reflect.New", call(dot(calls("target.Type"), "Elem")))),
				branch(
					define("err", calls("sglReadClickHouseText", calls("element.Elem"), id("text"))),
					op(id("err"), "!=", id("nil")),
					stmts(ret(id("err"))),
					nil,
				),
				do(calls("target.Set", id("element"))),
				ret(id("nil")),
			),
			match(
				exprs(sel("reflect.Interface")),
				ret(calls("sglReadClickHouseLooseText", id("target"), id("text"))),
			),
			match(nil),
		),
		when(
			calls("sglClickHouseDocumentHoldsNull", id("target")),
			branch(
				define("err", calls("sglReadClickHouseText", calls("target.Field", num("0")), id("text"))),
				op(id("err"), "!=", id("nil")),
				stmts(ret(id("err"))),
				nil,
			),
			do(call(dot(calls("target.Field", num("1")), "SetBool"), id("true"))),
			ret(id("nil")),
		),
		branch(
			define(
				"unmarshaler, unmarshals",
				call(index(sel("reflect.TypeAssert"), sel("json.Unmarshaler")), calls("target.Addr")),
			),
			id("unmarshals"),
			stmts(ret(calls("unmarshaler.UnmarshalJSON", id("text")))),
			nil,
		),
		branch(
			define(
				"scanner, scans",
				call(index(sel("reflect.TypeAssert"), sel("sql.Scanner")), calls("target.Addr")),
			),
			id("scans"),
			stmts(ret(calls("scanner.Scan", calls("bytes.Clone", id("text"))))),
			nil,
		),
		choose(
			nil,
			nil,
			match(
				exprs(
					op(
						op(calls("target.Kind"), "==", sel("reflect.Slice")),
						"&&",
						op(call(dot(call(dot(calls("target.Type"), "Elem")), "Kind")), "==", sel("reflect.Uint8")),
					),
				),
				do(calls("target.SetBytes", calls("bytes.Clone", id("text")))),
				ret(id("nil")),
			),
			match(
				exprs(op(calls("target.Kind"), "==", sel("reflect.String"))),
				do(calls("target.SetString", calls("string", id("text")))),
				ret(id("nil")),
			),
			match(
				nil,
				ret(calls("sglJSONUnmarshal", id("text"), call(dot(calls("target.Addr"), "Interface")))),
			),
		),
	)
}

// chvaluesClickhouseDocumentsSglReadClickHouseLooseText builds the
// sglReadClickHouseLooseText declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseDocumentsSglReadClickHouseLooseText() ast.Decl {
	return function(
		"sglReadClickHouseLooseText",
		"func(target reflect.Value, text []byte) error",
		define("jsonType", call(index(sel("reflect.TypeFor"), id("sglClickHouseJSON")))),
		when(
			op(calls("jsonType.Kind"), "==", sel("reflect.Interface")),
			ret(calls("sglJSONUnmarshal", id("text"), call(dot(calls("target.Addr"), "Interface")))),
		),
		when(
			un("!", calls("jsonType.AssignableTo", calls("target.Type"))),
			ret(calls("fmt.Errorf", str("cannot read a JSON document into %s"), calls("target.Type"))),
		),
		define("document", call(dot(calls("reflect.New", id("jsonType")), "Elem"))),
		branch(
			define("err", calls("sglReadClickHouseText", id("document"), id("text"))),
			op(id("err"), "!=", id("nil")),
			stmts(ret(id("err"))),
			nil,
		),
		do(calls("target.Set", id("document"))),
		ret(id("nil")),
	)
}

// chvaluesClickhouseDocumentsSglClickHouseMayHold builds the sglClickHouseMayHold
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseDocumentsSglClickHouseMayHold() ast.Decl {
	return function(
		"sglClickHouseMayHold",
		"func(candidate reflect.Type, depth int) bool",
		choose(
			nil,
			nil,
			match(exprs(op(id("depth"), ">", id("sglClickHouseDocumentDepth"))), ret(id("false"))),
			match(
				exprs(
					op(id("candidate"), "==", call(index(sel("reflect.TypeFor"), id("sglClickHouseDocument")))),
				),
				ret(id("true")),
			),
			match(nil),
		),
		choose(
			nil,
			calls("candidate.Kind"),
			match(exprs(sel("reflect.Interface")), ret(id("true"))),
			match(
				exprs(sel("reflect.Pointer"), sel("reflect.Slice"), sel("reflect.Array"), sel("reflect.Map")),
				ret(calls("sglClickHouseMayHold", calls("candidate.Elem"), op(id("depth"), "+", num("1")))),
			),
			match(nil, ret(id("false"))),
		),
	)
}

// chvaluesClickhouseDocumentsSglClickHouseLooseType builds the sglClickHouseLooseType
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseDocumentsSglClickHouseLooseType() ast.Decl {
	return function(
		"sglClickHouseLooseType",
		"func(candidate reflect.Type, depth int) reflect.Type",
		define("document", call(index(sel("reflect.TypeFor"), id("sglClickHouseDocument")))),
		choose(
			nil,
			nil,
			match(exprs(op(id("depth"), ">", id("sglClickHouseDocumentDepth"))), ret(id("candidate"))),
			match(
				exprs(
					op(
						op(id("candidate"), "==", id("document")),
						"||",
						op(id("candidate"), "==", calls("reflect.PointerTo", id("document"))),
					),
				),
				ret(call(index(sel("reflect.TypeFor"), id("sglClickHouseJSON")))),
			),
			match(nil),
		),
		choose(
			nil,
			calls("candidate.Kind"),
			match(exprs(sel("reflect.Slice"), sel("reflect.Array"), sel("reflect.Map"))),
			match(nil, ret(id("candidate"))),
		),
		define(
			"element",
			calls("sglClickHouseLooseType", calls("candidate.Elem"), op(id("depth"), "+", num("1"))),
		),
		choose(
			nil,
			nil,
			match(exprs(op(id("element"), "==", calls("candidate.Elem"))), ret(id("candidate"))),
			match(
				exprs(op(calls("candidate.Kind"), "==", sel("reflect.Slice"))),
				ret(calls("reflect.SliceOf", id("element"))),
			),
			match(
				exprs(op(calls("candidate.Kind"), "==", sel("reflect.Array"))),
				ret(calls("reflect.ArrayOf", calls("candidate.Len"), id("element"))),
			),
			match(nil, ret(calls("reflect.MapOf", calls("candidate.Key"), id("element")))),
		),
	)
}

// chvaluesClickhouseDocumentsSglClickHouseLoose builds the sglClickHouseLoose
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseDocumentsSglClickHouseLoose() ast.Decl {
	return function(
		"sglClickHouseLoose",
		"func(value reflect.Value, depth int) (reflect.Value, error)",
		when(
			un("!", calls("sglClickHouseMayHold", calls("value.Type"), id("depth"))),
			ret(id("value"), id("nil")),
		),
		choose(
			nil,
			calls("value.Kind"),
			match(
				exprs(sel("reflect.Interface")),
				ret(calls("sglClickHouseLooseInterface", id("value"), id("depth"))),
			),
			match(
				exprs(sel("reflect.Slice"), sel("reflect.Array")),
				ret(calls("sglClickHouseLooseList", id("value"), id("depth"))),
			),
			match(exprs(sel("reflect.Map")), ret(calls("sglClickHouseLooseMap", id("value"), id("depth")))),
			match(nil, ret(calls("sglClickHouseLooseDocument", id("value"), id("depth")))),
		),
	)
}

// chvaluesClickhouseDocumentsSglClickHouseLooseInterface builds the
// sglClickHouseLooseInterface declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseDocumentsSglClickHouseLooseInterface() ast.Decl {
	return function(
		"sglClickHouseLooseInterface",
		"func(value reflect.Value, depth int) (reflect.Value, error)",
		when(calls("value.IsNil"), ret(id("value"), id("nil"))),
		define(
			"held, err",
			calls("sglClickHouseLoose", calls("value.Elem"), op(id("depth"), "+", num("1"))),
		),
		when(op(id("err"), "!=", id("nil")), ret(composite(typ("reflect.Value")), id("err"))),
		define("copied", call(dot(calls("reflect.New", calls("value.Type")), "Elem"))),
		do(calls("copied.Set", id("held"))),
		ret(id("copied"), id("nil")),
	)
}

// chvaluesClickhouseDocumentsSglClickHouseLooseList builds the sglClickHouseLooseList
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseDocumentsSglClickHouseLooseList() ast.Decl {
	return function(
		"sglClickHouseLooseList",
		"func(value reflect.Value, depth int) (reflect.Value, error)",
		define("looseType", calls("sglClickHouseLooseType", calls("value.Type"), id("depth"))),
		when(
			op(op(calls("value.Kind"), "==", sel("reflect.Slice")), "&&", calls("value.IsNil")),
			ret(calls("reflect.Zero", id("looseType")), id("nil")),
		),
		define("copied", call(dot(calls("reflect.New", id("looseType")), "Elem"))),
		when(
			op(calls("value.Kind"), "==", sel("reflect.Slice")),
			set(
				id("copied"),
				calls("reflect.MakeSlice", id("looseType"), calls("value.Len"), calls("value.Len")),
			),
		),
		each(
			id("index"),
			nil,
			":=",
			calls("value.Len"),
			define(
				"element, err",
				calls("sglClickHouseLoose", calls("value.Index", id("index")), op(id("depth"), "+", num("1"))),
			),
			when(op(id("err"), "!=", id("nil")), ret(composite(typ("reflect.Value")), id("err"))),
			do(call(dot(calls("copied.Index", id("index")), "Set"), id("element"))),
		),
		ret(id("copied"), id("nil")),
	)
}

// chvaluesClickhouseDocumentsSglClickHouseLooseMap builds the sglClickHouseLooseMap
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseDocumentsSglClickHouseLooseMap() ast.Decl {
	return function(
		"sglClickHouseLooseMap",
		"func(value reflect.Value, depth int) (reflect.Value, error)",
		define("looseType", calls("sglClickHouseLooseType", calls("value.Type"), id("depth"))),
		when(calls("value.IsNil"), ret(calls("reflect.Zero", id("looseType")), id("nil"))),
		define("copied", calls("reflect.MakeMapWithSize", id("looseType"), calls("value.Len"))),
		define("entries", calls("value.MapRange")),
		loop(
			nil,
			calls("entries.Next"),
			nil,
			define(
				"element, err",
				calls("sglClickHouseLoose", calls("entries.Value"), op(id("depth"), "+", num("1"))),
			),
			when(op(id("err"), "!=", id("nil")), ret(composite(typ("reflect.Value")), id("err"))),
			do(calls("copied.SetMapIndex", calls("entries.Key"), id("element"))),
		),
		ret(id("copied"), id("nil")),
	)
}

// chvaluesClickhouseDocumentsSglClickHouseLooseDocument builds the
// sglClickHouseLooseDocument declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseDocumentsSglClickHouseLooseDocument() ast.Decl {
	return function(
		"sglClickHouseLooseDocument",
		"func(value reflect.Value, depth int) (reflect.Value, error)",
		define("looseType", calls("sglClickHouseLooseType", calls("value.Type"), id("depth"))),
		when(op(id("looseType"), "==", calls("value.Type")), ret(id("value"), id("nil"))),
		when(
			op(op(calls("value.Kind"), "==", sel("reflect.Pointer")), "&&", calls("value.IsNil")),
			ret(calls("reflect.Zero", id("looseType")), id("nil")),
		),
		define("text, _, err", calls("sglClickHouseDocumentText", calls("value.Interface"))),
		when(op(id("err"), "!=", id("nil")), ret(composite(typ("reflect.Value")), id("err"))),
		define("document", call(dot(calls("reflect.New", id("looseType")), "Elem"))),
		branch(
			define("err", calls("sglReadClickHouseText", id("document"), id("text"))),
			op(id("err"), "!=", id("nil")),
			stmts(ret(composite(typ("reflect.Value")), id("err"))),
			nil,
		),
		ret(id("document"), id("nil")),
	)
}

// chvaluesClickhouseDocumentsSglClickHouseMember builds the sglClickHouseMember
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseDocumentsSglClickHouseMember() ast.Decl {
	return single(
		"type",
		named(
			"sglClickHouseMember",
			"",
			structure(field("value", id("any")), field("path", id("string"))),
		),
	)
}

// chvaluesClickhouseDocumentsSglClickHouseMarshal builds the sglClickHouseMarshal
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseDocumentsSglClickHouseMarshal() ast.Decl {
	return function(
		"sglClickHouseMarshal",
		"func(value any) ([]byte, error)",
		define("document, ok", assert(id("value"), typ("*sglClickHouseDocument"))),
		when(
			op(un("!", id("ok")), "||", op(id("document"), "==", id("nil"))),
			ret(calls("json.Marshal", id("value"))),
		),
		define("paths", calls("document.ValuesByPath")),
		local(single("var", value("local", typ("[sglClickHouseLocalMembers]sglClickHouseMember")))),
		define("members", slice(id("local"), nil, num("0"), nil)),
		when(
			op(calls("len", id("paths")), ">", calls("cap", id("members"))),
			set(
				id("members"),
				calls("make", typ("[]sglClickHouseMember"), num("0"), calls("len", id("paths"))),
			),
		),
		each(
			id("path"),
			id("leaf"),
			":=",
			id("paths"),
			branch(
				define("variant, ok", assert(id("leaf"), id("sglClickHouseVariant"))),
				id("ok"),
				stmts(
					set(id("leaf"), calls("variant.Any")),
					when(op(id("leaf"), "==", id("nil")), jump("continue", "")),
				),
				nil,
			),
			set(
				id("members"),
				calls(
					"append",
					id("members"),
					composite(id("sglClickHouseMember"), kv(id("path"), id("path")), kv(id("value"), id("leaf"))),
				),
			),
		),
		do(calls("slices.SortFunc", id("members"), id("sglClickHouseComparePaths"))),
		define("out", calls("make", typ("[]byte"), num("0"), id("sglClickHouseInitialDocumentBytes"))),
		branch(
			define("text, supported", calls("sglClickHouseObject", id("out"), id("members"), num("0"))),
			id("supported"),
			stmts(ret(id("text"), id("nil"))),
			nil,
		),
		ret(calls("json.Marshal", id("document"))),
	)
}

// chvaluesClickhouseDocumentsSglClickHouseComparePaths builds the
// sglClickHouseComparePaths declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseDocumentsSglClickHouseComparePaths() ast.Decl {
	return function(
		"sglClickHouseComparePaths",
		"func(left, right sglClickHouseMember) int",
		define("a, b", sel("left.path"), sel("right.path")),
		loop(
			nil,
			nil,
			nil,
			define("ak, ar, moreA", calls("strings.Cut", id("a"), str("."))),
			define("bk, br, moreB", calls("strings.Cut", id("b"), str("."))),
			branch(
				define("order", calls("strings.Compare", id("ak"), id("bk"))),
				op(id("order"), "!=", num("0")),
				stmts(ret(id("order"))),
				nil,
			),
			choose(
				nil,
				nil,
				match(exprs(op(un("!", id("moreA")), "&&", un("!", id("moreB")))), ret(num("0"))),
				match(exprs(un("!", id("moreA"))), ret(un("-", num("1")))),
				match(exprs(un("!", id("moreB"))), ret(num("1"))),
			),
			assign(exprs(id("a"), id("b")), "=", id("ar"), id("br")),
		),
	)
}

// chvaluesClickhouseDocumentsSglClickHouseObject builds the sglClickHouseObject
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseDocumentsSglClickHouseObject() ast.Decl {
	return function(
		"sglClickHouseObject",
		"func(out []byte, members []sglClickHouseMember, depth int) ([]byte, bool)",
		when(op(id("depth"), ">", id("sglClickHouseDocumentDepth")), ret(id("nil"), id("false"))),
		set(id("out"), calls("append", id("out"), char("'{'"))),
		loop(
			define("i", num("0")),
			op(id("i"), "<", calls("len", id("members"))),
			nil,
			when(op(id("i"), "!=", num("0")), set(id("out"), calls("append", id("out"), char("','")))),
			define(
				"key, nested, count",
				call(dot(index(id("members"), id("i")), "group"), slice(id("members"), id("i"), nil, nil)),
			),
			set(
				id("out"),
				calls("append", calls("sglClickHouseJSONString", id("out"), id("key")), char("':'")),
			),
			when(op(id("count"), "==", num("0")), ret(id("nil"), id("false"))),
			define("next", op(id("i"), "+", id("count"))),
			local(single("var", value("supported", id("bool")))),
			branch(
				nil,
				id("nested"),
				stmts(
					assign(
						exprs(id("out"), id("supported")),
						"=",
						calls(
							"sglClickHouseObject",
							id("out"),
							slice(id("members"), id("i"), id("next"), nil),
							op(id("depth"), "+", num("1")),
						),
					),
				),
				block(
					assign(
						exprs(id("out"), id("supported")),
						"=",
						calls("sglClickHouseJSONLeaf", id("out"), dot(index(id("members"), id("i")), "value")),
					),
				),
			),
			when(un("!", id("supported")), ret(id("nil"), id("false"))),
			set(id("i"), id("next")),
		),
		ret(calls("append", id("out"), char("'}'")), id("true")),
	)
}

// chvaluesClickhouseDocumentsSglClickHouseMemberGroup builds the
// sglClickHouseMember.group declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseDocumentsSglClickHouseMemberGroup() ast.Decl {
	return method(
		"first sglClickHouseMember",
		"group",
		"func(members []sglClickHouseMember) (string, bool, int)",
		define("key, _, nested", calls("strings.Cut", sel("first.path"), str("."))),
		each(
			id("i"),
			nil,
			":=",
			id("members"),
			define(
				"name, rest, more",
				calls("strings.Cut", dot(index(id("members"), id("i")), "path"), str(".")),
			),
			when(op(id("name"), "!=", id("key")), ret(id("key"), id("nested"), id("i"))),
			when(op(id("more"), "!=", id("nested")), ret(id("key"), id("nested"), num("0"))),
			set(dot(index(id("members"), id("i")), "path"), id("rest")),
		),
		ret(id("key"), id("nested"), calls("len", id("members"))),
	)
}

// chvaluesClickhouseDocumentsSglClickHouseJSONString builds the sglClickHouseJSONString
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseDocumentsSglClickHouseJSONString() ast.Decl {
	return function(
		"sglClickHouseJSONString",
		"func(out []byte, text string) []byte",
		each(
			id("i"),
			nil,
			":=",
			calls("len", id("text")),
			define("c", index(id("text"), id("i"))),
			when(
				op(
					op(
						op(
							op(
								op(
									op(op(id("c"), "<", char("' '")), "||", op(id("c"), ">=", sel("unicode.MaxASCII"))),
									"||",
									op(id("c"), "==", char("'\"'")),
								),
								"||",
								op(id("c"), "==", char("'\\\\'")),
							),
							"||",
							op(id("c"), "==", char("'<'")),
						),
						"||",
						op(id("c"), "==", char("'>'")),
					),
					"||",
					op(id("c"), "==", char("'&'")),
				),
				define("encoded, _", calls("json.Marshal", id("text"))),
				ret(spread(calls("append", id("out"), id("encoded")))),
			),
		),
		ret(
			calls(
				"append",
				spread(calls("append", calls("append", id("out"), char("'\"'")), id("text"))),
				char("'\"'"),
			),
		),
	)
}
