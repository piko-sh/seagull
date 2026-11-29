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

package sqlmodel

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRelationTypeColumnsFollowCurrentRelationFields(t *testing.T) {
	t.Parallel()
	schema := &Schema{
		Tables: map[string]*Table{"origin": {Name: "origin", Columns: []Column{{Name: "table_field"}}}},
		Views: map[string]*View{
			"projection": {Name: "projection", Kind: ViewOrdinary, Columns: []Column{{Name: "view_field"}}},
			"snapshot":   {Name: "snapshot", Kind: ViewMaterialized, Columns: []Column{{Name: "stored_field"}}},
		},
	}
	for _, tc := range []struct {
		key   string
		kinds RowTypeRelations
		want  string
	}{
		{"origin", TableRowType, "table_field"},
		{"projection", ViewRowType, "view_field"},
		{"snapshot", MaterializedViewRowType, "stored_field"},
		{"origin", ViewRowType, ""},
		{"projection", TableRowType, ""},
		{"snapshot", ViewRowType, ""},
		{"absent", TableRowType | ViewRowType | MaterializedViewRowType, ""},
	} {
		cols, ok := tc.kinds.Columns(schema, tc.key)
		require.Equal(t, tc.want != "", ok, tc.key)
		if ok {
			require.Equal(t, tc.want, cols[0].Name)
		}
	}
	schema.Tables["origin"].Columns[0].Name = "renamed"
	cols, ok := TableRowType.Columns(schema, "origin")
	require.True(t, ok)
	require.Equal(t, "renamed", cols[0].Name)
}

func TestRowTypeLookupUsesTheFirstVisibleRepresentedRelation(t *testing.T) {
	t.Parallel()
	kinds := TableRowType | ViewRowType
	catalogue := &Catalogue{
		Schemas: map[string]*Schema{
			"early": {Name: "early", Tables: map[string]*Table{"item": {Name: "item"}}},
			"late":  {Name: "late", Enums: map[string]*Enum{"item": {Name: "item"}}, Domains: map[string]*Domain{"shadow": {Name: "shadow"}}},
			"off":   {Name: "off", Views: map[string]*View{"other": {Name: "other"}}},
		},
		SearchPath: []string{"early", "late"},
	}
	early := catalogue.Schemas["early"]
	early.Views = map[string]*View{"shadow": {Name: "shadow"}}
	for _, tc := range []struct {
		name, wantSchema string
		category         SQLTypeCategory
	}{
		{"item", "early", TypeCategoryComposite},
		{"late.item", "late", TypeCategoryEnum},
		{"off.other", "off", TypeCategoryComposite},
		{"other", "", TypeCategoryUnknown},
	} {
		resolved := kinds.ResolveNamedType(catalogue, NewSQLType(TypeCategoryUnknown, tc.name))
		require.Equal(t, tc.category, resolved.Category, tc.name)
		require.Equal(t, tc.wantSchema, resolved.Schema, tc.name)
	}
	require.Nil(t, kinds.LookupDomain(catalogue, "", "shadow"))
}
