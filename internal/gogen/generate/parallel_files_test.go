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

package generate

import (
	"context"
	"go/ast"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/gogen"
	"seagull.sh/seagull/internal/sqlmodel"
)

func TestIndependentQueryFilesBuildTogether(t *testing.T) {
	if runtime.GOOS == "js" && runtime.GOARCH == "wasm" {
		t.Skip("the js/wasm runtime uses one thread")
	}
	previous := runtime.GOMAXPROCS(2)
	defer runtime.GOMAXPROCS(previous)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	both := make(chan struct{})
	var started atomic.Int32
	driver := testDriver()
	driver.ConcurrentFiles = true
	driver.Binds = gogen.BindRules{{Name: "test both files", Sites: gogen.BindValue, Applies: func(*sqlmodel.QueryParameter) bool { return true },
		Wrap: func(access ast.Expr, _ *sqlmodel.QueryParameter, _ gogen.BindTarget) ast.Expr {
			if started.Add(1) == 2 {
				close(both)
			}
			select {
			case <-both:
			case <-ctx.Done():
			}
			return access
		},
	}}
	plan := testEmission(testDialectInfo(question(true), dialect.PlaceholderSigil{}), textMappings(), driver)
	names := []string{"B", "A"}
	queries := make([]*sqlmodel.AnalysedQuery, 0, len(names))
	for _, name := range names {
		queries = append(queries, &sqlmodel.AnalysedQuery{Name: "Delete" + name, Filename: strings.ToLower(name) + ".sql", SQL: "DELETE FROM t WHERE id = ?1", Command: sqlmodel.QueryCommandExec, Parameters: []sqlmodel.QueryParameter{textParam("id", 1)}})
	}
	files, err := emitQueriesFor(ctx, plan, queries)
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(files), 2)
	require.Equal(t, "a.sql.go", files[0].Name)
	require.Equal(t, "b.sql.go", files[1].Name)
}
