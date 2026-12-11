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

package pipeline

import (
	"context"
	"fmt"

	"seagull.sh/seagull/internal/fault"
	"seagull.sh/seagull/internal/schema"
	"seagull.sh/seagull/internal/sqlfile"
)

// readExternalSchemas loads the optional external schema scripts.
//
// When the request sets an external schema path without a filesystem, the path is read
// from the migration filesystem.
//
// Takes request (AnalysisRequest) which supplies the external schema source and fallback.
// Takes budget (*sqlfile.ByteBudget) which caps total bytes read across the run.
//
// Returns []schema.DDLScript which holds the scripts in replay order, or nil when
// external schemas are disabled.
// Returns error which wraps fault.ErrNoSource when a requested schema has no filesystem,
// fault.ErrInvalidConfig when the reader factory is missing or the path is invalid, or
// the reader's error when reading fails.
func (p *Analyser) readExternalSchemas(
	ctx context.Context,
	request AnalysisRequest,
	budget *sqlfile.ByteBudget,
) ([]schema.DDLScript, error) {
	filesystem, target := request.ExternalSchemaSource()
	if filesystem == nil && target == "" {
		return nil, nil
	}
	if filesystem == nil {
		filesystem, _ = request.MigrationSource()
	}
	if filesystem == nil {
		return nil, fmt.Errorf("no external schema files to read: %w", fault.ErrNoSource)
	}
	if p.externalSchemas == nil {
		return nil, fmt.Errorf("no reader for external schema files is configured: %w", fault.ErrInvalidConfig)
	}
	cleaned, err := cleanSchemaPath("external schema", target)
	if err != nil {
		return nil, err
	}
	scripts, err := p.externalSchemas(filesystem, cleaned).ReadDDL(ctx, p.openFiles(budget))
	if err != nil {
		return nil, fmt.Errorf("reading external schemas: %w", err)
	}
	return scripts, nil
}
