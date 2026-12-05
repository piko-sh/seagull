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

package main

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGeneratedAliasesAndFacadeSurfaceFollowOnlyTheTable(t *testing.T) {
	t.Chdir(t.TempDir())
	require.NoError(t, os.MkdirAll("internal/diag", 0o700))
	declarations := "package diag\nconst (\n// CodeSecond documents the second code.\nCodeSecond = \"Q002\"\n" +
		"// CodeFirst documents the first code.\nCodeFirst = \"Q001\"\n// unused is private.\nunused = 3\n)\n"
	table := "package diag\nvar unrelated = []CodeInfo{{Code: unused}}\nvar codeTable = []CodeInfo{{Code: CodeFirst},{Code: CodeSecond}}\n"
	require.NoError(t, os.WriteFile(declarationFile, []byte(declarations), outputPermissions))
	require.NoError(t, os.WriteFile(tableFile, []byte(table), outputPermissions))
	require.NoError(t, generate(false))
	require.NoError(t, generate(true))
	for _, file := range []string{publicFile, surfaceFile} {
		content, err := os.ReadFile(file)
		require.NoError(t, err)
		assert.Contains(t, string(content), "CodeFirst")
		assert.Contains(t, string(content), "CodeSecond")
		assert.NotContains(t, string(content), "unused")
		require.NoError(t, os.WriteFile(file, []byte("stale"), outputPermissions))
		require.ErrorContains(t, generate(true), file+" is stale")
		require.NoError(t, os.WriteFile(file, content, outputPermissions))
	}
	require.NoError(t, os.WriteFile(tableFile, []byte("package diag\nvar codeTable = []CodeInfo{{Code: \"Q099\"}}\n"), outputPermissions))
	require.ErrorContains(t, generate(false), "row 1 needs a Code constant")
	require.NoError(t, os.WriteFile(tableFile, []byte("package diag\nvar codeTable = []CodeInfo{{Code: CodeFirst}, {Code: CodeFirst}}\n"), outputPermissions))
	require.ErrorContains(t, generate(false), "row 2 repeats CodeFirst")
}
