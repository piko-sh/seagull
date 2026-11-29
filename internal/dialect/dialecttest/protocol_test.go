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
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/dialect/clickhouse"
	"seagull.sh/seagull/internal/dialect/dialectkit"
	"seagull.sh/seagull/internal/dialect/duckdb"
	"seagull.sh/seagull/internal/dialect/mysql"
	"seagull.sh/seagull/internal/dialect/postgres"
	"seagull.sh/seagull/internal/dialect/sqlite"
)

func TestDDLErrorPrecedence(t *testing.T) {
	t.Parallel()
	const limit = 6
	const query = "CREATE TABLE t (id integer)\nDROP TABLE t;"
	for _, tc := range []struct {
		name        string
		engine      dialect.DialectPort
		budgetFirst bool
	}{
		{"postgres", postgres.New(postgres.Options.WithMaxTokensPerStatement(limit)), true},
		{"mysql", mysql.New(mysql.Options.WithMaxTokensPerStatement(limit)), false},
		{"sqlite", sqlite.New(sqlite.Options.WithMaxTokensPerStatement(limit)), false},
		{"duckdb", duckdb.New(duckdb.Options.WithMaxTokensPerStatement(limit)), false},
		{"clickhouse", clickhouse.New(clickhouse.Options.WithMaxTokensPerStatement(limit)), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			statements, err := tc.engine.ParseStatements(t.Context(), query)
			require.NoError(t, err)
			require.Len(t, statements, 1)
			mutation, err := tc.engine.ApplyDDL(t.Context(), nil, statements[0])
			require.Nil(t, mutation)
			if tc.budgetFirst {
				require.ErrorIs(t, err, dialectkit.ErrTokenBudget)
			} else {
				var location *dialectkit.ParseError
				require.ErrorAs(t, err, &location)
				require.Equal(t, "DROP", location.Token)
				require.Equal(t, strings.Index(query, "DROP"), location.Position)
			}
			stopped, cancel := context.WithCancel(t.Context())
			cancel()
			_, err = tc.engine.ApplyDDL(stopped, nil, ast.ParsedStatement{})
			require.ErrorIs(t, err, dialect.ErrForeignStatement)
			_, err = tc.engine.ApplyDDL(stopped, nil, statements[0])
			require.ErrorIs(t, err, context.Canceled)
		})
	}
}
