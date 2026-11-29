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

package cli

import (
	"bytes"
	"context"
	"database/sql"
	"io"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite"

	"seagull.sh/seagull"
	"seagull.sh/seagull/cmd/internal/config"
	"seagull.sh/seagull/cmd/sgl/internal/output"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_clickhouse"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_sqlite"
)

func TestSchemaDiffFiltersTheClickHouseMigrationProgressTable(t *testing.T) {
	t.Parallel()

	engine := dialect_engine_clickhouse.New()
	configured := &config.Database{Name: "warehouse", Dialect: "clickhouse", Migrate: config.Migrate{
		Namespace: config.DefaultNamespace, HistoryTable: "warehouse_history",
	}}
	opened := &connection{dialect: engine, info: new(engine.Info()), configured: configured}
	analyser, err := seagull.NewAnalyser(engine)
	require.NoError(t, err)

	catalogueFrom := func(ddl string) schemaDump {
		t.Helper()
		files := fstest.MapFS{"001_schema.up.sql": {Data: []byte(ddl)}}
		catalogue, diagnostics, err := analyser.Catalogue(t.Context(), seagull.AnalysisInput{Migrations: files, MigrationDir: "."})
		require.NoError(t, err)
		require.Empty(t, diagnostics)
		return dumpCatalogue(configured.Name, catalogue)
	}
	const orders = "CREATE TABLE orders (id UInt64) ENGINE = Memory;"
	expected := catalogueFrom(orders)
	live := catalogueFrom(orders + `
CREATE TABLE warehouse_history_progress (id UInt64) ENGINE = Memory;
CREATE TABLE warehouse_history_progress_notes (id UInt64) ENGINE = Memory;`)
	const progress = "+ table default.warehouse_history_progress is in the database but not the migrations"
	const user = "+ table default.warehouse_history_progress_notes is in the database but not the migrations"
	require.Equal(t, []string{progress, user}, diffSchemas(expected, live, nil))
	require.Equal(t, []string{user}, diffSchemas(expected, live, opened.bookkeepingTables()))
}

func TestLiveCatalogueReadsThroughTheOpenConnection(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		cancelled bool
		wantTable bool
	}{
		{name: "the connection already open", cancelled: false, wantTable: true},
		{name: "a cancelled run", cancelled: true, wantTable: false},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			database, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "app.db"))
			require.NoError(t, err)
			t.Cleanup(func() { assert.NoError(t, database.Close()) })
			_, err = database.ExecContext(t.Context(), "CREATE TABLE authors (id INTEGER PRIMARY KEY, name TEXT NOT NULL)")
			require.NoError(t, err)
			configured := &config.Database{Name: "app", Dialect: "sqlite"}
			built := dialect_engine_sqlite.New()
			opened := &connection{
				dialect: built, info: new(built.Info()), database: database, configured: configured, backends: nil,
				loaded: &project{assembled: nil, config: nil, path: "sgl.yaml", databases: []*config.Database{configured}},
				dsn:    "file:/never/opened/twice.db?_pragma=busy_timeout(1)",
			}
			var stderr bytes.Buffer
			inv := &invocation{streams: output.IO{Stdin: nil, Stdout: io.Discard, Stderr: &stderr}, directory: t.TempDir()}
			ctx, cancel := context.WithCancel(t.Context())
			if testCase.cancelled {
				cancel()
			}
			defer cancel()

			catalogue, err := inv.liveCatalogue(ctx, opened)

			if !testCase.wantTable {
				require.ErrorIs(t, err, context.Canceled)
				assert.Equal(t, exitInterrupted, inv.fail(err), "an interrupted introspection is not a database failure")
				return
			}
			require.NoError(t, err)
			assert.Contains(t, dumpCatalogue("app", catalogue).Tables[0].Name, "authors")
		})
	}
}
