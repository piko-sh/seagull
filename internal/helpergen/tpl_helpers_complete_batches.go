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

// helpersCompleteBatchesTemplate generates
// internal/gogen/helpers/source/complete_batches.go.
var helpersCompleteBatchesTemplate = Template{
	Declarations: helpersCompleteBatchesDeclarations,
	Path:         "internal/gogen/helpers/source/complete_batches.go",
	Package:      "source",
	Imports: []string{
		"errors",
		"fmt",
	},
	Ignored: false,
}

// helpersCompleteBatchesDeclarations builds the declarations of complete_batches.go.
//
// Returns []ast.Decl which holds them in source order.
func helpersCompleteBatchesDeclarations() []ast.Decl {
	return []ast.Decl{
		helpersCompleteBatchesErrSglIncompleteBatch(),
		helpersCompleteBatchesSglCompleteBatch(),
	}
}

// helpersCompleteBatchesErrSglIncompleteBatch builds the ErrSglIncompleteBatch
// declaration.
//
// Returns ast.Decl which declares it.
func helpersCompleteBatchesErrSglIncompleteBatch() ast.Decl {
	return single(
		"var",
		value("ErrSglIncompleteBatch", nil, calls("errors.New", str("sgl: the batch did not write every row"))),
	)
}

// helpersCompleteBatchesSglCompleteBatch builds the sglCompleteBatch declaration.
//
// Returns ast.Decl which declares it.
func helpersCompleteBatchesSglCompleteBatch() ast.Decl {
	return function(
		"sglCompleteBatch",
		"func(written int64, rows int) error",
		when(op(id("written"), "==", calls("int64", id("rows"))), ret(id("nil"))),
		ret(
			calls(
				"fmt.Errorf",
				str("sgl: the database wrote %d of %d rows: %w"),
				id("written"),
				id("rows"),
				id("ErrSglIncompleteBatch"),
			),
		),
	)
}
