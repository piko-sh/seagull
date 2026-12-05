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

package seagull_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func constantNames(t *testing.T, path string) map[string]bool {
	t.Helper()

	file, err := parser.ParseFile(token.NewFileSet(), filepath.FromSlash(path), nil, parser.SkipObjectResolution)
	require.NoError(t, err)
	names := map[string]bool{}
	for _, declaration := range file.Decls {
		general, isGeneral := declaration.(*ast.GenDecl)
		if !isGeneral || general.Tok != token.CONST {
			continue
		}
		for _, spec := range general.Specs {
			for _, name := range spec.(*ast.ValueSpec).Names {
				if strings.HasPrefix(name.Name, "Code") {
					names[name.Name] = true
				}
			}
		}
	}
	require.NotEmpty(t, names, "%s declares no Code constants", path)
	return names
}

func TestEveryDiagnosticCodeHasAPublicName(t *testing.T) {
	declared := constantNames(t, "internal/diag/diagnostic_codes.go")
	public := constantNames(t, "diagnostic_codes_generated.go")

	for name := range declared {
		if !public[name] {
			t.Errorf("internal/diag declares %s but the public facade does not export it", name)
		}
	}
	for name := range public {
		if !declared[name] {
			t.Errorf("the public facade exports %s, which internal/diag does not declare", name)
		}
	}
}
