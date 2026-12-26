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

package gotypes

import (
	"testing"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/gomodel"
	"seagull.sh/seagull/internal/sqlmodel"
)

func TestReusableScanDestinationsFollowTheSelectedMapping(t *testing.T) {
	t.Parallel()
	json := sqlmodel.SQLType{Category: sqlmodel.TypeCategoryJSON}
	text := sqlmodel.SQLType{Category: sqlmodel.TypeCategoryText}
	binary := sqlmodel.SQLType{Category: sqlmodel.TypeCategoryBinary}
	array := func(e *sqlmodel.SQLType) sqlmodel.SQLType {
		return sqlmodel.SQLType{Category: sqlmodel.TypeCategoryArray, ElementType: e}
	}
	var natural MappingTable
	for _, value := range []sqlmodel.SQLType{json, text, binary, array(&text), {Category: sqlmodel.TypeCategoryUUID}, {Category: sqlmodel.TypeCategoryMap, KeyType: &text, ElementType: &json}} {
		require.True(t, natural.ReusableScanDestination(value, false))
		require.True(t, natural.ReusableScanDestination(value, true))
	}
	for _, value := range []sqlmodel.SQLType{array(&binary), array(&sqlmodel.SQLType{Category: sqlmodel.TypeCategoryInteger, Width: 8, Unsigned: true}), {Category: sqlmodel.TypeCategoryUnknown}, {Category: sqlmodel.TypeCategoryStruct}} {
		require.False(t, natural.ReusableScanDestination(value, false))
	}
	configured := MappingTable{Slots: gomodel.TypeSlots{JSON: gomodel.TypeSlot{NotNull: gomodel.GoType{Name: "Document"}}}}
	require.False(t, configured.ReusableScanDestination(json, false))
	require.False(t, configured.ReusableScanDestination(array(&json), false))
	configured.Mappings = []Mapping{{SQLCategory: sqlmodel.TypeCategoryText, NotNull: gomodel.GoType{Name: "Tagged"}}}
	require.False(t, configured.ReusableScanDestination(array(&text), false))
	borrowing := MappingTable{Mappings: []Mapping{{
		SQLCategory: sqlmodel.TypeCategoryBinary,
		NotNull:     gomodel.GoType{Package: "database/sql", Name: "RawBytes"},
	}}}
	require.False(t, borrowing.ReusableScanDestination(binary, false))
}

func TestReusableEnumScanDestinationUsesItsDeclaredName(t *testing.T) {
	t.Parallel()
	namer := namerOf(map[string]string{"mood": "Mood"})
	custom := MappingTable{
		Namer: namer,
		Slots: gomodel.TypeSlots{Enum: gomodel.TypeSlot{
			NotNull:  gomodel.GoType{Name: "Mood"},
			Nullable: gomodel.GoType{Name: "NullableMood"},
		}},
	}
	tests := []struct {
		name     string
		table    *MappingTable
		nullable bool
		reusable bool
	}{
		{name: "named enum", table: &MappingTable{Namer: namer}, reusable: true},
		{name: "nullable named enum", table: &MappingTable{Namer: namer}, nullable: true, reusable: true},
		{name: "slot matches the required type", table: &custom, reusable: true},
		{name: "slot changes the nullable type", table: &custom, nullable: true},
		{name: "default enum", table: nil, nullable: true, reusable: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.reusable, tc.table.ReusableScanDestination(moodType(), tc.nullable))
		})
	}
}

func TestReusableTextScanDestinationAllocatesNothing(t *testing.T) {
	table := MappingTable{}
	value := sqlmodel.NewSQLType(sqlmodel.TypeCategoryText, "text")
	allocations := testing.AllocsPerRun(100, func() {
		_ = table.ReusableScanDestination(value, false)
	})
	require.Zero(t, allocations)
}
