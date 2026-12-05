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

// clickhouseNativeCompositesTemplate generates
// internal/emit/clickhouse/internal/source/native_composites.go.
var clickhouseNativeCompositesTemplate = Template{
	Declarations: clickhouseNativeCompositesDeclarations,
	Path:         "internal/emit/clickhouse/internal/source/native_composites.go",
	Package:      "source",
	Imports: []string{
		"bytes",
		"database/sql",
		"encoding",
		"fmt",
		"net",
		"net/netip",
		"reflect",
		"strings",
		"reading seagull.sh/seagull/internal/emit/internal/valuereading/source",
	},
	Ignored: false,
}

// clickhouseNativeCompositesDeclarations builds the declarations of native_composites.go.
//
// Returns []ast.Decl which holds them in source order.
func clickhouseNativeCompositesDeclarations() []ast.Decl {
	return []ast.Decl{
		clickhouseNativeCompositesSglNativeReadsDocuments(),
		clickhouseNativeCompositesSglNativeDocument(),
		clickhouseNativeCompositesSglNativeCompositeScanner(),
		clickhouseNativeCompositesSglNativeCompositeScannerScan(),
		clickhouseNativeCompositesSglNativeCompositeScannerDeserializeClickHouseJSON(),
		clickhouseNativeCompositesSglNativeEntries(),
		clickhouseNativeCompositesSglNativeEntriesGet(),
		clickhouseNativeCompositesSglNativeEntriesPut(),
		clickhouseNativeCompositesSglNativeEntriesKeys(),
		clickhouseNativeCompositesSglReadClickHouseDocuments(),
		clickhouseNativeCompositesSglReadList(),
		clickhouseNativeCompositesSglReadMap(),
		clickhouseNativeCompositesSglReadScalar(),
		clickhouseNativeCompositesSglUnreadable(),
		clickhouseNativeCompositesSglScanNativeComposite(),
		clickhouseNativeCompositesSglReadNativeColumn(),
		clickhouseNativeCompositesSglReadNativeEntries(),
		clickhouseNativeCompositesSglReadNativeValue(),
		clickhouseNativeCompositesSglNativeNull(),
		clickhouseNativeCompositesSglNativeHoldsNull(),
		clickhouseNativeCompositesSglReadNativeDocuments(),
		clickhouseNativeCompositesSglReadNativeShape(),
		clickhouseNativeCompositesSglReadNativeText(),
		clickhouseNativeCompositesSglNativeText(),
		clickhouseNativeCompositesSglReadNativeAddress(),
		clickhouseNativeCompositesSglReadNativeStruct(),
		clickhouseNativeCompositesSglNativeField(),
		clickhouseNativeCompositesSglNativeTagName(),
	}
}

// clickhouseNativeCompositesSglNativeReadsDocuments builds the sglNativeReadsDocuments
// const group declaration.
//
// Returns ast.Decl which declares it.
func clickhouseNativeCompositesSglNativeReadsDocuments() ast.Decl {
	return group(
		"const",
		directed(value("sglNativeReadsDocuments", nil, id("true")), "inline readsDocuments"),
		directed(value("sglNativeReadsEntries", nil, id("true")), "inline readsEntries"),
	)
}

// clickhouseNativeCompositesSglNativeDocument builds the sglNativeDocument declaration.
//
// Returns ast.Decl which declares it.
func clickhouseNativeCompositesSglNativeDocument() ast.Decl {
	return directed(single("type", named("sglNativeDocument", "", typ("struct{}"))), "inline documentType")
}

// clickhouseNativeCompositesSglNativeCompositeScanner builds the
// sglNativeCompositeScanner declaration.
//
// Returns ast.Decl which declares it.
func clickhouseNativeCompositesSglNativeCompositeScanner() ast.Decl {
	return single("type", named("sglNativeCompositeScanner", "T any", structure(field("dest", typ("*T")))))
}

// clickhouseNativeCompositesSglNativeCompositeScannerScan builds the
// sglNativeCompositeScanner.Scan declaration.
//
// Returns ast.Decl which declares it.
func clickhouseNativeCompositesSglNativeCompositeScannerScan() ast.Decl {
	return method(
		"scanner *sglNativeCompositeScanner[T]",
		"Scan",
		"func(source any) error",
		branch(
			define(
				"err",
				calls(
					"sglReadNativeValue",
					call(dot(calls("reflect.ValueOf", sel("scanner.dest")), "Elem")),
					id("source"),
				),
			),
			op(id("err"), "!=", id("nil")),
			stmts(
				ret(
					calls(
						"fmt.Errorf",
						str("sgl: read %T into %T: %w"),
						id("source"),
						star(sel("scanner.dest")),
						id("err"),
					),
				),
			),
			nil,
		),
		ret(id("nil")),
	)
}

// clickhouseNativeCompositesSglNativeCompositeScannerDeserializeClickHouseJSON builds the
// sglNativeCompositeScanner.DeserializeClickHouseJSON declaration.
//
// Returns ast.Decl which declares it.
func clickhouseNativeCompositesSglNativeCompositeScannerDeserializeClickHouseJSON() ast.Decl {
	return directed(
		method(
			"scanner *sglNativeCompositeScanner[T]",
			"DeserializeClickHouseJSON",
			"func(document *sglNativeDocument) error",
			ret(calls("scanner.Scan", id("document"))),
		),
		"when documents",
	)
}

// clickhouseNativeCompositesSglNativeEntries builds the sglNativeEntries declaration.
//
// Returns ast.Decl which declares it.
func clickhouseNativeCompositesSglNativeEntries() ast.Decl {
	return directed(single("type", named("sglNativeEntries", "", typ("map[any]any"))), "when entries")
}

// clickhouseNativeCompositesSglNativeEntriesGet builds the sglNativeEntries.Get
// declaration.
//
// Returns ast.Decl which declares it.
func clickhouseNativeCompositesSglNativeEntriesGet() ast.Decl {
	return directed(
		method(
			"entries *sglNativeEntries",
			"Get",
			"func(key any) (any, bool)",
			define("value, found", index(paren(star(id("entries"))), id("key"))),
			ret(id("value"), id("found")),
		),
		"when entries",
	)
}

// clickhouseNativeCompositesSglNativeEntriesPut builds the sglNativeEntries.Put
// declaration.
//
// Returns ast.Decl which declares it.
func clickhouseNativeCompositesSglNativeEntriesPut() ast.Decl {
	return directed(
		method(
			"entries *sglNativeEntries",
			"Put",
			"func(key any, value any)",
			when(
				op(star(id("entries")), "==", id("nil")),
				set(star(id("entries")), calls("make", id("sglNativeEntries"))),
			),
			set(index(paren(star(id("entries"))), id("key")), id("value")),
		),
		"when entries",
	)
}

// clickhouseNativeCompositesSglNativeEntriesKeys builds the sglNativeEntries.Keys
// declaration.
//
// Returns ast.Decl which declares it.
func clickhouseNativeCompositesSglNativeEntriesKeys() ast.Decl {
	return directed(
		method(
			"entries *sglNativeEntries",
			"Keys",
			"func() <-chan any",
			define("keys", calls("make", typ("chan any"), calls("len", star(id("entries"))))),
			each(id("key"), nil, ":=", star(id("entries")), send(id("keys"), id("key"))),
			do(calls("close", id("keys"))),
			ret(id("keys")),
		),
		"when entries",
	)
}

// clickhouseNativeCompositesSglReadClickHouseDocuments builds the
// sglReadClickHouseDocuments declaration.
//
// Returns ast.Decl which declares it.
func clickhouseNativeCompositesSglReadClickHouseDocuments() ast.Decl {
	return directed(
		function(
			"sglReadClickHouseDocuments",
			"func(_ reflect.Value, _ any) (bool, error)",
			ret(id("false"), id("nil")),
		),
		"when standIns",
	)
}

// clickhouseNativeCompositesSglReadList builds the sglReadList declaration.
//
// Returns ast.Decl which declares it.
func clickhouseNativeCompositesSglReadList() ast.Decl {
	return directed(
		function(
			"sglReadList",
			"func(target reflect.Value, value reflect.Value, read func(reflect.Value, any) error) error",
			ret(calls("reading.ReadList", id("target"), id("value"), id("read"))),
		),
		"when standIns",
	)
}

// clickhouseNativeCompositesSglReadMap builds the sglReadMap declaration.
//
// Returns ast.Decl which declares it.
func clickhouseNativeCompositesSglReadMap() ast.Decl {
	return directed(
		function(
			"sglReadMap",
			"func(target reflect.Value, value reflect.Value, read func(reflect.Value, any) error) error",
			ret(calls("reading.ReadMap", id("target"), id("value"), id("read"))),
		),
		"when standIns",
	)
}

// clickhouseNativeCompositesSglReadScalar builds the sglReadScalar declaration.
//
// Returns ast.Decl which declares it.
func clickhouseNativeCompositesSglReadScalar() ast.Decl {
	return directed(
		function(
			"sglReadScalar",
			"func(target reflect.Value, value reflect.Value) error",
			ret(calls("reading.ReadScalar", id("target"), id("value"))),
		),
		"when standIns",
	)
}

// clickhouseNativeCompositesSglUnreadable builds the sglUnreadable declaration.
//
// Returns ast.Decl which declares it.
func clickhouseNativeCompositesSglUnreadable() ast.Decl {
	return directed(
		function(
			"sglUnreadable",
			"func(source reflect.Type, target reflect.Type) error",
			ret(calls("reading.Unreadable", id("source"), id("target"))),
		),
		"when standIns",
	)
}

// clickhouseNativeCompositesSglScanNativeComposite builds the sglScanNativeComposite
// declaration.
//
// Returns ast.Decl which declares it.
func clickhouseNativeCompositesSglScanNativeComposite() ast.Decl {
	return function(
		"sglScanNativeComposite",
		"func[T any](dest *T) sql.Scanner",
		ret(un("&", composite(typ("sglNativeCompositeScanner[T]"), kv(id("dest"), id("dest"))))),
	)
}

// clickhouseNativeCompositesSglReadNativeColumn builds the sglReadNativeColumn
// declaration.
//
// Returns ast.Decl which declares it.
func clickhouseNativeCompositesSglReadNativeColumn() ast.Decl {
	return function(
		"sglReadNativeColumn",
		"func[T any](dest *T, source any) error",
		branch(
			define(
				"err",
				calls(
					"sglReadNativeValue",
					call(dot(calls("reflect.ValueOf", id("dest")), "Elem")),
					id("source"),
				),
			),
			op(id("err"), "!=", id("nil")),
			stmts(
				ret(
					calls("fmt.Errorf", str("sgl: read %T into %T: %w"), id("source"), star(id("dest")), id("err")),
				),
			),
			nil,
		),
		ret(id("nil")),
	)
}

// clickhouseNativeCompositesSglReadNativeEntries builds the sglReadNativeEntries
// declaration.
//
// Returns ast.Decl which declares it.
func clickhouseNativeCompositesSglReadNativeEntries() ast.Decl {
	return directed(
		function(
			"sglReadNativeEntries",
			"func(target reflect.Value, entries sglNativeEntries) error",
			when(op(id("entries"), "==", id("nil")), set(id("entries"), composite(id("sglNativeEntries")))),
			ret(
				calls(
					"sglReadMap",
					id("target"),
					calls("reflect.ValueOf", call(typ("map[any]any"), id("entries"))),
					id("sglReadNativeValue"),
				),
			),
		),
		"when entries",
	)
}

// clickhouseNativeCompositesSglReadNativeValue builds the sglReadNativeValue declaration.
//
// Returns ast.Decl which declares it.
func clickhouseNativeCompositesSglReadNativeValue() ast.Decl {
	return function(
		"sglReadNativeValue",
		"func(target reflect.Value, source any) error",
		define("value", calls("reflect.ValueOf", id("source"))),
		when(calls("sglNativeNull", id("value")), do(calls("target.SetZero")), ret(id("nil"))),
		when(
			id("sglNativeReadsDocuments"),
			branch(
				define("read, err", calls("sglReadNativeDocuments", id("target"), id("source"))),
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
				define("err", calls("sglReadNativeValue", calls("element.Elem"), id("source"))),
				op(id("err"), "!=", id("nil")),
				stmts(ret(id("err"))),
				nil,
			),
			do(calls("target.Set", id("element"))),
			ret(id("nil")),
		),
		when(
			calls("sglNativeHoldsNull", id("target")),
			branch(
				define("err", calls("sglReadNativeValue", calls("target.Field", num("0")), id("source"))),
				op(id("err"), "!=", id("nil")),
				stmts(ret(id("err"))),
				nil,
			),
			do(call(dot(calls("target.Field", num("1")), "SetBool"), id("true"))),
			ret(id("nil")),
		),
		when(
			op(calls("value.Kind"), "==", sel("reflect.Pointer")),
			ret(calls("sglReadNativeValue", id("target"), call(dot(calls("value.Elem"), "Interface")))),
		),
		define("address", call(dot(calls("target.Addr"), "Interface"))),
		branch(
			define("scanner, isScanner", assert(id("address"), typ("sql.Scanner"))),
			id("isScanner"),
			stmts(ret(calls("scanner.Scan", id("source")))),
			nil,
		),
		branch(
			define("ip, isIP", assert(id("source"), typ("net.IP"))),
			op(
				id("isIP"),
				"&&",
				op(calls("target.Type"), "==", call(index(sel("reflect.TypeFor"), sel("netip.Addr")))),
			),
			stmts(ret(calls("sglReadNativeAddress", id("target"), id("ip")))),
			nil,
		),
		ret(calls("sglReadNativeShape", id("target"), id("value"))),
	)
}

// clickhouseNativeCompositesSglNativeHoldsNull builds the sglNativeHoldsNull declaration.
//
// Returns ast.Decl which declares it.
func clickhouseNativeCompositesSglNativeHoldsNull() ast.Decl {
	return function(
		"sglNativeHoldsNull",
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

// clickhouseNativeCompositesSglNativeNull builds the sglNativeNull declaration.
//
// Returns ast.Decl which declares it.
func clickhouseNativeCompositesSglNativeNull() ast.Decl {
	return function(
		"sglNativeNull",
		"func(value reflect.Value) bool",
		ret(
			op(
				un("!", calls("value.IsValid")),
				"||",
				op(op(calls("value.Kind"), "==", sel("reflect.Pointer")), "&&", calls("value.IsNil")),
			),
		),
	)
}

// clickhouseNativeCompositesSglReadNativeDocuments builds the sglReadNativeDocuments
// declaration.
//
// Returns ast.Decl which declares it.
func clickhouseNativeCompositesSglReadNativeDocuments() ast.Decl {
	return directed(
		function(
			"sglReadNativeDocuments",
			"func(target reflect.Value, source any) (bool, error)",
			when(
				id("sglNativeReadsEntries"),
				branch(
					define("entries, isEntries", assert(id("source"), id("sglNativeEntries"))),
					id("isEntries"),
					stmts(ret(id("true"), calls("sglReadNativeEntries", id("target"), id("entries")))),
					nil,
				),
			),
			ret(calls("sglReadClickHouseDocuments", id("target"), id("source"))),
		),
		"when documents",
	)
}

// clickhouseNativeCompositesSglReadNativeShape builds the sglReadNativeShape declaration.
//
// Returns ast.Decl which declares it.
func clickhouseNativeCompositesSglReadNativeShape() ast.Decl {
	return function(
		"sglReadNativeShape",
		"func(target reflect.Value, value reflect.Value) error",
		branch(
			define("read, err", calls("sglReadNativeText", id("target"), id("value"))),
			id("read"),
			stmts(ret(id("err"))),
			nil,
		),
		choose(
			nil,
			calls("target.Kind"),
			match(
				exprs(sel("reflect.Struct")),
				ret(calls("sglReadNativeStruct", id("target"), id("value"))),
			),
			match(
				exprs(sel("reflect.Map")),
				ret(calls("sglReadMap", id("target"), id("value"), id("sglReadNativeValue"))),
			),
			match(
				exprs(sel("reflect.Slice")),
				ret(calls("sglReadList", id("target"), id("value"), id("sglReadNativeValue"))),
			),
			match(nil, ret(calls("sglReadScalar", id("target"), id("value")))),
		),
	)
}

// clickhouseNativeCompositesSglReadNativeText builds the sglReadNativeText declaration.
//
// Returns ast.Decl which declares it.
func clickhouseNativeCompositesSglReadNativeText() ast.Decl {
	return function(
		"sglReadNativeText",
		"func(target reflect.Value, value reflect.Value) (bool, error)",
		define("text, isText", calls("sglNativeText", id("value"))),
		when(un("!", id("isText")), ret(id("false"), id("nil"))),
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
				do(calls("target.SetBytes", calls("bytes.Clone", id("text")))),
				ret(id("true"), id("nil")),
			),
			match(nil, ret(id("false"), id("nil"))),
		),
	)
}

// clickhouseNativeCompositesSglNativeText builds the sglNativeText declaration.
//
// Returns ast.Decl which declares it.
func clickhouseNativeCompositesSglNativeText() ast.Decl {
	return function(
		"sglNativeText",
		"func(value reflect.Value) ([]byte, bool)",
		branch(
			define(
				"marshaler, marshals",
				call(index(sel("reflect.TypeAssert"), sel("encoding.TextMarshaler")), id("value")),
			),
			id("marshals"),
			stmts(
				define("text, err", calls("marshaler.MarshalText")),
				ret(id("text"), op(id("err"), "==", id("nil"))),
			),
			nil,
		),
		choose(
			nil,
			nil,
			match(
				exprs(op(calls("value.Kind"), "==", sel("reflect.String"))),
				ret(call(typ("[]byte"), calls("value.String")), id("true")),
			),
			match(
				exprs(
					op(
						op(calls("value.Kind"), "==", sel("reflect.Slice")),
						"&&",
						op(call(dot(call(dot(calls("value.Type"), "Elem")), "Kind")), "==", sel("reflect.Uint8")),
					),
				),
				ret(calls("value.Bytes"), id("true")),
			),
			match(nil, ret(id("nil"), id("false"))),
		),
	)
}

// clickhouseNativeCompositesSglReadNativeAddress builds the sglReadNativeAddress
// declaration.
//
// Returns ast.Decl which declares it.
func clickhouseNativeCompositesSglReadNativeAddress() ast.Decl {
	return function(
		"sglReadNativeAddress",
		"func(target reflect.Value, address net.IP) error",
		define("parsed, valid", calls("netip.AddrFromSlice", id("address"))),
		when(
			un("!", id("valid")),
			ret(
				calls(
					"fmt.Errorf",
					str("cannot read the address %v into %s"),
					id("address"),
					calls("target.Type"),
				),
			),
		),
		do(calls("target.Set", calls("reflect.ValueOf", id("parsed")))),
		ret(id("nil")),
	)
}

// clickhouseNativeCompositesSglReadNativeStruct builds the sglReadNativeStruct
// declaration.
//
// Returns ast.Decl which declares it.
func clickhouseNativeCompositesSglReadNativeStruct() ast.Decl {
	return function(
		"sglReadNativeStruct",
		"func(target reflect.Value, value reflect.Value) error",
		when(
			op(
				op(calls("value.Kind"), "!=", sel("reflect.Map")),
				"||",
				op(call(dot(call(dot(calls("value.Type"), "Key")), "Kind")), "!=", sel("reflect.String")),
			),
			ret(calls("sglUnreadable", calls("value.Type"), calls("target.Type"))),
		),
		define("iterator", calls("value.MapRange")),
		loop(
			nil,
			calls("iterator.Next"),
			nil,
			define("name", call(dot(calls("iterator.Key"), "String"))),
			define("field, found", calls("sglNativeField", id("target"), id("name"))),
			when(un("!", id("found")), jump("continue", "")),
			branch(
				define(
					"err",
					calls("sglReadNativeValue", id("field"), call(dot(calls("iterator.Value"), "Interface"))),
				),
				op(id("err"), "!=", id("nil")),
				stmts(ret(calls("fmt.Errorf", str("element %s: %w"), id("name"), id("err")))),
				nil,
			),
		),
		ret(id("nil")),
	)
}

// clickhouseNativeCompositesSglNativeField builds the sglNativeField declaration.
//
// Returns ast.Decl which declares it.
func clickhouseNativeCompositesSglNativeField() ast.Decl {
	return function(
		"sglNativeField",
		"func(target reflect.Value, name string) (reflect.Value, bool)",
		define("structType", calls("target.Type")),
		each(
			id("index"),
			nil,
			":=",
			calls("structType.NumField"),
			define("field", calls("structType.Field", id("index"))),
			when(un("!", calls("field.IsExported")), jump("continue", "")),
			when(
				op(
					op(calls("sglNativeTagName", calls("field.Tag.Get", str("json"))), "==", id("name")),
					"||",
					op(calls("sglNativeTagName", calls("field.Tag.Get", str("ch"))), "==", id("name")),
				),
				ret(calls("target.Field", id("index")), id("true")),
			),
		),
		define("field, found", calls("structType.FieldByName", id("name"))),
		when(
			op(
				op(un("!", id("found")), "||", un("!", calls("field.IsExported"))),
				"||",
				op(calls("len", sel("field.Index")), "!=", num("1")),
			),
			ret(composite(typ("reflect.Value")), id("false")),
		),
		ret(calls("target.FieldByIndex", sel("field.Index")), id("true")),
	)
}

// clickhouseNativeCompositesSglNativeTagName builds the sglNativeTagName declaration.
//
// Returns ast.Decl which declares it.
func clickhouseNativeCompositesSglNativeTagName() ast.Decl {
	return function(
		"sglNativeTagName",
		"func(tag string) string",
		define("name, _, _", calls("strings.Cut", id("tag"), str(","))),
		ret(id("name")),
	)
}
