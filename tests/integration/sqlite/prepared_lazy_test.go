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
	preparedLazySchemaSQL = `CREATE TABLE core_jobs (
	id INTEGER PRIMARY KEY,
	name TEXT NOT NULL
);

CREATE TABLE optional_tenants (
	id TEXT PRIMARY KEY NOT NULL,
	label TEXT NOT NULL
);`
	preparedLazyQueriesSQL = `-- sgl.query(name: InsertJob, command: exec)
INSERT INTO core_jobs (id, name) VALUES (:id, :name);

-- sgl.query(name: GetJob, command: one)
SELECT id, name FROM core_jobs WHERE id = :id;

-- sgl.query(name: InsertTenant, command: exec)
INSERT INTO optional_tenants (id, label) VALUES (:id, :label);

-- sgl.query(name: GetTenant, command: one)
SELECT id, label FROM optional_tenants WHERE id = :id;

-- sgl.query(name: ListTenants, command: many)
SELECT id, label FROM optional_tenants ORDER BY id;
`
	preparedLazyRunnerSource = `package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	_ "modernc.org/sqlite"

	"lazycheck/store"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	ctx := context.Background()
	dbPath := filepath.Join(os.TempDir(), fmt.Sprintf("seagull_lazy_%d.db", os.Getpid()))
	defer os.Remove(dbPath)
	defer os.Remove(dbPath + "-wal")
	defer os.Remove(dbPath + "-shm")

	dsn := "file:" + dbPath + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"
	writer, err := sql.Open("sqlite", dsn)
	if err != nil {
		return err
	}
	defer writer.Close()
	writer.SetMaxOpenConns(1)

	if _, err := writer.ExecContext(ctx, "CREATE TABLE core_jobs (id INTEGER PRIMARY KEY, name TEXT NOT NULL)"); err != nil {
		return err
	}

	if eager, err := store.Prepare(ctx, writer); err == nil {
		_ = eager.Close()
		return fmt.Errorf("expected eager Prepare to fail on partial schema")
	}

	prepared := store.PrepareLazy(writer)
	queries := store.New(prepared)

	// The transaction can hold the only connection while background preparation waits.
	if err := queries.RunInTx(ctx, prepared.UnderlyingDB(), func(inTx *store.Queries) error {
		if err := inTx.InsertJob(ctx, store.InsertJobParams{ID: 1, Name: "first"}); err != nil {
			return err
		}
		return inTx.InsertJob(ctx, store.InsertJobParams{ID: 2, Name: "second"})
	}); err != nil {
		return fmt.Errorf("tx insert: %w", err)
	}

	job, err := queries.GetJob(ctx, 1)
	if err != nil || job.Name != "first" {
		return fmt.Errorf("get job 1: row=%+v err=%w", job, err)
	}

	if err := queries.InsertTenant(ctx, store.InsertTenantParams{ID: "t1", Label: "alpha"}); err == nil || !strings.Contains(err.Error(), "no such table") {
		return fmt.Errorf("expected no such table on InsertTenant, got %v", err)
	}
	if _, err := queries.GetTenant(ctx, "t1"); err == nil || !strings.Contains(err.Error(), "no such table") {
		return fmt.Errorf("expected no such table on GetTenant, got %v", err)
	}
	if _, err := queries.ListTenants(ctx); err == nil || !strings.Contains(err.Error(), "no such table") {
		return fmt.Errorf("expected no such table on ListTenants, got %v", err)
	}

	if _, err := writer.ExecContext(ctx, "CREATE TABLE optional_tenants (id TEXT PRIMARY KEY NOT NULL, label TEXT NOT NULL)"); err != nil {
		return err
	}
	if err := queries.InsertTenant(ctx, store.InsertTenantParams{ID: "t1", Label: "alpha"}); err != nil {
		return fmt.Errorf("retry InsertTenant: %w", err)
	}
	tenant, err := queries.GetTenant(ctx, "t1")
	if err != nil || tenant.Label != "alpha" {
		return fmt.Errorf("retry GetTenant: row=%+v err=%w", tenant, err)
	}
	tenants, err := queries.ListTenants(ctx)
	if err != nil || len(tenants) != 1 || tenants[0].ID != "t1" {
		return fmt.Errorf("retry ListTenants: rows=%+v err=%w", tenants, err)
	}

	reader, err := sql.Open("sqlite", dsn)
	if err != nil {
		return err
	}
	defer reader.Close()
	reader.SetMaxOpenConns(4)

	lazyReader := store.PrepareLazy(reader)
	readerQueries := store.New(lazyReader)
	const workers = 16
	errs := make(chan error, workers)
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			row, qErr := readerQueries.GetTenant(ctx, "t1")
			if qErr != nil {
				errs <- qErr
				return
			}
			if row.Label != "alpha" {
				errs <- fmt.Errorf("unexpected label %q", row.Label)
				return
			}
			errs <- nil
		})
	}
	wg.Wait()
	close(errs)
	for workerErr := range errs {
		if workerErr != nil {
			return workerErr
		}
	}

	if err := lazyReader.Close(); err != nil {
		return fmt.Errorf("first reader close: %w", err)
	}
	if err := lazyReader.Close(); err != nil {
		return fmt.Errorf("second reader close: %w", err)
	}
	if row, err := readerQueries.GetTenant(ctx, "t1"); !errors.Is(err, store.ErrSglPreparedClosed) {
		return fmt.Errorf("post-close query: row=%+v err=%w", row, err)
	}
	if err := prepared.Close(); err != nil {
		return fmt.Errorf("first writer close: %w", err)
	}
	if err := prepared.Close(); err != nil {
		return fmt.Errorf("second writer close: %w", err)
	}
	return nil
}
`
)

func TestSQLitePrepareLazyPartialSchemaConcurrentAndClose(t *testing.T) {
	generator, err := seagull.New(
		dialect_engine_sqlite.New(),
		seagull.WithEmitter(emit_driver_databasesql.New(
			emit_driver_databasesql.WithDriver("modernc.org/sqlite"),
		)),
	)
	require.NoError(t, err)

	generated, err := generator.Generate(t.Context(), seagull.Input{
		Package:    "store",
		Migrations: fstest.MapFS{"001_schema.up.sql": &fstest.MapFile{Data: []byte(preparedLazySchemaSQL)}},
		Queries:    fstest.MapFS{"queries.sql": &fstest.MapFile{Data: []byte(preparedLazyQueriesSQL)}},
	})
	require.NoError(t, err)
	require.Empty(t, generated.Diagnostics)

	runPreparedLazySQLiteProgram(t, generated.Files)
}

func runPreparedLazySQLiteProgram(t *testing.T, files []emit.GeneratedFile) {
	t.Helper()

	workDirectory := t.TempDir()
	storeDirectory := filepath.Join(workDirectory, "store")
	require.NoError(t, os.MkdirAll(storeDirectory, 0o750))
	for _, file := range files {
		require.NoError(t, os.WriteFile(filepath.Join(storeDirectory, file.Name), file.Content, 0o600))
	}
	require.NoError(t, os.WriteFile(filepath.Join(workDirectory, "main.go"), []byte(preparedLazyRunnerSource), 0o600))

	moduleContent := harness.RunnerModuleFile("lazycheck", map[string]string{
		"modernc.org/sqlite": harness.ModuleVersion(t, "modernc.org/sqlite"),
	})
	require.NoError(t, os.WriteFile(filepath.Join(workDirectory, "go.mod"), []byte(moduleContent), 0o600))
	harness.TidyModule(t.Context(), t, workDirectory)

	command := exec.CommandContext(t.Context(), "go", "run", "-race", "-buildvcs=false", ".")
	command.Dir = workDirectory
	command.Env = append(os.Environ(), "GOWORK=off")

	output, err := command.CombinedOutput()
	require.NoError(t, err, "running generated SQLite PrepareLazy program failed:\n%s", string(output))
}
