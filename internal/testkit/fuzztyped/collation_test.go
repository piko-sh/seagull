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

package fuzztyped

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/testkit/engineprofile"
)

func TestGeneratedCollationsOrderTiesAndCompareBoundText(t *testing.T) {
	t.Parallel()
	abc, mixed, empty := "abc", "AbC", ""
	rows := []exprRow{{id: 1, s: &abc}, {id: 2, s: nil}, {id: 3, s: &empty}, {id: 4, s: &mixed}, {id: 5, s: &empty}}
	ordered := [][]Value{{Integer(3), Text(empty)}, {Integer(5), Text(empty)}, {Integer(1), Text(abc)}}
	for _, engine := range engines {
		for _, method := range []string{exprSortAlias, exprSortCollatedAlias, exprSortCollatedColumn, exprCollatedColumnLeft, exprCollatedColumnRight} {
			admitted := true
			switch method {
			case exprSortCollatedAlias:
				admitted = engine != engineprofile.Postgres && engine != engineprofile.CockroachDB && engine != engineprofile.TimescaleDB
			case exprCollatedColumnLeft, exprCollatedColumnRight:
				admitted = engine != engineprofile.ClickHouse
			}
			hasMethod := slices.ContainsFunc(admittedExpressions(engine), func(entry *expression) bool { return entry.name == method })
			require.Equal(t, admitted, hasMethod, "%s %s", engine, method)
			if !admitted {
				found := false
				for _, capability := range Capabilities(engine) {
					if capability.Feature == "query/"+method {
						require.NotEmpty(t, capability.Reason)
						found = true
					}
				}
				require.True(t, found, "%s must explain %s", engine, method)
				continue
			}
			want := ordered
			if method == exprCollatedColumnLeft || method == exprCollatedColumnRight {
				want = [][]Value{{Integer(1)}}
				if engine == engineprofile.SQLite || engine == engineprofile.DuckDB {
					want = [][]Value{{Integer(1)}, {Integer(4)}}
				}
			}
			_, got := evaluate(engine, method, rows, []Value{Text(abc)})
			require.Equal(t, want, got, "%s %s", engine, method)
		}
	}
}

func TestSeedsExerciseCollatedSortOrderAndBothParameterPositions(t *testing.T) {
	t.Parallel()
	for _, engine := range engines {
		ordered := false
		matched := map[string]bool{}
		for _, data := range Seeds(engine) {
			model, _ := Decode(engine, data)
			if model.Family != expressionFamily {
				continue
			}
			for _, call := range model.Calls {
				switch call.Method {
				case exprSortAlias:
					if len(call.Want) >= 2 && call.Want[0][1].Text != call.Want[len(call.Want)-1][1].Text {
						ordered = true
					}
				case exprCollatedColumnLeft, exprCollatedColumnRight:
					if len(call.Want) != 0 {
						matched[call.Method] = true
					}
				}
			}
		}
		require.True(t, ordered, "%s never sorts an empty string and abc together", engine)
		if engine != engineprofile.ClickHouse {
			require.True(t, matched[exprCollatedColumnLeft], "%s never matches a right-hand parameter", engine)
			require.True(t, matched[exprCollatedColumnRight], "%s never matches a left-hand parameter", engine)
		}
	}
}
