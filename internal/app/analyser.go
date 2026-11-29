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

package app

import (
	"context"
	"fmt"

	"seagull.sh/seagull/internal/diag"
	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/fault"
	"seagull.sh/seagull/internal/pipeline"
	"seagull.sh/seagull/internal/sqlanalysis"
	"seagull.sh/seagull/internal/sqlmodel"
)

// Analysis holds the SQL facts of one run.
type Analysis = sqlanalysis.Analysis

// Analyser analyses migrations and queries for one dialect.
type Analyser struct {
	// pipeline owns the shared SQL stages.
	pipeline *pipeline.Analyser
}

// NewAnalyser builds the SQL stages for a dialect.
//
// Takes engine (dialect.DialectPort) which analyses the SQL.
// Takes options (...AnalysisOption) which configure the sources and SQL policy.
//
// Returns *Analyser which is ready to run.
// Returns error when the configuration cannot be used.
func NewAnalyser(engine dialect.DialectPort, options ...AnalysisOption) (*Analyser, error) {
	settings := newSettings()
	for index, option := range options {
		if option == nil {
			settings.reject("NewAnalyser: option %d is nil", index)
			continue
		}
		option(settings)
	}
	config, err := settings.pipelineConfig(engine)
	if err != nil {
		return nil, err
	}
	built, err := pipeline.NewAnalyser(config)
	if err != nil {
		return nil, err
	}
	return &Analyser{pipeline: built}, nil
}

// Analyser returns the SQL analyser used by generation.
//
// Returns *Analyser which shares the generator's SQL stages.
func (g *Generator) Analyser() *Analyser {
	if g == nil {
		return nil
	}
	return g.analyser
}

// Analyse reads SQL schema and query facts.
//
// Takes input (AnalysisInput) which supplies the SQL sources.
//
// Returns *Analysis which holds the catalogue, queries and findings.
// Returns error when the run cannot finish.
func (a *Analyser) Analyse(ctx context.Context, input AnalysisInput) (*Analysis, error) {
	if a == nil || a.pipeline == nil {
		return nil, fmt.Errorf("analyser was not made by seagull.NewAnalyser: %w", fault.ErrInvalidConfig)
	}
	return a.pipeline.Analyse(ctx, input)
}

// Catalogue builds the schema without reading query files.
//
// Takes input (AnalysisInput) which supplies migrations when there is no schema source.
//
// Returns *sqlmodel.Catalogue which holds the schema.
// Returns []diag.SourceError which holds the findings.
// Returns error when the run cannot finish.
func (a *Analyser) Catalogue(ctx context.Context, input AnalysisInput) (*sqlmodel.Catalogue, []diag.SourceError, error) {
	if a == nil || a.pipeline == nil {
		return nil, nil, fmt.Errorf("analyser was not made by seagull.NewAnalyser: %w", fault.ErrInvalidConfig)
	}
	return a.pipeline.Catalogue(ctx, input)
}
