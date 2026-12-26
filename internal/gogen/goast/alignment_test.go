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

package goast_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"testing"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/gogen/goast"
)

func structFields(t *testing.T, source string) []*ast.Field {
	t.Helper()
	expression, err := parser.ParseExpr("struct {\n" + source + "\n}")
	require.NoError(t, err)
	structure, ok := expression.(*ast.StructType)
	require.True(t, ok)
	return structure.Fields.List
}

func fieldNames(fields []*ast.Field) []string {
	names := make([]string, len(fields))
	for index, field := range fields {
		names[index] = field.Names[0].Name
	}
	return names
}

func structSize(t *testing.T, fields []*ast.Field) int64 {
	t.Helper()
	fileSet := token.NewFileSet()
	file := &ast.File{Name: ast.NewIdent("store"), Decls: []ast.Decl{&ast.GenDecl{Tok: token.TYPE, Specs: []ast.Spec{
		&ast.TypeSpec{Name: ast.NewIdent("Row"), Type: &ast.StructType{Fields: &ast.FieldList{List: fields}}},
	}}}}
	checked, err := new(types.Config).Check("store", fileSet, []*ast.File{file}, nil)
	require.NoError(t, err)
	return types.SizesFor("gc", "amd64").Sizeof(checked.Scope().Lookup("Row").Type())
}

func TestAlignFieldsPutsPointersFirstAndSmallFieldsLast(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name   string
		source string
		want   []string
	}{
		{name: "numbers by their alignment", source: "A bool\nB int64\nC int16\nD int32", want: []string{"B", "D", "C", "A"}},
		{name: "pointers before numbers", source: "A int64\nB string\nC []byte\nD *int32\nE time.Time", want: []string{"E", "D", "B", "C", "A"}},
		{name: "a nullable value is placed by its value's alignment", source: "A Null[bool]\nB Null[int64]\nC Null[string]\nD sql.Null[[]byte]\nE string",
			want: []string{"E", "C", "D", "B", "A"}},
		{name: "equal fields keep their order", source: "Z string\nA string\nM string", want: []string{"Z", "A", "M"}},
		{name: "a type nothing is known of comes after the words", source: "A bool\nB Mood\nC geo.Point[string]\nD int64\nE Null[Mood]", want: []string{"D", "B", "C", "E", "A"}},
		{name: "an array lies as its elements do", source: "A [2]byte\nB int64\nC [2]string\nD bool\nE [size]int64", want: []string{"C", "B", "E", "A", "D"}},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			fields := structFields(t, testCase.source)
			before := fieldNames(fields)

			require.Equal(t, testCase.want, fieldNames(goast.AlignFields(fields)))
			require.Equal(t, before, fieldNames(fields), "the given order stays as it was")
		})
	}
}

func TestAlignFieldsMakesAStructSmaller(t *testing.T) {
	t.Parallel()

	fields := structFields(t, "A bool\nB string\nC bool\nD int64\nE int32\nF []byte\nG bool")

	require.Equal(t, int64(80), structSize(t, fields))
	require.Equal(t, int64(56), structSize(t, goast.AlignFields(fields)))
}
