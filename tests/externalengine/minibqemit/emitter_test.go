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

package minibqemit_test

import (
	"context"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull"
	"seagull.sh/seagull/sdk/dialect"
	"seagull.sh/seagull/sdk/emit"
	"seagull.sh/seagull/tests/externalengine/minibq"
	"seagull.sh/seagull/tests/externalengine/minibqemit"
)

func request(query *emit.AnalysedQuery) *emit.Request {
	generated := &emit.Request{}
	generated.Package = "store"
	generated.Queries = []*emit.AnalysedQuery{query}
	naming := emit.QueryNaming{}
	naming.Method = query.Name
	naming.ParameterFields = make([]string, len(query.Parameters))
	naming.ColumnFields = make([]string, len(query.OutputColumns))
	generated.Naming.Queries = []emit.QueryNaming{naming}
	return generated
}

func withZero[S ~[]E, E any](slice S) S {
	var zero E
	return append(slice, zero)
}

func TestEmitRefusesWhatItCannotGenerate(t *testing.T) {
	oneRow := &emit.AnalysedQuery{}
	oneRow.Name = "GetUser"
	oneRow.Command = emit.QueryCommandOne
	unknownColumn := &emit.AnalysedQuery{}
	unknownColumn.Name = "ListUsers"
	unknownColumn.Command = emit.QueryCommandMany
	unknownColumn.OutputColumns = []emit.OutputColumn{{Name: "shape", SQLType: dialect.NewSQLType(dialect.TypeCategoryUnknown, "GEOGRAPHY")}}
	unknownParameter := &emit.AnalysedQuery{}
	unknownParameter.Name = "AddUser"
	unknownParameter.Command = emit.QueryCommandExec
	unknownParameter.Parameters = []emit.QueryParameter{{Name: "shape", SQLType: dialect.NewSQLType(dialect.TypeCategoryUnknown, "GEOGRAPHY")}}

	for _, query := range []*emit.AnalysedQuery{oneRow, unknownColumn, unknownParameter} {
		_, err := minibqemit.New().Emit(t.Context(), request(query))

		require.ErrorIs(t, err, minibqemit.ErrUnsupported, query.Name)
	}
}

func TestEmitRefusesARowItCannotDeclare(t *testing.T) {
	query := &emit.AnalysedQuery{}
	query.Name = "ListUsers"
	query.Command = emit.QueryCommandMany
	shared := request(query)
	shared.Naming.Queries[0].SharedRow = true
	embedded := request(query)
	embedded.Naming.Queries[0].Embeds = withZero(embedded.Naming.Queries[0].Embeds)

	for _, refused := range []*emit.Request{shared, embedded} {
		_, err := minibqemit.New().Emit(t.Context(), refused)

		require.ErrorIs(t, err, minibqemit.ErrUnsupported)
	}
}

func TestEmitNeedsTheNamingPlan(t *testing.T) {
	query := &emit.AnalysedQuery{}
	query.Name = "AddUser"
	query.Command = emit.QueryCommandExec
	unplanned := request(query)
	unplanned.Naming.Queries = nil
	uncovered := request(query)
	uncovered.Naming.Queries[0].ParameterFields = []string{"id"}

	for _, refused := range []*emit.Request{nil, unplanned, uncovered} {
		_, err := minibqemit.New().Emit(t.Context(), refused)

		require.ErrorIs(t, err, minibqemit.ErrNoNamingPlan)
	}
}

func TestReserveCoversTheNamesTheFileDeclares(t *testing.T) {
	reservation := minibqemit.New().Reserve(&dialect.Facts{}, &emit.Style{})

	assert.Equal(t, "queries", reservation.Receiver)
	assert.Subset(t, reservation.Locals, []string{"ctx", "err", "result", "rows"})
	assert.Subset(t, reservation.Declarations, []string{"New", "Queries", "Runner", "assign", "assignNullable"})
	assert.Equal(t, []string{"queries.go"}, reservation.Files)
}

func TestEmitStopsOnceTheContextIsDone(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	query := &emit.AnalysedQuery{}
	query.Command = emit.QueryCommandExec

	_, err := minibqemit.New().Emit(ctx, request(query))

	require.ErrorIs(t, err, context.Canceled)
}

func TestEmitWritesAMethodPerQuery(t *testing.T) {
	files := fstest.MapFS{
		"migrations/001_events.up.sql": &fstest.MapFile{Data: []byte("CREATE TABLE events (id INT64 NOT NULL, happened TIMESTAMP, payload BYTES NOT NULL, kept BOOL NOT NULL);\n")},
		"queries/events.sql": &fstest.MapFile{Data: []byte("-- sgl.query(ListEvents, many)\nSELECT happened, payload, kept FROM events WHERE id = @id;\n\n" +
			"-- sgl.query(AddEvent, exec)\nINSERT INTO events (id, happened, payload, kept) VALUES (@id, @happened, @payload, @kept);\n\n" +
			"-- sgl.query(ListEventsByResult, many)\nSELECT kept FROM events WHERE id = @result;\n")},
	}
	generator, err := seagull.New(minibq.New(), seagull.WithEmitter(minibqemit.New()))
	require.NoError(t, err)

	result, err := generator.Generate(t.Context(), seagull.Input{Package: "events", Migrations: files, MigrationDir: "migrations", Queries: files, QueryDir: "queries"})

	require.NoError(t, err)
	require.NoError(t, result.Err())
	require.Len(t, result.Files, 1)
	source := string(result.Files[0].Content)
	assert.Contains(t, source, "Happened *time.Time")
	assert.Contains(t, source, "assignNullable(row[0], &item.Happened)")
	assert.Contains(t, source, "func (queries *Queries) AddEvent(ctx context.Context, params AddEventParams) error")
	assert.Contains(t, source, `"happened": params.Happened`)
	assert.NotContains(t, source, "result int64")
}
