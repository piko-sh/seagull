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

package duckdb_test

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/sdk/dialect"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_duckdb"
	"seagull.sh/seagull/tests/integration/internal/harness"
)

const functionSpec = "../../../internal/dialect/duckdb/builtin_functions.spec"

func fuzzSuite() harness.FuzzSuite {
	return harness.FuzzSuite{
		Engine:  "duckdb",
		Dialect: func() dialect.Dialect { return dialect_engine_duckdb.New() },
		Open: func(t *testing.T) *sql.DB {
			t.Helper()
			database, err := sql.Open("duckdb", filepath.Join(t.TempDir(), "fuzz.db"))
			require.NoError(t, err)
			database.SetMaxOpenConns(1)
			t.Cleanup(func() {
				assert.NoError(t, database.Close())
			})
			return database
		},
		ParseType:    harness.DuckDBTypeName,
		TypeFunction: "typeof(%s)",
		Width:        true,
	}
}

func nativeFuzzSuite() harness.NativeFuzzSuite {
	return harness.NativeFuzzSuite{FuzzSuite: fuzzSuite(),
		Driver:           harness.Driver{Module: "github.com/duckdb/duckdb-go/v2", Import: "github.com/duckdb/duckdb-go/v2", Name: "duckdb"},
		BuildEnvironment: []string{"CGO_ENABLED=1"},
		OpenNative: func(t *testing.T) (*sql.DB, string) {
			t.Helper()
			connection := filepath.Join(t.TempDir(), "native.db")
			database, err := sql.Open("duckdb", connection)
			require.NoError(t, err)
			t.Cleanup(func() {
				assert.NoError(t, database.Close())
			})
			return database, connection
		},
	}
}

func checkSuite() harness.CheckSuite {
	return harness.CheckSuite{Native: nativeFuzzSuite(), FunctionSpec: functionSpec, AbsentFunctions: nil, ANSIQuotes: nil}
}
