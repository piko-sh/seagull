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

// chvaluesClickhouseColumnsTemplate generates
// internal/emit/internal/chvalues/source/clickhouse_columns.go.
var chvaluesClickhouseColumnsTemplate = Template{
	Declarations: chvaluesClickhouseColumnsDeclarations,
	Path:         "internal/emit/internal/chvalues/source/clickhouse_columns.go",
	Package:      "source",
	Imports:      nil,
	Ignored:      false,
}

// chvaluesClickhouseColumnsDeclarations builds the declarations of clickhouse_columns.go.
//
// Returns []ast.Decl which holds them in source order.
func chvaluesClickhouseColumnsDeclarations() []ast.Decl {
	return []ast.Decl{
		chvaluesClickhouseColumnsSglAppendNativeColumn(),
	}
}

// chvaluesClickhouseColumnsSglAppendNativeColumn builds the sglAppendNativeColumn
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseColumnsSglAppendNativeColumn() ast.Decl {
	return function(
		"sglAppendNativeColumn",
		"func[Row, Value any](column interface{ Append(any) error }, rows []Row, field func(*Row) Value) error",
		define("values", calls("make", typ("[]Value"), calls("len", id("rows")))),
		each(
			id("index"),
			nil,
			":=",
			id("rows"),
			set(index(id("values"), id("index")), calls("field", un("&", index(id("rows"), id("index"))))),
		),
		ret(calls("column.Append", id("values"))),
	)
}
