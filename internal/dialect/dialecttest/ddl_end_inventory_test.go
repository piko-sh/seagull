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

package dialecttest_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDDLFormsMatchDispatch(t *testing.T) {
	t.Parallel()
	forms := ddlForms(t, ddlFormRows)
	for engine, group := range map[string]string{"postgres": "pg", "mysql": "my", "sqlite": "sqlite", "duckdb": "duckdb", "clickhouse": "clickhouse"} {
		tree, err := parser.ParseFile(token.NewFileSet(), "../"+engine+"/engine.go", nil, parser.SkipObjectResolution)
		require.NoError(t, err)
		count := 0
		ast.Inspect(tree, func(node ast.Node) bool {
			spec, ok := node.(*ast.ValueSpec)
			if !ok || len(spec.Names) != 1 || (spec.Names[0].Name != "ddlHandlers" && spec.Names[0].Name != "ddlParserDispatch") {
				return true
			}
			require.Len(t, spec.Values, 1)
			dispatch, ok := spec.Values[0].(*ast.CompositeLit)
			require.True(t, ok, "%s.%s must have a DDL-kind map or array literal", engine, spec.Names[0].Name)
			for _, element := range dispatch.Elts {
				entry, ok := element.(*ast.KeyValueExpr)
				require.True(t, ok, "%s DDL dispatch entry must specify a kind", engine)
				if value, ok := entry.Value.(*ast.Ident); ok && value.Name == "nil" {
					continue
				}
				key, ok := entry.Key.(*ast.Ident)
				require.True(t, ok, "%s DDL dispatch key must name a statement kind", engine)
				name := strings.TrimPrefix(key.Name, "statementKind")
				for _, profile := range ddlProfiles(group) {
					checkDDLDispatchForm(t, forms, ddlForm{engine: profile, name: name})
				}
				count++
			}
			return false
		})
		require.Positive(t, count, "could not find the %s DDL dispatch", engine)
	}
	tree, err := parser.ParseFile(token.NewFileSet(), "../timescaledb/extension.go", nil, parser.SkipObjectResolution)
	require.NoError(t, err)
	extensions := 0
	for _, decl := range tree.Decls {
		block, ok := decl.(*ast.GenDecl)
		if !ok || block.Tok != token.CONST {
			continue
		}
		for _, spec := range block.Specs {
			values, ok := spec.(*ast.ValueSpec)
			require.True(t, ok, "TimescaleDB CONST declaration must list its names")
			for _, id := range values.Names {
				name, kind := strings.CutPrefix(id.Name, "statementKind")
				if kind && name != "CountSentinel" {
					require.Contains(t, forms, ddlForm{engine: "timescaledb", name: name})
					extensions++
				}
			}
		}
	}
	require.Positive(t, extensions)
	require.Contains(t, forms, ddlForm{engine: "martian", name: "CreateTable"})
}

func checkDDLDispatchForm(t *testing.T, forms map[ddlForm]string, form ddlForm) {
	t.Helper()
	switch form {
	case ddlForm{engine: "duckdb", name: "AlterType"},
		ddlForm{engine: "cockroachdb", name: "DropExtension"},
		ddlForm{engine: "mysql", name: "CreateSequence"},
		ddlForm{engine: "mysql", name: "DropSequence"}:
		return
	}
	require.Contains(t, forms, form)
}
