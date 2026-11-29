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

// helpersRuntimeHelpersTemplate generates
// internal/gogen/helpers/source/runtime_helpers.go.
var helpersRuntimeHelpersTemplate = Template{
	Declarations: helpersRuntimeHelpersDeclarations,
	Path:         "internal/gogen/helpers/source/runtime_helpers.go",
	Package:      "source",
	Imports: []string{
		"database/sql/driver",
		"errors",
		"fmt",
		"math",
		"reflect",
		"regexp",
		"slices",
		"strconv",
		"strings",
		"unicode",
	},
	Ignored: false,
}

// helpersRuntimeHelpersDeclarations builds the declarations of runtime_helpers.go.
//
// Returns []ast.Decl which holds them in source order.
func helpersRuntimeHelpersDeclarations() []ast.Decl {
	return []ast.Decl{
		helpersRuntimeHelpersSglBindPrefix(),
		helpersRuntimeHelpersSglBindSuffix(),
		helpersRuntimeHelpersSglBindNumbered(),
		helpersRuntimeHelpersSglBindFloatAsText(),
		helpersRuntimeHelpersSglFilterFloatDepth(),
		helpersRuntimeHelpersSglFilterFloatWrapper(),
		helpersRuntimeHelpersSglDecimalBase(),
		helpersRuntimeHelpersSglIntDigits(),
		helpersRuntimeHelpersSglOffsetFirst(),
		helpersRuntimeHelpersSglNullsFirstAscending(),
		helpersRuntimeHelpersSglNullsFirstDescending(),
		helpersRuntimeHelpersSglNullsByIsNull(),
		helpersRuntimeHelpersSglDistinctNullsDefaultOnly(),
		helpersRuntimeHelpersSglOrderAscending(),
		helpersRuntimeHelpersSglMaxColumnExpressionLength(),
		helpersRuntimeHelpersSglEmptyMembership(),
		helpersRuntimeHelpersSglEmptyExclusion(),
		helpersRuntimeHelpersSglLimitBefore(),
		helpersRuntimeHelpersSglLimitAfter(),
		helpersRuntimeHelpersSglOffsetBefore(),
		helpersRuntimeHelpersSglOffsetAfter(),
		helpersRuntimeHelpersSglUnboundedLimit(),
		helpersRuntimeHelpersSglParts(),
		helpersRuntimeHelpersSglArrayMembershipBefore(),
		helpersRuntimeHelpersSglArrayMembershipAfter(),
		helpersRuntimeHelpersSglArrayExclusionBefore(),
		helpersRuntimeHelpersSglArrayExclusionAfter(),
		helpersRuntimeHelpersSglPredicateShape(),
		helpersRuntimeHelpersSglPredicateBare(),
		helpersRuntimeHelpersErrSglUnknownColumn(),
		helpersRuntimeHelpersErrSglUnknownOperator(),
		helpersRuntimeHelpersErrSglUnknownDirection(),
		helpersRuntimeHelpersSglJSONPathOpenings(),
		helpersRuntimeHelpersSglRootOperators(),
		helpersRuntimeHelpersSglAllowedOperators(),
		helpersRuntimeHelpersSglAllowedDirections(),
		helpersRuntimeHelpersSglColumnExpressionRegex(),
		helpersRuntimeHelpersSglCastPatterns(),
		helpersRuntimeHelpersSglCastBefore(),
		helpersRuntimeHelpersSglCastMiddle(),
		helpersRuntimeHelpersSglCastAfter(),
		helpersRuntimeHelpersSglCastTypes(),
		helpersRuntimeHelpersSglPredicate(),
		helpersRuntimeHelpersSglPartsAdd(),
		helpersRuntimeHelpersSglPredicateBound(),
		helpersRuntimeHelpersSglNormaliseDirection(),
		helpersRuntimeHelpersSglResolveColumn(),
		helpersRuntimeHelpersSglSimpleColumn(),
		helpersRuntimeHelpersSglSplitCast(),
		helpersRuntimeHelpersSglExtractColumnRoot(),
		helpersRuntimeHelpersSglIsUnaryOperator(),
		helpersRuntimeHelpersSglIsMultiOperator(),
		helpersRuntimeHelpersSglReflectSlice(),
		helpersRuntimeHelpersSglBoxSlice(),
		helpersRuntimeHelpersSglMultiValueLen(),
		helpersRuntimeHelpersSglListBinder(),
		helpersRuntimeHelpersSglArrayArgument(),
		helpersRuntimeHelpersSglOwnedArray(),
		helpersRuntimeHelpersSglOwnedArrayArgument(),
		helpersRuntimeHelpersSglSnapshotArray(),
		helpersRuntimeHelpersSglNativeInts(),
		helpersRuntimeHelpersSglTextInts(),
		helpersRuntimeHelpersSglNativeFlags(),
		helpersRuntimeHelpersSglTextFlags(),
		helpersRuntimeHelpersSglNewPredicate(),
		helpersRuntimeHelpersSglListBinderArray(),
		helpersRuntimeHelpersSglListPredicate(),
		helpersRuntimeHelpersSglOrdering(),
		helpersRuntimeHelpersSglOrderingBytes(),
		helpersRuntimeHelpersSglOrderingWrite(),
		helpersRuntimeHelpersSglNewOrder(),
		helpersRuntimeHelpersSglNullsFirstByDefault(),
		helpersRuntimeHelpersSglWriteBindPlaceholder(),
		helpersRuntimeHelpersSglFilterCount(),
		helpersRuntimeHelpersSglMayBindFloat(),
		helpersRuntimeHelpersSglFilterSize(),
		helpersRuntimeHelpersSglFilterFloatSize(),
		helpersRuntimeHelpersSglWriteFilter(),
		helpersRuntimeHelpersSglPredicateWriteArray(),
		helpersRuntimeHelpersSglWriteFilterValue(),
		helpersRuntimeHelpersSglPaginationCount(),
		helpersRuntimeHelpersSglPaginationSize(),
		helpersRuntimeHelpersSglWritePagination(),
		helpersRuntimeHelpersSglReflectedFilterBits(),
		helpersRuntimeHelpersSglFilterFloat(),
		helpersRuntimeHelpersSglFilterHoldsNull(),
		helpersRuntimeHelpersSglStatementWhereOpen(),
		helpersRuntimeHelpersSglStatementWhereClose(),
		helpersRuntimeHelpersSglOrderSize(),
		helpersRuntimeHelpersSglStatementOrder(),
		helpersRuntimeHelpersSglStatementPaginate(),
	}
}

// helpersRuntimeHelpersSglBindPrefix builds the sglBindPrefix declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglBindPrefix() ast.Decl {
	return directed(single("const", value("sglBindPrefix", nil, str("#"))), "inline prefix")
}

// helpersRuntimeHelpersSglBindSuffix builds the sglBindSuffix declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglBindSuffix() ast.Decl {
	return directed(single("const", value("sglBindSuffix", nil, str(""))), "inline suffix")
}

// helpersRuntimeHelpersSglBindNumbered builds the sglBindNumbered declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglBindNumbered() ast.Decl {
	return directed(single("const", value("sglBindNumbered", nil, id("true"))), "inline numbered")
}

// helpersRuntimeHelpersSglBindFloatAsText builds the sglBindFloatAsText declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglBindFloatAsText() ast.Decl {
	return directed(single("const", value("sglBindFloatAsText", nil, id("true"))), "inline castFloats")
}

// helpersRuntimeHelpersSglFilterFloatDepth builds the sglFilterFloatDepth declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglFilterFloatDepth() ast.Decl {
	return single("const", value("sglFilterFloatDepth", nil, num("32")))
}

// helpersRuntimeHelpersSglFilterFloatWrapper builds the sglFilterFloatWrapper
// declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglFilterFloatWrapper() ast.Decl {
	return single(
		"const",
		value("sglFilterFloatWrapper", nil, str("reinterpretAsFloat64(CAST( AS UInt64))")),
	)
}

// helpersRuntimeHelpersSglDecimalBase builds the sglDecimalBase declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglDecimalBase() ast.Decl {
	return single("const", value("sglDecimalBase", nil, num("10")))
}

// helpersRuntimeHelpersSglIntDigits builds the sglIntDigits declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglIntDigits() ast.Decl {
	return single("const", value("sglIntDigits", nil, calls("len", str("-9223372036854775808"))))
}

// helpersRuntimeHelpersSglOffsetFirst builds the sglOffsetFirst declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglOffsetFirst() ast.Decl {
	return directed(single("const", value("sglOffsetFirst", nil, id("false"))), "inline offsetFirst")
}

// helpersRuntimeHelpersSglNullsFirstAscending builds the sglNullsFirstAscending
// declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglNullsFirstAscending() ast.Decl {
	return directed(
		single("const", value("sglNullsFirstAscending", nil, id("false"))),
		"inline nullsFirstAscending",
	)
}

// helpersRuntimeHelpersSglNullsFirstDescending builds the sglNullsFirstDescending
// declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglNullsFirstDescending() ast.Decl {
	return directed(
		single("const", value("sglNullsFirstDescending", nil, id("true"))),
		"inline nullsFirstDescending",
	)
}

// helpersRuntimeHelpersSglNullsByIsNull builds the sglNullsByIsNull declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglNullsByIsNull() ast.Decl {
	return directed(single("const", value("sglNullsByIsNull", nil, id("false"))), "inline nullsByIsNull")
}

// helpersRuntimeHelpersSglDistinctNullsDefaultOnly builds the sglDistinctNullsDefaultOnly
// declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglDistinctNullsDefaultOnly() ast.Decl {
	return directed(
		single("const", value("sglDistinctNullsDefaultOnly", nil, id("false"))),
		"inline distinctNullsDefaultOnly",
	)
}

// helpersRuntimeHelpersSglOrderAscending builds the sglOrderAscending const group
// declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglOrderAscending() ast.Decl {
	return group(
		"const",
		value("sglOrderAscending", nil, str("ASC")),
		value("sglOrderDescending", nil, str("DESC")),
		value("sglOrderGap", nil, str(" ")),
		value("sglOrderSeparator", nil, str(", ")),
	)
}

// helpersRuntimeHelpersSglMaxColumnExpressionLength builds the
// sglMaxColumnExpressionLength declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglMaxColumnExpressionLength() ast.Decl {
	return single("const", value("sglMaxColumnExpressionLength", nil, num("256")))
}

// helpersRuntimeHelpersSglEmptyMembership builds the sglEmptyMembership declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglEmptyMembership() ast.Decl {
	return directed(
		single("const", value("sglEmptyMembership", nil, str("IN (SELECT NULL WHERE 1 = 0)"))),
		"data emptyMembership",
	)
}

// helpersRuntimeHelpersSglEmptyExclusion builds the sglEmptyExclusion declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglEmptyExclusion() ast.Decl {
	return directed(
		single("const", value("sglEmptyExclusion", nil, str("NOT IN (SELECT NULL WHERE 1 = 0)"))),
		"data emptyExclusion",
	)
}

// helpersRuntimeHelpersSglLimitBefore builds the sglLimitBefore declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglLimitBefore() ast.Decl {
	return directed(single("const", value("sglLimitBefore", nil, str("FETCH NEXT "))), "data limitBefore")
}

// helpersRuntimeHelpersSglLimitAfter builds the sglLimitAfter declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglLimitAfter() ast.Decl {
	return directed(single("const", value("sglLimitAfter", nil, str(" ROWS ONLY"))), "data limitAfter")
}

// helpersRuntimeHelpersSglOffsetBefore builds the sglOffsetBefore declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglOffsetBefore() ast.Decl {
	return directed(single("const", value("sglOffsetBefore", nil, str("OFFSET "))), "data offsetBefore")
}

// helpersRuntimeHelpersSglOffsetAfter builds the sglOffsetAfter declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglOffsetAfter() ast.Decl {
	return directed(single("const", value("sglOffsetAfter", nil, str(" ROWS"))), "data offsetAfter")
}

// helpersRuntimeHelpersSglUnboundedLimit builds the sglUnboundedLimit declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglUnboundedLimit() ast.Decl {
	return directed(single("const", value("sglUnboundedLimit", nil, str(""))), "data unboundedLimit")
}

// helpersRuntimeHelpersSglParts builds the sglParts declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglParts() ast.Decl {
	return single("type", named("sglParts", "T any", typ("[]T")))
}

// helpersRuntimeHelpersSglArrayMembershipBefore builds the sglArrayMembershipBefore
// declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglArrayMembershipBefore() ast.Decl {
	return directed(
		single("const", value("sglArrayMembershipBefore", nil, str("= ANY("))),
		"data arrayMembershipBefore",
	)
}

// helpersRuntimeHelpersSglArrayMembershipAfter builds the sglArrayMembershipAfter
// declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglArrayMembershipAfter() ast.Decl {
	return directed(
		single("const", value("sglArrayMembershipAfter", nil, str(")"))),
		"data arrayMembershipAfter",
	)
}

// helpersRuntimeHelpersSglArrayExclusionBefore builds the sglArrayExclusionBefore
// declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglArrayExclusionBefore() ast.Decl {
	return directed(
		single("const", value("sglArrayExclusionBefore", nil, str("<> ALL("))),
		"data arrayExclusionBefore",
	)
}

// helpersRuntimeHelpersSglArrayExclusionAfter builds the sglArrayExclusionAfter
// declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglArrayExclusionAfter() ast.Decl {
	return directed(
		single("const", value("sglArrayExclusionAfter", nil, str(")"))),
		"data arrayExclusionAfter",
	)
}

// helpersRuntimeHelpersSglPredicateShape builds the sglPredicateShape declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglPredicateShape() ast.Decl {
	return single("type", named("sglPredicateShape", "", id("uint8")))
}

// helpersRuntimeHelpersSglPredicateBare builds the sglPredicateBare const group
// declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglPredicateBare() ast.Decl {
	return group(
		"const",
		value("sglPredicateBare", id("sglPredicateShape"), id("iota")),
		value("sglPredicateScalar", nil),
		value("sglPredicateArray", nil),
		value("sglPredicateExcludedArray", nil),
		value("sglPredicateList", nil),
	)
}

// helpersRuntimeHelpersErrSglUnknownColumn builds the ErrSglUnknownColumn declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersErrSglUnknownColumn() ast.Decl {
	return single(
		"var",
		value(
			"ErrSglUnknownColumn",
			nil,
			calls("errors.New", str("sgl: unknown column in runtime query filter")),
		),
	)
}

// helpersRuntimeHelpersErrSglUnknownOperator builds the ErrSglUnknownOperator
// declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersErrSglUnknownOperator() ast.Decl {
	return single(
		"var",
		value(
			"ErrSglUnknownOperator",
			nil,
			calls("errors.New", str("sgl: unknown operator in runtime query filter")),
		),
	)
}

// helpersRuntimeHelpersErrSglUnknownDirection builds the ErrSglUnknownDirection
// declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersErrSglUnknownDirection() ast.Decl {
	return single(
		"var",
		value(
			"ErrSglUnknownDirection",
			nil,
			calls("errors.New", str("sgl: unknown sort direction in runtime query order")),
		),
	)
}

// helpersRuntimeHelpersSglJSONPathOpenings builds the sglJSONPathOpenings declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglJSONPathOpenings() ast.Decl {
	return directed(
		single("var", value("sglJSONPathOpenings", nil, composite(typ("[]string"), str("path(")))),
		"inline jsonPathOpenings",
	)
}

// helpersRuntimeHelpersSglRootOperators builds the sglRootOperators declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglRootOperators() ast.Decl {
	return directed(
		single("var", value("sglRootOperators", nil, composite(typ("[]string"), str("~>")))),
		"inline rootOperators",
	)
}

// helpersRuntimeHelpersSglAllowedOperators builds the sglAllowedOperators declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglAllowedOperators() ast.Decl {
	return directed(
		single(
			"var",
			value(
				"sglAllowedOperators",
				nil,
				lines(composite(
					typ("map[string]bool"),
					nl(),
					kv(str("="), id("true")),
					nl(),
					kv(str("IN"), id("true")),
					nl(),
					kv(str("NOT IN"), id("true")),
					nl(),
					kv(str("IS NULL"), id("true")),
					nl(),
					kv(str("IS NOT NULL"), id("true")),
				)),
			),
		),
		"data operators",
	)
}

// helpersRuntimeHelpersSglAllowedDirections builds the sglAllowedDirections declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglAllowedDirections() ast.Decl {
	return single(
		"var",
		value(
			"sglAllowedDirections",
			nil,
			lines(composite(
				typ("map[string]bool"),
				nl(),
				kv(str("ASC"), id("true")),
				nl(),
				kv(str("DESC"), id("true")),
				nl(),
				kv(str("ASC NULLS FIRST"), id("true")),
				nl(),
				kv(str("ASC NULLS LAST"), id("true")),
				nl(),
				kv(str("DESC NULLS FIRST"), id("true")),
				nl(),
				kv(str("DESC NULLS LAST"), id("true")),
			)),
		),
	)
}

// helpersRuntimeHelpersSglColumnExpressionRegex builds the sglColumnExpressionRegex
// declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglColumnExpressionRegex() ast.Decl {
	return directed(
		single(
			"var",
			value(
				"sglColumnExpressionRegex",
				nil,
				calls(
					"regexp.MustCompile",
					lit(
						token.STRING,
						"`^(?i:[\\pL_][\\pL\\pN_]*(?:~>(?:'[^'\\\\]*'|[0-9]+))*|path\\([\\pL_][\\pL\\pN_]*,\\s*'[^'\\\\]*'\\)|convert\\(\\s*[\\pL_][\\pL\\pN_]*\\s+to\\s+(?:whole|text)\\s*\\))$`",
					),
				),
			),
		),
		"data columnExpression",
	)
}

// helpersRuntimeHelpersSglCastPatterns builds the sglCastPatterns declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglCastPatterns() ast.Decl {
	return directed(
		single(
			"var",
			value(
				"sglCastPatterns",
				nil,
				composite(
					typ("[]*regexp.Regexp"),
					calls(
						"regexp.MustCompile",
						lit(token.STRING, "`^(?i:convert\\(\\s*(.*?)\\s+to\\s+(whole|text)\\s*\\))$`"),
					),
				),
			),
		),
		"data castPatterns",
	)
}

// helpersRuntimeHelpersSglCastBefore builds the sglCastBefore declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglCastBefore() ast.Decl {
	return directed(
		single("var", value("sglCastBefore", nil, composite(typ("[]string"), str("CONVERT(")))),
		"data castBefore",
	)
}

// helpersRuntimeHelpersSglCastMiddle builds the sglCastMiddle declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglCastMiddle() ast.Decl {
	return directed(
		single("var", value("sglCastMiddle", nil, composite(typ("[]string"), str(" TO ")))),
		"data castMiddle",
	)
}

// helpersRuntimeHelpersSglCastAfter builds the sglCastAfter declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglCastAfter() ast.Decl {
	return directed(
		single("var", value("sglCastAfter", nil, composite(typ("[]string"), str(")")))),
		"data castAfter",
	)
}

// helpersRuntimeHelpersSglCastTypes builds the sglCastTypes declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglCastTypes() ast.Decl {
	return directed(
		single("var", value("sglCastTypes", nil, composite(typ("[]string"), str("WHOLE"), str("TEXT")))),
		"data castTypes",
	)
}

// helpersRuntimeHelpersSglPredicate builds the sglPredicate declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglPredicate() ast.Decl {
	return single(
		"type",
		named(
			"sglPredicate",
			"",
			structure(
				field("value", id("any")),
				field("column", id("string")),
				field("operator", id("string")),
				field("values", typ("[]any")),
				field("shape", id("sglPredicateShape")),
			),
		),
	)
}

// helpersRuntimeHelpersSglPartsAdd builds the sglParts.add declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglPartsAdd() ast.Decl {
	return method(
		"parts *sglParts[T]",
		"add",
		"func(value T)",
		local(single("const", value("independentEntries", nil, num("2")))),
		choose(
			nil,
			calls("len", star(id("parts"))),
			match(exprs(num("0")), set(star(id("parts")), composite(typ("[]T"), id("value")))),
			match(
				exprs(num("1")),
				set(
					star(id("parts")),
					composite(typ("[]T"), index(paren(star(id("parts"))), num("0")), id("value")),
				),
			),
			match(
				exprs(id("independentEntries")),
				define(
					"next",
					calls(
						"make",
						typ("[]T"),
						op(id("independentEntries"), "+", num("1")),
						op(num("2"), "*", id("independentEntries")),
					),
				),
				do(calls("copy", id("next"), star(id("parts")))),
				set(index(id("next"), id("independentEntries")), id("value")),
				set(star(id("parts")), id("next")),
			),
			match(nil, set(star(id("parts")), calls("append", star(id("parts")), id("value")))),
		),
	)
}

// helpersRuntimeHelpersSglPredicateBound builds the sglPredicate.bound declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglPredicateBound() ast.Decl {
	return method(
		"predicate *sglPredicate",
		"bound",
		"func() int",
		choose(
			nil,
			sel("predicate.shape"),
			match(
				exprs(id("sglPredicateScalar"), id("sglPredicateArray"), id("sglPredicateExcludedArray")),
				ret(num("1")),
			),
			match(exprs(id("sglPredicateList")), ret(calls("len", sel("predicate.values")))),
			match(nil, ret(num("0"))),
		),
	)
}

// helpersRuntimeHelpersSglNormaliseDirection builds the sglNormaliseDirection
// declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglNormaliseDirection() ast.Decl {
	return function(
		"sglNormaliseDirection",
		"func(direction string) string",
		ret(calls("strings.ToUpper", calls("strings.TrimSpace", id("direction")))),
	)
}

// helpersRuntimeHelpersSglResolveColumn builds the sglResolveColumn declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglResolveColumn() ast.Decl {
	return function(
		"sglResolveColumn",
		"func(column string, allowed map[string]string) (string, bool)",
		local(single("const", value("unsafeText", nil, str("\\\x00")))),
		define("trimmed", calls("strings.TrimSpace", id("column"))),
		when(
			op(
				op(calls("len", id("trimmed")), ">", id("sglMaxColumnExpressionLength")),
				"||",
				calls("strings.ContainsAny", id("trimmed"), id("unsafeText")),
			),
			ret(str(""), id("false")),
		),
		branch(
			define("resolved, ok", index(id("allowed"), id("trimmed"))),
			op(id("ok"), "||", calls("sglSimpleColumn", id("trimmed"))),
			stmts(ret(id("resolved"), id("ok"))),
			nil,
		),
		when(
			un("!", calls("sglColumnExpressionRegex.MatchString", id("trimmed"))),
			ret(str(""), id("false")),
		),
		define("inner, castType, form", calls("sglSplitCast", id("trimmed"))),
		define("root, start", calls("sglExtractColumnRoot", id("inner"))),
		define("resolved, ok", index(id("allowed"), id("root"))),
		when(un("!", id("ok")), ret(str(""), id("false"))),
		define(
			"expression",
			op(
				op(slice(id("inner"), nil, id("start"), nil), "+", id("resolved")),
				"+",
				slice(id("inner"), op(id("start"), "+", calls("len", id("root"))), nil, nil),
			),
		),
		when(op(id("form"), "<", num("0")), ret(id("expression"), id("true"))),
		ret(
			op(
				op(
					op(
						op(index(id("sglCastBefore"), id("form")), "+", id("expression")),
						"+",
						index(id("sglCastMiddle"), id("form")),
					),
					"+",
					id("castType"),
				),
				"+",
				index(id("sglCastAfter"), id("form")),
			),
			id("true"),
		),
	)
}

// helpersRuntimeHelpersSglSimpleColumn builds the sglSimpleColumn declaration.
//
// Returns ast.Decl which declares it.
func helpersRuntimeHelpersSglSimpleColumn() ast.Decl {
	return function(
		"sglSimpleColumn",
		"func(name string) bool",
		when(op(id("name"), "==", str("")), ret(id("false"))),
		each(
			id("index"),
			id("character"),
			":=",
			id("name"),
			when(
				op(
					op(
						op(id("character"), "!=", char("'_'")),
						"&&",
						un("!", calls("unicode.IsLetter", id("character"))),
					),
					"&&",
					paren(
						op(op(id("index"), "<=", num("0")), "||", un("!", calls("unicode.IsDigit", id("character")))),
					),
				),
				ret(id("false")),
			),
		),
		ret(id("true")),
	)
}
