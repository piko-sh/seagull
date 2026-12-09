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
	"go/token"
	"go/types"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/tools/go/packages"

	"seagull.sh/seagull/internal/testkit"
)

type facadeMirror struct {
	model    string
	facades  []string
	excluded []string
}

func TestDialectFacadesNameEveryPartOfTheModel(t *testing.T) {
	mirrors := []facadeMirror{
		{
			model:    modulePath + "/internal/dialect/ast",
			facades:  []string{modulePath + "/sdk/dialect/dialect_ast"},
			excluded: []string{"RowShapeOf"},
		},
		{
			model:   modulePath + "/internal/dialect",
			facades: []string{modulePath + "/sdk/dialect/dialect_kit", modulePath + "/sdk/dialect"},
			excluded: []string{
				"AnalysisDialect", "BuiltinServerInfo", "Capabilities", "CapabilitiesOf", "ForAnalysis",
				"JSONOperators", "MaterializedViewRowType", "RowTypeRelations", "ServerInfo", "TableRowType",
				"Unwrap", "ViewRowType",
			},
		},
		{
			model:   modulePath + "/internal/sqlmodel",
			facades: []string{modulePath + "/sdk/dialect"},
			excluded: []string{
				"AllowedColumn", "AnalysedQuery", "CustomDataAccess", "CustomFunctionConfig", "CustomNullability",
				"GroupedProjection", "OutputColumn", "ParameterDirectiveKind", "QueryCommand", "QueryParameter",
				"ResolveCustomDataAccess", "ResolveCustomNullability", "ResultShape", "RowQuantifier", "RowShape",
				"SQLSegment", "SQLSegmentKind", "SQLTemplate",
			},
		},
	}
	patterns := []string{}
	for _, mirror := range mirrors {
		patterns = append(patterns, mirror.model)
		patterns = append(patterns, mirror.facades...)
	}
	loaded, err := packages.Load(&packages.Config{
		Mode:    packages.NeedName | packages.NeedTypes,
		Context: t.Context(),
		Dir:     ".",
		Env:     testkit.ToolchainEnvironment(),
		Tests:   false,
	}, patterns...)
	require.NoError(t, err)
	require.Zero(t, packages.PrintErrors(loaded), "the model and its facades must type-check")
	scopes := map[string]*types.Scope{}
	for _, loadedPackage := range loaded {
		scopes[loadedPackage.PkgPath] = loadedPackage.Types.Scope()
	}

	for _, mirror := range mirrors {
		var missing []string
		for _, name := range scopes[mirror.model].Names() {
			if !token.IsExported(name) || slices.Contains(mirror.excluded, name) {
				continue
			}
			named := slices.ContainsFunc(mirror.facades, func(facade string) bool {
				return scopes[facade].Lookup(name) != nil
			})
			if !named {
				missing = append(missing, name)
			}
		}
		require.Empty(t, missing, "%s names these, and no facade of %v does", mirror.model, mirror.facades)
	}
}
