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

// helpersConvertStringsTemplate generates
// internal/gogen/helpers/source/convert_strings.go.
var helpersConvertStringsTemplate = Template{
	Declarations: helpersConvertStringsDeclarations,
	Path:         "internal/gogen/helpers/source/convert_strings.go",
	Package:      "source",
	Imports:      nil,
	Ignored:      false,
}

// helpersConvertStringsDeclarations builds the declarations of convert_strings.go.
//
// Returns []ast.Decl which holds them in source order.
func helpersConvertStringsDeclarations() []ast.Decl {
	return []ast.Decl{
		helpersConvertStringsSglConvertStrings(),
		helpersConvertStringsSglConvertStringPointers(),
		helpersConvertStringsSglConvertStringMap(),
		helpersConvertStringsSglDereference(),
	}
}

// helpersConvertStringsSglConvertStrings builds the sglConvertStrings declaration.
//
// Returns ast.Decl which declares it.
func helpersConvertStringsSglConvertStrings() ast.Decl {
	return directed(
		function(
			"sglConvertStrings",
			"func[To, From ~string](values []From) []To",
			when(op(id("values"), "==", id("nil")), ret(id("nil"))),
			define("converted", calls("make", typ("[]To"), calls("len", id("values")))),
			each(
				id("index"),
				id("value"),
				":=",
				id("values"),
				set(index(id("converted"), id("index")), calls("To", id("value"))),
			),
			ret(id("converted")),
		),
		"when slice",
	)
}

// helpersConvertStringsSglConvertStringPointers builds the sglConvertStringPointers
// declaration.
//
// Returns ast.Decl which declares it.
func helpersConvertStringsSglConvertStringPointers() ast.Decl {
	return directed(
		function(
			"sglConvertStringPointers",
			"func[To, From ~string](values []*From) []*To",
			when(op(id("values"), "==", id("nil")), ret(id("nil"))),
			define("converted", calls("make", typ("[]*To"), calls("len", id("values")))),
			each(
				id("index"),
				id("value"),
				":=",
				id("values"),
				when(
					op(id("value"), "!=", id("nil")),
					define("copied", calls("To", star(id("value")))),
					set(index(id("converted"), id("index")), un("&", id("copied"))),
				),
			),
			ret(id("converted")),
		),
		"when pointers",
	)
}

// helpersConvertStringsSglConvertStringMap builds the sglConvertStringMap declaration.
//
// Returns ast.Decl which declares it.
func helpersConvertStringsSglConvertStringMap() ast.Decl {
	return directed(
		function(
			"sglConvertStringMap",
			"func[To ~string, Key comparable, From ~string](values map[Key]From) map[Key]To",
			when(op(id("values"), "==", id("nil")), ret(id("nil"))),
			define("converted", calls("make", typ("map[Key]To"), calls("len", id("values")))),
			each(
				id("key"),
				id("value"),
				":=",
				id("values"),
				set(index(id("converted"), id("key")), calls("To", id("value"))),
			),
			ret(id("converted")),
		),
		"when map",
	)
}

// helpersConvertStringsSglDereference builds the sglDereference declaration.
//
// Returns ast.Decl which declares it.
func helpersConvertStringsSglDereference() ast.Decl {
	return directed(
		function(
			"sglDereference",
			"func[T any](value *T) T",
			when(
				op(id("value"), "==", id("nil")),
				local(single("var", value("zero", id("T")))),
				ret(id("zero")),
			),
			ret(star(id("value"))),
		),
		"when dereference",
	)
}
