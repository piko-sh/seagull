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

package analyse

import (
	"context"

	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/directive"
	"seagull.sh/seagull/internal/resolve"
	"seagull.sh/seagull/internal/sqlmodel"
)

// resolveQueryParameters resolves query parameters and records assigned sortable ordinals
// in their source directives.
//
// Takes typing (*resolve.TypeResolver) which resolves SQL parameter types.
// Takes raw (*ast.RawQueryAnalysis) which contains the parsed query.
// Takes scope (*resolve.ScopeChain) which resolves names visible at this point in the
// query.
// Takes declarations ([]*directive.ParameterDirective) which lists the parameter
// directives in source order.
//
// Returns []sqlmodel.QueryParameter which holds the resolved parameters.
// Returns []*resolve.Error which lists the parameter resolution problems.
func resolveQueryParameters(
	ctx context.Context,
	typing *resolve.TypeResolver,
	raw *ast.RawQueryAnalysis,
	scope *resolve.ScopeChain,
	declarations []*directive.ParameterDirective,
) ([]sqlmodel.QueryParameter, []*resolve.Error) {
	hints := parameterHints(declarations)
	parameters, problems := typing.ResolveParameters(ctx, raw, scope, hints)
	for index := range hints {
		if hints[index].Kind == sqlmodel.ParameterDirectiveSortable {
			declarations[index].Number = hints[index].Number
		}
	}
	return parameters, problems
}

// parameterHints copies declarations into resolution hints without changing their
// spelling or optional settings.
//
// Takes declarations ([]*directive.ParameterDirective) which lists the parameter
// directives in source order.
//
// Returns []resolve.ParameterHint which preserves directive order and distinguishes nil
// from an empty list.
func parameterHints(declarations []*directive.ParameterDirective) []resolve.ParameterHint {
	if declarations == nil {
		return nil
	}
	hints := make([]resolve.ParameterHint, len(declarations))
	for index, source := range declarations {
		hints[index] = resolve.ParameterHint{
			TypeHint:        source.TypeHint,
			Nullable:        source.Nullable,
			DefaultValue:    source.DefaultValue,
			MaxValue:        source.MaxValue,
			NonNullElements: source.NonNullElements,
			Name:            source.Name,
			Anchor:          source.Anchor,
			LookupName:      source.DirectiveName,
			Columns:         source.Columns,
			Number:          source.Number,
			Kind:            source.Kind,
			IsOptional:      source.IsOptional,
			IsSlice:         source.IsSlice,
		}
	}
	return hints
}
