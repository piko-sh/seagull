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

package harness

import (
	"testing"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/testkit/fuzzcase"
	"seagull.sh/seagull/sdk/dialect"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_duckdb"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_mysql"
)

func TestStoredHistoryKeepsRuntimeColumnsUntilTheProjectionCloses(t *testing.T) {
	for _, example := range []struct {
		name   string
		engine dialect.Dialect
	}{{"duckdb", dialect_engine_duckdb.New()}, {"mysql", dialect_engine_mysql.New()}} {
		t.Run(example.name, func(t *testing.T) {
			count := 0
			for _, seed := range fuzzcase.HistorySeeds(example.name) {
				model, ok := fuzzcase.DecodeHistory(example.name, seed)
				require.True(t, ok)
				if model.StoredColumns == nil {
					continue
				}
				count++
				checkStoredColumnsCatalogue(t.Context(), t, example.engine, model.StoredColumns, model.StoredColumns.Statements("local-column-source.csv"))
			}
			require.Equal(t, 2, count)
		})
	}
}
