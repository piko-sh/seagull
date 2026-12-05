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

//go:build integration

package clickhouse_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/dialect/dialecttest"
	"seagull.sh/seagull/internal/testkit/fakedialect"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_clickhouse"
)

func TestClickHouseDialectFactsHoldOnTheEngine(t *testing.T) {
	database := openMigrationDatabase(t)
	create := "CREATE TABLE facts (id Int64, label String) ENGINE = MergeTree ORDER BY id"
	for _, statement := range []string{
		create,
		"INSERT INTO facts (id, label) VALUES (1, 'one'), (2, 'two'), (3, 'three')",
	} {
		_, err := database.ExecContext(t.Context(), statement)
		require.NoError(t, err)
	}

	engine := dialect_engine_clickhouse.New()
	dialecttest.RunEngineFacts(t, &dialecttest.EngineFixture{
		Database: database, Table: "facts", Dialect: engine, Migration: create, Info: fakedialect.Port(engine).Info(),
	})
}

func TestClickHouseVirtualColumnsFollowTheTableEngine(t *testing.T) {
	database := openMigrationDatabase(t)
	engine := dialect_engine_clickhouse.New()
	testCases := []struct {
		name      string
		migration string
		setup     string
	}{
		{name: "merge tree with a partition key", migration: "CREATE TABLE virtual_parted (id Int64, day Date) ENGINE = MergeTree PARTITION BY day ORDER BY id"},
		{name: "replacing merge tree", migration: "CREATE TABLE virtual_replacing (id Int64, hits UInt32) ENGINE = ReplacingMergeTree(hits) ORDER BY id"},
		{name: "memory", migration: "CREATE TABLE virtual_memory (id Int64) ENGINE = Memory"},
		{name: "log", migration: "CREATE TABLE virtual_log (id Int64) ENGINE = Log"},
		{name: "distributed", migration: "CREATE TABLE virtual_distributed (id Int64) ENGINE = Distributed(default, currentDatabase(), virtual_memory)"},
		{name: "merge", migration: "CREATE TABLE virtual_merge (id Int64) ENGINE = Merge(currentDatabase(), '^virtual_memory$')"},
		{name: "buffer", migration: "CREATE TABLE virtual_buffer (id Int64) ENGINE = Buffer(currentDatabase(), virtual_memory, 1, 10, 100, 10000, 1000000, 10000000, 100000000)"},
		{name: "file", migration: "CREATE TABLE virtual_file (id Int64) ENGINE = File(CSV)", setup: "INSERT INTO virtual_file (id) VALUES (1)"},
		{name: "url", migration: "CREATE TABLE virtual_url (id Int64) ENGINE = URL('http://127.0.0.1:1/rows.csv', CSV)"},
		{name: "null", migration: "CREATE TABLE virtual_null (id Int64) ENGINE = Null"},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			for _, statement := range []string{testCase.migration, testCase.setup} {
				if statement == "" {
					continue
				}
				_, err := database.ExecContext(t.Context(), statement)
				require.NoError(t, err)
			}
			table := strings.Fields(testCase.migration)[2]
			dialecttest.RunHiddenColumnFacts(t, &dialecttest.EngineFixture{
				Database: database, Table: table, Dialect: engine, Migration: testCase.migration, Info: fakedialect.Port(engine).Info(),
			})
		})
	}
}
