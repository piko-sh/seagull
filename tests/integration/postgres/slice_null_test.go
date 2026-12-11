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

package postgres_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_postgres"
	"seagull.sh/seagull/sdk/emit"
	"seagull.sh/seagull/sdk/emit/emit_driver_pgx"
	"seagull.sh/seagull/tests/integration/internal/harness"
)

const (
	postgresSliceSchemaSQL = `CREATE TABLE pg_slice_jobs (
	id BIGINT PRIMARY KEY,
	status TEXT NOT NULL,
	run_at TIMESTAMPTZ NOT NULL
);`

	postgresSliceQueriesSQL = `-- sgl.query(name: ListJobsByOptionalStatuses, command: many)
-- :statuses as sgl.param(kind: slice)
SELECT id, status FROM pg_slice_jobs
WHERE :statuses IS NULL OR status IN (:statuses)
ORDER BY id;

-- sgl.query(name: ListJobsWhenStatusesPresent, command: many)
-- :statuses as sgl.param(kind: slice)
SELECT id, status FROM pg_slice_jobs
WHERE :statuses IS NOT NULL AND status IN (:statuses)
ORDER BY id;

-- sgl.query(name: ListJobsExcludingOptionalStatuses, command: many)
-- :statuses as sgl.param(kind: slice)
SELECT id, status FROM pg_slice_jobs
WHERE :statuses IS NULL OR status NOT IN (:statuses)
ORDER BY id;

-- sgl.query(name: NotifyChannels, command: batch)
SELECT pg_notify($1, $2);

-- sgl.query(name: LockQueue, command: exec)
SELECT pg_advisory_xact_lock(hashtextextended($1, 0));

-- sgl.query(name: RescheduleJob, command: exec)
UPDATE pg_slice_jobs
SET run_at = CASE WHEN $1 THEN $2::timestamptz ELSE $3 END
WHERE id = $4;
`

	postgresSliceRunnerSource = `package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5"

	"pgslicecheck/store"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, os.Getenv("TEST_DSN"))
	if err != nil {
		return err
	}
	defer conn.Close(ctx)

	tx, err := conn.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, ` + "`" + `
		CREATE TEMP TABLE pg_slice_jobs (
			id BIGINT PRIMARY KEY,
			status TEXT NOT NULL,
			run_at TIMESTAMPTZ NOT NULL
		) ON COMMIT DROP;
		INSERT INTO pg_slice_jobs (id, status, run_at) VALUES
			(1, 'queued', '2026-01-01T00:00:00Z'),
			(2, 'running', '2026-01-01T00:00:00Z'),
			(3, 'done', '2026-01-01T00:00:00Z'),
			(4, 'failed', '2026-01-01T00:00:00Z');
	` + "`" + `); err != nil {
		return err
	}

	queries := store.New(tx)
	if err := queries.LockQueue(ctx, "default"); err != nil {
		return fmt.Errorf("LockQueue: %w", err)
	}
	if err := queries.NotifyChannels(ctx, []store.NotifyChannelsParams{
		{Channel: store.Null[string]{V: "jobs", Valid: true}, Payload: store.Null[string]{V: "wake-1", Valid: true}},
		{Channel: store.Null[string]{V: "jobs", Valid: true}, Payload: store.Null[string]{V: "wake-2", Valid: true}},
	}); err != nil {
		return fmt.Errorf("NotifyChannels: %w", err)
	}
	t1 := time.Date(2026, 2, 1, 12, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	if err := queries.RescheduleJob(ctx, store.RescheduleJobParams{
		RunAt:  true,
		RunAt2: t1,
		RunAt3: t2,
		ID:     1,
	}); err != nil {
		return fmt.Errorf("RescheduleJob: %w", err)
	}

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
		{name: "not_in_nil", fn: func() ([]int64, error) {
			rows, err := queries.ListJobsExcludingOptionalStatuses(ctx, store.ListJobsExcludingOptionalStatusesParams{Statuses: nil})
			return collectIDs(len(rows), func(index int) int64 { return rows[index].ID }), err
		}},
		{name: "not_in_single", fn: func() ([]int64, error) {
			rows, err := queries.ListJobsExcludingOptionalStatuses(ctx, store.ListJobsExcludingOptionalStatusesParams{Statuses: []string{"failed"}})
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

func TestPostgresOptionalSliceVoidBatchAndAdvisoryLockEndToEnd(t *testing.T) {
	generator, err := seagull.New(
		dialect_engine_postgres.New(),
		seagull.WithEmitter(emit_driver_pgx.New()),
	)
	require.NoError(t, err)

	generated, err := generator.Generate(t.Context(), seagull.Input{
		AnalysisInput: seagull.AnalysisInput{
			Migrations: fstest.MapFS{"001_schema.up.sql": &fstest.MapFile{Data: []byte(postgresSliceSchemaSQL)}},
			Queries:    fstest.MapFS{"jobs.sql": &fstest.MapFile{Data: []byte(postgresSliceQueriesSQL)}},
		},
		Package: "store",
	})
	require.NoError(t, err)
	require.Empty(t, generated.Diagnostics)

	for _, file := range generated.Files {
		if file.Name == "jobs.sql.go" {
			assert.NotContains(t, string(file.Content), "NotifyChannelsRow")
			assert.NotContains(t, string(file.Content), "NotifyChannelsBatchRow")
		}
	}

	got := runPostgresEndToEndProgram(t, generated.Files)
	want := map[string][]int64{
		"is_null_nil":        {1, 2, 3, 4},
		"is_null_empty":      {},
		"is_null_single":     {1},
		"is_null_multi":      {1, 4},
		"is_not_null_nil":    {},
		"is_not_null_empty":  {},
		"is_not_null_single": {2},
		"not_in_nil":         {1, 2, 3, 4},
		"not_in_single":      {1, 2, 3},
	}
	require.Equal(t, want, got)
}

func runPostgresEndToEndProgram(t *testing.T, files []emit.GeneratedFile) map[string][]int64 {
	t.Helper()

	workDirectory := t.TempDir()
	storeDirectory := filepath.Join(workDirectory, "store")
	require.NoError(t, os.MkdirAll(storeDirectory, 0o750))
	for _, file := range files {
		require.NoError(t, os.WriteFile(filepath.Join(storeDirectory, file.Name), file.Content, 0o600))
	}
	require.NoError(t, os.WriteFile(filepath.Join(workDirectory, "main.go"), []byte(postgresSliceRunnerSource), 0o600))

	moduleContent := harness.RunnerModuleFile("pgslicecheck", map[string]string{
		"github.com/jackc/pgx/v5": harness.ModuleVersion(t, "github.com/jackc/pgx/v5"),
	})
	require.NoError(t, os.WriteFile(filepath.Join(workDirectory, "go.mod"), []byte(moduleContent), 0o600))
	harness.TidyModule(t.Context(), t, workDirectory)

	command := exec.CommandContext(t.Context(), "go", "run", "-buildvcs=false", ".")
	command.Dir = workDirectory
	command.Env = append(os.Environ(), "GOWORK=off", "TEST_DSN="+testConnectionString)

	output, err := command.CombinedOutput()
	require.NoError(t, err, "running generated PostgreSQL end-to-end program failed:\n%s", string(output))

	var got map[string][]int64
	require.NoError(t, json.Unmarshal(output, &got), "output: %s", string(output))
	return got
}
