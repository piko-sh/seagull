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

// chvaluesClickhouseAppendingSglAppendNativeList builds the sglAppendNativeList
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseAppendingSglAppendNativeList() ast.Decl {
	return function(
		"sglAppendNativeList",
		"func(value reflect.Value, shape sglClickHouseShape, forms bool, depth int) (reflect.Value, bool, string)",
		define("target", calls("sglAppendNativeTarget", calls("value.Type"), id("forms"))),
		when(
			calls("value.IsNil"),
			ret(calls("reflect.Zero", id("target")), op(id("target"), "!=", calls("value.Type")), str("")),
		),
		define("changed", op(id("target"), "!=", calls("value.Type"))),
		define("rebuilt", op(id("forms"), "||", id("changed"))),
		define("converted", id("value")),
		when(
			id("rebuilt"),
			set(
				id("converted"),
				calls("reflect.MakeSlice", id("target"), calls("value.Len"), calls("value.Len")),
			),
		),
		each(
			id("index"),
			nil,
			":=",
			calls("value.Len"),
			define(
				"element, elementChanged, failure",
				calls(
					"sglAppendNative",
					calls("value.Index", id("index")),
					calls("sglAppendNativeItem", id("shape"), id("index")),
					id("forms"),
					op(id("depth"), "+", num("1")),
				),
			),
			when(op(id("failure"), "!=", str("")), ret(id("value"), id("false"), id("failure"))),
			set(id("changed"), op(id("changed"), "||", id("elementChanged"))),
			when(id("rebuilt"), do(call(dot(calls("converted.Index", id("index")), "Set"), id("element")))),
		),
		when(un("!", id("changed")), ret(id("value"), id("false"), str(""))),
		ret(id("converted"), id("true"), str("")),
	)
}

// chvaluesClickhouseAppendingSglAppendNativeMap builds the sglAppendNativeMap
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseAppendingSglAppendNativeMap() ast.Decl {
	return function(
		"sglAppendNativeMap",
		"func(value reflect.Value, shape sglClickHouseShape, forms bool, depth int) (reflect.Value, bool, string)",
		define("target", calls("sglAppendNativeTarget", calls("value.Type"), id("forms"))),
		when(
			calls("value.IsNil"),
			ret(calls("reflect.Zero", id("target")), op(id("target"), "!=", calls("value.Type")), str("")),
		),
		define("changed", op(id("target"), "!=", calls("value.Type"))),
		define("rebuilt", op(id("forms"), "||", id("changed"))),
		define("converted", id("value")),
		when(
			id("rebuilt"),
			set(id("converted"), calls("reflect.MakeMapWithSize", id("target"), calls("value.Len"))),
		),
		define("iterator", calls("value.MapRange")),
		loop(
			nil,
			calls("iterator.Next"),
			nil,
			define(
				"element, elementChanged, failure",
				calls(
					"sglAppendNative",
					calls("iterator.Value"),
					calls("sglAppendNativeEntry", id("shape"), calls("iterator.Key")),
					id("forms"),
					op(id("depth"), "+", num("1")),
				),
			),
			when(op(id("failure"), "!=", str("")), ret(id("value"), id("false"), id("failure"))),
			set(id("changed"), op(id("changed"), "||", id("elementChanged"))),
			when(
				id("rebuilt"),
				do(
					calls(
						"converted.SetMapIndex",
						call(dot(calls("iterator.Key"), "Convert"), calls("target.Key")),
						id("element"),
					),
				),
			),
		),
		when(un("!", id("changed")), ret(id("value"), id("false"), str(""))),
		ret(id("converted"), id("true"), str("")),
	)
}

// chvaluesClickhouseAppendingSglAppendNativeFields builds the sglAppendNativeFields
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseAppendingSglAppendNativeFields() ast.Decl {
	return function(
		"sglAppendNativeFields",
		"func(value reflect.Value, shape sglClickHouseShape, forms, asMap bool, depth int) (reflect.Value, bool, string)",
		define("structType", calls("value.Type")),
		local(single("var", value("names", typ("[]string")))),
		local(single("var", value("indexes", typ("[]int")))),
		each(
			id("index"),
			nil,
			":=",
			calls("structType.NumField"),
			branch(
				define("name, kept", calls("sglAppendNativeFieldName", calls("structType.Field", id("index")))),
				id("kept"),
				stmts(
					set(id("names"), calls("append", id("names"), id("name"))),
					set(id("indexes"), calls("append", id("indexes"), id("index"))),
				),
				nil,
			),
		),
		when(
			op(
				op(sel("shape.kind"), "!=", char("'('")),
				"||",
				op(calls("len", sel("shape.elements")), "!=", calls("len", id("indexes"))),
			),
			set(id("shape"), id("sglAppendNativeUnknown")),
		),
		local(single("var", value("fields", typ("map[string]any")))),
		when(
			id("asMap"),
			set(id("fields"), calls("make", typ("map[string]any"), calls("len", id("indexes")))),
		),
		each(
			id("position"),
			id("index"),
			":=",
			id("indexes"),
			define(
				"element, _, failure",
				calls(
					"sglAppendNative",
					calls("value.Field", id("index")),
					calls("sglAppendNativeItem", id("shape"), id("position")),
					id("forms"),
					op(id("depth"), "+", num("1")),
				),
			),
			when(op(id("failure"), "!=", str("")), ret(id("value"), id("false"), id("failure"))),
			when(
				id("asMap"),
				set(index(id("fields"), index(id("names"), id("position"))), calls("element.Interface")),
			),
		),
		when(un("!", id("asMap")), ret(id("value"), id("false"), str(""))),
		ret(calls("reflect.ValueOf", id("fields")), id("true"), str("")),
	)
}

// chvaluesClickhouseAppendingSglAppendNativeItem builds the sglAppendNativeItem
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseAppendingSglAppendNativeItem() ast.Decl {
	return function(
		"sglAppendNativeItem",
		"func(shape sglClickHouseShape, position int) sglClickHouseShape",
		choose(
			nil,
			nil,
			match(
				exprs(
					op(
						op(sel("shape.kind"), "==", char("'['")),
						"&&",
						op(calls("len", sel("shape.elements")), "==", num("1")),
					),
				),
				ret(index(sel("shape.elements"), num("0"))),
			),
			match(
				exprs(
					op(
						op(sel("shape.kind"), "==", char("'('")),
						"&&",
						op(id("position"), "<", calls("len", sel("shape.elements"))),
					),
				),
				ret(index(sel("shape.elements"), id("position"))),
			),
			match(nil, ret(id("sglAppendNativeUnknown"))),
		),
	)
}

// chvaluesClickhouseAppendingSglAppendNativeEntry builds the sglAppendNativeEntry
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseAppendingSglAppendNativeEntry() ast.Decl {
	return function(
		"sglAppendNativeEntry",
		"func(shape sglClickHouseShape, key reflect.Value) sglClickHouseShape",
		choose(
			nil,
			nil,
			match(
				exprs(
					op(
						op(sel("shape.kind"), "==", char("'{'")),
						"&&",
						op(calls("len", sel("shape.elements")), "==", num("2")),
					),
				),
				ret(index(sel("shape.elements"), num("1"))),
			),
			match(
				exprs(
					op(
						op(sel("shape.kind"), "==", char("'('")),
						"&&",
						op(calls("key.Kind"), "==", sel("reflect.String")),
					),
				),
				branch(
					define("position", calls("slices.Index", sel("shape.names"), calls("key.String"))),
					op(op(id("position"), ">=", num("0")), "&&", op(calls("key.String"), "!=", str(""))),
					stmts(ret(index(sel("shape.elements"), id("position")))),
					nil,
				),
			),
			match(nil),
		),
		ret(id("sglAppendNativeUnknown")),
	)
}

// chvaluesClickhouseAppendingSglAppendNativeFieldName builds the sglAppendNativeFieldName
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseAppendingSglAppendNativeFieldName() ast.Decl {
	return function(
		"sglAppendNativeFieldName",
		"func(field reflect.StructField) (string, bool)",
		when(un("!", calls("field.IsExported")), ret(str(""), id("false"))),
		each(
			id("_"),
			id("key"),
			":=",
			composite(typ("[]string"), str("json"), str("ch")),
			define("tag", calls("field.Tag.Get", id("key"))),
			when(op(id("tag"), "==", str("-")), ret(str(""), id("false"))),
			branch(
				define("name, _, _", calls("strings.Cut", id("tag"), str(","))),
				op(id("name"), "!=", str("")),
				stmts(ret(id("name"), id("true"))),
				nil,
			),
		),
		ret(sel("field.Name"), id("true")),
	)
}
