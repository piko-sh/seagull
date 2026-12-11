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

package catalogue

import (
	"context"
	"fmt"

	"seagull.sh/seagull/internal/diag"
	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/namespace"
	"seagull.sh/seagull/internal/panicguard"
	"seagull.sh/seagull/internal/schema"
	"seagull.sh/seagull/internal/sqlmodel"
)

// applyExternalDDL replays analysis-only scripts and marks their tables, views and enums
// as external.
//
// Search-path and domain-comment changes from external scripts are cleared so they cannot
// affect migrations or declared schema scripts.
//
// Takes scripts ([]schema.DDLScript) which hold the external DDL in replay order.
//
// Returns []diag.SourceError which holds replay diagnostics, with file locations tagged
// diag.OriginSchema.
// Returns error which wraps the cause when the context is cancelled.
func (b *catalogueBuilder) applyExternalDDL(ctx context.Context, scripts []schema.DDLScript) ([]diag.SourceError, error) {
	if len(scripts) == 0 {
		return nil, nil
	}
	previousWithoutOrigins := b.withoutOrigins
	previousExternal := b.external
	b.withoutOrigins = true
	b.external = true
	defer func() {
		b.withoutOrigins = previousWithoutOrigins
		b.external = previousExternal
		b.searchPaths = newSearchPaths(b.searchPaths.start)
		b.useSearchPath(b.searchPaths.start)
		b.domainComments = domainCommentScope{}
	}()

	var diagnostics []diag.SourceError
	for index, script := range scripts {
		if cause := context.Cause(ctx); cause != nil {
			return diagnostics, fmt.Errorf("building catalogue from external schemas cancelled: %w", cause)
		}
		applied, err := b.ApplyMigration(ctx, script.Name, []byte(script.Text), index)
		for i := range applied {
			if applied[i].Filename != "" {
				applied[i].Origin = diag.OriginSchema
			}
		}
		diagnostics = append(diagnostics, applied...)
		if err != nil {
			return diagnostics, fmt.Errorf("building catalogue from external schema %s: %w", script.Name, err)
		}
	}
	if cause := context.Cause(ctx); cause != nil {
		return diagnostics, fmt.Errorf("building catalogue from external schemas cancelled: %w", cause)
	}
	return diagnostics, nil
}

// ApplyExternalDDLToCatalogue adds external DDL to an adopted catalogue.
//
// Matching live definitions are kept and marked external. Replay is skipped when the
// catalogue is nil or there are no scripts.
//
// Takes bound (*dialect.AnalysisDialect) which parses and interprets the DDL.
// Takes catalogue (*sqlmodel.Catalogue) which is updated in place with external objects.
// Takes scripts ([]schema.DDLScript) which hold the external DDL in replay order.
// Takes prefixes (namespace.Set) which names the directive prefixes recognised in DDL.
// Takes overrides ([]sqlmodel.ColumnOverride) which supply configured column overrides.
//
// Returns []diag.SourceError which holds replay diagnostics, with file locations tagged
// diag.OriginSchema.
// Returns error when the dialect panics during preparation or the context is cancelled.
func ApplyExternalDDLToCatalogue(
	ctx context.Context,
	bound *dialect.AnalysisDialect,
	catalogue *sqlmodel.Catalogue,
	scripts []schema.DDLScript,
	prefixes namespace.Set,
	overrides []sqlmodel.ColumnOverride,
) ([]diag.SourceError, error) {
	if len(scripts) == 0 || catalogue == nil {
		return nil, nil
	}
	builder, err := panicguard.RunValue(ctx, "catalogue: prepare external DDL replay", func() (*catalogueBuilder, error) {
		prepared := newReplayBuilderForCatalogue(bound, prefixes, catalogue, new(bound.Info()))
		prepared.columnOverrides = readConfiguredColumnOverrides(overrides)
		prepared.adopting = true
		return prepared, nil
	})
	if err != nil {
		return nil, fmt.Errorf("building catalogue from external schemas: %w", err)
	}
	diagnostics, err := builder.applyExternalDDL(ctx, scripts)
	if err != nil {
		return diagnostics, err
	}
	_, finishDiagnostics := finishReplay(ctx, bound.Dialect, builder)
	return append(diagnostics, finishDiagnostics...), nil
}
