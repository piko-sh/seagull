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

package methods

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"piko.sh/goastutil"

	"seagull.sh/seagull/internal/gogen"
	"seagull.sh/seagull/internal/gogen/goast"
	"seagull.sh/seagull/internal/gomodel"
	"seagull.sh/seagull/internal/sqlmodel"
)

func TestGroupedParentFlagLeavesPackageQualifiersTypesAndConvertersInScope(t *testing.T) {
	t.Parallel()

	source := `package store
func read() {
	var scanned repeatedParent.Row
	results = append(results, repeatedParent2{Parent: repeatedParent3(scanned)})
	repeatedParent4(&scanned, value)
}`
	file, err := parser.ParseFile(token.NewFileSet(), "query.go", source, 0)
	require.NoError(t, err)
	body := file.Decls[0].(*ast.FuncDecl).Body
	require.Equal(t, "repeatedParent5", groupedParentFlagName(body.List))
	require.Equal(t, "repeatedParent", groupedParentFlagName(nil))
}

func TestGroupedParentFlagRespectsExplicitRowAndEmbedTypeNames(t *testing.T) {
	t.Parallel()

	emission := runtimeEmission()
	emission.Driver.Capabilities.ReadsTextProtocolBytes = true
	query := queryFor(t, emission, &sqlmodel.AnalysedQuery{
		Name:       "ListOrders",
		Filename:   "orders.sql",
		Command:    sqlmodel.QueryCommandMany,
		GroupByKey: []string{"orders.id"},
		OutputColumns: []sqlmodel.OutputColumn{
			embeddedColumn("id", "orders", false),
			embeddedColumn("sku", "items", false),
		},
		Template: template(text("SELECT orders.id, items.sku FROM orders JOIN items ON items.order_id = orders.id")),
	})
	require.Equal(t, gogen.ReadParentText, query.Reads[0].Kind)
	query.Naming.Row = "repeatedParent"
	query.Naming.Embeds[0].Type = "repeatedParent2"

	source := renderDecl(t, GroupedManyMethod(emission, query, StaticPrelude(query)))
	require.Contains(t, source, "var repeatedParent3 bool")
	require.Contains(t, source, "append(results, repeatedParent{Orders: repeatedParent2{")
}

func TestGroupKeysCompareValuesAndNotPointers(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name   string
		goType gomodel.GoType
		index  string
		key    string
	}{
		{name: "a plain value", goType: gomodel.GoType{Name: "string"}, index: "string", key: "column"},
		{name: "bytes", goType: gomodel.GoType{Name: "[]byte"}, index: "string", key: "string(column)"},
		{name: "bytes by their other name", goType: gomodel.GoType{Name: "[]uint8"}, index: "string", key: "string(column)"},
		{name: "a decimal", goType: gomodel.GoType{Package: "github.com/shopspring/decimal", Name: "Decimal"}, index: "string", key: "column.String()"},
		{name: "a pointer to text", goType: gomodel.GoType{Name: "*string"}, index: "struct {\n\tvalue\tstring\n\tpresent\tbool\n}", key: "*column"},
		{name: "a pointer to a time", goType: gomodel.GoType{Package: "time", Name: "*Time"}, index: "struct {\n\tvalue\ttime.Time\n\tpresent\tbool\n}", key: "*column"},
		{name: "a pointer to bytes", goType: gomodel.GoType{Name: "*[]byte"}, index: "struct {\n\tvalue\tstring\n\tpresent\tbool\n}", key: "string(*column)"},
		{name: "a pointer to a big integer", goType: gomodel.GoType{Package: "math/big", Name: "*Int"}, index: "struct {\n\tvalue\tstring\n\tpresent\tbool\n}", key: "column.String()"},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			index := keyTypeExpression(testCase.goType, goast.NewImportTracker())
			key := keyValue(testCase.goType, goastutil.CachedIdent("column"))
			require.Equal(t, []string{testCase.index, testCase.key}, renderExpressions(t, []ast.Expr{index, key}))
		})
	}
}

func TestGroupByKeyColumnAndTableSplitOnDot(t *testing.T) {
	for _, tc := range []struct {
		keys          []string
		table, column string
	}{
		{keys: []string{"orders.id"}, table: "orders", column: "id"},
		{keys: []string{"id"}, column: "id"},
		{},
	} {
		table, column := gogen.GroupKey(&sqlmodel.AnalysedQuery{GroupByKey: tc.keys})
		assert.Equal(t, tc.table, table)
		assert.Equal(t, tc.column, column)
	}
}

func TestEmbedGroupsFollowThePlanAndTheColumns(t *testing.T) {
	t.Parallel()

	emission := runtimeEmission()
	query := queryFor(t, emission, &sqlmodel.AnalysedQuery{
		Name:     "ListReports",
		Filename: "reports.sql",
		Command:  sqlmodel.QueryCommandMany,
		OutputColumns: []sqlmodel.OutputColumn{
			textColumn("id", false),
			namedEmbeddedColumn("id", "employees", "Report", false),
			namedEmbeddedColumn("id", "employees", "Manager", true),
			namedEmbeddedColumn("name", "employees", "Manager", true),
		},
		Template: template(text("SELECT r.id, r.id, m.id, m.name FROM employees r LEFT JOIN employees m ON m.id = r.manager")),
	})

	groups := embedGroups(query)

	require.Equal(t, []int{0}, flatColumns(query.Analysed))
	require.Len(t, groups, 2)
	assert.Equal(t, "ListReportsReport", groups[0].naming.Type)
	assert.Equal(t, "employees", groups[0].TableName)
	assert.Equal(t, []int{1}, groups[0].Columns)
	assert.False(t, groups[0].IsOuter)
	assert.Equal(t, "Manager", groups[1].naming.Field)
	assert.Equal(t, []int{2, 3}, groups[1].Columns)
	assert.True(t, groups[1].IsOuter)
}

func TestDetailEmbedIsAnyTableButTheKey(t *testing.T) {
	keyGroup := embedGroup{TableName: "orders"}
	detailGroup := embedGroup{TableName: "items"}
	assert.False(t, isGroupByDetailEmbed(&keyGroup, "orders"), "the key table is not a detail embed")
	assert.True(t, isGroupByDetailEmbed(&detailGroup, "orders"), "a non-key table is a detail embed")
	assert.False(t, isGroupByDetailEmbed(&detailGroup, ""), "no key table means no detail embeds")
}

func TestGroupedLocalsComeFromThePlan(t *testing.T) {
	t.Parallel()

	emission := runtimeEmission()
	query := queryFor(t, emission, &sqlmodel.AnalysedQuery{
		Name:       "ListOrders",
		Filename:   "orders.sql",
		Command:    sqlmodel.QueryCommandMany,
		GroupByKey: []string{"orders.id"},
		OutputColumns: []sqlmodel.OutputColumn{
			textColumn("id", false),
			textColumn("id", false),
			embeddedColumn("sku", "items", true),
		},
		Template: template(text("SELECT orders.id, items.order_id AS id, items.sku FROM orders LEFT JOIN items ON items.order_id = orders.id")),
	})

	method := GroupedManyMethod(emission, query, StaticPrelude(query))

	source := renderDecl(t, method)
	require.Contains(t, source, "scanArgs := []any{&scanned.values.colID, &scanned.values.colID2, &scanned.values.itemsSku}")
	require.Contains(t, source, "rows.Scan(scanArgs...)")
}

func embeddedColumn(name, embedTable string, isOuter bool) sqlmodel.OutputColumn {
	return sqlmodel.OutputColumn{
		Name:         name,
		SQLType:      sqlmodel.SQLType{Category: sqlmodel.TypeCategoryText},
		IsEmbedded:   true,
		EmbedTable:   embedTable,
		EmbedIsOuter: isOuter,

		Nullable: isOuter,
	}
}

func namedEmbeddedColumn(name, embedTable, embedName string, isOuter bool) sqlmodel.OutputColumn {
	column := embeddedColumn(name, embedTable, isOuter)
	column.EmbedName = embedName
	return column
}
