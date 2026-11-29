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

	"seagull.sh/seagull/internal/panicguard"
	"seagull.sh/seagull/internal/sqlanalysis"
)

// Analyse builds the catalogue and SQL query facts for a single request.
//
// Takes request (AnalysisRequest) which supplies the SQL files.
//
// Returns *sqlanalysis.Analysis which owns the facts of the run.
// Returns error when analysis cannot finish.
func (p *Analyser) Analyse(ctx context.Context, request AnalysisRequest) (*sqlanalysis.Analysis, error) {
	ctx = p.contextFor(ctx)
	return panicguard.RunValue(ctx, "analyse", func() (*sqlanalysis.Analysis, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		analysed, err := p.analyse(ctx, request)
		if err != nil {
			return nil, err
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return analysed.product(), nil
	})
}

// product returns the catalogue, query facts and diagnostics before generation checks.
//
// Returns *sqlanalysis.Analysis which holds the result.
func (a *analysis) product() *sqlanalysis.Analysis {
	result := &sqlanalysis.Analysis{Catalogue: a.catalogue, Queries: nil, Diagnostics: a.diagnostics}
	for _, block := range a.facts {
		result.Queries = append(result.Queries, block.Query)
	}
	return result
}
