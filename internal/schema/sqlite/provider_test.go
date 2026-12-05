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

package sqlite

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/schema"
)

var errFakeUnsupported = errors.New("fake database: operation not supported")

type fakeAnswer struct {
	err        error
	statements []string
	queries    *[]string
}

type fakeConnector struct{ answer fakeAnswer }

type fakeDriver struct{}

type fakeConnection struct{ answer fakeAnswer }

type fakeRows struct {
	statements []string
	position   int
}

func (connector fakeConnector) Connect(context.Context) (driver.Conn, error) {
	return fakeConnection(connector), nil
}

func (fakeConnector) Driver() driver.Driver { return fakeDriver{} }

func (fakeDriver) Open(string) (driver.Conn, error) { return nil, errFakeUnsupported }

func (fakeConnection) Prepare(string) (driver.Stmt, error) { return nil, errFakeUnsupported }

func (fakeConnection) Close() error { return nil }

func (fakeConnection) Begin() (driver.Tx, error) { return nil, errFakeUnsupported }

func (connection fakeConnection) QueryContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	if connection.answer.queries != nil {
		*connection.answer.queries = append(*connection.answer.queries, query)
	}
	if connection.answer.err != nil {
		return nil, connection.answer.err
	}
	return &fakeRows{statements: connection.answer.statements, position: 0}, nil
}

func (*fakeRows) Columns() []string { return []string{"sql"} }

func (*fakeRows) Close() error { return nil }

func (rows *fakeRows) Next(destination []driver.Value) error {
	if rows.position >= len(rows.statements) {
		return io.EOF
	}
	destination[0] = rows.statements[rows.position]
	rows.position++
	return nil
}

func openFakeDatabase(t *testing.T, answer fakeAnswer) *sql.DB {
	t.Helper()

	database := sql.OpenDB(fakeConnector{answer: answer})
	t.Cleanup(func() { assert.NoError(t, database.Close()) })
	return database
}

func TestReadDDLJoinsTheStatementsIntoOneScript(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name       string
		statements []string
		want       string
	}{
		{name: "an empty database", statements: nil, want: ""},
		{
			name:       "statements in the order SQLite gives them",
			statements: []string{"CREATE TABLE a (id INTEGER)", "CREATE INDEX a_id ON a (id)", "CREATE VIEW v AS SELECT id FROM a"},
			want:       "CREATE TABLE a (id INTEGER)\n;\nCREATE INDEX a_id ON a (id)\n;\nCREATE VIEW v AS SELECT id FROM a\n;\n",
		},
		{
			name:       "a statement that ends with a line comment",
			statements: []string{"CREATE TABLE a (id INTEGER) -- the ids", "CREATE TABLE b (id INTEGER)"},
			want:       "CREATE TABLE a (id INTEGER) -- the ids\n;\nCREATE TABLE b (id INTEGER)\n;\n",
		},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var queries []string
			database := openFakeDatabase(t, fakeAnswer{err: nil, statements: testCase.statements, queries: &queries})

			scripts, err := New(database).ReadDDL(t.Context(), nil)
			require.NoError(t, err)
			require.Equal(t, []schema.DDLScript{{Name: ScriptName, Text: testCase.want}}, scripts)
			require.Equal(t, []string{schemaStatementsQuery}, queries)
		})
	}
}

func TestReadDDLReportsWhatFailed(t *testing.T) {
	t.Parallel()

	failure := errors.New("disk I/O error")
	cancelled, cancel := context.WithCancelCause(t.Context())
	cause := errors.New("the run was stopped")
	cancel(cause)

	testCases := []struct {
		name    string
		ctx     context.Context
		source  *Source
		wantErr []error
	}{
		{name: "no database", ctx: t.Context(), source: New(nil), wantErr: []error{ErrNotConfigured}},
		{name: "a failed query", ctx: t.Context(), source: New(openFakeDatabase(t, fakeAnswer{err: failure, statements: nil, queries: nil})),
			wantErr: []error{failure}},
		{name: "an ended context", ctx: cancelled, source: New(openFakeDatabase(t, fakeAnswer{err: failure, statements: nil, queries: nil})),
			wantErr: []error{cause}},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			_, err := testCase.source.ReadDDL(testCase.ctx, nil)
			for _, want := range testCase.wantErr {
				require.ErrorIs(t, err, want)
			}
		})
	}
}
