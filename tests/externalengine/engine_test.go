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

package externalengine_test

import (
	"context"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull"
	"seagull.sh/seagull/sdk/migrate"
	"seagull.sh/seagull/tests/externalengine/memorymigrate"
	"seagull.sh/seagull/tests/externalengine/minibq"
	"seagull.sh/seagull/tests/externalengine/minibqemit"
)

const (
	createUsers  = "CREATE TABLE users (id INT64 NOT NULL, name STRING NOT NULL, email STRING, joined TIMESTAMP NOT NULL);\n"
	createOrders = "-- a second migration\nCREATE TABLE `orders` (id INT64 NOT NULL, user_id INT64 NOT NULL, total FLOAT64);\n"
	queries      = "-- sgl.query(ListUsers, many)\nSELECT id, name, email, joined FROM users WHERE id = @id;\n\n" +
		"-- sgl.query(AddUser, exec)\nINSERT INTO users (id, name, email, joined) VALUES (@id, @name, @email, @joined);\n\n" +
		"-- sgl.query(ListOrders, many)\nSELECT id, total FROM `orders`;\n"
)

type recorder struct {
	statements []string
	mu         sync.Mutex
}

func (r *recorder) execute(_ context.Context, sql string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.statements = append(r.statements, sql)
	return nil
}

func project() fstest.MapFS {
	return fstest.MapFS{
		"migrations/001_users.up.sql":    &fstest.MapFile{Data: []byte(createUsers)},
		"migrations/001_users.down.sql":  &fstest.MapFile{Data: []byte("DROP TABLE users;\n")},
		"migrations/002_orders.up.sql":   &fstest.MapFile{Data: []byte(createOrders)},
		"migrations/002_orders.down.sql": &fstest.MapFile{Data: []byte("DROP TABLE `orders`;\n")},
		"queries/users.sql":              &fstest.MapFile{Data: []byte(queries)},
		"seeds/001_users.sql":            &fstest.MapFile{Data: []byte("INSERT INTO users (id, name, email, joined) VALUES (@id, @name, @email, @joined);\n")},
	}
}

func TestAnExternalEngineGeneratesCode(t *testing.T) {
	generator, err := seagull.New(minibq.New(), seagull.WithEmitter(minibqemit.New()))
	require.NoError(t, err)

	result, err := generator.Generate(t.Context(), seagull.Input{
		Package:      "store",
		Migrations:   project(),
		MigrationDir: "migrations",
		Queries:      project(),
		QueryDir:     "queries",
	})
	require.NoError(t, err)
	require.NoError(t, result.Err(), "%v", result.Diagnostics)
	require.Len(t, result.Files, 1)
	source := string(result.Files[0].Content)

	assert.Contains(t, source, "func (queries *Queries) ListUsers(ctx context.Context, id int64) ([]ListUsersRow, error)")
	assert.Contains(t, source, "Email  *string")
	assert.Contains(t, source, "Joined time.Time")
	assert.Contains(t, source, "func (queries *Queries) AddUser(ctx context.Context, params AddUserParams) error")
	assert.Contains(t, source, "Total *float64")
	assert.Contains(t, source, "WHERE id = @id")
	typeCheck(t, result.Files[0].Name, source)
}

func TestAnExternalEngineAnalysesQueries(t *testing.T) {
	analyser, err := seagull.NewAnalyser(minibq.New())
	require.NoError(t, err)

	analysis, err := analyser.Analyse(t.Context(), seagull.AnalysisInput{
		Migrations:   project(),
		MigrationDir: "migrations",
		Queries:      project(),
		QueryDir:     "queries",
	})
	require.NoError(t, err)
	require.Len(t, analysis.Queries, 3)
}

func TestAnExternalEngineReportsAnUnknownColumnWhereItIsWritten(t *testing.T) {
	analyser, err := seagull.NewAnalyser(minibq.New())
	require.NoError(t, err)
	files := project()
	files["queries/users.sql"] = &fstest.MapFile{Data: []byte("-- sgl.query(Broken, many)\nSELECT missing FROM users;\n")}

	analysis, err := analyser.Analyse(t.Context(), seagull.AnalysisInput{Migrations: files, MigrationDir: "migrations", Queries: files, QueryDir: "queries"})
	require.NoError(t, err)
	require.Len(t, analysis.Diagnostics, 1)
	assert.Equal(t, seagull.CodeUnknownColumn, analysis.Diagnostics[0].Code)
	assert.Equal(t, 2, analysis.Diagnostics[0].Line)
	assert.Equal(t, 8, analysis.Diagnostics[0].Column)
}

func TestAnExternalEngineReportsASyntaxError(t *testing.T) {
	generator, err := seagull.New(minibq.New(), seagull.WithEmitter(minibqemit.New()))
	require.NoError(t, err)
	files := project()
	files["queries/users.sql"] = &fstest.MapFile{Data: []byte("-- sgl.query(Broken, many)\nSELECT FROM users;\n")}

	result, err := generator.Generate(t.Context(), seagull.Input{Package: "store", Migrations: files, MigrationDir: "migrations", Queries: files, QueryDir: "queries"})
	require.NoError(t, err)
	require.Error(t, result.Err())
	assert.Empty(t, result.Files)
}

func TestAnExternalEngineRunsMigrationsWithoutDatabaseSQL(t *testing.T) {
	executed := &recorder{statements: nil, mu: sync.Mutex{}}
	store, err := memorymigrate.New(executed.execute, func() time.Time { return time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC) })
	require.NoError(t, err)

	migrator, err := migrate.NewMigratorFor(store, project(), "migrations")
	require.NoError(t, err)
	applied, err := migrator.Up(t.Context())
	require.NoError(t, err)
	assert.Equal(t, 2, applied)

	status, err := migrator.Status(t.Context())
	require.NoError(t, err)
	require.Len(t, status, 2)
	assert.True(t, status[0].Applied)
	assert.True(t, status[1].Applied)

	reverted, err := migrator.Down(t.Context(), 1)
	require.NoError(t, err)
	assert.Equal(t, 1, reverted)

	seeder, err := migrate.NewSeederFor(store, project(), "seeds")
	require.NoError(t, err)
	seeded, err := seeder.Apply(t.Context())
	require.NoError(t, err)
	assert.Equal(t, 1, seeded)

	assert.Len(t, executed.statements, 4)
	assert.True(t, strings.HasPrefix(executed.statements[0], "CREATE TABLE users"))
}

func typeCheck(t *testing.T, name, source string) {
	t.Helper()
	files := token.NewFileSet()
	parsed, err := parser.ParseFile(files, name, source, parser.SkipObjectResolution)
	require.NoError(t, err)
	checker := types.Config{Importer: importer.ForCompiler(files, "source", nil)}
	_, err = checker.Check("store", files, []*ast.File{parsed}, nil)
	require.NoError(t, err)
}
