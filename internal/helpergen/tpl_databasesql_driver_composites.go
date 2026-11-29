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

// databasesqlDriverCompositesTemplate generates
// internal/emit/databasesql/internal/source/driver_composites.go.
var databasesqlDriverCompositesTemplate = Template{
	Declarations: databasesqlDriverCompositesDeclarations,
	Path:         "internal/emit/databasesql/internal/source/driver_composites.go",
	Package:      "source",
	Imports: []string{
		"database/sql",
		"database/sql/driver",
		"encoding",
		"encoding/json",
		"fmt",
		"math/big",
		"reflect",
		"strconv",
		"strings",
		"reading seagull.sh/seagull/internal/emit/internal/valuereading/source",
	},
	Ignored: false,
}

// databasesqlDriverCompositesDeclarations builds the declarations of
// driver_composites.go.
//
// Returns []ast.Decl which holds them in source order.
func databasesqlDriverCompositesDeclarations() []ast.Decl {
	return []ast.Decl{
		databasesqlDriverCompositesSglMicrosecondsPerHour(),
		databasesqlDriverCompositesSglDriverMap(),
		databasesqlDriverCompositesSglDriverInterval(),
		databasesqlDriverCompositesSglDriverDecimal(),
		databasesqlDriverCompositesSglDriverRefusal(),
		databasesqlDriverCompositesSglDriverRefusalValue(),
		databasesqlDriverCompositesSglDriverList(),
		databasesqlDriverCompositesSglDriverListValue(),
		databasesqlDriverCompositesSglDriverCompositeScanner(),
		databasesqlDriverCompositesSglDriverCompositeScannerScan(),
		databasesqlDriverCompositesSglDuckDBOrderedMap(),
		databasesqlDriverCompositesSglDuckDBOrderedMapKeys(),
		databasesqlDriverCompositesSglDuckDBOrderedMapValues(),
		databasesqlDriverCompositesSglDuckDBScan(),
		databasesqlDriverCompositesSglDuckDBScanScan(),
		databasesqlDriverCompositesSglScanDuckDBValue(),
		databasesqlDriverCompositesSglDuckDBScalar(),
		databasesqlDriverCompositesSglDuckDBOptional(),
		databasesqlDriverCompositesSglDuckDBList(),
		databasesqlDriverCompositesSglDuckDBPointerList(),
		databasesqlDriverCompositesSglDuckDBMap(),
		databasesqlDriverCompositesSglDuckDBStruct(),
		databasesqlDriverCompositesSglDuckDBField(),
		databasesqlDriverCompositesSglOverrideScanner(),
		databasesqlDriverCompositesSglOverrideScannerScan(),
		databasesqlDriverCompositesSglOverrideJSONScanner(),
		databasesqlDriverCompositesSglOverrideJSONScannerScan(),
		databasesqlDriverCompositesSglReadClickHouseDocuments(),
		databasesqlDriverCompositesSglReadList(),
		databasesqlDriverCompositesSglReadMap(),
		databasesqlDriverCompositesSglReadScalar(),
		databasesqlDriverCompositesSglUnreadable(),
		databasesqlDriverCompositesSglDriverComposite(),
		databasesqlDriverCompositesSglDriverInferredList(),
		databasesqlDriverCompositesSglDriverConvert(),
		databasesqlDriverCompositesSglDriverTooDeep(),
		databasesqlDriverCompositesSglDriverBasic(),
		databasesqlDriverCompositesSglDriverNumberType(),
		databasesqlDriverCompositesSglDriverCompositeMap(),
		databasesqlDriverCompositesSglDriverCompositeSlice(),
		databasesqlDriverCompositesSglDriverCompositeStruct(),
		databasesqlDriverCompositesSglScanDriverComposite(),
		databasesqlDriverCompositesSglScanOverride(),
		databasesqlDriverCompositesSglScanOverrideJSON(),
		databasesqlDriverCompositesSglReadOverrideJSON(),
		databasesqlDriverCompositesSglReadOverride(),
		databasesqlDriverCompositesSglReadOverrideText(),
		databasesqlDriverCompositesSglReadDriverValue(),
		databasesqlDriverCompositesSglDriverHoldsNull(),
		databasesqlDriverCompositesSglReadDriverNull(),
		databasesqlDriverCompositesSglReadDriverShape(),
		databasesqlDriverCompositesSglReadDriverLeaf(),
		databasesqlDriverCompositesSglReadDriverDecimal(),
		databasesqlDriverCompositesSglDriverDecimalText(),
		databasesqlDriverCompositesSglReadDriverStruct(),
		databasesqlDriverCompositesSglDriverFieldName(),
		databasesqlDriverCompositesSglDriverField(),
		databasesqlDriverCompositesSglDriverIntervalText(),
		databasesqlDriverCompositesSglDriverIntervalPart(),
		databasesqlDriverCompositesSglDriverIntervalClock(),
		databasesqlDriverCompositesSglDuckDBWriteScalar(),
		databasesqlDriverCompositesSglDuckDBWriteBytes(),
		databasesqlDriverCompositesSglDuckDBWritePointer(),
		databasesqlDriverCompositesSglDuckDBWriteElements(),
		databasesqlDriverCompositesSglDuckDBWriteList(),
		databasesqlDriverCompositesSglDuckDBWriteInferredList(),
		databasesqlDriverCompositesSglDuckDBWriteMap(),
	}
}

// databasesqlDriverCompositesSglMicrosecondsPerHour builds the sglMicrosecondsPerHour
// const group declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglMicrosecondsPerHour() ast.Decl {
	return group(
		"const",
		directed(value("sglMicrosecondsPerHour", nil, num("3_600_000_000")), "when reads ownTypes"),
		directed(value("sglMicrosecondsPerMinute", nil, num("60_000_000")), "when reads ownTypes"),
		directed(value("sglMicrosecondsPerSecond", nil, num("1_000_000")), "when reads ownTypes"),
		directed(value("sglMonthsPerYear", nil, num("12")), "when reads ownTypes"),
		directed(value("sglMinus", nil, str("-")), "when reads ownTypes"),
		directed(value("sglDriverMaxDepth", nil, num("32")), "when bind"),
		directed(value("sglDriverReadsOwnTypes", nil, id("true")), "when reads", "inline readsOwnTypes"),
		directed(
			value("sglDriverReadsDocuments", nil, id("true")),
			"when reads",
			"inline readsDocuments",
		),
	)
}

// databasesqlDriverCompositesSglDriverMap builds the sglDriverMap declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglDriverMap() ast.Decl {
	return directed(
		single("type", named("sglDriverMap", "", typ("map[any]any"))),
		"when bind",
		"inline mapType",
	)
}

// databasesqlDriverCompositesSglDriverInterval builds the sglDriverInterval declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglDriverInterval() ast.Decl {
	return directed(
		single(
			"type",
			named(
				"sglDriverInterval",
				"",
				structure(
					field("Days", id("int32")),
					field("Months", id("int32")),
					field("Micros", id("int64")),
				),
			),
		),
		"when reads ownTypes",
		"inline intervalType",
	)
}

// databasesqlDriverCompositesSglDriverDecimal builds the sglDriverDecimal declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglDriverDecimal() ast.Decl {
	return directed(
		single(
			"type",
			named(
				"sglDriverDecimal",
				"",
				structure(
					field("Value", typ("*big.Int")),
					field("Width", id("uint8")),
					field("Scale", id("uint8")),
				),
			),
		),
		"when reads ownTypes",
		"inline decimalType",
	)
}

// databasesqlDriverCompositesSglDriverRefusal builds the sglDriverRefusal declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglDriverRefusal() ast.Decl {
	return directed(
		single("type", named("sglDriverRefusal", "", structure(field("err", id("error"))))),
		"when bind",
	)
}

// databasesqlDriverCompositesSglDriverRefusalValue builds the sglDriverRefusal.Value
// declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglDriverRefusalValue() ast.Decl {
	return directed(
		method(
			"refusal sglDriverRefusal",
			"Value",
			"func() (driver.Value, error)",
			ret(id("nil"), sel("refusal.err")),
		),
		"when bind",
	)
}

// databasesqlDriverCompositesSglDriverList builds the sglDriverList declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglDriverList() ast.Decl {
	return directed(single("type", named("sglDriverList", "", typ("[]any"))), "when bind lists")
}

// databasesqlDriverCompositesSglDriverListValue builds the sglDriverList.Value
// declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglDriverListValue() ast.Decl {
	return directed(
		method(
			"list sglDriverList",
			"Value",
			"func() (driver.Value, error)",
			ret(call(typ("[]any"), id("list")), id("nil")),
		),
		"when bind lists",
	)
}

// databasesqlDriverCompositesSglDriverCompositeScanner builds the
// sglDriverCompositeScanner declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglDriverCompositeScanner() ast.Decl {
	return directed(
		single("type", named("sglDriverCompositeScanner", "T any", structure(field("dest", typ("*T"))))),
		"when scan",
	)
}

// databasesqlDriverCompositesSglDriverCompositeScannerScan builds the
// sglDriverCompositeScanner.Scan declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglDriverCompositeScannerScan() ast.Decl {
	return directed(
		method(
			"scanner sglDriverCompositeScanner[T]",
			"Scan",
			"func(source any) error",
			branch(
				define(
					"err",
					calls(
						"sglReadDriverValue",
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
		),
		"when scan",
	)
}

// databasesqlDriverCompositesSglDuckDBOrderedMap builds the sglDuckDBOrderedMap
// declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglDuckDBOrderedMap() ast.Decl {
	return directed(
		single("type", named("sglDuckDBOrderedMap", "", structure(field("keys, values", typ("[]any"))))),
		"when scan ownTypes",
		"inline orderedMapType",
	)
}

// databasesqlDriverCompositesSglDuckDBOrderedMapKeys builds the sglDuckDBOrderedMap.Keys
// declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglDuckDBOrderedMapKeys() ast.Decl {
	return directed(
		inline(method("value *sglDuckDBOrderedMap", "Keys", "func() []any", ret(sel("value.keys")))),
		"when standIns",
	)
}

// databasesqlDriverCompositesSglDuckDBOrderedMapValues builds the
// sglDuckDBOrderedMap.Values declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglDuckDBOrderedMapValues() ast.Decl {
	return directed(
		inline(method("value *sglDuckDBOrderedMap", "Values", "func() []any", ret(sel("value.values")))),
		"when standIns",
	)
}

// databasesqlDriverCompositesSglDuckDBScan builds the sglDuckDBScan declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglDuckDBScan() ast.Decl {
	return directed(
		single("type", named("sglDuckDBScan", "", typ("func(any) error"))),
		"when scan ownTypes",
	)
}

// databasesqlDriverCompositesSglDuckDBScanScan builds the sglDuckDBScan.Scan declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglDuckDBScanScan() ast.Decl {
	return directed(
		inline(method("read sglDuckDBScan", "Scan", "func(source any) error", ret(calls("read", id("source"))))),
		"when scan ownTypes",
	)
}

// databasesqlDriverCompositesSglScanDuckDBValue builds the sglScanDuckDBValue
// declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglScanDuckDBValue() ast.Decl {
	return directed(
		function(
			"sglScanDuckDBValue",
			"func[T any](dest *T, read func(any) (T, bool)) sql.Scanner",
			ret(
				calls(
					"sglDuckDBScan",
					closure(
						"func(source any) error",
						branch(
							define("value, ok", assert(id("source"), id("T"))),
							id("ok"),
							stmts(set(star(id("dest")), id("value")), ret(id("nil"))),
							nil,
						),
						branch(
							define("value, ok", calls("read", id("source"))),
							id("ok"),
							stmts(set(star(id("dest")), id("value")), ret(id("nil"))),
							nil,
						),
						ret(
							call(
								dot(composite(typ("sglDriverCompositeScanner[T]"), kv(id("dest"), id("dest"))), "Scan"),
								id("source"),
							),
						),
					),
				),
			),
		),
		"when scan ownTypes",
	)
}

// databasesqlDriverCompositesSglDuckDBScalar builds the sglDuckDBScalar declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglDuckDBScalar() ast.Decl {
	return directed(
		function(
			"sglDuckDBScalar",
			"func[T any](source any) (T, bool)",
			define("value, ok", assert(id("source"), id("T"))),
			ret(id("value"), id("ok")),
		),
		"when scan ownTypes",
	)
}

// databasesqlDriverCompositesSglDuckDBOptional builds the sglDuckDBOptional declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglDuckDBOptional() ast.Decl {
	return directed(
		function(
			"sglDuckDBOptional",
			"func[T any](read func(any) (T, bool)) func(any) (*T, bool)",
			ret(
				closure(
					"func(source any) (*T, bool)",
					when(op(id("source"), "==", id("nil")), ret(id("nil"), id("true"))),
					define("value, ok", calls("read", id("source"))),
					ret(un("&", id("value")), id("ok")),
				),
			),
		),
		"when scan ownTypes",
	)
}

// databasesqlDriverCompositesSglDuckDBList builds the sglDuckDBList declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglDuckDBList() ast.Decl {
	return directed(
		function(
			"sglDuckDBList",
			"func[T any](read func(any) (T, bool)) func(any) ([]T, bool)",
			ret(
				closure(
					"func(source any) ([]T, bool)",
					define("list, ok", assert(id("source"), typ("[]any"))),
					when(
						op(un("!", id("ok")), "||", op(id("list"), "==", id("nil"))),
						ret(id("nil"), op(op(id("source"), "==", id("nil")), "||", id("ok"))),
					),
					define("out", calls("make", typ("[]T"), calls("len", id("list")))),
					each(
						id("i"),
						id("item"),
						":=",
						id("list"),
						assign(exprs(index(id("out"), id("i")), id("ok")), "=", calls("read", id("item"))),
						when(un("!", id("ok")), ret(id("nil"), id("false"))),
					),
					ret(id("out"), id("true")),
				),
			),
		),
		"when scan ownTypes",
	)
}

// databasesqlDriverCompositesSglDuckDBPointerList builds the sglDuckDBPointerList
// declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglDuckDBPointerList() ast.Decl {
	return directed(
		function(
			"sglDuckDBPointerList",
			"func[T any](read func(any) (T, bool)) func(any) ([]*T, bool)",
			ret(
				closure(
					"func(source any) ([]*T, bool)",
					define("list, ok", assert(id("source"), typ("[]any"))),
					when(
						op(un("!", id("ok")), "||", op(id("list"), "==", id("nil"))),
						ret(id("nil"), op(op(id("source"), "==", id("nil")), "||", id("ok"))),
					),
					define(
						"values, out",
						calls("make", typ("[]T"), calls("len", id("list"))),
						calls("make", typ("[]*T"), calls("len", id("list"))),
					),
					each(
						id("i"),
						id("item"),
						":=",
						id("list"),
						when(
							op(id("item"), "!=", id("nil")),
							assign(exprs(index(id("values"), id("i")), id("ok")), "=", calls("read", id("item"))),
							when(un("!", id("ok")), ret(id("nil"), id("false"))),
							set(index(id("out"), id("i")), un("&", index(id("values"), id("i")))),
						),
					),
					ret(id("out"), id("true")),
				),
			),
		),
		"when scan ownTypes",
	)
}

// databasesqlDriverCompositesSglDuckDBMap builds the sglDuckDBMap declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglDuckDBMap() ast.Decl {
	return directed(
		function(
			"sglDuckDBMap",
			"func[K comparable, V any](readKey func(any) (K, bool), readValue func(any) (V, bool)) func(any) (map[K]V, bool)",
			ret(
				closure(
					"func(source any) (map[K]V, bool)",
					when(op(id("source"), "==", id("nil")), ret(id("nil"), id("true"))),
					define("ordered, ok", assert(id("source"), id("sglDuckDBOrderedMap"))),
					when(un("!", id("ok")), ret(id("nil"), id("false"))),
					define("keys, values", calls("ordered.Keys"), calls("ordered.Values")),
					when(
						op(calls("len", id("keys")), "!=", calls("len", id("values"))),
						ret(id("nil"), id("false")),
					),
					define("out", calls("make", typ("map[K]V"), calls("len", id("keys")))),
					each(
						id("i"),
						id("k"),
						":=",
						id("keys"),
						define("key, ok", calls("readKey", id("k"))),
						when(un("!", id("ok")), ret(id("nil"), id("false"))),
						define("value, ok", calls("readValue", index(id("values"), id("i")))),
						when(un("!", id("ok")), ret(id("nil"), id("false"))),
						set(index(id("out"), id("key")), id("value")),
					),
					ret(id("out"), id("true")),
				),
			),
		),
		"when scan ownTypes",
	)
}

// databasesqlDriverCompositesSglDuckDBStruct builds the sglDuckDBStruct declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglDuckDBStruct() ast.Decl {
	return directed(
		function(
			"sglDuckDBStruct",
			"func[T any](read func(*T, map[string]any) bool) func(any) (T, bool)",
			ret(
				closure(
					"func(source any) (T, bool)",
					local(single("var", value("value", id("T")))),
					define("fields, ok", assert(id("source"), typ("map[string]any"))),
					when(un("!", id("ok")), ret(id("value"), id("false"))),
					set(id("ok"), calls("read", un("&", id("value")), id("fields"))),
					ret(id("value"), id("ok")),
				),
			),
		),
		"when scan ownTypes",
	)
}

// databasesqlDriverCompositesSglDuckDBField builds the sglDuckDBField declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglDuckDBField() ast.Decl {
	return directed(
		function(
			"sglDuckDBField",
			"func[T any](fields map[string]any, name string, dest *T, read func(any) (T, bool)) bool",
			define("value, found", calls("sglDriverField", id("fields"), id("name"))),
			when(un("!", id("found")), ret(id("true"))),
			local(single("var", value("ok", id("bool")))),
			assign(exprs(star(id("dest")), id("ok")), "=", calls("read", id("value"))),
			ret(id("ok")),
		),
		"when scan ownTypes",
	)
}

// databasesqlDriverCompositesSglOverrideScanner builds the sglOverrideScanner
// declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglOverrideScanner() ast.Decl {
	return directed(
		single("type", named("sglOverrideScanner", "T any", structure(field("dest", typ("*T"))))),
		"when override",
	)
}

// databasesqlDriverCompositesSglOverrideScannerScan builds the sglOverrideScanner.Scan
// declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglOverrideScannerScan() ast.Decl {
	return directed(
		method(
			"scanner sglOverrideScanner[T]",
			"Scan",
			"func(source any) error",
			define("target", call(dot(calls("reflect.ValueOf", sel("scanner.dest")), "Elem"))),
			when(op(id("source"), "==", id("nil")), ret(calls("sglReadDriverNull", id("target")))),
			local(single("var", value("read", typ("sql.Null[T]")))),
			define("err", calls("read.Scan", id("source"))),
			when(
				op(id("err"), "==", id("nil")),
				set(star(sel("scanner.dest")), sel("read.V")),
				ret(id("nil")),
			),
			when(op(calls("sglReadOverride", id("target"), id("source")), "!=", id("nil")), ret(id("err"))),
			ret(id("nil")),
		),
		"when override",
	)
}

// databasesqlDriverCompositesSglOverrideJSONScanner builds the sglOverrideJSONScanner
// declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglOverrideJSONScanner() ast.Decl {
	return directed(
		single("type", named("sglOverrideJSONScanner", "T any", structure(field("dest", typ("*T"))))),
		"when overrideJSON",
	)
}

// databasesqlDriverCompositesSglOverrideJSONScannerScan builds the
// sglOverrideJSONScanner.Scan declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglOverrideJSONScannerScan() ast.Decl {
	return directed(
		method(
			"scanner sglOverrideJSONScanner[T]",
			"Scan",
			"func(source any) error",
			branch(
				define(
					"err",
					calls(
						"sglReadOverrideJSON",
						call(dot(calls("reflect.ValueOf", sel("scanner.dest")), "Elem")),
						id("source"),
					),
				),
				op(id("err"), "!=", id("nil")),
				stmts(
					ret(
						calls(
							"fmt.Errorf",
							str("sgl: read a JSON document into %T: %w"),
							star(sel("scanner.dest")),
							id("err"),
						),
					),
				),
				nil,
			),
			ret(id("nil")),
		),
		"when overrideJSON",
	)
}

// databasesqlDriverCompositesSglReadClickHouseDocuments builds the
// sglReadClickHouseDocuments declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglReadClickHouseDocuments() ast.Decl {
	return directed(
		function(
			"sglReadClickHouseDocuments",
			"func(_ reflect.Value, _ any) (bool, error)",
			ret(id("false"), id("nil")),
		),
		"when standIns",
	)
}

// databasesqlDriverCompositesSglReadList builds the sglReadList declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglReadList() ast.Decl {
	return directed(
		function(
			"sglReadList",
			"func(target reflect.Value, value reflect.Value, read func(reflect.Value, any) error) error",
			ret(calls("reading.ReadList", id("target"), id("value"), id("read"))),
		),
		"when standIns",
	)
}

// databasesqlDriverCompositesSglReadMap builds the sglReadMap declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglReadMap() ast.Decl {
	return directed(
		function(
			"sglReadMap",
			"func(target reflect.Value, value reflect.Value, read func(reflect.Value, any) error) error",
			ret(calls("reading.ReadMap", id("target"), id("value"), id("read"))),
		),
		"when standIns",
	)
}

// databasesqlDriverCompositesSglReadScalar builds the sglReadScalar declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglReadScalar() ast.Decl {
	return directed(
		function(
			"sglReadScalar",
			"func(target reflect.Value, value reflect.Value) error",
			ret(calls("reading.ReadScalar", id("target"), id("value"))),
		),
		"when standIns",
	)
}

// databasesqlDriverCompositesSglUnreadable builds the sglUnreadable declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglUnreadable() ast.Decl {
	return directed(
		function(
			"sglUnreadable",
			"func(source reflect.Type, target reflect.Type) error",
			ret(calls("reading.Unreadable", id("source"), id("target"))),
		),
		"when standIns",
	)
}

// databasesqlDriverCompositesSglDriverComposite builds the sglDriverComposite
// declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglDriverComposite() ast.Decl {
	return directed(
		function(
			"sglDriverComposite",
			"func(value any) any",
			define("converted, err", calls("sglDriverConvert", id("value"), num("0"))),
			when(
				op(id("err"), "!=", id("nil")),
				ret(composite(id("sglDriverRefusal"), kv(id("err"), id("err")))),
			),
			ret(id("converted")),
		),
		"when bind",
	)
}
