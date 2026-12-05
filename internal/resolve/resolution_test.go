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

package resolve

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/sqlmodel"
	"seagull.sh/seagull/internal/testkit/fakedialect"
)

func TestQueryResolutionUsesEachOverloadOnceForItsTypeAndRowShape(t *testing.T) {
	t.Parallel()

	var calls []string
	integer := sqlmodel.NewSQLType(sqlmodel.TypeCategoryInteger, "int4")
	engine := &fakedialect.FunctionResolverEngine{Engine: &fakedialect.Engine{}, ResolveFunc: func(_ context.Context, name string, args []sqlmodel.SQLType) (*ast.FunctionResolution, error) {
		if len(args) != 0 {
			calls = append(calls, name)
		}
		return &ast.FunctionResolution{ReturnType: integer, ReturnsSet: name == "series", DataAccess: sqlmodel.DataAccessReadOnly}, nil
	}}
	catalogue := dataAccessCatalogue()
	typing := NewTypeResolver(catalogue, NewFunctionResolver(&ast.FunctionCatalogue{}, catalogue, engine), engine)
	scope := setupTypeResolverScope()
	typing.RecordExpressions()

	value := &ast.LiteralExpression{TypeName: "integer"}
	projected := callOf("projected", value, &ast.ParameterExpression{Number: 1})
	ordered := callOf("series", value)
	nested := callOf("nested", value)
	body := &ast.RawQueryAnalysis{OutputColumns: []ast.RawOutputColumn{{Expression: nested}}}
	raw := &ast.RawQueryAnalysis{
		OutputColumns: []ast.RawOutputColumn{{Expression: projected}},
		ClauseExpressions: []ast.ClauseExpression{
			{Expression: ordered, Clause: ast.ClauseOrderBy},
			{Expression: &ast.ScalarSubqueryExpression{InnerQuery: body}, Clause: ast.ClauseWhere},
		},
		PredicateSubqueries: []*ast.RawQueryAnalysis{body},
	}
	typing.TypeRelation(t.Context(), raw, scope, nil)
	typing.ResolveParameters(t.Context(), raw, scope, nil)
	facts := typing.ResolveQuery(t.Context(), raw, scope)
	require.ElementsMatch(t, []string{"projected", "series", "nested"}, calls)
	require.True(t, facts.OrderByAddsRows)
	require.False(t, facts.ChangesData)
	require.Equal(t, integer, facts.Expressions[ExpressionUse{Node: nested, Item: &body.OutputColumns[0].Expression}].Type)
	require.Len(t, facts.Nested, 1)
}

func TestQueryResolutionKeepsAnOrderByAliasDistinctFromTheSameSourceColumn(t *testing.T) {
	t.Parallel()

	typing, items := newExplodingResolver()
	typing.RecordExpressions()
	rules := testScopeRules
	rules.ShadowingAliases = ast.ClauseOrderBy
	scope := NewRootScopeChain(ScopeKindQuery, rules)
	scope.AddTable(ast.TableReference{Name: "items"}, ast.JoinInner, items)
	shared := call("explode", column("id"))
	raw := &ast.RawQueryAnalysis{
		OutputColumns:     []ast.RawOutputColumn{{Expression: column("tags"), Name: "id"}},
		ClauseExpressions: []ast.ClauseExpression{{Clause: ast.ClauseWhere, Expression: shared}, {Clause: ast.ClauseOrderBy, Expression: shared}},
	}
	typing.ResolveProjection(t.Context(), raw.OutputColumns, nil, scope)
	facts := typing.ResolveQuery(t.Context(), raw, scope)
	require.True(t, facts.OrderByAddsRows, "explode sees tags[] in ORDER BY and the integer source id in WHERE")
}

func TestQueryResolutionKeepsALambdaBindingWhenItsBodyShadowsAColumn(t *testing.T) {
	t.Parallel()

	typing, scope, _ := newLambdaTestResolver(t)
	typing.RecordExpressions()
	param := column("name")
	inner := call("measure", param)
	typing.expressions &^= ast.SQLFeatureStructConstruction

	untyped := &ast.StructExpression{Names: []string{"value"}, Values: []ast.Expression{inner}}
	apply := call("apply", column("crew"), lambda(untyped, "name"))
	raw := &ast.RawQueryAnalysis{OutputColumns: []ast.RawOutputColumn{{Expression: apply}}}
	typing.ResolveProjection(t.Context(), raw.OutputColumns, nil, scope)
	facts := typing.ResolveQuery(t.Context(), raw, scope)
	require.Equal(t, "int4", facts.Expressions[ExpressionUse{Node: param, Item: &raw.OutputColumns[0].Expression, Lambda: apply.Arguments[1].(*ast.LambdaExpression)}].Type.EngineName, "the integer from crew shadows the text column name")
}

func TestQueryResolutionRecordsEveryExpressionCarrier(t *testing.T) {
	t.Parallel()

	row := reflect.TypeFor[ast.RawQueryAnalysis]()
	for _, path := range expressionFields(row) {
		raw := &ast.RawQueryAnalysis{}
		marker := call("touch", &ast.LiteralExpression{TypeName: "text"})
		value := reflect.ValueOf(raw).Elem()
		var fields []string
		for _, index := range path {
			fields = append(fields, value.Type().Field(index).Name)
			value = value.Field(index)
			switch value.Kind() {
			case reflect.Slice:
				value.Set(reflect.MakeSlice(value.Type(), 1, 1))
				value = value.Index(0)
			case reflect.Pointer:
				value.Set(reflect.New(value.Type().Elem()))
				value = value.Elem()
			}
		}
		value.Set(reflect.ValueOf(marker))

		t.Run(strings.Join(fields, "."), func(t *testing.T) {
			typing := newTypeResolverWithCatalogue(dataAccessCatalogue())
			facts := typing.ResolveQuery(t.Context(), raw, setupTypeResolverScope())
			require.True(t, facts.ChangesData)
			for use := range facts.Expressions {
				if use.Node == marker {
					return
				}
			}
			t.Fatal("no resolution for the expression")
		})
	}
}

func expressionFields(typ reflect.Type) [][]int {
	var paths [][]int
	for index := range typ.NumField() {
		field := typ.Field(index).Type
		for field.Kind() == reflect.Slice || field.Kind() == reflect.Pointer {
			field = field.Elem()
		}
		if field == reflect.TypeFor[ast.Expression]() {
			paths = append(paths, []int{index})
			continue
		}
		root := reflect.TypeFor[ast.RawQueryAnalysis]()
		if field.Kind() != reflect.Struct || field.PkgPath() != root.PkgPath() || field == root {
			continue
		}
		for _, path := range expressionFields(field) {
			paths = append(paths, slices.Concat([]int{index}, path))
		}
	}
	return paths
}

func TestQueryResolutionSeesWritesInFiltersAndAssignmentValues(t *testing.T) {
	t.Parallel()

	for _, clause := range []ast.Clause{ast.ClauseSelectList, ast.ClauseSetValue, ast.ClauseInsertValue} {
		t.Run(clause.String(), func(t *testing.T) {
			typing := newTypeResolverWithCatalogue(dataAccessCatalogue())
			typing.expressions &^= ast.SQLFeatureWindowFunction
			value := &ast.LiteralExpression{TypeName: "text"}
			read := call("measure", value)
			read.FilterExpression = call("touch", value)
			window := &ast.WindowFunctionExpression{Function: read}
			raw := &ast.RawQueryAnalysis{ClauseExpressions: []ast.ClauseExpression{{Clause: clause, Expression: window}}}
			facts := typing.ResolveQuery(t.Context(), raw, setupTypeResolverScope())
			require.True(t, facts.ChangesData)
		})
	}
}
