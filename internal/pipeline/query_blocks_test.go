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

package pipeline

import (
	"context"
	"runtime"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/dialect/sqlite"
	"seagull.sh/seagull/internal/observe"
	"seagull.sh/seagull/internal/sqlmodel"
	"seagull.sh/seagull/internal/testkit/fakedialect"
)

type blockingQueries struct {
	dialect.DialectPort
	started atomic.Int32
	both    chan struct{}
}

func (*blockingQueries) ConcurrentQueryAnalysis() bool { return true }
func (e *blockingQueries) AnalyseQuery(ctx context.Context, catalogue *sqlmodel.Catalogue, statement ast.ParsedStatement) (*ast.RawQueryAnalysis, error) {
	if e.started.Add(1) == 2 {
		close(e.both)
	}
	select {
	case <-e.both:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	return e.DialectPort.AnalyseQuery(ctx, catalogue, statement)
}

func TestIndependentQueryFilesAreAnalysedTogetherInSourceOrder(t *testing.T) {
	if runtime.GOOS == "js" && runtime.GOARCH == "wasm" {
		t.Skip("the js/wasm runtime uses one thread")
	}
	previous := runtime.GOMAXPROCS(2)
	defer runtime.GOMAXPROCS(previous)
	engine := &blockingQueries{DialectPort: sqlite.New(), both: make(chan struct{})}
	p, err := New(Config{Dialect: engine, Emitter: &fakedialect.Emitter{}, SchemaDDL: statedDDL{}})
	require.NoError(t, err)
	dataset := testRequest{queryDirectory: "queries", queries: fstest.MapFS{
		"queries/a.sql": {Data: []byte("-- sgl.query(A, one)\nSELECT 1 AS n;")},
		"queries/b.sql": {Data: []byte("-- sgl.query(B, one)\nSELECT 2 AS n;")},
	}}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	result, err := p.Analyse(ctx, dataset)
	require.NoError(t, err)
	require.Empty(t, result.Diagnostics)
	require.Len(t, result.Queries, 2)
	require.Equal(t, "A", result.Queries[0].Name)
	require.Equal(t, "B", result.Queries[1].Name)
}

func TestHostHooksAndObserversKeepTheirQueryOrder(t *testing.T) {
	t.Parallel()
	previous := sqlite.New(sqlite.Options.WithTypeNormaliserHook(func(string, []int) *sqlmodel.SQLType { return nil }))
	require.False(t, previous.ConcurrentQueryAnalysis())
	require.True(t, sqlite.New().ConcurrentQueryAnalysis())
	require.False(t, observe.Attached(t.Context()))
	require.True(t, observe.Attached(observe.ContextWithObserver(t.Context(), &recordingObserver{})))
}
