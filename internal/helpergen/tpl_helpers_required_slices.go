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

// helpersRequiredSlicesTemplate generates
// internal/gogen/helpers/source/required_slices.go.
var helpersRequiredSlicesTemplate = Template{
	Declarations: helpersRequiredSlicesDeclarations,
	Path:         "internal/gogen/helpers/source/required_slices.go",
	Package:      "source",
	Imports:      nil,
	Ignored:      false,
}

// helpersRequiredSlicesDeclarations builds the declarations of required_slices.go.
//
// Returns []ast.Decl which holds them in source order.
func helpersRequiredSlicesDeclarations() []ast.Decl {
	return []ast.Decl{
		helpersRequiredSlicesSglNonNil(),
	}
}

// helpersRequiredSlicesSglNonNil builds the sglNonNil declaration.
//
// Returns ast.Decl which declares it.
func helpersRequiredSlicesSglNonNil() ast.Decl {
	return function(
		"sglNonNil",
		"func[T any](values []T) []T",
		when(op(id("values"), "==", id("nil")), ret(composite(typ("[]T")))),
		ret(id("values")),
	)
}
