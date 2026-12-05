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

// helpersScanTextTemplate generates internal/gogen/helpers/source/scan_text.go.
var helpersScanTextTemplate = Template{
	Declarations: helpersScanTextDeclarations,
	Path:         "internal/gogen/helpers/source/scan_text.go",
	Package:      "source",
	Imports: []string{
		"database/sql",
		"errors",
	},
	Ignored: false,
}

// helpersScanTextDeclarations builds the declarations of scan_text.go.
//
// Returns []ast.Decl which holds them in source order.
func helpersScanTextDeclarations() []ast.Decl {
	return []ast.Decl{
		helpersScanTextSglParentText(),
		helpersScanTextSglParentTextScan(),
	}
}

// helpersScanTextSglParentText builds the sglParentText declaration.
//
// Returns ast.Decl which declares it.
func helpersScanTextSglParentText() ast.Decl {
	return single("type", named("sglParentText", "", id("string")))
}

// helpersScanTextSglParentTextScan builds the sglParentText.Scan declaration.
//
// Returns ast.Decl which declares it.
func helpersScanTextSglParentTextScan() ast.Decl {
	return method(
		"last *sglParentText",
		"Scan",
		"func(source any) error",
		chooseType(
			nil,
			define("value", assert(id("source"), nil)),
			match(
				exprs(typ("[]byte")),
				when(
					op(calls("string", star(id("last"))), "!=", calls("string", id("value"))),
					set(star(id("last")), calls("sglParentText", id("value"))),
				),
			),
			match(exprs(id("string")), set(star(id("last")), calls("sglParentText", id("value")))),
			match(
				exprs(id("nil")),
				ret(calls("errors.New", str("converting NULL to string is unsupported"))),
			),
			match(
				nil,
				local(single("var", value("text", typ("sql.NullString")))),
				branch(
					define("err", calls("text.Scan", id("source"))),
					op(id("err"), "!=", id("nil")),
					stmts(ret(id("err"))),
					nil,
				),
				set(star(id("last")), calls("sglParentText", sel("text.String"))),
			),
		),
		ret(id("nil")),
	)
}
