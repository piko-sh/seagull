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

// helpersRuntimeHelpersSglSplitCast builds the sglSplitCast declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglSplitCast() ast.Decl {
	return function(
		"sglSplitCast",
		"func(expression string) (column, castType string, form int)",
		each(
			id("index"),
			id("pattern"),
			":=",
			id("sglCastPatterns"),
			define("match", calls("pattern.FindStringSubmatch", id("expression"))),
			when(op(id("match"), "==", id("nil")), jump("continue", "")),
			define("written", calls("strings.Fields", index(id("match"), num("2")))),
			each(
				id("_"),
				id("spelled"),
				":=",
				id("sglCastTypes"),
				when(
					calls(
						"slices.EqualFunc",
						calls("strings.Fields", id("spelled")),
						id("written"),
						sel("strings.EqualFold"),
					),
					ret(calls("strings.TrimSpace", index(id("match"), num("1"))), id("spelled"), id("index")),
				),
			),
		),
		ret(id("expression"), str(""), un("-", num("1"))),
	)
}

// helpersRuntimeHelpersSglExtractColumnRoot builds the sglExtractColumnRoot declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglExtractColumnRoot() ast.Decl {
	return function(
		"sglExtractColumnRoot",
		"func(column string) (root string, start int)",
		set(
			id("start"),
			op(
				calls("len", id("column")),
				"-",
				calls("len", calls("strings.TrimLeftFunc", id("column"), sel("unicode.IsSpace"))),
			),
		),
		define("trimmed", calls("strings.TrimSpace", id("column"))),
		each(
			id("_"),
			id("opening"),
			":=",
			id("sglJSONPathOpenings"),
			when(
				op(
					op(calls("len", id("trimmed")), ">", calls("len", id("opening"))),
					"&&",
					calls(
						"strings.EqualFold",
						slice(id("trimmed"), nil, calls("len", id("opening")), nil),
						id("opening"),
					),
				),
				branch(
					define(
						"argument, _, found",
						calls("strings.Cut", slice(id("trimmed"), calls("len", id("opening")), nil, nil), str(",")),
					),
					op(id("found"), "&&", op(id("argument"), "!=", str(""))),
					stmts(
						define(
							"leading",
							op(
								calls("len", id("argument")),
								"-",
								calls("len", calls("strings.TrimLeftFunc", id("argument"), sel("unicode.IsSpace"))),
							),
						),
						ret(
							calls("strings.TrimSpace", id("argument")),
							op(op(id("start"), "+", calls("len", id("opening"))), "+", id("leading")),
						),
					),
					nil,
				),
			),
		),
		each(
			id("_"),
			id("operator"),
			":=",
			id("sglRootOperators"),
			branch(
				define("arrowIndex", calls("strings.Index", id("trimmed"), id("operator"))),
				op(id("arrowIndex"), ">", num("0")),
				stmts(
					ret(calls("strings.TrimSpace", slice(id("trimmed"), nil, id("arrowIndex"), nil)), id("start")),
				),
				nil,
			),
		),
		ret(id("trimmed"), id("start")),
	)
}

// helpersRuntimeHelpersSglIsUnaryOperator builds the sglIsUnaryOperator declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglIsUnaryOperator() ast.Decl {
	return function(
		"sglIsUnaryOperator",
		"func(op string) bool",
		choose(
			nil,
			calls("strings.ToUpper", calls("strings.TrimSpace", id("op"))),
			match(exprs(str("IS NULL"), str("IS NOT NULL")), ret(id("true"))),
		),
		ret(id("false")),
	)
}

// helpersRuntimeHelpersSglIsMultiOperator builds the sglIsMultiOperator declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglIsMultiOperator() ast.Decl {
	return function(
		"sglIsMultiOperator",
		"func(op string) bool",
		choose(
			nil,
			calls("strings.ToUpper", calls("strings.TrimSpace", id("op"))),
			match(exprs(str("IN"), str("NOT IN")), ret(id("true"))),
		),
		ret(id("false")),
	)
}

// helpersRuntimeHelpersSglReflectSlice builds the sglReflectSlice declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglReflectSlice() ast.Decl {
	return function(
		"sglReflectSlice",
		"func(value any) []any",
		chooseType(
			nil,
			define("values", assert(id("value"), nil)),
			match(exprs(typ("[]string")), ret(calls("sglBoxSlice", id("values")))),
			match(
				exprs(typ("[]int")),
				ret(
					calls(
						"sglAppendIDs",
						calls("make", typ("[]any"), num("0"), calls("len", id("values"))),
						id("values"),
					),
				),
			),
			match(exprs(typ("[]int8")), ret(calls("sglBoxSlice", id("values")))),
			match(
				exprs(typ("[]int16")),
				ret(
					calls(
						"sglAppendIDs",
						calls("make", typ("[]any"), num("0"), calls("len", id("values"))),
						id("values"),
					),
				),
			),
			match(
				exprs(typ("[]int32")),
				ret(
					calls(
						"sglAppendIDs",
						calls("make", typ("[]any"), num("0"), calls("len", id("values"))),
						id("values"),
					),
				),
			),
			match(
				exprs(typ("[]int64")),
				ret(
					calls(
						"sglAppendIDs",
						calls("make", typ("[]any"), num("0"), calls("len", id("values"))),
						id("values"),
					),
				),
			),
			match(
				exprs(typ("[]uint")),
				ret(
					calls(
						"sglAppendIDs",
						calls("make", typ("[]any"), num("0"), calls("len", id("values"))),
						id("values"),
					),
				),
			),
			match(
				exprs(typ("[]uint16")),
				ret(
					calls(
						"sglAppendIDs",
						calls("make", typ("[]any"), num("0"), calls("len", id("values"))),
						id("values"),
					),
				),
			),
			match(
				exprs(typ("[]uint32")),
				ret(
					calls(
						"sglAppendIDs",
						calls("make", typ("[]any"), num("0"), calls("len", id("values"))),
						id("values"),
					),
				),
			),
			match(
				exprs(typ("[]uint64")),
				ret(
					calls(
						"sglAppendIDs",
						calls("make", typ("[]any"), num("0"), calls("len", id("values"))),
						id("values"),
					),
				),
			),
			match(exprs(typ("[]float32")), ret(calls("sglBoxSlice", id("values")))),
			match(exprs(typ("[]float64")), ret(calls("sglBoxSlice", id("values")))),
			match(exprs(typ("[]bool")), ret(calls("sglBoxSlice", id("values")))),
		),
		when(op(id("value"), "==", id("nil")), ret(id("nil"))),
		branch(
			define("boxed, ok", assert(id("value"), typ("[]any"))),
			id("ok"),
			stmts(ret(id("boxed"))),
			nil,
		),
		branch(
			define("blob, ok", assert(id("value"), typ("[]byte"))),
			id("ok"),
			stmts(ret(composite(typ("[]any"), id("blob")))),
			nil,
		),
		define("reflected", calls("reflect.ValueOf", id("value"))),
		when(
			op(
				op(calls("reflected.Kind"), "!=", sel("reflect.Slice")),
				"&&",
				op(calls("reflected.Kind"), "!=", sel("reflect.Array")),
			),
			ret(composite(typ("[]any"), id("value"))),
		),
		define("result", calls("make", typ("[]any"), calls("reflected.Len"))),
		each(
			id("index"),
			nil,
			":=",
			calls("reflected.Len"),
			set(
				index(id("result"), id("index")),
				call(dot(calls("reflected.Index", id("index")), "Interface")),
			),
		),
		ret(id("result")),
	)
}

// helpersRuntimeHelpersSglBoxSlice builds the sglBoxSlice declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglBoxSlice() ast.Decl {
	return function(
		"sglBoxSlice",
		"func[T any](values []T) []any",
		define("result", calls("make", typ("[]any"), calls("len", id("values")))),
		each(
			id("index"),
			id("value"),
			":=",
			id("values"),
			set(index(id("result"), id("index")), id("value")),
		),
		ret(id("result")),
	)
}

// helpersRuntimeHelpersSglMultiValueLen builds the sglMultiValueLen declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglMultiValueLen() ast.Decl {
	return function(
		"sglMultiValueLen",
		"func(value any) int",
		when(op(id("value"), "==", id("nil")), ret(num("0"))),
		branch(
			define("boxed, ok", assert(id("value"), typ("[]any"))),
			id("ok"),
			stmts(ret(calls("len", id("boxed")))),
			nil,
		),
		branch(define("_, ok", assert(id("value"), typ("[]byte"))), id("ok"), stmts(ret(num("1"))), nil),
		define("reflected", calls("reflect.ValueOf", id("value"))),
		when(
			op(
				op(calls("reflected.Kind"), "!=", sel("reflect.Slice")),
				"&&",
				op(calls("reflected.Kind"), "!=", sel("reflect.Array")),
			),
			ret(num("1")),
		),
		ret(calls("reflected.Len")),
	)
}

// helpersRuntimeHelpersSglListBinder builds the sglListBinder declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglListBinder() ast.Decl {
	return single("type", named("sglListBinder", "", typ("func(any) (any, bool)")))
}

// helpersRuntimeHelpersSglArrayArgument builds the sglArrayArgument declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglArrayArgument() ast.Decl {
	return single("type", named("sglArrayArgument", "", iface(signatureField("argument", "func() any"))))
}

// helpersRuntimeHelpersSglOwnedArray builds the sglOwnedArray declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglOwnedArray() ast.Decl {
	return single("type", named("sglOwnedArray", "T any", typ("[]T")))
}

// helpersRuntimeHelpersSglOwnedArrayArgument builds the sglOwnedArray.argument
// declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglOwnedArrayArgument() ast.Decl {
	return inline(method(
		"array sglOwnedArray[T]",
		"argument",
		"func() any",
		ret(calls("slices.Clone", call(typ("[]T"), id("array")))),
	))
}

// helpersRuntimeHelpersSglSnapshotArray builds the sglSnapshotArray declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglSnapshotArray() ast.Decl {
	return function(
		"sglSnapshotArray",
		"func[T any](values []T) (any, bool)",
		ret(call(index(id("sglOwnedArray"), id("T")), calls("slices.Clone", id("values"))), id("true")),
	)
}

// helpersRuntimeHelpersSglNativeInts builds the sglNativeInts declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglNativeInts() ast.Decl {
	return function(
		"sglNativeInts",
		"func(value any) (any, bool)",
		chooseType(
			nil,
			define("v", assert(id("value"), nil)),
			match(exprs(typ("[]int")), ret(calls("sglSnapshotArray", id("v")))),
			match(exprs(typ("[]int16")), ret(calls("sglSnapshotArray", id("v")))),
			match(exprs(typ("[]int32")), ret(calls("sglSnapshotArray", id("v")))),
			match(exprs(typ("[]int64")), ret(calls("sglSnapshotArray", id("v")))),
			match(nil, ret(id("nil"), id("false"))),
		),
	)
}

// helpersRuntimeHelpersSglTextInts builds the sglTextInts declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglTextInts() ast.Decl {
	return function(
		"sglTextInts",
		"func(value any) (any, bool)",
		chooseType(
			nil,
			define("v", assert(id("value"), nil)),
			match(exprs(typ("[]int")), ret(calls("sglArrayLiteral", id("v")), id("true"))),
			match(exprs(typ("[]int16")), ret(calls("sglArrayLiteral", id("v")), id("true"))),
			match(exprs(typ("[]int32")), ret(calls("sglArrayLiteral", id("v")), id("true"))),
			match(exprs(typ("[]int64")), ret(calls("sglArrayLiteral", id("v")), id("true"))),
			match(nil, ret(id("nil"), id("false"))),
		),
	)
}

// helpersRuntimeHelpersSglNativeFlags builds the sglNativeFlags declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglNativeFlags() ast.Decl {
	return function(
		"sglNativeFlags",
		"func(value any) (any, bool)",
		define("v, ok", assert(id("value"), typ("[]bool"))),
		when(un("!", id("ok")), ret(id("nil"), id("false"))),
		ret(calls("sglSnapshotArray", id("v"))),
	)
}

// helpersRuntimeHelpersSglTextFlags builds the sglTextFlags declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglTextFlags() ast.Decl {
	return function(
		"sglTextFlags",
		"func(value any) (any, bool)",
		define("v, ok", assert(id("value"), typ("[]bool"))),
		when(un("!", id("ok")), ret(id("nil"), id("false"))),
		ret(calls("sglArrayLiteral", id("v")), id("true")),
	)
}

// helpersRuntimeHelpersSglNewPredicate builds the sglNewPredicate declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglNewPredicate() ast.Decl {
	return function(
		"sglNewPredicate",
		"func(column, operator string, value any, allowed map[string]string, bind ...sglListBinder) (sglPredicate, error)",
		define("resolved, ok", calls("sglResolveColumn", id("column"), id("allowed"))),
		when(un("!", id("ok")), ret(composite(id("sglPredicate")), id("ErrSglUnknownColumn"))),
		when(
			un("!", index(id("sglAllowedOperators"), id("operator"))),
			ret(composite(id("sglPredicate")), id("ErrSglUnknownOperator")),
		),
		choose(
			nil,
			nil,
			match(
				exprs(calls("sglIsUnaryOperator", id("operator"))),
				ret(
					composite(
						id("sglPredicate"),
						kv(id("value"), id("nil")),
						kv(id("column"), id("resolved")),
						kv(id("operator"), id("operator")),
						kv(id("values"), id("nil")),
						kv(id("shape"), id("sglPredicateBare")),
					),
					id("nil"),
				),
			),
			match(
				exprs(calls("sglIsMultiOperator", id("operator"))),
				local(single("var", value("binder", id("sglListBinder")))),
				when(
					op(calls("len", id("bind")), ">", num("0")),
					set(id("binder"), index(id("bind"), num("0"))),
				),
				ret(
					calls(
						"sglListPredicate",
						id("column"),
						id("resolved"),
						id("operator"),
						id("value"),
						id("binder"),
					),
				),
			),
			match(
				nil,
				ret(
					composite(
						id("sglPredicate"),
						kv(id("value"), id("value")),
						kv(id("column"), id("resolved")),
						kv(id("operator"), id("operator")),
						kv(id("values"), id("nil")),
						kv(id("shape"), id("sglPredicateScalar")),
					),
					id("nil"),
				),
			),
		),
	)
}

// helpersRuntimeHelpersSglListBinderArray builds the sglListBinder.array declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglListBinderArray() ast.Decl {
	return method(
		"bind sglListBinder",
		"array",
		"func(value any) (any, bool)",
		when(op(id("bind"), "==", id("nil")), ret(id("nil"), id("false"))),
		ret(calls("bind", id("value"))),
	)
}

// helpersRuntimeHelpersSglListPredicate builds the sglListPredicate declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglListPredicate() ast.Decl {
	return function(
		"sglListPredicate",
		"func(column, resolved, operator string, value any, bind sglListBinder) (sglPredicate, error)",
		define("count", calls("sglMultiValueLen", id("value"))),
		when(
			op(id("count"), ">", id("sglMaxBindVariables")),
			ret(
				composite(id("sglPredicate")),
				calls(
					"fmt.Errorf",
					str("sgl: column %q IN/NOT IN list of %d exceeds the limit of %d: %w"),
					id("column"),
					id("count"),
					id("sglMaxBindVariables"),
					id("ErrSglTooManyBindVariables"),
				),
			),
		),
		when(
			op(id("count"), "==", num("0")),
			define("empty", id("sglEmptyMembership")),
			when(
				calls("strings.EqualFold", calls("strings.TrimSpace", id("operator")), str("NOT IN")),
				set(id("empty"), id("sglEmptyExclusion")),
			),
			ret(
				composite(
					id("sglPredicate"),
					kv(id("value"), id("nil")),
					kv(id("column"), id("resolved")),
					kv(id("operator"), id("empty")),
					kv(id("values"), id("nil")),
					kv(id("shape"), id("sglPredicateBare")),
				),
				id("nil"),
			),
		),
		branch(
			define("array, ok", calls("bind.array", id("value"))),
			id("ok"),
			stmts(
				define("before, shape", id("sglArrayMembershipBefore"), id("sglPredicateArray")),
				when(
					op(id("operator"), "==", str("NOT IN")),
					assign(
						exprs(id("before"), id("shape")),
						"=",
						id("sglArrayExclusionBefore"),
						id("sglPredicateExcludedArray"),
					),
				),
				ret(
					composite(
						id("sglPredicate"),
						kv(id("value"), id("array")),
						kv(id("column"), id("resolved")),
						kv(id("operator"), id("before")),
						kv(id("values"), id("nil")),
						kv(id("shape"), id("shape")),
					),
					id("nil"),
				),
			),
			nil,
		),
		ret(
			composite(
				id("sglPredicate"),
				kv(id("value"), id("nil")),
				kv(id("column"), id("resolved")),
				kv(id("operator"), id("operator")),
				kv(id("values"), calls("sglReflectSlice", id("value"))),
				kv(id("shape"), id("sglPredicateList")),
			),
			id("nil"),
		),
	)
}

// helpersRuntimeHelpersSglOrdering builds the sglOrdering declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglOrdering() ast.Decl {
	return single(
		"type",
		named(
			"sglOrdering",
			"",
			structure(
				field("column", id("string")),
				field("direction", id("string")),
				field("nullOrder", id("string")),
			),
		),
	)
}

// helpersRuntimeHelpersSglOrderingBytes builds the sglOrdering.bytes declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglOrderingBytes() ast.Decl {
	return method(
		"order sglOrdering",
		"bytes",
		"func() int",
		define(
			"size",
			op(
				op(calls("len", sel("order.column")), "+", calls("len", id("sglOrderGap"))),
				"+",
				calls("len", sel("order.direction")),
			),
		),
		when(
			op(sel("order.nullOrder"), "!=", str("")),
			assign(
				exprs(id("size")),
				"+=",
				op(
					op(
						op(calls("len", str("( IS NULL) ")), "+", calls("len", sel("order.column"))),
						"+",
						calls("len", sel("order.nullOrder")),
					),
					"+",
					calls("len", id("sglOrderSeparator")),
				),
			),
		),
		ret(id("size")),
	)
}

// helpersRuntimeHelpersSglOrderingWrite builds the sglOrdering.write declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglOrderingWrite() ast.Decl {
	return method(
		"order sglOrdering",
		"write",
		"func(builder *strings.Builder)",
		when(
			op(sel("order.nullOrder"), "!=", str("")),
			do(calls("builder.WriteByte", char("'('"))),
			do(calls("builder.WriteString", sel("order.column"))),
			do(calls("builder.WriteString", str(" IS NULL) "))),
			do(calls("builder.WriteString", sel("order.nullOrder"))),
			do(calls("builder.WriteString", id("sglOrderSeparator"))),
		),
		do(calls("builder.WriteString", sel("order.column"))),
		do(calls("builder.WriteString", id("sglOrderGap"))),
		do(calls("builder.WriteString", sel("order.direction"))),
	)
}

// helpersRuntimeHelpersSglNewOrder builds the sglNewOrder declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglNewOrder() ast.Decl {
	return function(
		"sglNewOrder",
		"func(column, direction string, allowed map[string]string, distinct bool) (sglOrdering, error)",
		define("resolved, ok", calls("sglResolveColumn", id("column"), id("allowed"))),
		when(un("!", id("ok")), ret(composite(id("sglOrdering")), id("ErrSglUnknownColumn"))),
		define("normalised", calls("sglNormaliseDirection", id("direction"))),
		when(
			un("!", index(id("sglAllowedDirections"), id("normalised"))),
			ret(composite(id("sglOrdering")), id("ErrSglUnknownDirection")),
		),
		define("order, placement, placed", calls("strings.Cut", id("normalised"), str(" NULLS "))),
		when(
			un("!", id("placed")),
			ret(
				composite(
					id("sglOrdering"),
					kv(id("column"), id("resolved")),
					kv(id("direction"), id("order")),
					kv(id("nullOrder"), str("")),
				),
				id("nil"),
			),
		),
		define("nullsFirst", op(id("placement"), "==", str("FIRST"))),
		when(
			op(id("nullsFirst"), "==", calls("sglNullsFirstByDefault", id("order"))),
			ret(
				composite(
					id("sglOrdering"),
					kv(id("column"), id("resolved")),
					kv(id("direction"), id("order")),
					kv(id("nullOrder"), str("")),
				),
				id("nil"),
			),
		),
		choose(
			nil,
			nil,
			match(
				exprs(op(id("distinct"), "&&", id("sglDistinctNullsDefaultOnly"))),
				ret(
					composite(id("sglOrdering")),
					calls(
						"fmt.Errorf",
						str("%w: the engine cannot place NULLs %s in a SELECT DISTINCT, as the placement is not in its select list"),
						nl(),
						id("ErrSglUnknownDirection"),
						calls("strings.ToLower", id("placement")),
					),
				),
			),
			match(
				exprs(id("sglNullsByIsNull")),
				define("nullOrder", id("sglOrderAscending")),
				when(id("nullsFirst"), set(id("nullOrder"), id("sglOrderDescending"))),
				ret(
					composite(
						id("sglOrdering"),
						kv(id("column"), id("resolved")),
						kv(id("direction"), id("order")),
						kv(id("nullOrder"), id("nullOrder")),
					),
					id("nil"),
				),
			),
			match(
				nil,
				ret(
					composite(
						id("sglOrdering"),
						kv(id("column"), id("resolved")),
						kv(id("direction"), id("normalised")),
						kv(id("nullOrder"), str("")),
					),
					id("nil"),
				),
			),
		),
	)
}

// helpersRuntimeHelpersSglNullsFirstByDefault builds the sglNullsFirstByDefault
// declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglNullsFirstByDefault() ast.Decl {
	return function(
		"sglNullsFirstByDefault",
		"func(order string) bool",
		when(op(id("order"), "==", id("sglOrderAscending")), ret(id("sglNullsFirstAscending"))),
		ret(op(op(id("order"), "==", id("sglOrderDescending")), "&&", id("sglNullsFirstDescending"))),
	)
}

// helpersRuntimeHelpersSglWriteBindPlaceholder builds the sglWriteBindPlaceholder
// declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglWriteBindPlaceholder() ast.Decl {
	return function(
		"sglWriteBindPlaceholder",
		"func(builder *strings.Builder, number int)",
		do(calls("builder.WriteString", id("sglBindPrefix"))),
		when(
			id("sglBindNumbered"),
			local(single("var", value("digits", typ("[sglIntDigits]byte")))),
			do(
				calls(
					"builder.Write",
					calls(
						"strconv.AppendInt",
						slice(id("digits"), nil, num("0"), nil),
						calls("int64", id("number")),
						id("sglDecimalBase"),
					),
				),
			),
		),
		do(calls("builder.WriteString", id("sglBindSuffix"))),
	)
}

// helpersRuntimeHelpersSglFilterCount builds the sglFilterCount declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglFilterCount() ast.Decl {
	return function(
		"sglFilterCount",
		"func(predicates []sglPredicate) int",
		define("count", num("0")),
		each(
			id("index"),
			nil,
			":=",
			id("predicates"),
			assign(exprs(id("count")), "+=", call(dot(index(id("predicates"), id("index")), "bound"))),
		),
		ret(id("count")),
	)
}
