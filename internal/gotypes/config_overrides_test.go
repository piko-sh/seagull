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

package gotypes

import (
	"testing"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/diag"
	"seagull.sh/seagull/internal/diagbuild"
	"seagull.sh/seagull/internal/gomodel"
	"seagull.sh/seagull/internal/sqlmodel"
)

func TestConfiguredDestinationsReportUnusableGoTypes(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name        string
		override    TypeOverride
		wantMessage string
	}{
		{
			name:        "spaced name on a column",
			override:    TypeOverride{Column: "users.settings", GoPackage: "", GoName: "bad type"},
			wantMessage: `type override for column "users.settings": go type "bad type" is unusable: "bad type" is not a Go type name`,
		},
		{
			name:        "map on a column",
			override:    TypeOverride{Column: "users.settings", GoPackage: "", GoName: "map[string]int"},
			wantMessage: `"map[string]int" is not a Go type name`,
		},
		{
			name:        "numeric name on a column",
			override:    TypeOverride{Column: "users.settings", GoPackage: "example.com/menu", GoName: "123"},
			wantMessage: `go type "example.com/menu.123" is unusable`,
		},
		{
			name:        "spaced name on a SQL type",
			override:    TypeOverride{SQLTypeName: "text", GoPackage: "", GoName: "not a type"},
			wantMessage: `type override for SQL type "text": go type "not a type" is unusable`,
		},
		{
			name:        "invalid import path on a SQL type",
			override:    TypeOverride{SQLTypeName: "text", GoPackage: "example.com/my menu", GoName: "Text"},
			wantMessage: `"example.com/my menu" is not a valid import path`,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			diagnostic, unusable := UnusableTypeOverride(testCase.override)

			require.True(t, unusable)
			require.Equal(t, diag.CodeUnusableGoTypeOverride, diagnostic.Code)
			require.Equal(t, diag.SeverityError, diagnostic.Severity)
			require.Contains(t, diagnostic.Message, testCase.wantMessage)
		})
	}
}

func TestMigrationDestinationDiagnosticsPreserveValueSpans(t *testing.T) {
	for _, spelling := range []string{"uuid.UUID", "pkg.", "bad type", "map[string]int", "example.com/menu.123", "github.com/google/uuid.UUID"} {
		t.Run(spelling, func(t *testing.T) {
			decl := sqlmodel.TypeDeclaration{Text: spelling, Target: "users.id", Filename: "001_init.up.sql", Span: diagbuild.TextSpan{Line: 3, Column: 30, EndLine: 3, EndColumn: 40}}
			overlay := Overlay{Declarations: make(map[sqlmodel.TypeDeclaration]*gomodel.GoType)}
			findings := overlay.ReadSchema(&sqlmodel.Catalogue{TypeDeclarations: []sqlmodel.TypeDeclaration{decl, decl}}, nil)
			if spelling == "uuid.UUID" || spelling == "github.com/google/uuid.UUID" {
				require.Empty(t, findings)
				require.NotNil(t, overlay.Destination(&decl))
				return
			}
			require.Len(t, findings, 1)
			found := findings[0]
			require.Equal(t, diag.CodeUnusableGoTypeOverride, found.Code)
			require.Equal(t, diag.SeverityError, found.Severity)
			require.Equal(t, decl.Filename, found.Filename)
			require.Equal(t, []int{3, 30, 3, 40}, []int{found.Line, found.Column, found.EndLine, found.EndColumn})
			require.Contains(t, found.Message, spelling)
		})
	}
}
