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
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/clickhouse"
	"seagull.sh/seagull/internal/dialect/duckdb"
	"seagull.sh/seagull/internal/dialect/mysql"
	"seagull.sh/seagull/internal/dialect/postgres"
	"seagull.sh/seagull/internal/dialect/sqlite"
	"seagull.sh/seagull/internal/sqlmodel"
)

type normaliserHook = func(string, []int) *sqlmodel.SQLType

func withNormalisers[O any, D dialect.TypeNormaliserPort](makeEngine func(...O) D, option func(normaliserHook) O) func(...normaliserHook) dialect.TypeNormaliserPort {
	return func(hooks ...normaliserHook) dialect.TypeNormaliserPort {
		options := make([]O, 0, len(hooks))
		for _, hook := range hooks {
			options = append(options, option(hook))
		}
		return makeEngine(options...)
	}
}

func TestNormaliserHookOrder(t *testing.T) {
	t.Parallel()
	const written = "decimal(9,2)"
	first := sqlmodel.NewSQLType(sqlmodel.TypeCategoryText, "first")
	last := sqlmodel.NewSQLType(sqlmodel.TypeCategoryText, "last")
	base := sqlmodel.NewSQLType(sqlmodel.TypeCategoryText, "base")
	wholeHook := func(answer *sqlmodel.SQLType) normaliserHook {
		return func(name string, _ []int) *sqlmodel.SQLType {
			if strings.EqualFold(name, written) {
				return answer
			}
			return nil
		}
	}
	baseHook := func(name string, modifiers []int) *sqlmodel.SQLType {
		if strings.EqualFold(name, "decimal") && slices.Equal(modifiers, []int{9, 2}) {
			return &base
		}
		return nil
	}
	for _, tc := range []struct {
		name      string
		newEngine func(...normaliserHook) dialect.TypeNormaliserPort
	}{
		{"postgres", withNormalisers(postgres.New, postgres.Options.WithTypeNormaliserHook)},
		{"mysql", withNormalisers(mysql.New, mysql.Options.WithTypeNormaliserHook)},
		{"sqlite", withNormalisers(sqlite.New, sqlite.Options.WithTypeNormaliserHook)},
		{"duckdb", withNormalisers(duckdb.New, duckdb.Options.WithTypeNormaliserHook)},
		{"clickhouse", withNormalisers(clickhouse.New, clickhouse.Options.WithTypeNormaliserHook)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			engine := tc.newEngine(wholeHook(&first), wholeHook(&last), baseHook)
			require.Equal(t, last, engine.NormaliseTypeName(written), "last hook answering the written spelling wins")
			engine = tc.newEngine(baseHook, wholeHook(nil))
			require.Equal(t, base, engine.NormaliseTypeName(written), "fall back to the base name and modifiers")
			require.Equal(t, base, engine.NormaliseTypeName("decimal", 9, 2), "explicit modifiers take the same route")
			require.Equal(t, sqlmodel.TypeCategoryDecimal, tc.newEngine().NormaliseTypeName(written).Category)
		})
	}
}

func TestPostgresNormaliserPreservesQuotedNames(t *testing.T) {
	t.Parallel()
	hookType := sqlmodel.NewSQLType(sqlmodel.TypeCategoryText, "hook")
	engine := postgres.New(postgres.Options.WithTypeNormaliserHook(func(name string, _ []int) *sqlmodel.SQLType {
		if strings.Contains(strings.ToLower(name), "point") {
			return &hookType
		}
		return nil
	}))
	require.Equal(t, "Point", engine.NormaliseTypeName(`"Point"`).EngineName)
	require.Equal(t, hookType, engine.NormaliseTypeName(`"point"`))
}

func TestFoldedExtraTypeNamesHaveAStableWinner(t *testing.T) {
	t.Parallel()
	upper := sqlmodel.NewSQLType(sqlmodel.TypeCategoryText, "upper")
	lower := sqlmodel.NewSQLType(sqlmodel.TypeCategoryBoolean, "lower")
	types := map[string]sqlmodel.SQLType{"EXTENSION": upper, "extension": lower}
	engines := []dialect.TypeNormaliserPort{
		postgres.New(postgres.Options.WithExtraTypes(types)),
		mysql.New(mysql.Options.WithExtraTypes(types)),
		duckdb.New(duckdb.Options.WithExtraTypes(types)),
		sqlite.New(sqlite.Options.WithExtraTypes(types)),
		clickhouse.New(clickhouse.Options.WithExtraTypes(types)),
	}
	for _, engine := range engines {
		require.Equal(t, lower, engine.NormaliseTypeName("EXTENSION"), "%T", engine)
	}
}
