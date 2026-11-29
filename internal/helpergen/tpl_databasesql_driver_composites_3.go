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

// databasesqlDriverCompositesSglReadDriverStruct builds the sglReadDriverStruct
// declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglReadDriverStruct() ast.Decl {
	return directed(
		function(
			"sglReadDriverStruct",
			"func(target reflect.Value, value reflect.Value) error",
			define("source", calls("value.Interface")),
			define("fields, ok", assert(id("source"), typ("map[string]any"))),
			when(un("!", id("ok")), ret(calls("sglUnreadable", calls("value.Type"), calls("target.Type")))),
			do(calls("target.SetZero")),
			define("structType", calls("target.Type")),
			each(
				id("index"),
				nil,
				":=",
				calls("structType.NumField"),
				define("name, readable", calls("sglDriverFieldName", calls("structType.Field", id("index")))),
				when(un("!", id("readable")), jump("continue", "")),
				define("element, found", calls("sglDriverField", id("fields"), id("name"))),
				when(un("!", id("found")), jump("continue", "")),
				branch(
					define("err", calls("sglReadDriverValue", calls("target.Field", id("index")), id("element"))),
					op(id("err"), "!=", id("nil")),
					stmts(ret(calls("fmt.Errorf", str("field %s: %w"), id("name"), id("err")))),
					nil,
				),
			),
			ret(id("nil")),
		),
		"when reads",
	)
}

// databasesqlDriverCompositesSglDriverFieldName builds the sglDriverFieldName
// declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglDriverFieldName() ast.Decl {
	return directed(
		function(
			"sglDriverFieldName",
			"func(field reflect.StructField) (string, bool)",
			when(un("!", calls("field.IsExported")), ret(str(""), id("false"))),
			define("name, _, _", calls("strings.Cut", calls("field.Tag.Get", str("json")), str(","))),
			choose(
				nil,
				id("name"),
				match(exprs(str("-")), ret(str(""), id("false"))),
				match(exprs(str("")), ret(sel("field.Name"), id("true"))),
				match(nil, ret(id("name"), id("true"))),
			),
		),
		"when reads",
	)
}

// databasesqlDriverCompositesSglDriverField builds the sglDriverField declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglDriverField() ast.Decl {
	return directed(
		function(
			"sglDriverField",
			"func(fields map[string]any, name string) (any, bool)",
			branch(
				define("element, found", index(id("fields"), id("name"))),
				id("found"),
				stmts(ret(id("element"), id("true"))),
				nil,
			),
			each(
				id("key"),
				id("element"),
				":=",
				id("fields"),
				when(calls("strings.EqualFold", id("key"), id("name")), ret(id("element"), id("true"))),
			),
			ret(id("nil"), id("false")),
		),
		"when reads",
	)
}

// databasesqlDriverCompositesSglDriverIntervalText builds the sglDriverIntervalText
// declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglDriverIntervalText() ast.Decl {
	return directed(
		function(
			"sglDriverIntervalText",
			"func(interval sglDriverInterval) string",
			local(single("var", value("parts", typ("[]string")))),
			set(
				id("parts"),
				calls(
					"sglDriverIntervalPart",
					id("parts"),
					calls("int64", op(sel("interval.Months"), "/", id("sglMonthsPerYear"))),
					str("year"),
				),
			),
			set(
				id("parts"),
				calls(
					"sglDriverIntervalPart",
					id("parts"),
					calls("int64", op(sel("interval.Months"), "%", id("sglMonthsPerYear"))),
					str("month"),
				),
			),
			set(
				id("parts"),
				calls("sglDriverIntervalPart", id("parts"), calls("int64", sel("interval.Days")), str("day")),
			),
			when(
				op(sel("interval.Micros"), "!=", num("0")),
				set(
					id("parts"),
					calls("append", id("parts"), calls("sglDriverIntervalClock", sel("interval.Micros"))),
				),
			),
			when(op(calls("len", id("parts")), "==", num("0")), ret(str("00:00:00"))),
			ret(calls("strings.Join", id("parts"), str(" "))),
		),
		"when reads ownTypes",
	)
}

// databasesqlDriverCompositesSglDriverIntervalPart builds the sglDriverIntervalPart
// declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglDriverIntervalPart() ast.Decl {
	return directed(
		function(
			"sglDriverIntervalPart",
			"func(parts []string, count int64, unit string) []string",
			when(op(id("count"), "==", num("0")), ret(id("parts"))),
			when(
				op(op(id("count"), "!=", num("1")), "&&", op(id("count"), "!=", un("-", num("1")))),
				assign(exprs(id("unit")), "+=", str("s")),
			),
			ret(
				calls(
					"append",
					id("parts"),
					op(op(calls("strconv.FormatInt", id("count"), num("10")), "+", str(" ")), "+", id("unit")),
				),
			),
		),
		"when reads ownTypes",
	)
}

// databasesqlDriverCompositesSglDriverIntervalClock builds the sglDriverIntervalClock
// declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglDriverIntervalClock() ast.Decl {
	return directed(
		function(
			"sglDriverIntervalClock",
			"func(micros int64) string",
			define("sign", str("")),
			define("remainder", id("micros")),
			branch(
				nil,
				op(id("micros"), "<", num("0")),
				stmts(set(id("sign"), id("sglMinus"))),
				block(set(id("remainder"), un("-", id("micros")))),
			),
			define("hours", un("-", paren(op(id("remainder"), "/", id("sglMicrosecondsPerHour"))))),
			assign(exprs(id("remainder")), "+=", op(id("hours"), "*", id("sglMicrosecondsPerHour"))),
			define("minutes", un("-", paren(op(id("remainder"), "/", id("sglMicrosecondsPerMinute"))))),
			assign(exprs(id("remainder")), "+=", op(id("minutes"), "*", id("sglMicrosecondsPerMinute"))),
			define("seconds", un("-", paren(op(id("remainder"), "/", id("sglMicrosecondsPerSecond"))))),
			define(
				"clock",
				calls(
					"fmt.Sprintf",
					str("%s%02d:%02d:%02d"),
					id("sign"),
					id("hours"),
					id("minutes"),
					id("seconds"),
				),
			),
			branch(
				define(
					"fraction",
					un("-", paren(op(id("remainder"), "+", op(id("seconds"), "*", id("sglMicrosecondsPerSecond"))))),
				),
				op(id("fraction"), "!=", num("0")),
				stmts(
					assign(
						exprs(id("clock")),
						"+=",
						op(
							str("."),
							"+",
							calls("strings.TrimRight", calls("fmt.Sprintf", str("%06d"), id("fraction")), str("0")),
						),
					),
				),
				nil,
			),
			ret(id("clock")),
		),
		"when reads ownTypes",
	)
}

// databasesqlDriverCompositesSglDuckDBWriteScalar builds the sglDuckDBWriteScalar
// declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglDuckDBWriteScalar() ast.Decl {
	return directed(
		inline(function("sglDuckDBWriteScalar", "func[T any](value T) any", ret(id("value")))),
		"when bind",
	)
}

// databasesqlDriverCompositesSglDuckDBWriteBytes builds the sglDuckDBWriteBytes
// declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglDuckDBWriteBytes() ast.Decl {
	return directed(
		function(
			"sglDuckDBWriteBytes",
			"func(value []byte) any",
			when(op(id("value"), "==", id("nil")), ret(id("nil"))),
			ret(id("value")),
		),
		"when bind",
	)
}

// databasesqlDriverCompositesSglDuckDBWritePointer builds the sglDuckDBWritePointer
// declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglDuckDBWritePointer() ast.Decl {
	return directed(
		function(
			"sglDuckDBWritePointer",
			"func[T any](item func(T) any) func(*T) any",
			ret(
				closure(
					"func(value *T) any",
					when(op(id("value"), "==", id("nil")), ret(id("nil"))),
					ret(calls("item", star(id("value")))),
				),
			),
		),
		"when bind",
	)
}

// databasesqlDriverCompositesSglDuckDBWriteElements builds the sglDuckDBWriteElements
// declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglDuckDBWriteElements() ast.Decl {
	return directed(
		function(
			"sglDuckDBWriteElements",
			"func[T any](values []T, item func(T) any) []any",
			define("elements", calls("make", typ("[]any"), calls("len", id("values")))),
			each(
				id("index"),
				id("value"),
				":=",
				id("values"),
				set(index(id("elements"), id("index")), calls("item", id("value"))),
			),
			ret(id("elements")),
		),
		"when bind",
	)
}

// databasesqlDriverCompositesSglDuckDBWriteList builds the sglDuckDBWriteList
// declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglDuckDBWriteList() ast.Decl {
	return directed(
		function(
			"sglDuckDBWriteList",
			"func[T any](item func(T) any) func([]T) any",
			ret(
				closure(
					"func(values []T) any",
					when(op(id("values"), "==", id("nil")), ret(id("nil"))),
					ret(calls("sglDuckDBWriteElements", id("values"), id("item"))),
				),
			),
		),
		"when bind",
	)
}

// databasesqlDriverCompositesSglDuckDBWriteInferredList builds the
// sglDuckDBWriteInferredList declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglDuckDBWriteInferredList() ast.Decl {
	return directed(
		function(
			"sglDuckDBWriteInferredList",
			"func[T any](item func(T) any) func([]T) any",
			ret(
				closure(
					"func(values []T) any",
					when(op(id("values"), "==", id("nil")), ret(id("nil"))),
					ret(calls("sglDriverList", calls("sglDuckDBWriteElements", id("values"), id("item")))),
				),
			),
		),
		"when bind lists",
	)
}

// databasesqlDriverCompositesSglDuckDBWriteMap builds the sglDuckDBWriteMap declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDriverCompositesSglDuckDBWriteMap() ast.Decl {
	return directed(
		function(
			"sglDuckDBWriteMap",
			"func[K comparable, V any](item func(V) any) func(map[K]V) any",
			ret(
				closure(
					"func(values map[K]V) any",
					when(op(id("values"), "==", id("nil")), ret(id("nil"))),
					define("entries", calls("make", id("sglDriverMap"), calls("len", id("values")))),
					each(
						id("key"),
						id("value"),
						":=",
						id("values"),
						set(index(id("entries"), id("key")), calls("item", id("value"))),
					),
					ret(id("entries")),
				),
			),
		),
		"when bind",
	)
}
