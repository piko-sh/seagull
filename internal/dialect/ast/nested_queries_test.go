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

package ast_test

import (
	"reflect"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/dialect/ast"
)

var rawQueryType = reflect.TypeFor[ast.RawQueryAnalysis]()

func queryPaths(structType reflect.Type, prefix []int) [][]int {
	var paths [][]int
	for index := range structType.NumField() {
		field := structType.Field(index)
		path := append(slices.Clone(prefix), index)
		switch {
		case field.Type == reflect.PointerTo(rawQueryType):
			paths = append(paths, path)
		case field.Type.Kind() == reflect.Slice && field.Type.Elem() == reflect.PointerTo(rawQueryType):
			paths = append(paths, path)
		case field.Type.Kind() == reflect.Struct:
			paths = append(paths, queryPaths(field.Type, path)...)
		case field.Type.Kind() == reflect.Slice && field.Type.Elem().Kind() == reflect.Struct:
			paths = append(paths, queryPaths(field.Type.Elem(), path)...)
		}
	}
	return paths
}

func plantQuery(raw *ast.RawQueryAnalysis, path []int, marker *ast.RawQueryAnalysis) {
	value := reflect.ValueOf(raw).Elem()
	for step, index := range path {
		field := value.Field(index)
		last := step == len(path)-1
		switch {
		case last && field.Kind() == reflect.Pointer:
			field.Set(reflect.ValueOf(marker))
		case last && field.Kind() == reflect.Slice:
			field.Set(reflect.Append(field, reflect.ValueOf(marker)))
		case field.Kind() == reflect.Slice:
			field.Set(reflect.MakeSlice(field.Type(), 1, 1))
			value = field.Index(0)
		default:
			value = field
		}
	}
}

func TestNestedQueriesSeesEveryPlaceAQueryIsHeld(t *testing.T) {
	t.Parallel()

	paths := queryPaths(rawQueryType, nil)
	require.NotEmpty(t, paths)
	for _, path := range paths {
		raw := &ast.RawQueryAnalysis{}
		marker := &ast.RawQueryAnalysis{}
		plantQuery(raw, path, marker)

		found := slices.Contains(slices.Collect(ast.NestedQueries(raw)), marker)

		require.True(t, found, "NestedQueries does not yield the query held at field path %v of RawQueryAnalysis", path)
	}
}

func TestNestedQueriesSkipsNilsAndStopsWhenAsked(t *testing.T) {
	t.Parallel()

	first, second := &ast.RawQueryAnalysis{}, &ast.RawQueryAnalysis{}
	raw := &ast.RawQueryAnalysis{
		PredicateSubqueries: []*ast.RawQueryAnalysis{nil, first, second},
	}

	require.Equal(t, []*ast.RawQueryAnalysis{first, second}, slices.Collect(ast.NestedQueries(raw)))
	for query := range ast.NestedQueries(raw) {
		require.Same(t, first, query)
		break
	}
	require.Empty(t, slices.Collect(ast.NestedQueries(nil)))
}
