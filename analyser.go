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

package seagull

import (
	"context"

	"seagull.sh/seagull/internal/app"
	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/sqlmodel"
)

// Analyser analyses a dialect's SQL schema and queries. Its API is experimental.
type Analyser struct {
	// analyser owns the SQL stages for this dialect.
	analyser *app.Analyser
}

// NewAnalyser creates an analyser for a dialect.
//
// Takes engine (dialect.Dialect) which parses and resolves SQL.
// Takes options (...AnalysisOption) which configure the SQL sources, policy and limits.
//
// Returns *Analyser which uses the configured sources and dialect.
// Returns error when the dialect or configuration cannot be used.
func NewAnalyser(engine dialect.Dialect, options ...AnalysisOption) (*Analyser, error) {
	a, err := app.NewAnalyser(dialect.Unwrap(engine), append([]AnalysisOption{externalSchemaFiles()}, options...)...)
	if err != nil {
		return nil, err
	}
	return &Analyser{analyser: a}, nil
}

// Analyse resolves the schema and queries and collects SQL diagnostics.
//
// Takes input (AnalysisInput) which supplies the SQL sources.
//
// Returns *Analysis which holds the resolved catalogue, queries and findings.
// Returns error when the run cannot finish.
func (a *Analyser) Analyse(ctx context.Context, input AnalysisInput) (*Analysis, error) {
	var impl *app.Analyser
	if a != nil {
		impl = a.analyser
	}
	return impl.Analyse(ctx, input)
}

// Catalogue builds the schema without reading queries.
//
// Takes input (AnalysisInput) which supplies migrations when no source is configured.
//
// Returns *sqlmodel.Catalogue which holds the resolved schema.
// Returns []SourceError which holds the schema findings.
// Returns error when the run cannot finish.
func (a *Analyser) Catalogue(ctx context.Context, input AnalysisInput) (*sqlmodel.Catalogue, []SourceError, error) {
	var impl *app.Analyser
	if a != nil {
		impl = a.analyser
	}
	return impl.Catalogue(ctx, input)
}
