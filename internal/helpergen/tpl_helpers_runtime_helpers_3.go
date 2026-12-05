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

// helpersRuntimeHelpersSglMayBindFloat builds the sglMayBindFloat declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglMayBindFloat() ast.Decl {
	return function(
		"sglMayBindFloat",
		"func(value any) bool",
		choose(
			nil,
			call(dot(calls("reflect.ValueOf", id("value")), "Kind")),
			match(
				exprs(sel("reflect.Float32"), sel("reflect.Float64"), sel("reflect.Pointer")),
				ret(id("true")),
			),
			match(exprs(sel("reflect.Struct")), ret(calls("sglFilterHoldsNull", calls("reflect.ValueOf", id("value"))))),
			match(nil, ret(id("false"))),
		),
	)
}

// helpersRuntimeHelpersSglFilterSize builds the sglFilterSize declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglFilterSize() ast.Decl {
	return function(
		"sglFilterSize",
		"func(predicates []sglPredicate, next int) int",
		when(op(calls("len", id("predicates")), "==", num("0")), ret(num("0"))),
		define("size", calls("len", str(" WHERE () AND "))),
		define(
			"width",
			op(op(calls("len", id("sglBindPrefix")), "+", calls("len", id("sglBindSuffix"))), "+", num("2")),
		),
		when(
			id("sglBindNumbered"),
			local(single("var", value("digits", typ("[sglIntDigits]byte")))),
			assign(
				exprs(id("width")),
				"+=",
				calls(
					"len",
					calls(
						"strconv.AppendInt",
						slice(id("digits"), nil, num("0"), nil),
						calls(
							"int64",
							op(op(id("next"), "+", calls("sglFilterCount", id("predicates"))), "-", num("1")),
						),
						id("sglDecimalBase"),
					),
				),
			),
		),
		each(
			id("index"),
			nil,
			":=",
			id("predicates"),
			define("predicate", un("&", index(id("predicates"), id("index")))),
			assign(
				exprs(id("size")),
				"+=",
				op(
					op(
						op(calls("len", sel("predicate.column")), "+", calls("len", sel("predicate.operator"))),
						"+",
						calls("len", str(" AND   ()")),
					),
					"+",
					op(calls("predicate.bound"), "*", id("width")),
				),
			),
			choose(
				nil,
				sel("predicate.shape"),
				match(
					exprs(id("sglPredicateArray")),
					assign(exprs(id("size")), "+=", calls("len", id("sglArrayMembershipAfter"))),
				),
				match(
					exprs(id("sglPredicateExcludedArray")),
					assign(exprs(id("size")), "+=", calls("len", id("sglArrayExclusionAfter"))),
				),
				match(
					exprs(id("sglPredicateScalar"), id("sglPredicateList")),
					when(
						id("sglBindFloatAsText"),
						assign(exprs(id("size")), "+=", calls("sglFilterFloatSize", id("predicate"))),
					),
				),
				match(exprs(id("sglPredicateBare"))),
			),
		),
		ret(id("size")),
	)
}

// helpersRuntimeHelpersSglFilterFloatSize builds the sglFilterFloatSize declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglFilterFloatSize() ast.Decl {
	return function(
		"sglFilterFloatSize",
		"func(predicate *sglPredicate) int",
		when(
			op(sel("predicate.shape"), "==", id("sglPredicateScalar")),
			when(
				calls("sglMayBindFloat", sel("predicate.value")),
				ret(calls("len", id("sglFilterFloatWrapper"))),
			),
			ret(num("0")),
		),
		define("size", num("0")),
		each(
			id("_"),
			id("value"),
			":=",
			sel("predicate.values"),
			when(
				calls("sglMayBindFloat", id("value")),
				assign(exprs(id("size")), "+=", calls("len", id("sglFilterFloatWrapper"))),
			),
		),
		ret(id("size")),
	)
}

// helpersRuntimeHelpersSglWriteFilter builds the sglWriteFilter declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglWriteFilter() ast.Decl {
	return function(
		"sglWriteFilter",
		"func(builder *strings.Builder, predicates []sglPredicate, next int, values []any) []any",
		define("start", calls("len", id("values"))),
		each(
			id("index"),
			nil,
			":=",
			id("predicates"),
			define("predicate", un("&", index(id("predicates"), id("index")))),
			when(op(id("index"), ">", num("0")), do(calls("builder.WriteString", str(" AND ")))),
			do(calls("builder.WriteString", sel("predicate.column"))),
			do(calls("builder.WriteByte", char("' '"))),
			do(calls("builder.WriteString", sel("predicate.operator"))),
			choose(
				nil,
				sel("predicate.shape"),
				match(
					exprs(id("sglPredicateScalar")),
					do(calls("builder.WriteByte", char("' '"))),
					set(
						id("values"),
						calls(
							"append",
							id("values"),
							calls(
								"sglWriteFilterValue",
								id("builder"),
								op(op(id("next"), "+", calls("len", id("values"))), "-", id("start")),
								sel("predicate.value"),
							),
						),
					),
				),
				match(
					exprs(id("sglPredicateArray"), id("sglPredicateExcludedArray")),
					set(
						id("values"),
						calls(
							"append",
							id("values"),
							calls(
								"predicate.writeArray",
								id("builder"),
								op(op(id("next"), "+", calls("len", id("values"))), "-", id("start")),
							),
						),
					),
				),
				match(
					exprs(id("sglPredicateList")),
					do(calls("builder.WriteString", str(" ("))),
					each(
						id("position"),
						id("value"),
						":=",
						sel("predicate.values"),
						when(op(id("position"), ">", num("0")), do(calls("builder.WriteString", str(", ")))),
						set(
							id("values"),
							calls(
								"append",
								id("values"),
								calls(
									"sglWriteFilterValue",
									id("builder"),
									op(op(id("next"), "+", calls("len", id("values"))), "-", id("start")),
									id("value"),
								),
							),
						),
					),
					do(calls("builder.WriteByte", char("')'"))),
				),
				match(nil),
			),
		),
		ret(id("values")),
	)
}

// helpersRuntimeHelpersSglPredicateWriteArray builds the sglPredicate.writeArray
// declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglPredicateWriteArray() ast.Decl {
	return method(
		"predicate *sglPredicate",
		"writeArray",
		"func(builder *strings.Builder, next int) any",
		do(calls("sglWriteBindPlaceholder", id("builder"), id("next"))),
		branch(
			nil,
			op(sel("predicate.shape"), "==", id("sglPredicateArray")),
			stmts(do(calls("builder.WriteString", id("sglArrayMembershipAfter")))),
			block(do(calls("builder.WriteString", id("sglArrayExclusionAfter")))),
		),
		branch(
			define("owned, ok", assert(sel("predicate.value"), id("sglArrayArgument"))),
			id("ok"),
			stmts(ret(calls("owned.argument"))),
			nil,
		),
		ret(sel("predicate.value")),
	)
}

// helpersRuntimeHelpersSglWriteFilterValue builds the sglWriteFilterValue declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglWriteFilterValue() ast.Decl {
	return function(
		"sglWriteFilterValue",
		"func(builder *strings.Builder, next int, value any) any",
		when(
			id("sglBindFloatAsText"),
			local(single("var", value("number", id("uint64")))),
			local(single("var", value("width", id("string")))),
			chooseType(
				nil,
				define("floating", assert(id("value"), nil)),
				match(
					exprs(id("float64")),
					assign(
						exprs(id("width"), id("number")),
						"=",
						str("64"),
						calls("math.Float64bits", id("floating")),
					),
				),
				match(
					exprs(id("float32")),
					assign(
						exprs(id("width"), id("number")),
						"=",
						str("32"),
						calls(
							"uint64",
							calls(
								"math.Float32bits",
								calls("float32", call(dot(calls("reflect.ValueOf", id("floating")), "Float"))),
							),
						),
					),
				),
				match(
					nil,
					when(
						calls("sglMayBindFloat", id("value")),
						assign(
							exprs(id("width"), id("number"), id("value")),
							"=",
							calls("sglReflectedFilterBits", id("value")),
						),
					),
				),
			),
			when(
				op(id("width"), "!=", str("")),
				do(
					calls(
						"builder.WriteString",
						op(op(str("reinterpretAsFloat"), "+", id("width")), "+", str("(CAST(")),
					),
				),
				do(calls("sglWriteBindPlaceholder", id("builder"), id("next"))),
				do(calls("builder.WriteString", op(op(str(" AS UInt"), "+", id("width")), "+", str("))")))),
				ret(calls("strconv.FormatUint", id("number"), id("sglDecimalBase"))),
			),
		),
		do(calls("sglWriteBindPlaceholder", id("builder"), id("next"))),
		ret(id("value")),
	)
}

// helpersRuntimeHelpersSglPaginationCount builds the sglPaginationCount declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglPaginationCount() ast.Decl {
	return function(
		"sglPaginationCount",
		"func(limit, offset int) int",
		define("count", num("0")),
		when(op(id("limit"), ">", num("0")), step(id("count"), "++")),
		when(op(id("offset"), ">", num("0")), step(id("count"), "++")),
		ret(id("count")),
	)
}

// helpersRuntimeHelpersSglPaginationSize builds the sglPaginationSize declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglPaginationSize() ast.Decl {
	return function(
		"sglPaginationSize",
		"func(limit, offset int) int",
		when(op(op(id("limit"), "<=", num("0")), "&&", op(id("offset"), "<=", num("0"))), ret(num("0"))),
		define(
			"clause",
			op(
				op(
					op(calls("len", str(" ")), "+", calls("len", id("sglBindPrefix"))),
					"+",
					calls("len", id("sglBindSuffix")),
				),
				"+",
				id("sglIntDigits"),
			),
		),
		ret(
			op(
				op(
					op(
						op(
							op(calls("len", id("sglLimitBefore")), "+", calls("len", id("sglLimitAfter"))),
							"+",
							calls("len", id("sglOffsetBefore")),
						),
						"+",
						calls("len", id("sglOffsetAfter")),
					),
					"+",
					calls("len", id("sglUnboundedLimit")),
				),
				"+",
				op(num("2"), "*", id("clause")),
			),
		),
	)
}

// helpersRuntimeHelpersSglWritePagination builds the sglWritePagination declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglWritePagination() ast.Decl {
	return function(
		"sglWritePagination",
		"func(builder *strings.Builder, limit, offset, next int, values []any) []any",
		define("start", calls("len", id("values"))),
		define(
			"write",
			closure(
				"func(before, after string, value int)",
				do(calls("builder.WriteByte", char("' '"))),
				do(calls("builder.WriteString", id("before"))),
				do(
					calls(
						"sglWriteBindPlaceholder",
						id("builder"),
						op(op(id("next"), "+", calls("len", id("values"))), "-", id("start")),
					),
				),
				do(calls("builder.WriteString", id("after"))),
				set(id("values"), calls("append", id("values"), id("value"))),
			),
		),
		define(
			"writeLimit",
			closure(
				"func()",
				choose(
					nil,
					nil,
					match(
						exprs(op(id("limit"), ">", num("0"))),
						do(calls("write", id("sglLimitBefore"), id("sglLimitAfter"), id("limit"))),
					),
					match(
						exprs(op(op(id("offset"), ">", num("0")), "&&", op(id("sglUnboundedLimit"), "!=", str("")))),
						do(calls("builder.WriteByte", char("' '"))),
						do(calls("builder.WriteString", id("sglLimitBefore"))),
						do(calls("builder.WriteString", id("sglUnboundedLimit"))),
						do(calls("builder.WriteString", id("sglLimitAfter"))),
					),
				),
			),
		),
		define(
			"writeOffset",
			closure(
				"func()",
				when(
					op(id("offset"), ">", num("0")),
					do(calls("write", id("sglOffsetBefore"), id("sglOffsetAfter"), id("offset"))),
				),
			),
		),
		branch(
			nil,
			id("sglOffsetFirst"),
			stmts(do(calls("writeOffset")), do(calls("writeLimit"))),
			block(do(calls("writeLimit")), do(calls("writeOffset"))),
		),
		ret(id("values")),
	)
}

// helpersRuntimeHelpersSglReflectedFilterBits builds the sglReflectedFilterBits
// declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglReflectedFilterBits() ast.Decl {
	return function(
		"sglReflectedFilterBits",
		"func(value any) (string, uint64, any)",
		define("current, original", calls("sglFilterFloat", id("value"))),
		choose(
			nil,
			calls("current.Kind"),
			match(
				exprs(sel("reflect.Float32")),
				ret(
					str("32"),
					calls("uint64", calls("math.Float32bits", calls("float32", calls("current.Float")))),
					id("original"),
				),
			),
			match(
				exprs(sel("reflect.Float64")),
				ret(str("64"), calls("math.Float64bits", calls("current.Float")), id("original")),
			),
			match(nil, ret(str(""), num("0"), id("original"))),
		),
	)
}

// helpersRuntimeHelpersSglFilterFloat builds the sglFilterFloat declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglFilterFloat() ast.Decl {
	return function(
		"sglFilterFloat",
		"func(value any) (reflect.Value, any)",
		define("current", calls("reflect.ValueOf", id("value"))),
		loop(
			define("depth", num("0")),
			op(calls("current.IsValid"), "&&", op(id("depth"), "<", id("sglFilterFloatDepth"))),
			step(id("depth"), "++"),
			define(
				"pointer",
				op(
					op(calls("current.Kind"), "==", sel("reflect.Pointer")),
					"||",
					op(calls("current.Kind"), "==", sel("reflect.Interface")),
				),
			),
			when(
				op(id("pointer"), "&&", calls("current.IsNil")),
				ret(composite(typ("reflect.Value")), id("nil")),
			),
			when(
				calls("sglFilterHoldsNull", id("current")),
				when(un("!", call(dot(calls("current.Field", num("1")), "Bool"))), ret(composite(typ("reflect.Value")), id("nil"))),
				set(id("current"), calls("current.Field", num("0"))),
				jump("continue", ""),
			),
			branch(
				define("_, ok", call(index(sel("reflect.TypeAssert"), sel("driver.Valuer")), id("current"))),
				id("ok"),
				stmts(ret(composite(typ("reflect.Value")), id("value"))),
				nil,
			),
			when(un("!", id("pointer")), jump("break", "")),
			set(id("current"), calls("current.Elem")),
		),
		ret(id("current"), id("value")),
	)
}

// helpersRuntimeHelpersSglFilterHoldsNull builds the sglFilterHoldsNull declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglFilterHoldsNull() ast.Decl {
	return function(
		"sglFilterHoldsNull",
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

// helpersRuntimeHelpersSglStatementWhereOpen builds the sglStatement.whereOpen
// declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglStatementWhereOpen() ast.Decl {
	return method(
		"statement *sglStatement",
		"whereOpen",
		"func(at int, predicates []sglPredicate)",
		when(
			op(calls("len", id("predicates")), ">", num("0")),
			do(calls("statement.replace", id("at"), id("at"), str("("))),
		),
	)
}

// helpersRuntimeHelpersSglStatementWhereClose builds the sglStatement.whereClose
// declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglStatementWhereClose() ast.Decl {
	return method(
		"statement *sglStatement",
		"whereClose",
		"func(at int, present bool, predicates []sglPredicate, next int, values []any) []any",
		when(op(calls("len", id("predicates")), "==", num("0")), ret(id("values"))),
		define("prefix", str(" WHERE ")),
		when(id("present"), set(id("prefix"), str(") AND "))),
		do(calls("statement.replace", id("at"), id("at"), id("prefix"))),
		ret(
			calls(
				"sglWriteFilter",
				un("&", sel("statement.builder")),
				id("predicates"),
				id("next"),
				id("values"),
			),
		),
	)
}

// helpersRuntimeHelpersSglOrderSize builds the sglOrderSize declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglOrderSize() ast.Decl {
	return function(
		"sglOrderSize",
		"func(orders []sglOrdering) int",
		when(op(calls("len", id("orders")), "==", num("0")), ret(num("0"))),
		define("size", calls("len", str(" ORDER BY "))),
		each(
			id("_"),
			id("order"),
			":=",
			id("orders"),
			assign(
				exprs(id("size")),
				"+=",
				op(calls("order.bytes"), "+", calls("len", id("sglOrderSeparator"))),
			),
		),
		ret(id("size")),
	)
}

// helpersRuntimeHelpersSglStatementOrder builds the sglStatement.order declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglStatementOrder() ast.Decl {
	return method(
		"statement *sglStatement",
		"order",
		"func(start, end int, extend bool, orders []sglOrdering)",
		when(op(calls("len", id("orders")), "==", num("0")), ret()),
		define("prefix, at", str(" ORDER BY "), id("start")),
		branch(
			nil,
			id("extend"),
			stmts(assign(exprs(id("prefix"), id("at")), "=", str(", "), id("end"))),
			when(op(id("start"), "!=", id("end")), set(id("prefix"), str("ORDER BY "))),
		),
		do(calls("statement.replace", id("at"), id("end"), id("prefix"))),
		each(
			id("i"),
			id("order"),
			":=",
			id("orders"),
			when(
				op(id("i"), ">", num("0")),
				do(calls("statement.builder.WriteString", id("sglOrderSeparator"))),
			),
			do(calls("order.write", un("&", sel("statement.builder")))),
		),
	)
}

// helpersRuntimeHelpersSglStatementPaginate builds the sglStatement.paginate declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglStatementPaginate() ast.Decl {
	return method(
		"statement *sglStatement",
		"paginate",
		"func(at, limit, offset, next int, values []any) []any",
		when(
			op(op(id("limit"), "<=", num("0")), "&&", op(id("offset"), "<=", num("0"))),
			ret(id("values")),
		),
		do(calls("statement.copyTo", id("at"))),
		ret(
			calls(
				"sglWritePagination",
				un("&", sel("statement.builder")),
				id("limit"),
				id("offset"),
				id("next"),
				id("values"),
			),
		),
	)
}
