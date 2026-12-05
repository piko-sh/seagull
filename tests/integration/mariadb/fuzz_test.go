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

package mariadb_test

import (
	"database/sql"
	"testing"

	"seagull.sh/seagull/sdk/dialect"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_mariadb"
	"seagull.sh/seagull/tests/integration/internal/harness"
)

const functionSpec = "../../../internal/dialect/mysql/builtin_functions.spec"

func fuzzSuite() harness.FuzzSuite {
	return harness.FuzzSuite{
		Engine:  "mariadb",
		Dialect: func() dialect.Dialect { return dialect_engine_mariadb.New() },
		Open: func(t *testing.T) *sql.DB {
			t.Helper()
			database, _ := harness.IsolatedDatabase(t, "mysql", testConnectionString)
			return database
		},
		ParseType:    harness.MySQLTypeName,
		TypeFunction: "",
		Width:        false,
	}
}

func nativeFuzzSuite() harness.NativeFuzzSuite {
	return harness.NativeFuzzSuite{FuzzSuite: fuzzSuite(),
		Driver:           harness.Driver{Module: "github.com/go-sql-driver/mysql", Import: "github.com/go-sql-driver/mysql", Name: "mysql"},
		BuildEnvironment: nil,
		OpenNative: func(t *testing.T) (*sql.DB, string) {
			t.Helper()
			return harness.IsolatedDatabase(t, "mysql", testConnectionString)
		},
	}
}

func checkSuite() harness.CheckSuite {
	return harness.CheckSuite{Native: nativeFuzzSuite(), FunctionSpec: functionSpec, AbsentFunctions: nil, ANSIQuotes: func() dialect.Dialect { return dialect_engine_mariadb.New(dialect_engine_mariadb.WithANSIQuotes(true)) }}
}
