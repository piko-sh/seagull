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

// helpersQueryNamesTemplate generates internal/gogen/helpers/source/query_names.go.
var helpersQueryNamesTemplate = Template{
	Declarations: helpersQueryNamesDeclarations,
	Path:         "internal/gogen/helpers/source/query_names.go",
	Package:      "source",
	Imports: []string{
		"strings",
	},
	Ignored: false,
}

// helpersQueryNamesDeclarations builds the declarations of query_names.go.
//
// Returns []ast.Decl which holds them in source order.
func helpersQueryNamesDeclarations() []ast.Decl {
	return []ast.Decl{
		helpersQueryNamesQueryNamePrefixed(),
		helpersQueryNamesQueryNameMap(),
		helpersQueryNamesQueryNamePrefixes(),
		helpersQueryNamesQueryNamePrefixNames(),
		helpersQueryNamesQueryName(),
	}
}

// helpersQueryNamesQueryNamePrefixed builds the queryNamePrefixed declaration.
//
// Returns ast.Decl which declares it.
func helpersQueryNamesQueryNamePrefixed() ast.Decl {
	return directed(single("const", value("queryNamePrefixed", nil, id("true"))), "inline prefixed")
}

// helpersQueryNamesQueryNameMap builds the queryNameMap declaration.
//
// Returns ast.Decl which declares it.
func helpersQueryNamesQueryNameMap() ast.Decl {
	return directed(
		single("var", value("queryNameMap", nil, composite(typ("map[string]string")))),
		"data names",
	)
}

// helpersQueryNamesQueryNamePrefixes builds the queryNamePrefixes declaration.
//
// Returns ast.Decl which declares it.
func helpersQueryNamesQueryNamePrefixes() ast.Decl {
	return directed(
		single("var", value("queryNamePrefixes", nil, composite(typ("[]string")))),
		"when prefixed",
		"data prefixes",
	)
}

// helpersQueryNamesQueryNamePrefixNames builds the queryNamePrefixNames declaration.
//
// Returns ast.Decl which declares it.
func helpersQueryNamesQueryNamePrefixNames() ast.Decl {
	return directed(
		single("var", value("queryNamePrefixNames", nil, composite(typ("[]string")))),
		"when prefixed",
		"data prefixNames",
	)
}

// helpersQueryNamesQueryName builds the QueryName declaration.
//
// Returns ast.Decl which declares it.
func helpersQueryNamesQueryName() ast.Decl {
	return function(
		"QueryName",
		"func(query string) string",
		when(un("!", id("queryNamePrefixed")), ret(index(id("queryNameMap"), id("query")))),
		branch(
			define("name, ok", index(id("queryNameMap"), id("query"))),
			id("ok"),
			stmts(ret(id("name"))),
			nil,
		),
		each(
			id("index"),
			id("prefix"),
			":=",
			id("queryNamePrefixes"),
			when(
				calls("strings.HasPrefix", id("query"), id("prefix")),
				ret(index(id("queryNamePrefixNames"), id("index"))),
			),
		),
		ret(str("")),
	)
}
