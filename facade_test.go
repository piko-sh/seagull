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
	"testing"

	"seagull.sh/seagull"
	"seagull.sh/seagull/internal/apitest"
)

func TestFacadeAPI(t *testing.T) {
	surface := apitest.Surface{
		"WithCanonicalPrefixHints":    seagull.WithCanonicalPrefixHints,
		"WithNonNullElements":         seagull.WithNonNullElements,
		"Generator":                   seagull.Generator{},
		"New":                         seagull.New,
		"CustomNullability":           seagull.CustomNullability(""),
		"CustomDataAccess":            seagull.CustomDataAccess(""),
		"CustomFunctionNullabilities": seagull.CustomFunctionNullabilities,
		"CustomFunctionDataAccesses":  seagull.CustomFunctionDataAccesses,
		"JSONCases":                   seagull.JSONCases,
		"CheckTypeOverride":           seagull.CheckTypeOverride,
		"CheckCustomFunction":         seagull.CheckCustomFunction,
		"CheckPackageName":            seagull.CheckPackageName,
		"FieldError":                  seagull.FieldError{},
		"ContextWithLogger":           seagull.ContextWithLogger,

		"Input":             seagull.Input{},
		"Result":            seagull.Result{},
		"DetailedResult":    seagull.DetailedResult{},
		"Report":            seagull.Report{},
		"DiagnosticsError":  seagull.DiagnosticsError{},
		"SchemaSourcePort":  (*seagull.SchemaSourcePort)(nil),
		"TypeOverride":      seagull.TypeOverride{},
		"CustomFunction":    seagull.CustomFunction{},
		"TypeSlots":         seagull.TypeSlots{},
		"Slot":              seagull.Slot{},
		"GoType":            seagull.GoType{},
		"QueryNames":        seagull.QueryNames{},
		"Interface":         seagull.Interface{},
		"JSONTags":          seagull.JSONTags{},
		"JSONCase":          seagull.JSONCase(""),
		"JSONCaseAsWritten": seagull.JSONCaseAsWritten,
		"JSONCaseSnake":     seagull.JSONCaseSnake,
		"JSONCaseCamel":     seagull.JSONCaseCamel,
		"JSONCasePascal":    seagull.JSONCasePascal,

		"AnalysisOption":               seagull.AnalysisOption(nil),
		"WithNullabilityOverrides":     seagull.WithNullabilityOverrides,
		"NullabilityOverride":          seagull.NullabilityOverride{},
		"NewAnalyser":                  seagull.NewAnalyser,
		"Analyser":                     (*seagull.Analyser)(nil),
		"AnalysisInput":                seagull.AnalysisInput{},
		"Analysis":                     seagull.Analysis{},
		"Option":                       (*seagull.Option)(nil),
		"WithEmitter":                  seagull.WithEmitter,
		"WithPreset":                   seagull.WithPreset,
		"WithDirectivePrefixes":        seagull.WithDirectivePrefixes,
		"WithForeignDirectivePrefixes": seagull.WithForeignDirectivePrefixes,
		"WithTypeOverrides":            seagull.WithTypeOverrides,
		"WithPackageNames":             seagull.WithPackageNames,
		"WithCustomFunctions":          seagull.WithCustomFunctions,
		"WithSchemaSource":             seagull.WithSchemaSource,
		"WithRuntimeTables":            seagull.WithRuntimeTables,
		"WithLogger":                   seagull.WithLogger,
		"WithObserver":                 seagull.WithObserver,
		"WithClock":                    seagull.WithClock,
		"WithMaxFileBytes":             seagull.WithMaxFileBytes,
		"WithMaxTotalBytes":            seagull.WithMaxTotalBytes,
		"WithMaxFiles":                 seagull.WithMaxFiles,
		"WithMaxQueries":               seagull.WithMaxQueries,
		"WithMaxDiagnostics":           seagull.WithMaxDiagnostics,
		"WithSkipFailingQueries":       seagull.WithSkipFailingQueries,

		"Preset":        seagull.Preset{},
		"Directives":    seagull.Directives{},
		"DefaultPreset": seagull.DefaultPreset,

		"WriteOption":         seagull.WriteOption(nil),
		"WriteFiles":          seagull.WriteFiles,
		"WithPrune":           seagull.WithPrune,
		"WithHeader":          seagull.WithHeader,
		"WithLegacyHeaders":   seagull.WithLegacyHeaders,
		"WithPermissions":     seagull.WithPermissions,
		"FormatDirectives":    seagull.FormatDirectives,
		"FormatDirectivesFor": seagull.FormatDirectivesFor,

		"ErrInvalidConfig": seagull.ErrInvalidConfig,
		"ErrLimit":         seagull.ErrLimit,
		"ErrParse":         seagull.ErrParse,
		"ErrPanic":         seagull.ErrPanic,
		"ErrDiagnostics":   seagull.ErrDiagnostics,
		"ErrNoSource":      seagull.ErrNoSource,
		"ErrInvalidPrefix": seagull.ErrInvalidPrefix,
		"ErrFileTooLarge":  seagull.ErrFileTooLarge,
		"ErrMalformedSQL":  seagull.ErrMalformedSQL,

		"SourceOrigin":      seagull.SourceOrigin(0),
		"OriginUnspecified": seagull.OriginUnspecified,
		"OriginMigration":   seagull.OriginMigration,
		"OriginQuery":       seagull.OriginQuery,
		"OriginSchema":      seagull.OriginSchema,
		"SourceError":       seagull.SourceError{},
		"ErrorSeverity":     seagull.ErrorSeverity(0),
		"SeverityError":     seagull.SeverityError,
		"SeverityWarning":   seagull.SeverityWarning,
		"SeverityHint":      seagull.SeverityHint,
		"CodeInfo":          seagull.CodeInfo{},
		"Codes":             seagull.Codes,
		"LookupCode":        seagull.LookupCode,
		"Presentation":      seagull.Presentation{},
		"Present":           seagull.Present,
		"WriteText":         seagull.WriteText,
		"DidYouMean":        seagull.DidYouMean,

		"CodegenVersion": seagull.CodegenVersion,
		"Version":        seagull.Version,
	}

	for name, code := range diagnosticCodeConstants {
		surface[name] = code
	}
	apitest.Check(t, surface, "facade_test.golden.yaml")
}
