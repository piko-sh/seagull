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

// helpersBindLimitsTemplate generates internal/gogen/helpers/source/bind_limits.go.
var helpersBindLimitsTemplate = Template{
	Declarations: helpersBindLimitsDeclarations,
	Path:         "internal/gogen/helpers/source/bind_limits.go",
	Package:      "source",
	Imports: []string{
		"errors",
		"fmt",
		"math",
		"reflect",
		"slices",
		"strings",
	},
	Ignored: false,
}

// helpersBindLimitsDeclarations builds the declarations of bind_limits.go.
//
// Returns []ast.Decl which holds them in source order.
func helpersBindLimitsDeclarations() []ast.Decl {
	return []ast.Decl{
		helpersBindLimitsSglMaxBindVariables(),
		helpersBindLimitsErrSglTooManyBindVariables(),
		helpersBindLimitsSglCheckBinds(),
		helpersBindLimitsSglStatement(),
		helpersBindLimitsSglStatementString(),
		helpersBindLimitsSglStatementBegin(),
		helpersBindLimitsSglStatementCopyTo(),
		helpersBindLimitsSglStatementReplace(),
		helpersBindLimitsSglAppendIDs(),
	}
}

// helpersBindLimitsSglMaxBindVariables builds the sglMaxBindVariables declaration.
//
// Returns ast.Decl which declares it.
func helpersBindLimitsSglMaxBindVariables() ast.Decl {
	return directed(
		single("const", value("sglMaxBindVariables", nil, num("65535"))),
		"data maxBindVariables",
	)
}

// helpersBindLimitsErrSglTooManyBindVariables builds the ErrSglTooManyBindVariables
// declaration.
//
// Returns ast.Decl which declares it.
func helpersBindLimitsErrSglTooManyBindVariables() ast.Decl {
	return single(
		"var",
		value(
			"ErrSglTooManyBindVariables",
			nil,
			calls("errors.New", str("sgl: too many bind variables")),
		),
	)
}

// helpersBindLimitsSglCheckBinds builds the sglCheckBinds declaration.
//
// Returns ast.Decl which declares it.
func helpersBindLimitsSglCheckBinds() ast.Decl {
	return function(
		"sglCheckBinds",
		"func(count int) error",
		when(
			op(id("count"), ">", id("sglMaxBindVariables")),
			ret(
				calls(
					"fmt.Errorf",
					str("sgl: a statement of %d bind variables exceeds the limit of %d: %w"),
					id("count"),
					id("sglMaxBindVariables"),
					id("ErrSglTooManyBindVariables"),
				),
			),
		),
		ret(id("nil")),
	)
}

// helpersBindLimitsSglStatement builds the sglStatement declaration.
//
// Returns ast.Decl which declares it.
func helpersBindLimitsSglStatement() ast.Decl {
	return single(
		"type",
		named(
			"sglStatement",
			"",
			structure(
				field("query", id("string")),
				field("builder", typ("strings.Builder")),
				field("cursor", id("int")),
			),
		),
	)
}

// helpersBindLimitsSglStatementString builds the sglStatement.String declaration.
//
// Returns ast.Decl which declares it.
func helpersBindLimitsSglStatementString() ast.Decl {
	return method(
		"statement *sglStatement",
		"String",
		"func() string",
		when(op(calls("statement.builder.Cap"), "==", num("0")), ret(sel("statement.query"))),
		do(calls("statement.copyTo", calls("len", sel("statement.query")))),
		ret(calls("statement.builder.String")),
	)
}

// helpersBindLimitsSglStatementBegin builds the sglStatement.begin declaration.
//
// Returns ast.Decl which declares it.
func helpersBindLimitsSglStatementBegin() ast.Decl {
	return method(
		"statement *sglStatement",
		"begin",
		"func(query string, extra int)",
		set(sel("statement.query"), id("query")),
		when(
			op(id("extra"), ">", num("0")),
			do(calls("statement.builder.Grow", op(calls("len", id("query")), "+", id("extra")))),
		),
	)
}

// helpersBindLimitsSglStatementCopyTo builds the sglStatement.copyTo declaration.
//
// Returns ast.Decl which declares it.
func helpersBindLimitsSglStatementCopyTo() ast.Decl {
	return method(
		"statement *sglStatement",
		"copyTo",
		"func(offset int)",
		do(
			calls(
				"statement.builder.WriteString",
				slice(sel("statement.query"), sel("statement.cursor"), id("offset"), nil),
			),
		),
		set(sel("statement.cursor"), id("offset")),
	)
}

// helpersBindLimitsSglStatementReplace builds the sglStatement.replace declaration.
//
// Returns ast.Decl which declares it.
func helpersBindLimitsSglStatementReplace() ast.Decl {
	return method(
		"statement *sglStatement",
		"replace",
		"func(start, end int, text string)",
		do(calls("statement.copyTo", id("start"))),
		do(calls("statement.builder.WriteString", id("text"))),
		set(sel("statement.cursor"), id("end")),
	)
}

// helpersBindLimitsSglAppendIDs builds the sglAppendIDs declaration.
//
// Returns ast.Decl which declares it.
func helpersBindLimitsSglAppendIDs() ast.Decl {
	return function(
		"sglAppendIDs",
		"func[T int | int16 | int32 | int64 | uint | uint16 | uint32 | uint64](args []any, ids []T) []any",
		define("start", calls("len", id("args"))),
		set(
			id("args"),
			slice(
				calls("slices.Grow", id("args"), calls("len", id("ids"))),
				nil,
				op(id("start"), "+", calls("len", id("ids"))),
				nil,
			),
		),
		branch(
			define("integers, ok", assert(calls("any", id("ids")), typ("[]int64"))),
			id("ok"),
			stmts(
				define(
					"usesStaticBox",
					inline(closure(
						"func(id int64) bool",
						ret(op(op(id("id"), ">=", num("0")), "&&", op(id("id"), "<=", sel("math.MaxUint8")))),
					)),
				),
				local(single("const", value("pairSize", nil, num("2")))),
				loop(
					nil,
					op(op(calls("len", id("ids")), "%", id("sglBulkBlockSize")), ">=", id("pairSize")),
					nil,
					define("end", op(calls("len", id("ids")), "-", id("pairSize"))),
					define("pair", call(typ("[pairSize]int64"), slice(id("integers"), id("end"), nil, nil))),
					when(
						calls("slices.ContainsFunc", slice(id("pair"), nil, nil, nil), id("usesStaticBox")),
						jump("break", ""),
					),
					do(
						calls(
							"sglBulkOwned",
							id("args"),
							op(id("start"), "+", id("end")),
							num("1"),
							calls("reflect.ValueOf", id("pair")),
						),
					),
					set(id("ids"), slice(id("ids"), nil, id("end"), nil)),
				),
				local(single("const", value("size", nil, id("sglBulkInt64BlockSize")))),
				loop(
					nil,
					op(calls("len", id("ids")), ">=", id("size")),
					nil,
					define("page", slice(id("integers"), nil, id("size"), nil)),
					when(calls("slices.ContainsFunc", id("page"), id("usesStaticBox")), jump("break", "")),
					do(
						calls(
							"sglBulkOwned",
							id("args"),
							id("start"),
							num("1"),
							calls("reflect.ValueOf", call(typ("[size]int64"), id("page"))),
						),
					),
					assign(exprs(id("start")), "+=", id("size")),
					set(id("integers"), slice(id("integers"), id("size"), nil, nil)),
					set(id("ids"), slice(id("ids"), id("size"), nil, nil)),
				),
			),
			nil,
		),
		do(
			calls(
				"sglBulkColumn",
				id("args"),
				id("ids"),
				id("start"),
				num("1"),
				inline(closure("func(id T) T", ret(id("id")))),
			),
		),
		ret(id("args")),
	)
}
