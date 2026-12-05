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

package migrate

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const protocolFile = "call_protocol.go"

var protocolSteps = []string{
	"contextFor", "enter",
	"AcquireLock", "TryAcquireLock", "ReleaseLock", "EnsureMigrationTable",
	"AcquireSeedLock", "TryAcquireSeedLock", "ReleaseSeedLock", "EnsureSeedTable",
}

var protocolReceivers = []string{"Migrator", "Seeder"}

func parsePackage(t *testing.T) map[string]*ast.File {
	t.Helper()
	paths, err := filepath.Glob("*.go")
	require.NoError(t, err)
	files := make(map[string]*ast.File, len(paths))
	fileSet := token.NewFileSet()
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, parseError := parser.ParseFile(fileSet, path, nil, 0)
		require.NoError(t, parseError)
		files[path] = file
	}
	return files
}

func receiverName(declaration *ast.FuncDecl) (string, string) {
	if declaration.Recv == nil || len(declaration.Recv.List) != 1 {
		return "", ""
	}
	field := declaration.Recv.List[0]
	star, isPointer := field.Type.(*ast.StarExpr)
	if !isPointer {
		return "", ""
	}
	typeName, isIdent := star.X.(*ast.Ident)
	if !isIdent || len(field.Names) != 1 {
		return "", ""
	}
	return typeName.Name, field.Names[0].Name
}

func callsProtocol(declaration *ast.FuncDecl, receiver string) bool {
	found := false
	ast.Inspect(declaration.Body, func(node ast.Node) bool {
		call, isCall := node.(*ast.CallExpr)
		if !isCall {
			return !found
		}
		selector, isSelector := call.Fun.(*ast.SelectorExpr)
		if !isSelector || selector.Sel.Name != "call" {
			return !found
		}
		if target, isIdent := selector.X.(*ast.Ident); isIdent && target.Name == receiver {
			found = true
		}
		return !found
	})
	return found
}

func TestEveryPublicMethodRunsUnderTheCallProtocol(t *testing.T) {
	t.Parallel()

	checked := 0
	for path, file := range parsePackage(t) {
		for _, declaration := range file.Decls {
			function, isFunction := declaration.(*ast.FuncDecl)
			if !isFunction || !function.Name.IsExported() {
				continue
			}
			typeName, receiver := receiverName(function)
			if !slices.Contains(protocolReceivers, typeName) {
				continue
			}
			checked++
			require.Truef(t, callsProtocol(function, receiver),
				"%s: (*%s).%s does not run under %s.call, so it may skip the span, gate, lock, release or ensure",
				path, typeName, function.Name.Name, receiver)
		}
	}
	require.GreaterOrEqual(t, checked, 13, "the scan found fewer public methods than the Migrator and Seeder have")
}

func TestOnlyTheCallProtocolTakesItsSteps(t *testing.T) {
	t.Parallel()

	for path, file := range parsePackage(t) {
		if path == protocolFile {
			continue
		}
		ast.Inspect(file, func(node ast.Node) bool {
			selector, isSelector := node.(*ast.SelectorExpr)
			if !isSelector {
				return true
			}
			if owner, isIdent := selector.X.(*ast.Ident); isIdent && owner.Name == "observe" && selector.Sel.Name == "From" {
				t.Errorf("%s opens a span outside %s", path, protocolFile)
			}
			if slices.Contains(protocolSteps, selector.Sel.Name) {
				t.Errorf("%s calls %s outside %s, so a public method can take a protocol step out of order", path, selector.Sel.Name, protocolFile)
			}
			return true
		})
	}
}
