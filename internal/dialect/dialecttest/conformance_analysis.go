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

package dialecttest

import (
	"context"
	"reflect"
	"testing/fstest"

	"seagull.sh/seagull/internal/app"
	"seagull.sh/seagull/internal/testkit/knownfailure"
)

// checkAnalysisMatchesGeneration compares the standalone SQL facts and findings against
// the product captured before generation checks on each dialect's own base migration.
//
// Takes fixture (*Fixture) which supplies the SQL accepted by that dialect.
//
// Returns checkOutcome which reports whether the analysis matches generation.
func checkAnalysisMatchesGeneration(ctx context.Context, _ checkEnvironment, fixture *Fixture) checkOutcome {
	source := fstest.MapFS{
		"migrations/001_items.up.sql": {Data: []byte(fixture.BaseMigration)},
		"queries/items.sql":           {Data: []byte("-- sgl.query(Items, many)\nSELECT id FROM items;\n-- sgl.query(Broken, many)\nSELECT missing_column FROM items;\n")},
	}
	input := app.AnalysisInput{Migrations: source, Queries: nil, MigrationDir: "migrations", QueryDir: "queries", ExternalSchemas: nil, ExternalSchemaDir: ""}
	analyser, err := app.NewAnalyser(fixture.NewDialect())
	if err != nil {
		return knownfailure.Failed("building analyser: %v", err)
	}
	pure, err := analyser.Analyse(ctx, input)
	if err != nil {
		return knownfailure.Failed("analysing fixture: %v", err)
	}
	generator, err := app.New(fixture.NewDialect())
	if err != nil {
		return knownfailure.Failed("building generator: %v", err)
	}
	detailed, err := generator.GenerateDetailed(ctx, app.Input{AnalysisInput: input, Package: "probe", PackagePath: ""})
	if err != nil {
		return knownfailure.Failed("generating fixture: %v", err)
	}
	if len(pure.Queries) != 2 || len(pure.Diagnostics) == 0 || pure.Queries[0].Statement != "SELECT" || pure.Queries[0].Span.EndColumn == 0 ||
		!reflect.DeepEqual(pure, detailed.Analysis) {
		return knownfailure.Failed("standalone and generated analysis differ or lack SQL facts: %v", pure.Diagnostics)
	}
	return passed
}
