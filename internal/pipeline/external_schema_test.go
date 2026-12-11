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
	"io/fs"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/fault"
	"seagull.sh/seagull/internal/schema"
	"seagull.sh/seagull/internal/schema/files"
	"seagull.sh/seagull/internal/sqlfile"
	"seagull.sh/seagull/internal/testkit/fakedialect"
)

func TestReadExternalSchemasFallsBackToTheMigrationFilesystem(t *testing.T) {
	t.Parallel()

	analyser := newExternalSchemaAnalyser(t, Limits{})
	migrations := fstest.MapFS{"external/pg.sql": {Data: []byte("CREATE TABLE a (id int);")}}
	request := testRequest{migrations: migrations, externalSchemaDirectory: "external"}
	scripts, err := analyser.readExternalSchemas(t.Context(), request, sqlfile.NewByteBudget(0))
	require.NoError(t, err)
	assert.Equal(t, []schema.DDLScript{{Name: "external/pg.sql", Text: "CREATE TABLE a (id int);"}}, scripts)
}

func TestReadExternalSchemasReportsMissingAndInvalidSources(t *testing.T) {
	t.Parallel()

	analyser := newExternalSchemaAnalyser(t, Limits{})
	testCases := []struct {
		name    string
		request testRequest
		wantErr error
	}{
		{name: "no filesystem", request: testRequest{externalSchemaDirectory: "external"}, wantErr: fault.ErrNoSource},
		{name: "not a sql file", request: testRequest{externalSchemas: fstest.MapFS{"pg.txt": {Data: []byte("x")}}, externalSchemaDirectory: "pg.txt"}, wantErr: fault.ErrInvalidConfig},
		{name: "escaping path", request: testRequest{externalSchemas: fstest.MapFS{}, externalSchemaDirectory: "../pg.sql"}, wantErr: fault.ErrInvalidConfig},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			_, err := analyser.readExternalSchemas(t.Context(), testCase.request, sqlfile.NewByteBudget(0))
			require.ErrorIs(t, err, testCase.wantErr)
		})
	}
}

func TestReadExternalSchemasReturnsNothingWhenNoneAreConfigured(t *testing.T) {
	t.Parallel()

	analyser := newExternalSchemaAnalyser(t, Limits{})
	scripts, err := analyser.readExternalSchemas(t.Context(), testRequest{}, sqlfile.NewByteBudget(0))
	require.NoError(t, err)
	assert.Nil(t, scripts)
}

func TestReadExternalSchemasSharesTheRunsByteBudget(t *testing.T) {
	t.Parallel()

	analyser := newExternalSchemaAnalyser(t, Limits{})
	external := fstest.MapFS{"pg.sql": {Data: []byte("CREATE TABLE a (id int);")}}
	budget := sqlfile.NewByteBudget(30)
	spent := sqlfile.NewFSReader(fstest.MapFS{"m.sql": {Data: []byte("0123456789")}}, 0, 0).WithBudget(budget)
	_, err := spent.ReadFile(t.Context(), "m.sql")
	require.NoError(t, err)

	_, err = analyser.readExternalSchemas(t.Context(), testRequest{externalSchemas: external, externalSchemaDirectory: "pg.sql"}, budget)
	require.ErrorIs(t, err, fault.ErrLimit)
}

func newExternalSchemaAnalyser(t *testing.T, limits Limits) *Analyser {
	t.Helper()
	analyser, err := NewAnalyser(Config{Dialect: &fakedialect.Engine{}, Emitter: &fakedialect.Emitter{}, Limits: limits, ExternalSchemas: filesReader})
	require.NoError(t, err)
	return analyser
}

func TestReadExternalSchemasRefusesARunWithoutAReader(t *testing.T) {
	t.Parallel()

	analyser, err := NewAnalyser(Config{Dialect: &fakedialect.Engine{}, Emitter: &fakedialect.Emitter{}})
	require.NoError(t, err)
	external := fstest.MapFS{"pg.sql": {Data: []byte("CREATE TABLE a (id int);")}}
	_, err = analyser.readExternalSchemas(t.Context(), testRequest{externalSchemas: external, externalSchemaDirectory: "pg.sql"}, sqlfile.NewByteBudget(0))
	require.ErrorIs(t, err, fault.ErrInvalidConfig)
}

func filesReader(filesystem fs.FS, path string) schema.DDLReaderPort {
	return files.New(filesystem, path)
}
