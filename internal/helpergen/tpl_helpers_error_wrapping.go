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

// helpersErrorWrappingTemplate generates internal/gogen/helpers/source/error_wrapping.go.
var helpersErrorWrappingTemplate = Template{
	Declarations: helpersErrorWrappingDeclarations,
	Path:         "internal/gogen/helpers/source/error_wrapping.go",
	Package:      "source",
	Imports: []string{
		"fmt",
	},
	Ignored: false,
}

// helpersErrorWrappingDeclarations builds the declarations of error_wrapping.go.
//
// Returns []ast.Decl which holds them in source order.
func helpersErrorWrappingDeclarations() []ast.Decl {
	return []ast.Decl{
		helpersErrorWrappingSglWrapError(),
		helpersErrorWrappingSglWrapResult(),
	}
}

// helpersErrorWrappingSglWrapError builds the sglWrapError declaration.
//
// Returns ast.Decl which declares it.
func helpersErrorWrappingSglWrapError() ast.Decl {
	return function(
		"sglWrapError",
		"func(label string, err error) error",
		when(op(id("err"), "==", id("nil")), ret(id("nil"))),
		ret(calls("fmt.Errorf", str("%s: %w"), id("label"), id("err"))),
	)
}

// helpersErrorWrappingSglWrapResult builds the sglWrapResult declaration.
//
// Returns ast.Decl which declares it.
func helpersErrorWrappingSglWrapResult() ast.Decl {
	return function(
		"sglWrapResult",
		"func[T any](label string) func(T, error) (T, error)",
		ret(
			closure(
				"func(value T, err error) (T, error)",
				ret(id("value"), calls("sglWrapError", id("label"), id("err"))),
			),
		),
	)
}
