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

// valuereadingValueReadingTemplate generates
// internal/emit/internal/valuereading/source/value_reading.go.
var valuereadingValueReadingTemplate = Template{
	Declarations: valuereadingValueReadingDeclarations,
	Path:         "internal/emit/internal/valuereading/source/value_reading.go",
	Package:      "source",
	Imports: []string{
		"fmt",
		"reflect",
	},
	Ignored: false,
}

// valuereadingValueReadingDeclarations builds the declarations of value_reading.go.
//
// Returns []ast.Decl which holds them in source order.
func valuereadingValueReadingDeclarations() []ast.Decl {
	return []ast.Decl{
		valuereadingValueReadingSglOrderedMap(),
		valuereadingValueReadingSglReadList(),
		valuereadingValueReadingSglReadMap(),
		valuereadingValueReadingSglMapEntries(),
		valuereadingValueReadingSglReadScalar(),
		valuereadingValueReadingSglScalarHolds(),
		valuereadingValueReadingSglScalarKind(),
		valuereadingValueReadingSglUnreadable(),
	}
}

// valuereadingValueReadingSglOrderedMap builds the sglOrderedMap declaration.
//
// Returns ast.Decl which declares it.
func valuereadingValueReadingSglOrderedMap() ast.Decl {
	return single(
		"type",
		named(
			"sglOrderedMap",
			"",
			iface(signatureField("Keys", "func() []any"), signatureField("Values", "func() []any")),
		),
	)
}

// valuereadingValueReadingSglReadList builds the sglReadList declaration.
//
// Returns ast.Decl which declares it.
func valuereadingValueReadingSglReadList() ast.Decl {
	return function(
		"sglReadList",
		"func(target reflect.Value, value reflect.Value, read func(reflect.Value, any) error) error",
		when(
			op(
				op(calls("value.Kind"), "!=", sel("reflect.Slice")),
				"&&",
				op(calls("value.Kind"), "!=", sel("reflect.Array")),
			),
			ret(calls("sglUnreadable", calls("value.Type"), calls("target.Type"))),
		),
		when(
			op(op(calls("value.Kind"), "==", sel("reflect.Slice")), "&&", calls("value.IsNil")),
			do(calls("target.SetZero")),
			ret(id("nil")),
		),
		define(
			"list",
			calls("reflect.MakeSlice", calls("target.Type"), calls("value.Len"), calls("value.Len")),
		),
		each(
			id("index"),
			nil,
			":=",
			calls("value.Len"),
			branch(
				define(
					"err",
					calls(
						"read",
						calls("list.Index", id("index")),
						call(dot(calls("value.Index", id("index")), "Interface")),
					),
				),
				op(id("err"), "!=", id("nil")),
				stmts(ret(calls("fmt.Errorf", str("element %d: %w"), id("index"), id("err")))),
				nil,
			),
		),
		do(calls("target.Set", id("list"))),
		ret(id("nil")),
	)
}

// valuereadingValueReadingSglReadMap builds the sglReadMap declaration.
//
// Returns ast.Decl which declares it.
func valuereadingValueReadingSglReadMap() ast.Decl {
	return function(
		"sglReadMap",
		"func(target reflect.Value, value reflect.Value, read func(reflect.Value, any) error) error",
		when(
			op(op(calls("value.Kind"), "==", sel("reflect.Map")), "&&", calls("value.IsNil")),
			do(calls("target.SetZero")),
			ret(id("nil")),
		),
		define("keys, values, ok", calls("sglMapEntries", id("value"))),
		when(un("!", id("ok")), ret(calls("sglUnreadable", calls("value.Type"), calls("target.Type")))),
		define(
			"converted",
			calls("reflect.MakeMapWithSize", calls("target.Type"), calls("len", id("keys"))),
		),
		each(
			id("index"),
			id("key"),
			":=",
			id("keys"),
			define(
				"convertedKey",
				call(dot(calls("reflect.New", call(dot(calls("target.Type"), "Key"))), "Elem")),
			),
			branch(
				define("err", calls("read", id("convertedKey"), id("key"))),
				op(id("err"), "!=", id("nil")),
				stmts(ret(calls("fmt.Errorf", str("key %v: %w"), id("key"), id("err")))),
				nil,
			),
			define(
				"element",
				call(dot(calls("reflect.New", call(dot(calls("target.Type"), "Elem"))), "Elem")),
			),
			branch(
				define("err", calls("read", id("element"), index(id("values"), id("index")))),
				op(id("err"), "!=", id("nil")),
				stmts(ret(calls("fmt.Errorf", str("value of key %v: %w"), id("key"), id("err")))),
				nil,
			),
			do(calls("converted.SetMapIndex", id("convertedKey"), id("element"))),
		),
		do(calls("target.Set", id("converted"))),
		ret(id("nil")),
	)
}

// valuereadingValueReadingSglMapEntries builds the sglMapEntries declaration.
//
// Returns ast.Decl which declares it.
func valuereadingValueReadingSglMapEntries() ast.Decl {
	return function(
		"sglMapEntries",
		"func(value reflect.Value) (keys []any, values []any, ok bool)",
		when(
			op(calls("value.Kind"), "==", sel("reflect.Map")),
			set(id("keys"), calls("make", typ("[]any"), num("0"), calls("value.Len"))),
			set(id("values"), calls("make", typ("[]any"), num("0"), calls("value.Len"))),
			define("entries", calls("value.MapRange")),
			loop(
				nil,
				calls("entries.Next"),
				nil,
				set(id("keys"), calls("append", id("keys"), call(dot(calls("entries.Key"), "Interface")))),
				set(id("values"), calls("append", id("values"), call(dot(calls("entries.Value"), "Interface")))),
			),
			ret(id("keys"), id("values"), id("true")),
		),
		define("pointer", calls("reflect.New", calls("value.Type"))),
		do(call(dot(calls("pointer.Elem"), "Set"), id("value"))),
		define(
			"ordered, ordersEntries",
			call(index(sel("reflect.TypeAssert"), id("sglOrderedMap")), id("pointer")),
		),
		when(un("!", id("ordersEntries")), ret(id("nil"), id("nil"), id("false"))),
		assign(exprs(id("keys"), id("values")), "=", calls("ordered.Keys"), calls("ordered.Values")),
		ret(id("keys"), id("values"), op(calls("len", id("keys")), "==", calls("len", id("values")))),
	)
}

// valuereadingValueReadingSglReadScalar builds the sglReadScalar declaration.
//
// Returns ast.Decl which declares it.
func valuereadingValueReadingSglReadScalar() ast.Decl {
	return function(
		"sglReadScalar",
		"func(target reflect.Value, value reflect.Value) error",
		define("kind", calls("sglScalarKind", calls("value.Kind"))),
		when(
			op(
				op(
					op(id("kind"), "==", str("")),
					"||",
					op(id("kind"), "!=", calls("sglScalarKind", calls("target.Kind"))),
				),
				"||",
				un("!", calls("value.CanConvert", calls("target.Type"))),
			),
			ret(calls("sglUnreadable", calls("value.Type"), calls("target.Type"))),
		),
		define("converted", calls("value.Convert", calls("target.Type"))),
		when(
			un("!", calls("sglScalarHolds", id("converted"), id("value"))),
			ret(calls("fmt.Errorf", str("%v overflows %s"), calls("value.Interface"), calls("target.Type"))),
		),
		do(calls("target.Set", id("converted"))),
		ret(id("nil")),
	)
}

// valuereadingValueReadingSglScalarHolds builds the sglScalarHolds declaration.
//
// Returns ast.Decl which declares it.
func valuereadingValueReadingSglScalarHolds() ast.Decl {
	return function(
		"sglScalarHolds",
		"func(converted reflect.Value, value reflect.Value) bool",
		choose(
			nil,
			nil,
			match(
				exprs(op(un("!", calls("value.CanInt")), "&&", un("!", calls("value.CanUint")))),
				ret(id("true")),
			),
			match(
				exprs(un("!", call(dot(calls("converted.Convert", calls("value.Type")), "Equal"), id("value")))),
				ret(id("false")),
			),
			match(
				exprs(op(calls("value.CanInt"), "&&", calls("converted.CanUint"))),
				ret(op(calls("value.Int"), ">=", num("0"))),
			),
			match(
				exprs(op(calls("value.CanUint"), "&&", calls("converted.CanInt"))),
				ret(op(calls("converted.Int"), ">=", num("0"))),
			),
			match(nil, ret(id("true"))),
		),
	)
}

// valuereadingValueReadingSglScalarKind builds the sglScalarKind declaration.
//
// Returns ast.Decl which declares it.
func valuereadingValueReadingSglScalarKind() ast.Decl {
	return function(
		"sglScalarKind",
		"func(kind reflect.Kind) string",
		choose(
			nil,
			id("kind"),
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
				),
				ret(str("integer")),
			),
			match(exprs(sel("reflect.Float32"), sel("reflect.Float64")), ret(str("float"))),
			match(exprs(sel("reflect.String")), ret(str("string"))),
			match(exprs(sel("reflect.Bool")), ret(str("boolean"))),
			match(nil, ret(str(""))),
		),
	)
}

// valuereadingValueReadingSglUnreadable builds the sglUnreadable declaration.
//
// Returns ast.Decl which declares it.
func valuereadingValueReadingSglUnreadable() ast.Decl {
	return function(
		"sglUnreadable",
		"func(source reflect.Type, target reflect.Type) error",
		ret(calls("fmt.Errorf", str("cannot read %s into %s"), id("source"), id("target"))),
	)
}
