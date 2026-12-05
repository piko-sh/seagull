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
	"context"
	"database/sql"
	"database/sql/driver"
	"testing"

	duckdb "github.com/duckdb/duckdb-go/v2"
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/sdk/dialect"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_duckdb"
	"seagull.sh/seagull/tests/integration/internal/harness"
)

func TestDuckDBInferredNumericTypesMatchTheServer(t *testing.T) {
	harness.CheckTypes(t, &harness.TypeSuite{
		Dialect:   func() dialect.Dialect { return dialect_engine_duckdb.New() },
		Database:  openMigrationDatabase(t),
		Probe:     harness.ValueTypeProbe("typeof(%s)"),
		Parse:     harness.DuckDBTypeName,
		Allowlist: harness.TypeAllowlist{},
		Schema:    harness.DuckDBNumericSchema(),
		Rows:      harness.DuckDBNumericRows(),
		Queries:   harness.DuckDBNumericProbes(),
		Width:     true,
	})
}

var duckDBParameterTypeNames = map[duckdb.Type]string{
	duckdb.TYPE_TINYINT: "TINYINT", duckdb.TYPE_SMALLINT: "SMALLINT", duckdb.TYPE_INTEGER: "INTEGER", duckdb.TYPE_BIGINT: "BIGINT",
	duckdb.TYPE_HUGEINT: "HUGEINT", duckdb.TYPE_UTINYINT: "UTINYINT", duckdb.TYPE_USMALLINT: "USMALLINT",
	duckdb.TYPE_UINTEGER: "UINTEGER", duckdb.TYPE_UBIGINT: "UBIGINT", duckdb.TYPE_UHUGEINT: "UHUGEINT",
	duckdb.TYPE_FLOAT: "FLOAT", duckdb.TYPE_DOUBLE: "DOUBLE", duckdb.TYPE_DECIMAL: "DECIMAL",
}

func TestDuckDBInferredPlaceholderTypesMatchTheServer(t *testing.T) {
	harness.CheckParameterTypes(t, &harness.TypeSuite{
		Dialect:   func() dialect.Dialect { return dialect_engine_duckdb.New() },
		Database:  openMigrationDatabase(t),
		Probe:     nil,
		Parse:     harness.DuckDBTypeName,
		Allowlist: harness.TypeAllowlist{},
		Schema:    harness.DuckDBNumericSchema(),
		Rows:      harness.DuckDBNumericRows(),
		Queries:   harness.DuckDBParameterProbes(),
		Width:     true,
	}, duckDBPreparedTypes)
}

func duckDBPreparedTypes(t *testing.T, connection *sql.Conn, _ int, query string) ([]string, bool) {
	t.Helper()

	var names []string
	rejected := false
	err := connection.Raw(func(raw any) error {
		prepared, err := raw.(driver.ConnPrepareContext).PrepareContext(context.Background(), query)
		if err != nil {
			t.Logf("skipped, the server rejects %q: %v", query, err)
			rejected = true
			return nil
		}
		defer func() { _ = prepared.Close() }()
		statement, ok := prepared.(*duckdb.Stmt)
		require.True(t, ok, "the driver prepares a %T", prepared)
		for position := 1; position <= prepared.NumInput(); position++ {
			parameterType, err := statement.ParamType(position)
			require.NoError(t, err)
			if parameterType == duckdb.TYPE_INVALID || parameterType == duckdb.TYPE_ANY {
				names = append(names, "")
				continue
			}
			name, known := duckDBParameterTypeNames[parameterType]
			require.Truef(t, known, "unmapped DuckDB prepared type %v at %d in %q", parameterType, position, query)
			names = append(names, name)
		}
		return nil
	})
	require.NoError(t, err)
	return names, !rejected
}

func TestPreparedArithmeticUsesTheBoundNumberType(t *testing.T) {
	db := openMigrationDatabase(t)
	ctx := t.Context()
	connection, err := db.Conn(ctx)
	require.NoError(t, err)
	t.Cleanup(func() { _ = connection.Close() })

	const query = "SELECT CAST(4 AS INTEGER) + ? AS value"
	types, accepted := duckDBPreparedTypes(t, connection, 1, query)
	require.True(t, accepted)
	require.Equal(t, []string{""}, types)

	statement, err := connection.PrepareContext(ctx, query)
	require.NoError(t, err)
	t.Cleanup(func() { _ = statement.Close() })

	for _, test := range []struct {
		name       string
		argument   any
		columnType string
		sum        float64
	}{
		{name: "integer", argument: int32(2), columnType: "BIGINT", sum: 6},
		{name: "fraction", argument: 2.5, columnType: "DOUBLE", sum: 6.5},
	} {
		t.Run(test.name, func(t *testing.T) {
			rows, queryErr := statement.QueryContext(ctx, test.argument)
			require.NoError(t, queryErr)
			defer func() { _ = rows.Close() }()
			columns, err := rows.ColumnTypes()
			require.NoError(t, err)
			require.Len(t, columns, 1)
			require.Equal(t, test.columnType, columns[0].DatabaseTypeName())
			require.True(t, rows.Next())
			var value float64
			require.NoError(t, rows.Scan(&value))
			require.InDelta(t, test.sum, value, 0)
			require.False(t, rows.Next())
			require.NoError(t, rows.Err())
		})
	}
}
