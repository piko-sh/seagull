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

package harness

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// runnerFile is the name of a case's runner program.
const runnerFile = "runner.go"

// CheckRunnerSchemas verifies that every embedded runner uses the shared migrations. A
// case exercising a later schema change must explicitly name that SQL in runtimeChanges.
//
// Takes t (*testing.T) which reports a failed check.
// Takes testdata (string) which holds the fixtures.
// Takes runtimeChanges (map[string][]string) which contains changes exercised after
// setup.
func CheckRunnerSchemas(t *testing.T, testdata string, runtimeChanges map[string][]string) {
	t.Helper()
	for _, name := range caseNames(t, testdata) {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(testdata, name, runnerFile)
			references, ddl := runnerSchemaReferences(t, path)
			assert.True(t, references, "runner must use the migration files used for generation")
			assert.Equal(t, runtimeChanges[name], ddl, "schema setup belongs in migrations/")
		})
	}
}

// runnerSchemaReferences walks the actual runner syntax to find migration references and
// every remaining CREATE, ALTER or DROP literal, including constants and list entries.
//
// Takes t (*testing.T) which reports a failed check.
// Takes path (string) which is the runner's Go source.
//
// Returns bool which records whether the runner references its migration fixture.
// Returns []string which holds any handwritten DDL in source order.
func runnerSchemaReferences(t *testing.T, path string) (bool, []string) {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
	require.NoError(t, err)
	var ddl []string
	var referenced bool
	ast.Inspect(file, func(node ast.Node) bool {
		switch expr := node.(type) {
		case *ast.Ident:
			if expr.Name == "caseMigrations" || expr.Name == "applyCaseMigrations" {
				referenced = true
			}
		case *ast.BasicLit:
			if text, ok := runnerDDL(t, expr); ok {
				ddl = append(ddl, text)
			}
		}
		return true
	})
	return referenced, ddl
}

// runnerDDL reads a SQL schema operation from a string literal.
//
// Takes t (*testing.T) which reports a failed check.
// Takes literal (*ast.BasicLit) which supplies the candidate literal.
//
// Returns string which holds the SQL text for a recognised schema operation.
// Returns bool which reports whether the literal contains a schema operation.
func runnerDDL(t *testing.T, literal *ast.BasicLit) (string, bool) {
	t.Helper()
	if literal.Kind != token.STRING {
		return "", false
	}
	text, err := strconv.Unquote(literal.Value)
	require.NoError(t, err)
	words := strings.Fields(text)
	if len(words) > 1 {
		switch strings.ToUpper(words[0]) {
		case "CREATE", "ALTER", "DROP":
			return text, true
		}
	}
	return "", false
}
