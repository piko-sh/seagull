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

// helpersSortableTemplate generates internal/gogen/helpers/source/sortable.go.
var helpersSortableTemplate = Template{
	Declarations: helpersSortableDeclarations,
	Path:         "internal/gogen/helpers/source/sortable.go",
	Package:      "source",
	Imports:      nil,
	Ignored:      false,
}

// helpersSortableDeclarations builds the declarations of sortable.go.
//
// Returns []ast.Decl which holds them in source order.
func helpersSortableDeclarations() []ast.Decl {
	return []ast.Decl{
		helpersSortableOrderDirection(),
		helpersSortableOrderAsc(),
	}
}

// helpersSortableOrderDirection builds the OrderDirection declaration.
//
// Returns ast.Decl which declares it.
func helpersSortableOrderDirection() ast.Decl {
	return single("type", named("OrderDirection", "", id("string")))
}

// helpersSortableOrderAsc builds the OrderAsc const group declaration.
//
// Returns ast.Decl which declares it.
func helpersSortableOrderAsc() ast.Decl {
	return group(
		"const",
		value("OrderAsc", id("OrderDirection"), str("ASC")),
		value("OrderDesc", id("OrderDirection"), str("DESC")),
	)
}
