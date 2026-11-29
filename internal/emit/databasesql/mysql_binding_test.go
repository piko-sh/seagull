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

package databasesql

import (
	"github.com/stretchr/testify/require"
	"seagull.sh/seagull/internal/gogen"
	"seagull.sh/seagull/internal/gomodel"
	"seagull.sh/seagull/internal/gotypes"
	"seagull.sh/seagull/internal/sqlmodel"
	"testing"
)

func TestMySQLScalarBindingsKeepUnsignedOptionalAndCustomValues(t *testing.T) {
	t.Parallel()
	mappings := defaultMappings()
	integer := sqlmodel.NewSQLType(sqlmodel.TypeCategoryInteger, "smallint")
	unsigned := sqlmodel.NewSQLType(sqlmodel.TypeCategoryInteger, "bigint unsigned")
	floating := sqlmodel.NewSQLType(sqlmodel.TypeCategoryFloat, "float")
	declaration := &sqlmodel.TypeDeclaration{Text: "ledger.Amount"}
	mappings.Destinations = make(gomodel.Destinations)
	mappings.Set(declaration, &integer, &gomodel.GoType{Package: "example.com/ledger", Name: "Amount"})
	mappings.Mappings = append(mappings.Mappings,
		gotypes.Mapping{SQLCategory: unsigned.Category, SQLName: "bigint unsigned", NotNull: gomodel.GoType{Name: "uint64"}},
		gotypes.Mapping{SQLCategory: floating.Category, SQLName: "float", NotNull: gomodel.GoType{Name: "float32"}})
	rules := mysqlScalarBinds(mappings)
	for _, tc := range []struct {
		name      string
		parameter sqlmodel.QueryParameter
		site      gogen.BindSite
		want      string
	}{
		{name: "signed", parameter: sqlmodel.QueryParameter{SQLType: integer}, site: gogen.BindValue, want: "int64"},
		{name: "positional", parameter: sqlmodel.QueryParameter{SQLType: integer}, site: gogen.BindPositional, want: "int64"},
		{name: "element", parameter: sqlmodel.QueryParameter{SQLType: floating, IsSlice: true}, site: gogen.BindElement, want: "float64"},
		{name: "whole list", parameter: sqlmodel.QueryParameter{SQLType: floating, IsSlice: true}, site: gogen.BindValue},
		{name: "unsigned", parameter: sqlmodel.QueryParameter{SQLType: unsigned}, site: gogen.BindValue},
		{name: "optional", parameter: sqlmodel.QueryParameter{SQLType: integer, IsOptional: true}, site: gogen.BindValue},
		{name: "nullable", parameter: sqlmodel.QueryParameter{SQLType: integer, Nullable: true}, site: gogen.BindValue},
		{name: "driver valuer", parameter: sqlmodel.QueryParameter{SQLType: integer, Declaration: declaration}, site: gogen.BindValue},
		{name: "pagination", parameter: sqlmodel.QueryParameter{Context: sqlmodel.ParameterContextLimit}, site: gogen.BindValue, want: "int64"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rule := rules.Choose(tc.site, &tc.parameter)
			if tc.want == "" {
				require.Nil(t, rule)
				return
			}
			require.NotNil(t, rule)
			require.Equal(t, tc.want, rule.Name)
		})
	}
	require.Empty(t, mysqlScalarBinds(nil))
}
