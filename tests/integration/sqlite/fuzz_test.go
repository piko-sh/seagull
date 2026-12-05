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

package sqlite_test

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/sdk/dialect"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_sqlite"
	"seagull.sh/seagull/tests/integration/internal/harness"
)

const functionSpec = "../../../internal/dialect/sqlite/builtin_functions.spec"

func fuzzSuite() harness.FuzzSuite {
	return harness.FuzzSuite{
		Engine:  "sqlite",
		Dialect: func() dialect.Dialect { return dialect_engine_sqlite.New() },
		Open: func(t *testing.T) *sql.DB {
			t.Helper()
			database, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "fuzz.db"))
			require.NoError(t, err)
			database.SetMaxOpenConns(1)
			t.Cleanup(func() {
				assert.NoError(t, database.Close())
			})
			return database
		},
		ParseType:    harness.SQLiteTypeName,
		TypeFunction: "typeof(%s)",
		Width:        true,
	}
}

func nativeFuzzSuite() harness.NativeFuzzSuite {
	return harness.NativeFuzzSuite{FuzzSuite: fuzzSuite(),
		Driver:           harness.Driver{Module: "modernc.org/sqlite", Import: "modernc.org/sqlite", Name: "sqlite"},
		BuildEnvironment: nil,
		OpenNative: func(t *testing.T) (*sql.DB, string) {
			t.Helper()
			connection := filepath.Join(t.TempDir(), "native.db")
			database, err := sql.Open("sqlite", connection)
			require.NoError(t, err)
			t.Cleanup(func() {
				assert.NoError(t, database.Close())
			})
			return database, connection
		},
	}
}

func checkSuite() harness.CheckSuite {
	return harness.CheckSuite{Native: nativeFuzzSuite(), FunctionSpec: functionSpec, AbsentFunctions: map[string]string{
		"matchinfo": "an FTS3 and FTS4 function, and modernc.org/sqlite builds SQLite without FTS3 and FTS4, as the SQLite dialect reference records",
	}, ANSIQuotes: nil}
}
