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

package sqlite_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_sqlite"
	"seagull.sh/seagull/sdk/emit"
	"seagull.sh/seagull/sdk/emit/emit_driver_databasesql"
	"seagull.sh/seagull/tests/integration/internal/harness"
)

const (
	optionalSliceSchemaSQL = `CREATE TABLE jobs (
	id INTEGER PRIMARY KEY,
	status TEXT NOT NULL,
	queue TEXT NOT NULL
);`

	optionalSliceQueriesSQL = `-- sgl.query(name: ListJobsByOptionalStatuses, command: many)
-- :statuses as sgl.param(kind: slice)
SELECT id, status FROM jobs
WHERE :statuses IS NULL OR status IN (:statuses)
ORDER BY id;

-- sgl.query(name: ListJobsWhenStatusesPresent, command: many)
-- :statuses as sgl.param(kind: slice)
SELECT id, status FROM jobs
WHERE :statuses IS NOT NULL AND status IN (:statuses)
ORDER BY id;

-- sgl.query(name: ListJobsExcludingOptionalStatuses, command: many)
-- :statuses as sgl.param(kind: slice)
SELECT id, status FROM jobs
WHERE :statuses IS NULL OR status NOT IN (:statuses)
ORDER BY id;

-- sgl.query(name: ListJobsByQueueAndOptionalIDs, command: many)
-- :ids as sgl.param(kind: slice)
SELECT id, status FROM jobs
WHERE queue = :queue AND (:ids IS NULL OR id IN (:ids))
ORDER BY id;

-- sgl.query(name: ListJobsByOptionalStatusesReversed, command: many)
-- :statuses as sgl.param(kind: slice)
SELECT id, status FROM jobs
WHERE status IN (:statuses) OR :statuses IS NULL
ORDER BY id;
`

	optionalSliceRunnerSource = `package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"

	_ "modernc.org/sqlite"

	"slicecheck/store"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	ctx := context.Background()
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		return err
	}
	defer database.Close()
	database.SetMaxOpenConns(1)

	if _, err := database.ExecContext(ctx, ` + "`" + `
		CREATE TABLE jobs (id INTEGER PRIMARY KEY, status TEXT NOT NULL, queue TEXT NOT NULL);
		INSERT INTO jobs (id, status, queue) VALUES
			(1, 'queued', 'default'),
			(2, 'running', 'default'),
			(3, 'done', 'default'),
			(4, 'failed', 'critical');
	` + "`" + `); err != nil {
		return err
	}

	queries := store.New(database)
	results := map[string][]int64{}
	checks := []struct {
		name string
		fn   func() ([]int64, error)
	}{
		{name: "is_null_nil", fn: func() ([]int64, error) {
			rows, err := queries.ListJobsByOptionalStatuses(ctx, store.ListJobsByOptionalStatusesParams{Statuses: nil})
			return collectIDs(len(rows), func(index int) int64 { return rows[index].ID }), err
		}},
		{name: "is_null_empty", fn: func() ([]int64, error) {
			rows, err := queries.ListJobsByOptionalStatuses(ctx, store.ListJobsByOptionalStatusesParams{Statuses: []string{}})
			return collectIDs(len(rows), func(index int) int64 { return rows[index].ID }), err
		}},
		{name: "is_null_single", fn: func() ([]int64, error) {
			rows, err := queries.ListJobsByOptionalStatuses(ctx, store.ListJobsByOptionalStatusesParams{Statuses: []string{"queued"}})
			return collectIDs(len(rows), func(index int) int64 { return rows[index].ID }), err
		}},
		{name: "is_null_multi", fn: func() ([]int64, error) {
			rows, err := queries.ListJobsByOptionalStatuses(ctx, store.ListJobsByOptionalStatusesParams{Statuses: []string{"queued", "failed"}})
			return collectIDs(len(rows), func(index int) int64 { return rows[index].ID }), err
		}},
		{name: "is_not_null_nil", fn: func() ([]int64, error) {
			rows, err := queries.ListJobsWhenStatusesPresent(ctx, store.ListJobsWhenStatusesPresentParams{Statuses: nil})
			return collectIDs(len(rows), func(index int) int64 { return rows[index].ID }), err
		}},
		{name: "is_not_null_empty", fn: func() ([]int64, error) {
			rows, err := queries.ListJobsWhenStatusesPresent(ctx, store.ListJobsWhenStatusesPresentParams{Statuses: []string{}})
			return collectIDs(len(rows), func(index int) int64 { return rows[index].ID }), err
		}},
		{name: "is_not_null_single", fn: func() ([]int64, error) {
			rows, err := queries.ListJobsWhenStatusesPresent(ctx, store.ListJobsWhenStatusesPresentParams{Statuses: []string{"running"}})
			return collectIDs(len(rows), func(index int) int64 { return rows[index].ID }), err
		}},
		{name: "is_not_null_multi", fn: func() ([]int64, error) {
			rows, err := queries.ListJobsWhenStatusesPresent(ctx, store.ListJobsWhenStatusesPresentParams{Statuses: []string{"queued", "done"}})
			return collectIDs(len(rows), func(index int) int64 { return rows[index].ID }), err
		}},
		{name: "not_in_nil", fn: func() ([]int64, error) {
			rows, err := queries.ListJobsExcludingOptionalStatuses(ctx, store.ListJobsExcludingOptionalStatusesParams{Statuses: nil})
			return collectIDs(len(rows), func(index int) int64 { return rows[index].ID }), err
		}},
		{name: "not_in_single", fn: func() ([]int64, error) {
			rows, err := queries.ListJobsExcludingOptionalStatuses(ctx, store.ListJobsExcludingOptionalStatusesParams{Statuses: []string{"failed"}})
			return collectIDs(len(rows), func(index int) int64 { return rows[index].ID }), err
		}},
		{name: "json_ids_nil", fn: func() ([]int64, error) {
			rows, err := queries.ListJobsByQueueAndOptionalIDs(ctx, store.ListJobsByQueueAndOptionalIDsParams{Queue: "default", IDs: nil})
			return collectIDs(len(rows), func(index int) int64 { return rows[index].ID }), err
		}},
		{name: "json_ids_empty", fn: func() ([]int64, error) {
			rows, err := queries.ListJobsByQueueAndOptionalIDs(ctx, store.ListJobsByQueueAndOptionalIDsParams{Queue: "default", IDs: []int64{}})
			return collectIDs(len(rows), func(index int) int64 { return rows[index].ID }), err
		}},
		{name: "json_ids_single", fn: func() ([]int64, error) {
			rows, err := queries.ListJobsByQueueAndOptionalIDs(ctx, store.ListJobsByQueueAndOptionalIDsParams{Queue: "default", IDs: []int64{2}})
			return collectIDs(len(rows), func(index int) int64 { return rows[index].ID }), err
		}},
		{name: "json_ids_multi", fn: func() ([]int64, error) {
			rows, err := queries.ListJobsByQueueAndOptionalIDs(ctx, store.ListJobsByQueueAndOptionalIDsParams{Queue: "default", IDs: []int64{1, 3}})
			return collectIDs(len(rows), func(index int) int64 { return rows[index].ID }), err
		}},
		{name: "reversed_nil", fn: func() ([]int64, error) {
			rows, err := queries.ListJobsByOptionalStatusesReversed(ctx, store.ListJobsByOptionalStatusesReversedParams{Statuses: nil})
			return collectIDs(len(rows), func(index int) int64 { return rows[index].ID }), err
		}},
		{name: "reversed_multi", fn: func() ([]int64, error) {
			rows, err := queries.ListJobsByOptionalStatusesReversed(ctx, store.ListJobsByOptionalStatusesReversedParams{Statuses: []string{"running", "done"}})
			return collectIDs(len(rows), func(index int) int64 { return rows[index].ID }), err
		}},
	}
	for _, check := range checks {
		ids, err := check.fn()
		if err != nil {
			return fmt.Errorf("%s: %w", check.name, err)
		}
		results[check.name] = ids
	}

	encoded, err := json.Marshal(results)
	if err != nil {
		return err
	}
	fmt.Println(string(encoded))
	return nil
}

func collectIDs(length int, idAt func(int) int64) []int64 {
	ids := make([]int64, 0, length)
	for index := range length {
		ids = append(ids, idAt(index))
	}
	return ids
}
`
)

func TestSQLiteOptionalSlicePredicatesExecuteEndToEnd(t *testing.T) {
	generator, err := seagull.New(
		dialect_engine_sqlite.New(),
		seagull.WithEmitter(emit_driver_databasesql.New(
			emit_driver_databasesql.WithDriver("modernc.org/sqlite"),
		)),
	)
	require.NoError(t, err)

	generated, err := generator.Generate(t.Context(), seagull.Input{
		Package:    "store",
		Migrations: fstest.MapFS{"001_schema.up.sql": &fstest.MapFile{Data: []byte(optionalSliceSchemaSQL)}},
		Queries:    fstest.MapFS{"jobs.sql": &fstest.MapFile{Data: []byte(optionalSliceQueriesSQL)}},
	})
	require.NoError(t, err)
	require.Empty(t, generated.Diagnostics)

	got := runOptionalSliceSQLiteProgram(t, generated.Files)
	want := map[string][]int64{
		"is_null_nil":        {1, 2, 3, 4},
		"is_null_empty":      {},
		"is_null_single":     {1},
		"is_null_multi":      {1, 4},
		"is_not_null_nil":    {},
		"is_not_null_empty":  {},
		"is_not_null_single": {2},
		"is_not_null_multi":  {1, 3},
		"not_in_nil":         {1, 2, 3, 4},
		"not_in_single":      {1, 2, 3},
		"json_ids_nil":       {1, 2, 3},
		"json_ids_empty":     {},
		"json_ids_single":    {2},
		"json_ids_multi":     {1, 3},
		"reversed_nil":       {1, 2, 3, 4},
		"reversed_multi":     {2, 3},
	}
	require.Equal(t, want, got)
}

func runOptionalSliceSQLiteProgram(t *testing.T, files []emit.GeneratedFile) map[string][]int64 {
	t.Helper()

	workDirectory := t.TempDir()
	storeDirectory := filepath.Join(workDirectory, "store")
	require.NoError(t, os.MkdirAll(storeDirectory, 0o750))
	for _, file := range files {
		require.NoError(t, os.WriteFile(filepath.Join(storeDirectory, file.Name), file.Content, 0o600))
	}
	require.NoError(t, os.WriteFile(filepath.Join(workDirectory, "main.go"), []byte(optionalSliceRunnerSource), 0o600))

	moduleContent := harness.RunnerModuleFile("slicecheck", map[string]string{
		"modernc.org/sqlite": harness.ModuleVersion(t, "modernc.org/sqlite"),
	})
	require.NoError(t, os.WriteFile(filepath.Join(workDirectory, "go.mod"), []byte(moduleContent), 0o600))
	harness.TidyModule(t.Context(), t, workDirectory)

	command := exec.CommandContext(t.Context(), "go", "run", "-buildvcs=false", ".")
	command.Dir = workDirectory
	command.Env = append(os.Environ(), "GOWORK=off")

	output, err := command.CombinedOutput()
	require.NoError(t, err, "running generated SQLite optional slice program failed:\n%s", string(output))

	var got map[string][]int64
	require.NoError(t, json.Unmarshal(output, &got), "output: %s", string(output))
	return got
}
