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

package dialecttest_test

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/app"
	"seagull.sh/seagull/internal/sqlanalysis"
)

var updateAnalysis = flag.Bool("update-analysis", false, "record each dialect's analysis document")

func TestAnalysisJSON(t *testing.T) {
	t.Parallel()
	for name, fixture := range conformanceFixtures() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := fstest.MapFS{"migrations/001_items.up.sql": {Data: []byte(fixture.BaseMigration)}, "queries/items.sql": {Data: []byte(fixture.ParamQuery + "\n-- sgl.query(Broken, many)\nSELECT missing_column FROM items;")}}
			analyser, err := app.NewAnalyser(fixture.NewDialect())
			require.NoError(t, err)
			product, err := analyser.Analyse(t.Context(), app.AnalysisInput{Migrations: files, Queries: nil, MigrationDir: "migrations", QueryDir: "queries"})
			require.NoError(t, err)
			require.Len(t, product.Queries, 2)
			require.NotEmpty(t, product.Queries[0].Parameters)
			require.NotEmpty(t, product.Diagnostics)
			var out bytes.Buffer
			require.NoError(t, sqlanalysis.WriteJSON(&out, []sqlanalysis.Database{{Name: "store", Dialect: name, Analysis: product}}))
			path := filepath.Join("testdata", "analysis", name+".json")
			if *updateAnalysis {
				require.NoError(t, os.WriteFile(path, out.Bytes(), 0o644))
			}
			golden, err := os.ReadFile(path)
			require.NoError(t, err)
			require.Equal(t, string(golden), out.String())
		})
	}
}
