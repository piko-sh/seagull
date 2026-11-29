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

package gogen

import "seagull.sh/seagull/internal/testkit/emitfixture"

import (
	"go/token"
	"go/types"
	"reflect"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"piko.sh/goastutil"

	"seagull.sh/seagull/internal/emit/emitkit"
	"seagull.sh/seagull/internal/gomodel"
	"seagull.sh/seagull/internal/gotypes"
	"seagull.sh/seagull/internal/sqlmodel"
)

func overrideReader(reading ColumnReading, reads bool) Capabilities {
	capabilities := fixedReader(reading)
	capabilities.Override = &OverrideReading{
		Reads:   func(gomodel.GoType, sqlmodel.SQLType) bool { return reads },
		Adapter: func(sqlmodel.SQLType) string { return "sglScanOverride" },
	}
	return capabilities
}

func TestOverrideChosenTellsTheUsersGoTypesFromTheGenerators(t *testing.T) {
	t.Parallel()

	label := gomodel.GoType{Package: "example.com/kinds", Name: "Label"}
	table := &gotypes.MappingTable{Mappings: []gotypes.Mapping{
		{SQLCategory: sqlmodel.TypeCategoryText, SQLName: "varchar", NotNull: label, Nullable: gomodel.GoType{Package: "example.com/kinds", Name: "*Label"}},
	}}
	varchar := sqlmodel.NewSQLType(sqlmodel.TypeCategoryText, "varchar")
	text := sqlmodel.NewSQLType(sqlmodel.TypeCategoryText, "text")
	testCases := []struct {
		types    gomodel.GoTypeResolver
		override *gomodel.GoType
		name     string
		sqlType  sqlmodel.SQLType
		chosen   bool
	}{
		{name: "a column's own override", types: table, override: &label, sqlType: text, chosen: true},
		{name: "a SQL type override", types: table, sqlType: varchar, chosen: true},
		{name: "a SQL type override of an array's elements", types: table,
			sqlType: sqlmodel.SQLType{Category: sqlmodel.TypeCategoryArray, EngineName: "varchar[]", ElementType: &varchar}, chosen: true},
		{name: "a type no override covers", types: table, sqlType: text, chosen: false},
		{name: "a table that cannot tell", types: nil, sqlType: varchar, chosen: false},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, testCase.chosen, OverrideChosen(testCase.types, testCase.override, testCase.sqlType))
		})
	}
}

func TestPredeclaredGoTypeKnowsGosOwnTypes(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		goType      gomodel.GoType
		predeclared bool
	}{
		{goType: gomodel.GoType{Name: "string"}, predeclared: true},
		{goType: gomodel.GoType{Name: "*int32"}, predeclared: true},
		{goType: gomodel.GoType{Name: "[]byte"}, predeclared: true},
		{goType: gomodel.GoType{Name: "[]*bool"}, predeclared: true},
		{goType: gomodel.GoType{Package: "encoding/json", Name: "RawMessage"}, predeclared: false},
		{goType: gomodel.GoType{Name: "Mood"}, predeclared: false},
		{goType: gomodel.GoType{Package: "example.com/kinds", Name: "[]Label"}, predeclared: false},
		{goType: gomodel.NewGoMap(gomodel.GoType{Name: "string"}, gomodel.GoType{Name: "string"}), predeclared: false},
	}
	for _, testCase := range testCases {
		t.Run(testCase.goType.Package+"."+testCase.goType.Name, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, testCase.predeclared, PredeclaredGoType(testCase.goType))
		})
	}
}

func TestChosenGoTypeWritesTheOverrideOrTheMappedType(t *testing.T) {
	t.Parallel()

	label := gomodel.GoType{Package: "example.com/kinds", Name: "Label"}
	labels := gomodel.GoType{Package: "example.com/kinds", Name: "[]Label"}
	table := &gotypes.MappingTable{Mappings: []gotypes.Mapping{
		{SQLCategory: sqlmodel.TypeCategoryText, NotNull: gomodel.GoType{Name: "string"}, Nullable: gomodel.GoType{Name: "*string"}},
	}}
	text := sqlmodel.NewSQLType(sqlmodel.TypeCategoryText, "text")
	textArray := sqlmodel.SQLType{Category: sqlmodel.TypeCategoryArray, EngineName: "text[]", ElementType: &text}
	testCases := []struct {
		override *gomodel.GoType
		name     string
		want     gomodel.GoType
		sqlType  sqlmodel.SQLType
		nullable bool
	}{
		{name: "an override of a value that cannot be NULL", override: &label, sqlType: text, want: label},
		{name: "an override of a nullable value", override: &label, sqlType: text, nullable: true,
			want: gomodel.GoType{Package: "example.com/kinds", Name: "*Label"}},
		{name: "a slice override of a nullable array", override: &labels, sqlType: textArray, nullable: true, want: labels},
		{name: "no override", sqlType: text, want: gomodel.GoType{Name: "string"}},
		{name: "no override of a nullable value", sqlType: text, nullable: true, want: gomodel.GoType{Name: "*string"}},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			require.Equal(t, testCase.want, ChosenGoType(table, testCase.override, testCase.sqlType, testCase.nullable))
		})
	}
}

func TestHoldsTextOrBytesKnowsGosOwnTextAndBytes(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		goType gomodel.GoType
		holds  bool
	}{
		{goType: gomodel.GoType{Name: "string"}, holds: true},
		{goType: gomodel.GoType{Name: "*string"}, holds: true},
		{goType: gomodel.GoType{Name: "[]byte"}, holds: true},
		{goType: gomodel.GoType{Name: "*[]uint8"}, holds: true},
		{goType: gomodel.GoType{Package: "encoding/json", Name: "RawMessage"}, holds: false},
		{goType: gomodel.GoType{Name: "Document"}, holds: false},
		{goType: gomodel.NewGoMap(gomodel.GoType{Name: "string"}, gomodel.GoType{Name: "string"}), holds: false},
	}

	for _, testCase := range testCases {
		t.Run(testCase.goType.Package+"."+testCase.goType.Name, func(t *testing.T) {
			t.Parallel()

			require.Equal(t, testCase.holds, HoldsTextOrBytes(testCase.goType))
		})
	}
}

func TestEncodesJSONDocumentBindsAnOverriddenJSONParameterAsItsDocument(t *testing.T) {
	t.Parallel()

	document := sqlmodel.TypeDeclaration{Text: "example.com/kinds.Document"}
	text := sqlmodel.TypeDeclaration{Text: "string"}
	jsonType := sqlmodel.NewSQLType(sqlmodel.TypeCategoryJSON, "jsonb")
	testCases := []struct {
		parameter sqlmodel.QueryParameter
		name      string
		encodes   bool
	}{
		{name: "a JSON parameter of a type of its own", encodes: true,
			parameter: sqlmodel.QueryParameter{Name: "body", SQLType: jsonType, Declaration: &document}},
		{name: "a JSON parameter held as text", encodes: false,
			parameter: sqlmodel.QueryParameter{Name: "body", SQLType: jsonType, Declaration: &text}},
		{name: "a JSON parameter no override chose", encodes: false,
			parameter: sqlmodel.QueryParameter{Name: "body", SQLType: jsonType}},
		{name: "a slice of JSON documents", encodes: false,
			parameter: sqlmodel.QueryParameter{Name: "bodies", SQLType: jsonType, Declaration: &document, IsSlice: true}},
		{name: "a parameter that is no JSON", encodes: false,
			parameter: sqlmodel.QueryParameter{Name: "label", SQLType: sqlmodel.NewSQLType(sqlmodel.TypeCategoryText, "text"), Declaration: &document}},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			require.Equal(t, testCase.encodes, EncodesJSONDocument(emitfixture.Mappings(nil, &sqlmodel.AnalysedQuery{Parameters: []sqlmodel.QueryParameter{testCase.parameter}}), &testCase.parameter))
		})
	}
}

func TestEmissionReadsAnOverriddenColumnThroughTheDriversAdapter(t *testing.T) {
	t.Parallel()

	text := sqlmodel.NewSQLType(sqlmodel.TypeCategoryText, "text")
	overridden := sqlmodel.OutputColumn{Name: "label", SQLType: text, Declaration: &sqlmodel.TypeDeclaration{Text: "example.com/kinds.Label"}}
	plain := sqlmodel.OutputColumn{Name: "rank", SQLType: sqlmodel.NewIntegerType("integer", 32, false)}
	testCases := []struct {
		reader  Capabilities
		name    string
		column  sqlmodel.OutputColumn
		scan    string
		reads   bool
		scanned []bool
	}{
		{name: "an adapter reading the override", reader: overrideReader(ColumnReadAsIs, true),
			column: overridden, reads: true, scan: "sglScanOverride(&row.Label)", scanned: []bool{true}},
		{name: "an adapter leaving the override to the scan", reader: overrideReader(ColumnReadAsIs, false),
			column: overridden, reads: false, scan: "sglScanOverride(&row.Label)", scanned: []bool{false}},
		{name: "a column no override chose", reader: overrideReader(ColumnReadAsIs, true),
			column: plain, reads: false, scan: "sglScanOverride(&row.Label)", scanned: []bool{false}},
		{name: "a driver with no adapter", reader: fixedReader(ColumnReadAsIs),
			column: overridden, reads: false, scan: "&row.Label", scanned: []bool{false}},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			query := &sqlmodel.AnalysedQuery{
				Name: "ListLabels", Filename: "labels.sql", Command: sqlmodel.QueryCommandMany,
				OutputColumns: []sqlmodel.OutputColumn{testCase.column},
				Template:      sqlmodel.SQLTemplate{Segments: []sqlmodel.SQLSegment{textSegment("SELECT label FROM labels")}},
			}
			emission := renderingEmission(renderingInfo(dollarForm, dollarForm), emitkit.ListExpand, testCase.reader, query)
			destination := goastutil.AddressExpr(goastutil.SelectorExpr("row", "Label"))

			require.Equal(t, testCase.reads, emission.readsOverride(&query.OutputColumns[0]))
			readsAny, err := emission.ReadsAny(ReadOverride)
			require.NoError(t, err)
			require.Equal(t, testCase.reads, readsAny)
			require.Equal(t, testCase.scan, renderExpression(t, emission.OverrideScan(destination, &query.OutputColumns[0])))
			reads, err := emission.ColumnReads(query)
			require.NoError(t, err)
			scanned := make([]bool, len(reads))
			for index := range reads {
				scanned[index] = reads[index].Kind == ReadOverride
			}
			require.Equal(t, testCase.scanned, scanned)
		})
	}
}

func TestBuiltinKindKeepsAliasesAndCustomDestinationsDistinct(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		target gomodel.GoType
		want   reflect.Kind
	}{
		{gomodel.GoType{Name: "int8"}, reflect.Int8},
		{gomodel.GoType{Name: "uint64"}, reflect.Uint64},
		{gomodel.GoType{Name: "uintptr"}, reflect.Uintptr},
		{gomodel.GoType{Name: "byte"}, reflect.Invalid},
		{gomodel.GoType{Name: "rune"}, reflect.Invalid},
		{gomodel.GoType{Name: "*int64"}, reflect.Invalid},
		{gomodel.GoType{Name: "[]uint8"}, reflect.Invalid},
		{gomodel.GoType{Name: "int64", Package: "example.com/model"}, reflect.Invalid},
		{gomodel.GoType{Name: "Label"}, reflect.Invalid},
	} {
		require.Equal(t, tc.want, BuiltinKind(tc.target), "%+v", tc.target)
	}
}

func TestGoDestinationClassificationMatchesTheCompilerUniverse(t *testing.T) {
	t.Parallel()

	names := append(types.Universe.Names(), "Label", "uint17", "", "interface{}", "Pointer", "func", "struct")
	for _, name := range names {
		target := gomodel.GoType{Name: name}
		object := types.Universe.Lookup(name)
		typeName, isType := object.(*types.TypeName)
		wantKind := reflect.Invalid.String()
		wantSimple, wantNarrow := false, false
		if object != nil {
			if basic, ok := object.Type().(*types.Basic); ok {
				if isType && !typeName.IsAlias() {
					wantKind = basic.Name()
				}
				wantSimple = basic.Info()&(types.IsBoolean|types.IsInteger|types.IsFloat|types.IsString) != 0
				switch basic.Kind() {
				case types.Int, types.Int8, types.Int16, types.Int32, types.Uint8, types.Uint16, types.Uint32, types.Float32:
					wantNarrow = true
				}
			}
		}
		assert.Equal(t, wantKind, BuiltinKind(target).String(), "binding kind of %q", name)
		assert.Equal(t, isType, PredeclaredGoType(target), "predeclared type %q", name)
		assert.Equal(t, wantSimple, simpleScanValue(target), "scan ownership for %q", name)
		assert.Equal(t, wantNarrow, narrowNumber(target), "narrow scan for %q", name)
		assert.Equal(t, token.IsIdentifier(name) && object == nil, packageType(target), "package type %q", name)
	}
}
