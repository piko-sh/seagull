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

package sqlite_cgo_test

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

const (
	functionSpec       = "../../../internal/dialect/sqlite/builtin_functions.spec"
	mattnMathFunctions = "github.com/mattn/go-sqlite3 builds SQLite without the math functions unless built with the sqlite_math_functions tag"
	mattnFTS5          = "github.com/mattn/go-sqlite3 builds SQLite without FTS5 unless built with the sqlite_fts5 tag"
	mattnDriver        = "sqlite3"
)

func fuzzSuite() harness.FuzzSuite {
	return harness.FuzzSuite{
		Engine:  "sqlite",
		Dialect: func() dialect.Dialect { return dialect_engine_sqlite.New() },
		Open: func(t *testing.T) *sql.DB {
			t.Helper()
			database, err := sql.Open(mattnDriver, filepath.Join(t.TempDir(), "fuzz.db"))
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
		Driver:           harness.Driver{Module: "github.com/mattn/go-sqlite3", Import: "github.com/mattn/go-sqlite3", Name: mattnDriver},
		BuildEnvironment: []string{"CGO_ENABLED=1"},
		OpenNative: func(t *testing.T) (*sql.DB, string) {
			t.Helper()
			connection := filepath.Join(t.TempDir(), "native.db")
			database, err := sql.Open(mattnDriver, connection)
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
		"acos":      mattnMathFunctions,
		"acosh":     mattnMathFunctions,
		"asin":      mattnMathFunctions,
		"asinh":     mattnMathFunctions,
		"atan":      mattnMathFunctions,
		"atan2":     mattnMathFunctions,
		"atanh":     mattnMathFunctions,
		"ceil":      mattnMathFunctions,
		"ceiling":   mattnMathFunctions,
		"cos":       mattnMathFunctions,
		"cosh":      mattnMathFunctions,
		"degrees":   mattnMathFunctions,
		"exp":       mattnMathFunctions,
		"floor":     mattnMathFunctions,
		"ln":        mattnMathFunctions,
		"log":       mattnMathFunctions,
		"log10":     mattnMathFunctions,
		"log2":      mattnMathFunctions,
		"mod":       mattnMathFunctions,
		"pi":        mattnMathFunctions,
		"pow":       mattnMathFunctions,
		"power":     mattnMathFunctions,
		"radians":   mattnMathFunctions,
		"sin":       mattnMathFunctions,
		"sinh":      mattnMathFunctions,
		"sqrt":      mattnMathFunctions,
		"tan":       mattnMathFunctions,
		"tanh":      mattnMathFunctions,
		"trunc":     mattnMathFunctions,
		"bm25":      mattnFTS5,
		"highlight": mattnFTS5,
		"soundex":   "github.com/mattn/go-sqlite3 builds SQLite without SQLITE_SOUNDEX",
	}, ANSIQuotes: nil}
}
