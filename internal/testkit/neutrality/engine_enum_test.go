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

package neutrality

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

var engineNamedIdentifier = regexp.MustCompile(`(Postgres|PostgreSQL|CockroachDB|MySQL|MariaDB|SQLite|DuckDB|ClickHouse|Timescale)`)

func countEngineEnumReferences(t *testing.T, root string) map[string]int {
	t.Helper()

	counts := map[string]int{}
	for _, packageRoot := range corePackageRoots {
		walkErr := filepath.WalkDir(filepath.Join(root, packageRoot), func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				if entry.Name() == "testdata" {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			file, parseErr := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
			if parseErr != nil {
				return parseErr
			}
			relative, relErr := filepath.Rel(root, path)
			if relErr != nil {
				return relErr
			}
			ast.Inspect(file, func(node ast.Node) bool {
				selector, isSelector := node.(*ast.SelectorExpr)
				if !isSelector {
					return true
				}
				qualifier, isIdent := selector.X.(*ast.Ident)
				if isIdent && qualifier.Name == "dialect" && engineNamedIdentifier.MatchString(selector.Sel.Name) {
					counts[filepath.ToSlash(relative)]++
				}
				return true
			})
			return nil
		})
		require.NoError(t, walkErr)
	}
	return counts
}

func TestCoreReferencesNoEngineNamedEnums(t *testing.T) {
	counts := countEngineEnumReferences(t, repositoryRoot(t))

	for _, file := range slices.Sorted(maps.Keys(counts)) {
		t.Errorf("%s references %d engine-named dialect identifiers; read a behaviour-named fact or a dialect strategy instead", file, counts[file])
	}
}
