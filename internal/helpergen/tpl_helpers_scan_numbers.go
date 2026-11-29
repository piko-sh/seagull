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

// helpersScanNumbersTemplate generates internal/gogen/helpers/source/scan_numbers.go.
var helpersScanNumbersTemplate = Template{
	Declarations: helpersScanNumbersDeclarations,
	Path:         "internal/gogen/helpers/source/scan_numbers.go",
	Package:      "source",
	Imports: []string{
		"database/sql",
		"fmt",
	},
	Ignored: false,
}

// helpersScanNumbersDeclarations builds the declarations of scan_numbers.go.
//
// Returns []ast.Decl which holds them in source order.
func helpersScanNumbersDeclarations() []ast.Decl {
	return []ast.Decl{
		helpersScanNumbersSglNarrowNumber(),
		helpersScanNumbersSglNumberScanner(),
		helpersScanNumbersSglScanNumber(),
		helpersScanNumbersSglNumberScannerScan(),
	}
}

// helpersScanNumbersSglNarrowNumber builds the sglNarrowNumber declaration.
//
// Returns ast.Decl which declares it.
func helpersScanNumbersSglNarrowNumber() ast.Decl {
	return single(
		"type",
		named(
			"sglNarrowNumber",
			"",
			iface(field("", typ("~int | ~int8 | ~int16 | ~int32 | ~uint8 | ~uint16 | ~uint32 | ~float32"))),
		),
	)
}

// helpersScanNumbersSglNumberScanner builds the sglNumberScanner declaration.
//
// Returns ast.Decl which declares it.
func helpersScanNumbersSglNumberScanner() ast.Decl {
	return single(
		"type",
		named("sglNumberScanner", "T sglNarrowNumber", structure(field("target", typ("*T")))),
	)
}

// helpersScanNumbersSglScanNumber builds the sglScanNumber declaration.
//
// Returns ast.Decl which declares it.
func helpersScanNumbersSglScanNumber() ast.Decl {
	return function(
		"sglScanNumber",
		"func[T sglNarrowNumber](target *T) sglNumberScanner[T]",
		ret(composite(typ("sglNumberScanner[T]"), kv(id("target"), id("target")))),
	)
}

// helpersScanNumbersSglNumberScannerScan builds the sglNumberScanner.Scan declaration.
//
// Returns ast.Decl which declares it.
func helpersScanNumbersSglNumberScannerScan() ast.Decl {
	return method(
		"scanner sglNumberScanner[T]",
		"Scan",
		"func(source any) error",
		chooseType(
			nil,
			define("value", assert(id("source"), nil)),
			match(exprs(id("T")), set(star(sel("scanner.target")), id("value")), ret(id("nil"))),
			match(
				exprs(id("int64")),
				branch(
					define("converted", calls("T", id("value"))),
					op(calls("int64", id("converted")), "==", id("value")),
					stmts(set(star(sel("scanner.target")), id("converted")), ret(id("nil"))),
					nil,
				),
			),
			match(
				exprs(id("float64")),
				branch(
					define("converted", calls("T", id("value"))),
					op(calls("float64", id("converted")), "==", id("value")),
					stmts(set(star(sel("scanner.target")), id("converted")), ret(id("nil"))),
					nil,
				),
			),
		),
		local(single("var", value("read", typ("sql.Null[T]")))),
		branch(
			define("err", calls("read.Scan", id("source"))),
			op(id("err"), "!=", id("nil")),
			stmts(ret(id("err"))),
			nil,
		),
		when(
			un("!", sel("read.Valid")),
			ret(calls("fmt.Errorf", str("sgl: cannot read NULL into %T"), star(sel("scanner.target")))),
		),
		set(star(sel("scanner.target")), sel("read.V")),
		ret(id("nil")),
	)
}
