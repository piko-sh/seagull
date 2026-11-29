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

package resolve_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/resolve"
	"seagull.sh/seagull/internal/sqlmodel"
)

func TestDeclaredType(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		catalogue *ast.TypeCatalogue
		spelling  string
		want      sqlmodel.SQLType
	}{
		{
			name: "resolves known type from catalogue",
			catalogue: &ast.TypeCatalogue{
				Types: map[string]sqlmodel.SQLType{
					"citext": {Category: sqlmodel.TypeCategoryText, EngineName: "citext"},
				},
			},
			spelling: "citext",
			want:     sqlmodel.SQLType{Category: sqlmodel.TypeCategoryText, EngineName: "citext"},
		},
		{
			name: "case-folds to lower when looking up catalogue",
			catalogue: &ast.TypeCatalogue{
				Types: map[string]sqlmodel.SQLType{
					"citext": {Category: sqlmodel.TypeCategoryText, EngineName: "citext"},
				},
			},
			spelling: "CITEXT",
			want:     sqlmodel.SQLType{Category: sqlmodel.TypeCategoryText, EngineName: "citext"},
		},
		{
			name: "unknown type name falls back to unknown category",
			catalogue: &ast.TypeCatalogue{
				Types: map[string]sqlmodel.SQLType{},
			},
			spelling: "mystery",
			want:     sqlmodel.SQLType{Category: sqlmodel.TypeCategoryUnknown, EngineName: "mystery"},
		},
		{
			name:      "nil catalogue falls back to unknown category",
			catalogue: nil,
			spelling:  "anything",
			want:      sqlmodel.SQLType{Category: sqlmodel.TypeCategoryUnknown, EngineName: "anything"},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			got := resolve.DeclaredType(testCase.catalogue, nil, testCase.spelling)
			assert.Equal(t, testCase.want, got)
		})
	}
}

func TestDeclaredType_CapsArrayDepth(t *testing.T) {
	t.Parallel()

	got := resolve.DeclaredType(nil, nil, "text[][][][][][][][]")

	wraps := 0
	current := got
	for current.Category == sqlmodel.TypeCategoryArray && current.ElementType != nil {
		wraps++
		current = *current.ElementType
	}

	assert.LessOrEqual(t, wraps, sqlmodel.MaxArrayDimensions, "array wraps must not exceed cap")
}
