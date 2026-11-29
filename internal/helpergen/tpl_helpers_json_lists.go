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

// helpersJSONListsTemplate generates internal/gogen/helpers/source/json_lists.go.
var helpersJSONListsTemplate = Template{
	Declarations: helpersJSONListsDeclarations,
	Path:         "internal/gogen/helpers/source/json_lists.go",
	Package:      "source",
	Imports: []string{
		"strconv",
		"strings",
	},
	Ignored: false,
}

// helpersJSONListsDeclarations builds the declarations of json_lists.go.
//
// Returns []ast.Decl which holds them in source order.
func helpersJSONListsDeclarations() []ast.Decl {
	return []ast.Decl{
		helpersJSONListsSglJSONList(),
		helpersJSONListsSglJSONIntegers(),
	}
}

// helpersJSONListsSglJSONList builds the sglJSONList declaration.
//
// Returns ast.Decl which declares it.
func helpersJSONListsSglJSONList() ast.Decl {
	return function(
		"sglJSONList",
		"func[E int | int8 | int16 | int32 | int64 | bool](values []E) string",
		when(op(calls("len", id("values")), "==", num("0")), ret(str("[]"))),
		branch(
			define("flags, ok", assert(calls("any", id("values")), typ("[]bool"))),
			id("ok"),
			stmts(
				local(single("var", value("list", typ("strings.Builder")))),
				do(
					calls(
						"list.Grow",
						op(op(calls("len", id("values")), "*", calls("len", str("false,"))), "+", num("1")),
					),
				),
				do(calls("list.WriteByte", char("'['"))),
				each(
					id("index"),
					id("flag"),
					":=",
					id("flags"),
					when(op(id("index"), "!=", num("0")), do(calls("list.WriteByte", char("','")))),
					do(calls("list.WriteString", calls("strconv.FormatBool", id("flag")))),
				),
				do(calls("list.WriteByte", char("']'"))),
				ret(calls("list.String")),
			),
			nil,
		),
		chooseType(
			nil,
			define("ints", assert(calls("any", id("values")), nil)),
			match(exprs(typ("[]int")), ret(calls("sglJSONIntegers", id("ints")))),
			match(exprs(typ("[]int8")), ret(calls("sglJSONIntegers", id("ints")))),
			match(exprs(typ("[]int16")), ret(calls("sglJSONIntegers", id("ints")))),
			match(exprs(typ("[]int32")), ret(calls("sglJSONIntegers", id("ints")))),
			match(exprs(typ("[]int64")), ret(calls("sglJSONIntegers", id("ints")))),
			match(nil, do(calls("panic", str("unreachable JSON list element type")))),
		),
	)
}

// helpersJSONListsSglJSONIntegers builds the sglJSONIntegers declaration.
//
// Returns ast.Decl which declares it.
func helpersJSONListsSglJSONIntegers() ast.Decl {
	return function(
		"sglJSONIntegers",
		"func[E int | int8 | int16 | int32 | int64](values []E) string",
		local(single("var", value("list", typ("strings.Builder")))),
		local(single("const", value("smallIntegerWidth, base", nil, num("3"), num("10")))),
		do(
			calls(
				"list.Grow",
				op(op(calls("len", id("values")), "*", id("smallIntegerWidth")), "+", num("2")),
			),
		),
		do(calls("list.WriteByte", char("'['"))),
		local(single("var", value("digits", typ("[len(\"-9223372036854775808\")]byte")))),
		each(
			id("index"),
			id("value"),
			":=",
			id("values"),
			when(op(id("index"), "!=", num("0")), do(calls("list.WriteByte", char("','")))),
			do(
				calls(
					"list.Write",
					calls(
						"strconv.AppendInt",
						slice(id("digits"), nil, num("0"), nil),
						calls("int64", id("value")),
						id("base"),
					),
				),
			),
		),
		do(calls("list.WriteByte", char("']'"))),
		ret(calls("list.String")),
	)
}
