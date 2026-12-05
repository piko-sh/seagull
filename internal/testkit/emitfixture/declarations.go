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

// Package emitfixture builds emission requests for tests that supply analysed SQL
// directly.
package emitfixture

import (
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// CheckDeclarations compares a helper's complete type-checked package scope with its
// recorded names under the fixture's vocabulary.
//
// Takes t (*testing.T) which reports a difference.
// Takes name (string) which names the fixture under testdata/helper_scopes.
// Takes declarations ([]string) which contains the package-level symbols.
func CheckDeclarations(t *testing.T, name string, declarations []string) {
	t.Helper()
	contents, err := fs.ReadFile(os.DirFS("testdata/helper_scopes"), name+".txt")
	require.NoError(t, err)
	require.Equal(t, strings.Fields(string(contents)), slices.Sorted(slices.Values(declarations)))
}
