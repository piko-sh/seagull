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

// helpersSliceHelpersTemplate generates internal/gogen/helpers/source/slice_helpers.go.
var helpersSliceHelpersTemplate = Template{
	Declarations: helpersSliceHelpersDeclarations,
	Path:         "internal/gogen/helpers/source/slice_helpers.go",
	Package:      "source",
	Imports: []string{
		"strconv",
		"strings",
	},
	Ignored: false,
}

// helpersSliceHelpersDeclarations builds the declarations of slice_helpers.go.
//
// Returns []ast.Decl which holds them in source order.
func helpersSliceHelpersDeclarations() []ast.Decl {
	return []ast.Decl{
		helpersSliceHelpersSglListPrefix(),
		helpersSliceHelpersSglListMark(),
		helpersSliceHelpersSglListExpansion(),
		helpersSliceHelpersSglList(),
		helpersSliceHelpersSglListNull(),
		helpersSliceHelpersSglSplice(),
		helpersSliceHelpersSglListSize(),
		helpersSliceHelpersSglWriteList(),
		helpersSliceHelpersSglExpandAt(),
		helpersSliceHelpersSglExpandCounted(),
	}
}

// helpersSliceHelpersSglListPrefix builds the sglListPrefix const group declaration.
//
// Returns ast.Decl which declares it.
func helpersSliceHelpersSglListPrefix() ast.Decl {
	return group(
		"const",
		directed(value("sglListPrefix", nil, str("#")), "inline prefix"),
		directed(value("sglListSuffix", nil, str("")), "inline suffix"),
		directed(value("sglListSuffixed", nil, id("false")), "inline suffixed"),
		directed(value("sglListNumbered", nil, id("true")), "inline numbered"),
		directed(value("sglListCounted", nil, id("false")), "inline counted"),
	)
}

// helpersSliceHelpersSglListMark builds the sglListMark declaration.
//
// Returns ast.Decl which declares it.
func helpersSliceHelpersSglListMark() ast.Decl {
	return single(
		"type",
		named(
			"sglListMark",
			"",
			structure(
				field("Empty", id("string")),
				field("Operator", id("int")),
				field("Start", id("int")),
				field("End", id("int")),
			),
		),
	)
}

// helpersSliceHelpersSglListExpansion builds the sglListExpansion declaration.
//
// Returns ast.Decl which declares it.
func helpersSliceHelpersSglListExpansion() ast.Decl {
	return single(
		"type",
		named(
			"sglListExpansion",
			"",
			structure(
				field("mark", id("sglListMark")),
				field("first", id("int")),
				field("count", id("int")),
			),
		),
	)
}

// helpersSliceHelpersSglList builds the sglList declaration.
//
// Returns ast.Decl which declares it.
func helpersSliceHelpersSglList() ast.Decl {
	return function(
		"sglList",
		"func(mark sglListMark, first, count int) sglListExpansion",
		ret(
			composite(
				id("sglListExpansion"),
				kv(id("mark"), id("mark")),
				kv(id("first"), id("first")),
				kv(id("count"), id("count")),
			),
		),
	)
}

// helpersSliceHelpersSglListNull builds the sglListNull declaration.
//
// Returns ast.Decl which declares it.
func helpersSliceHelpersSglListNull() ast.Decl {
	return directed(
		function(
			"sglListNull",
			"func(start, end int, whenNull, whenPresent string, null bool) sglListExpansion",
			define("replacement", id("whenPresent")),
			when(id("null"), set(id("replacement"), id("whenNull"))),
			ret(
				composite(
					id("sglListExpansion"),
					kv(
						id("mark"),
						composite(
							id("sglListMark"),
							kv(id("Empty"), id("replacement")),
							kv(id("Operator"), id("start")),
							kv(id("Start"), id("start")),
							kv(id("End"), id("end")),
						),
					),
				),
			),
		),
		"when listNull",
	)
}

// helpersSliceHelpersSglSplice builds the sglSplice declaration.
//
// Returns ast.Decl which declares it.
func helpersSliceHelpersSglSplice() ast.Decl {
	return function(
		"sglSplice",
		"func(query string, lists ...sglListExpansion) string",
		when(op(calls("len", id("lists")), "==", num("0")), ret(id("query"))),
		define("size", calls("len", id("query"))),
		each(
			id("_"),
			id("list"),
			":=",
			id("lists"),
			branch(
				nil,
				op(sel("list.count"), "==", num("0")),
				stmts(
					assign(
						exprs(id("size")),
						"+=",
						op(
							calls("len", sel("list.mark.Empty")),
							"-",
							paren(op(sel("list.mark.End"), "-", sel("list.mark.Operator"))),
						),
					),
				),
				block(
					assign(
						exprs(id("size")),
						"+=",
						op(
							calls("sglListSize", sel("list.first"), sel("list.count")),
							"-",
							paren(op(sel("list.mark.End"), "-", sel("list.mark.Start"))),
						),
					),
				),
			),
		),
		local(single("var", value("statement", id("sglStatement")))),
		set(sel("statement.query"), id("query")),
		do(calls("statement.builder.Grow", id("size"))),
		branch(
			nil,
			id("sglListCounted"),
			stmts(do(calls("sglExpandCounted", un("&", id("statement")), id("lists")))),
			block(each(
				id("_"),
				id("list"),
				":=",
				id("lists"),
				do(
					calls(
						"sglExpandAt",
						un("&", id("statement")),
						sel("list.mark"),
						sel("list.first"),
						sel("list.count"),
					),
				),
			)),
		),
		do(calls("statement.copyTo", calls("len", id("query")))),
		ret(calls("statement.builder.String")),
	)
}

// helpersSliceHelpersSglListSize builds the sglListSize declaration.
//
// Returns ast.Decl which declares it.
func helpersSliceHelpersSglListSize() ast.Decl {
	return function(
		"sglListSize",
		"func(first, count int) int",
		local(single("const", value("decimalBase", nil, num("10")))),
		define(
			"width",
			op(op(calls("len", id("sglListPrefix")), "+", calls("len", id("sglListSuffix"))), "+", num("1")),
		),
		when(
			id("sglListNumbered"),
			local(single("var", value("digits", typ("[20]byte")))),
			assign(
				exprs(id("width")),
				"+=",
				calls(
					"len",
					calls(
						"strconv.AppendInt",
						slice(id("digits"), nil, num("0"), nil),
						calls("int64", op(op(id("first"), "+", id("count")), "-", num("1"))),
						id("decimalBase"),
					),
				),
			),
		),
		ret(op(num("2"), "+", op(id("count"), "*", id("width")))),
	)
}

// helpersSliceHelpersSglWriteList builds the sglWriteList declaration.
//
// Returns ast.Decl which declares it.
func helpersSliceHelpersSglWriteList() ast.Decl {
	return function(
		"sglWriteList",
		"func(builder *strings.Builder, first, count int)",
		local(single("const", value("decimalBase", nil, num("10")))),
		do(calls("builder.WriteByte", char("'('"))),
		each(
			id("index"),
			nil,
			":=",
			id("count"),
			when(op(id("index"), ">", num("0")), do(calls("builder.WriteByte", char("','")))),
			do(calls("builder.WriteString", id("sglListPrefix"))),
			when(
				id("sglListNumbered"),
				local(single("var", value("digits", typ("[20]byte")))),
				do(
					calls(
						"builder.Write",
						calls(
							"strconv.AppendInt",
							slice(id("digits"), nil, num("0"), nil),
							calls("int64", op(id("first"), "+", id("index"))),
							id("decimalBase"),
						),
					),
				),
			),
			when(id("sglListSuffixed"), do(calls("builder.WriteString", id("sglListSuffix")))),
		),
		do(calls("builder.WriteByte", char("')'"))),
	)
}

// helpersSliceHelpersSglExpandAt builds the sglExpandAt declaration.
//
// Returns ast.Decl which declares it.
func helpersSliceHelpersSglExpandAt() ast.Decl {
	return function(
		"sglExpandAt",
		"func(statement *sglStatement, mark sglListMark, first, count int)",
		when(
			op(id("count"), "==", num("0")),
			do(calls("statement.replace", sel("mark.Operator"), sel("mark.End"), sel("mark.Empty"))),
			ret(),
		),
		do(calls("statement.copyTo", sel("mark.Start"))),
		do(calls("sglWriteList", un("&", sel("statement.builder")), id("first"), id("count"))),
		set(sel("statement.cursor"), sel("mark.End")),
	)
}

// helpersSliceHelpersSglExpandCounted builds the sglExpandCounted declaration.
//
// SQLite gives a bare ? the number after the largest one written so far. Only the first
// placeholder of a list needs its number then, unless an earlier list went past it. Some
// drivers compare the number of each numbered placeholder with every argument, so a long
// numbered list costs them quadratic time.
//
// Returns ast.Decl which declares it.
func helpersSliceHelpersSglExpandCounted() ast.Decl {
	return directed(
		function(
			"sglExpandCounted",
			"func(statement *sglStatement, lists []sglListExpansion)",
			define("largest", num("0")),
			each(
				id("_"),
				id("list"),
				":=",
				id("lists"),
				when(
					op(op(sel("list.count"), "==", num("0")), "||", op(sel("list.first"), "<=", id("largest"))),
					do(calls("sglExpandAt", id("statement"), sel("list.mark"), sel("list.first"), sel("list.count"))),
					jump("continue", ""),
				),
				do(calls("statement.copyTo", sel("list.mark.Start"))),
				do(calls("statement.builder.WriteString", op(str("("), "+", id("sglListPrefix")))),
				do(calls("statement.builder.WriteString", calls("strconv.Itoa", sel("list.first")))),
				each(
					nil,
					nil,
					"",
					op(sel("list.count"), "-", num("1")),
					do(calls("statement.builder.WriteString", op(str(","), "+", id("sglListPrefix")))),
				),
				do(calls("statement.builder.WriteByte", char("')'"))),
				set(sel("statement.cursor"), sel("list.mark.End")),
				set(id("largest"), op(op(sel("list.first"), "+", sel("list.count")), "-", num("1"))),
			),
		),
		"when counted",
	)
}
