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

package facade_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/testkit"
)

func TestGeneratedContainerBindings(t *testing.T) {
	for _, target := range runtimeTargets() {
		switch target.name {
		case "clickhouse_native":
			target.schema = "CREATE TABLE records (id UInt64, tags Map(String, Array(Nullable(Int32))), payload Tuple(label String, total Int64)) " +
				"ENGINE = MergeTree ORDER BY id;"
			target.queries = "-- sgl.query(StoreRecord, exec)\nINSERT INTO records (tags, payload) VALUES " +
				"({tags:Map(String, Array(Nullable(Int32)))}, {payload:Tuple(label String, total Int64)});"
			target.fixtures = []string{"clickhouse_container_test.go"}
		case "duckdb":
			target.schema = "CREATE TABLE records(id INTEGER PRIMARY KEY, tags MAP(VARCHAR, INTEGER[]), payload STRUCT(label VARCHAR, total BIGINT));"
			target.queries = "-- sgl.query(StoreRecord, exec)\nINSERT INTO records(tags,payload) VALUES ($1, $2);"
			target.fixtures = []string{"duckdb_container_test.go"}
		default:
			continue
		}
		t.Run(target.name, func(t *testing.T) {
			if target.cgo && !cgoCompilerFound() {
				t.Skip("the DuckDB driver needs a C compiler")
			}
			names := writeRuntimeSources(t, &target, t.TempDir(), false)
			environment := []string{workspaceAuto}
			if target.cgo {
				environment = append(environment, cgoEnabled)
			}
			args := append([]string{"test", "-count=1"}, names...)
			content, err := testkit.GoCommand(t, "", environment, args...).CombinedOutput()
			require.NoError(t, err, "%s", content)
		})
	}
}
