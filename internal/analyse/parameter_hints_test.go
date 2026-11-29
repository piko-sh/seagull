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

package analyse

import (
	"testing"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/directive"
	"seagull.sh/seagull/internal/sqlmodel"
)

func TestParameterHintsPreserveDeclarationValues(t *testing.T) {
	t.Parallel()

	require.Nil(t, parameterHints(nil))
	require.NotNil(t, parameterHints([]*directive.ParameterDirective{}))
	declarations := []*directive.ParameterDirective{
		{
			Number: 3, Name: "Buyer", Anchor: "Customer", DirectiveName: "param", Kind: sqlmodel.ParameterDirectiveParam,
			TypeHint: new("DomainName"), Nullable: new(false), NonNullElements: new(false), IsSlice: true,
		},
		{Kind: sqlmodel.ParameterDirectiveSortable, Name: "by", Columns: []string{"Label", "id"}},
		{Number: 1, Name: "page", DefaultValue: new(0), MaxValue: new(42), IsOptional: true},
	}
	hints := parameterHints(declarations)
	require.Len(t, hints, 3)
	first, sorter, last := hints[0], hints[1], hints[2]
	require.Equal(t, 3, first.Number)
	require.Equal(t, "Buyer", first.Name)
	require.Equal(t, "Customer", first.Anchor)
	require.Equal(t, "param", first.LookupName)
	require.Equal(t, new("DomainName"), first.TypeHint)
	require.Equal(t, new(false), first.Nullable)
	require.Equal(t, new(false), first.NonNullElements)
	require.True(t, first.IsSlice)
	require.Equal(t, sqlmodel.ParameterDirectiveSortable, sorter.Kind)
	require.Equal(t, []string{"Label", "id"}, sorter.Columns)
	require.Nil(t, sorter.Nullable)
	require.Nil(t, sorter.DefaultValue)
	require.Equal(t, 1, last.Number)
	require.Equal(t, new(0), last.DefaultValue)
	require.Equal(t, new(42), last.MaxValue)
	require.True(t, last.IsOptional)
}
