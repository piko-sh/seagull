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

package check

import (
	"context"
	"fmt"

	"seagull.sh/seagull/internal/diag"
	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/sqlmodel"
)

// untypedBranchPass warns when an untyped conditional branch defaults to text where the
// query expects another type.
type untypedBranchPass struct {
	// dialect holds the dialect's placeholder syntax for the suggested cast.
	dialect *dialectFacts
}

// Analyse reports conditional branch parameters that need a non-text type.
//
// Takes subject (*DiagnosticContext) which holds the query and raw analysis.
//
// Returns []diag.SourceError which holds any Q063 warnings produced.
func (p *untypedBranchPass) Analyse(_ context.Context, subject *DiagnosticContext) []diag.SourceError {
	if p.dialect == nil || subject.RawAnalysis == nil || len(subject.RawAnalysis.UntypedBranches) == 0 {
		return nil
	}
	parameters := indexQueryParameters(subject.Query.Parameters)
	problems := newQueryReporter(subject.Filename, subject.Query.SQL, subject.Query.Line)
	for _, site := range subject.RawAnalysis.UntypedBranches {
		parameter := parameters[site.Parameter]
		if !expectsNonTextType(parameter) {
			continue
		}
		typeName := parameter.SQLType.EngineName
		if typeName == "" {
			typeName = parameter.SQLType.Category.String()
		}
		failure := "refuses to assign it"
		if site.Compared {
			failure = "finds no operator to compare it with"
		}
		placeholder := formatPlaceholder(parameter, p.dialect.info.Placeholders)
		message := fmt.Sprintf("the server resolves %s with only untyped parameters to text, not %s, so it %s and the query "+
			"fails at run time; cast at least one branch explicitly, such as %s::%s",
			site.Construct, typeName, failure, placeholder, typeName)
		problems.add(site.Span, diag.CodeEngineReading, diag.SeverityWarning, message, "", diag.Subject{})
	}
	return problems.finish()
}

// indexQueryParameters builds a lookup from parameter number to parameter.
//
// Takes parameters ([]sqlmodel.QueryParameter) which supplies the entries to index.
//
// Returns map[int]*sqlmodel.QueryParameter which points into parameters by positive
// parameter number.
func indexQueryParameters(parameters []sqlmodel.QueryParameter) map[int]*sqlmodel.QueryParameter {
	indexed := make(map[int]*sqlmodel.QueryParameter, len(parameters))
	for index := range parameters {
		if parameters[index].Number > 0 {
			indexed[parameters[index].Number] = &parameters[index]
		}
	}
	return indexed
}

// expectsNonTextType reports whether a parameter has a known type other than text.
//
// Takes parameter (*sqlmodel.QueryParameter) which is the resolved parameter, or nil.
//
// Returns bool which is false for nil, unknown types and text.
func expectsNonTextType(parameter *sqlmodel.QueryParameter) bool {
	if parameter == nil {
		return false
	}
	category := parameter.SQLType.Category
	return category != sqlmodel.TypeCategoryUnknown && category != sqlmodel.TypeCategoryText
}

// formatPlaceholder spells a parameter using the dialect's placeholder syntax.
//
// Takes parameter (*sqlmodel.QueryParameter) which supplies the name or number.
// Takes syntax (dialect.Placeholders) which describes the dialect's placeholder forms.
//
// Returns string which is the formatted placeholder.
func formatPlaceholder(parameter *sqlmodel.QueryParameter, syntax dialect.Placeholders) string {
	if parameter.Placeholder != "" {
		for _, sigil := range syntax.Sigils {
			if sigil.Kind == dialect.PlaceholderNamed {
				return sigil.Render(parameter.Number, parameter.Placeholder, "")
			}
		}
		return parameter.Placeholder
	}
	return syntax.Execution.Render(parameter.Number, "", "")
}
