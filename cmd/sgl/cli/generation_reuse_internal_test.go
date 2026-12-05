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

package cli

import (
	"bytes"
	"context"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/cmd/internal/assemble"
	"seagull.sh/seagull/sdk/observe"
)

type generationFixture struct {
	project   string
	output    string
	cache     string
	migration string
	query     string
}

func newGenerationFixture(t *testing.T) generationFixture {
	t.Helper()
	p := t.TempDir()
	cache := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache)
	t.Setenv("LOCALAPPDATA", cache)
	t.Setenv("HOME", cache)
	q, m := filepath.Join(p, "queries"), filepath.Join(p, "migrations")
	for _, dir := range []string{q, m} {
		require.NoError(t, os.MkdirAll(dir, 0o700))
	}
	f := generationFixture{project: p, cache: cache, output: filepath.Join(p, "store"), query: filepath.Join(q, "read.sql"), migration: filepath.Join(m, "001_stocks.up.sql")}
	config := "version: 1\ndatabases:\n  - name: inventory\n    dialect: postgres\n    migrations: migrations\n    queries: queries\n    go:\n      package: store\n      out: store\n      driver: pgx\n"
	for name, body := range map[string]string{filepath.Join(p, "sgl.yaml"): config, f.query: "-- sgl.query(ListStock, many)\nSELECT amount FROM stocks;\n", f.migration: "CREATE TABLE stocks (amount INT4 NOT NULL);\n"} {
		require.NoError(t, os.WriteFile(name, []byte(body), 0o600))
	}
	return f
}

func actingAsCLI(s *settings) {
	s.processGeneration = true
	s.generationIdentity = strings.Repeat("a", 64)
}

func (f generationFixture) run(t *testing.T, code int, arguments ...string) (string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	actual := MainContext(t.Context(), append([]string{"generate"}, arguments...), WithDirectory(f.project), WithIO(nil, &stdout, &stderr), actingAsCLI)
	require.Equal(t, code, actual, "%s", stderr.String())
	return stdout.String(), stderr.String()
}

func TestVerifiedGenerationObservesHistoricalMigrationsAndReadOnlyModes(t *testing.T) {
	f := newGenerationFixture(t)
	require.NoError(t, os.WriteFile(filepath.Join(filepath.Dir(f.migration), "002_index.up.sql"), []byte("CREATE INDEX stock_amount ON stocks(amount);"), 0o600))
	f.run(t, 1, "--check")
	entries, err := os.ReadDir(f.cache)
	require.NoError(t, err)
	require.Empty(t, entries)
	_, stderr := f.run(t, 0)
	require.Empty(t, stderr)
	cacheDir, err := os.UserCacheDir()
	require.NoError(t, err)
	records, err := filepath.Glob(filepath.Join(cacheDir, "seagull", "generation", "*", generationReceiptName))
	require.NoError(t, err)
	require.Len(t, records, 1)
	saved, err := os.ReadFile(records[0])
	require.NoError(t, err)
	savedInfo, err := os.Stat(records[0])
	require.NoError(t, err)
	output := filepath.Join(f.output, "read.sql.go")
	info, err := os.Stat(output)
	require.NoError(t, err)
	f.run(t, 0, "--dry-run")
	f.run(t, 0, "--check", "--diff")
	later, err := os.Stat(output)
	require.NoError(t, err)
	require.Equal(t, info.ModTime(), later.ModTime())
	source, err := os.ReadFile(f.migration)
	require.NoError(t, err)
	stamp := time.Unix(1500000000, 0)
	require.NoError(t, os.Chtimes(f.migration, stamp, stamp))
	require.NoError(t, os.WriteFile(f.migration, bytes.ReplaceAll(source, []byte("INT4"), []byte("INT8")), 0o600))
	require.NoError(t, os.Chtimes(f.migration, stamp, stamp))
	_, stderr = f.run(t, 1, "--check")
	require.Contains(t, stderr, "models.go")
	require.Contains(t, stderr, "read.sql.go")
	after, err := os.ReadFile(records[0])
	require.NoError(t, err)
	require.Equal(t, saved, after)
	afterInfo, err := os.Stat(records[0])
	require.NoError(t, err)
	require.Equal(t, savedInfo.ModTime(), afterInfo.ModTime())
	f.run(t, 0)
	after, err = os.ReadFile(records[0])
	require.NoError(t, err)
	require.NotEqual(t, saved, after)
	require.NoError(t, os.WriteFile(filepath.Join(filepath.Dir(f.migration), "003_ignored.sql"), []byte("SELECT 1;"), 0o600))
	_, stderr = f.run(t, 0, "--check")
	require.Contains(t, stderr, "Q048")
}

func TestVerifiedGenerationRepairsOutputAndPreservesHandwrittenFiles(t *testing.T) {
	f := newGenerationFixture(t)
	f.run(t, 0)
	generated := filepath.Join(f.output, "read.sql.go")
	content, err := os.ReadFile(generated)
	require.NoError(t, err)
	old := time.Unix(1500000000, 0)
	require.NoError(t, os.Chtimes(generated, old, old))
	damaged := bytes.Replace(content, []byte("package store"), []byte("package stale"), 1)
	require.NotEqual(t, content, damaged)
	require.NoError(t, os.WriteFile(generated, damaged, 0o644))
	require.NoError(t, os.Chtimes(generated, old, old))
	_, stderr := f.run(t, 1, "--check")
	require.Contains(t, stderr, "read.sql.go")
	sibling := filepath.Join(f.output, "obsolete.go")
	keep := filepath.Join(f.output, "handwritten.go")
	require.NoError(t, os.WriteFile(sibling, content, 0o644))
	require.NoError(t, os.WriteFile(keep, []byte("package store\n"), 0o644))
	_, stderr = f.run(t, 1, "--check")
	require.Contains(t, stderr, "obsolete.go")
	f.run(t, 0)
	require.NoFileExists(t, sibling)
	actual, err := os.ReadFile(generated)
	require.NoError(t, err)
	require.Equal(t, content, actual)
	require.FileExists(t, keep)
	if runtime.GOOS != "windows" {
		require.NoError(t, os.Chmod(generated, 0o600))
		f.run(t, 0, "--check")
		f.run(t, 0)
		info, err := os.Stat(generated)
		require.NoError(t, err)
		require.Equal(t, fs.FileMode(0o644), info.Mode().Perm())
	}
}

func TestGenerationSnapshotRecordsTheBytesConsumedDuringAMiss(t *testing.T) {
	f := newGenerationFixture(t)
	options := newSettings([]Option{WithDirectory(f.project), WithIO(nil, io.Discard, io.Discard)})
	inv, _, err := newInvocation(options, []string{"generate"})
	require.NoError(t, err)
	loaded, err := inv.loadProject("inventory")
	require.NoError(t, err)
	opened, err := inv.openSession(t.Context(), loaded, loaded.databases[0], sessionOptions{})
	require.NoError(t, err)
	t.Cleanup(func() { _ = opened.Close() })
	observed, err := captureGeneration(loaded, opened)
	require.NoError(t, err)
	require.NoError(t, observed.bind(loaded, opened))
	original, err := os.ReadFile(f.migration)
	require.NoError(t, err)
	modified := bytes.ReplaceAll(original, []byte("INT4"), []byte("INT8"))
	require.NoError(t, os.WriteFile(f.migration, modified, 0o600))
	result, err := opened.generator.Generate(t.Context(), opened.input)
	require.NoError(t, err)
	require.Empty(t, result.Diagnostics)
	deps, _ := observed.dependencies()
	buffer := make([]byte, generationBufferSize)
	require.True(t, observed.matches(t.Context(), deps, buffer))
	require.NoError(t, os.WriteFile(f.migration, original, 0o600))
	require.False(t, observed.matches(t.Context(), deps, buffer))
}

func TestGenerationLockWaitHonoursCancellationAndRelease(t *testing.T) {
	f := newGenerationFixture(t)
	first, err := lockGenerationOutput(t.Context(), f.output, true)
	require.NoError(t, err)
	defer func() {
		if first != nil {
			first.release()
		}
	}()
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	_, err = lockGenerationOutput(ctx, f.output, true)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	first.release()
	first = nil
	next, err := lockGenerationOutput(t.Context(), f.output, false)
	require.NoError(t, err)
	next.release()
}

func TestGenerationReceiptFallsBackOnCorruptionAndPartialInputs(t *testing.T) {
	f := newGenerationFixture(t)
	f.run(t, 0)
	cache, err := os.UserCacheDir()
	require.NoError(t, err)
	records, err := filepath.Glob(filepath.Join(cache, "seagull", "generation", "*", generationReceiptName))
	require.NoError(t, err)
	require.Len(t, records, 1)
	path := records[0]
	for _, broken := range [][]byte{[]byte("truncated"), []byte(strings.Repeat("0", 64) + "\n{}")} {
		require.NoError(t, os.WriteFile(path, broken, 0o600))
		f.run(t, 0, "--check")
		onDisk, err := os.ReadFile(path)
		require.NoError(t, err)
		require.Equal(t, broken, onDisk)
		f.run(t, 0)
		onDisk, err = os.ReadFile(path)
		require.NoError(t, err)
		require.NotEqual(t, broken, onDisk)
	}
	original, err := os.ReadFile(path)
	require.NoError(t, err)
	badFile := filepath.Join(filepath.Dir(f.query), "bad.sql")
	require.NoError(t, os.WriteFile(badFile, []byte("-- sgl.query(Broken, one)\nSELECT amount FROM stocks WHERE amount = 'unterminated;"), 0o600))
	_, diag := f.run(t, 1)
	require.Contains(t, diag, "queries with errors")
	retained, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, original, retained)
	_, diag = f.run(t, 1, "--check")
	require.Contains(t, diag, "queries with errors")
}

func TestDeclaredSchemaSnapshotRetainsLexicalInputs(t *testing.T) {
	f := newGenerationFixture(t)
	cfg := filepath.Join(f.project, "sgl.yaml")
	body, err := os.ReadFile(cfg)
	require.NoError(t, err)
	body = bytes.ReplaceAll(body, []byte("migrations: migrations"), []byte("schema_path: schema"))
	require.NoError(t, os.WriteFile(cfg, body, 0o600))
	dir := filepath.Join(f.project, "schema")
	require.NoError(t, os.Mkdir(dir, 0o700))
	first, err := os.ReadFile(f.migration)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "a.sql"), first, 0o600))
	f.run(t, 0)
	f.run(t, 0, "--check")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "b.sql"), []byte("ALTER TABLE stocks ADD COLUMN label TEXT;"), 0o600))
	_, stderr := f.run(t, 1, "--check")
	require.Contains(t, stderr, "models.go")
	f.run(t, 0)
	require.NoError(t, os.Rename(filepath.Join(dir, "b.sql"), filepath.Join(dir, "0.sql")))
	_, stderr = f.run(t, 1, "--check")
	require.NotEmpty(t, stderr)
}

func TestVerifiedGenerationTracksDownNamesAndIgnoresRollbackContents(t *testing.T) {
	f := newGenerationFixture(t)
	directory := filepath.Dir(f.migration)
	down := filepath.Join(directory, "001_stocks.down.sql")
	require.NoError(t, os.WriteFile(down, []byte("DROP TABLE stocks;"), 0o600))
	f.run(t, 0)
	require.NoError(t, os.WriteFile(down, []byte("SELECT 'different rollback';"), 0o600))
	require.False(t, f.observedEmission(t, actingAsCLI, "--check"))
	require.NoError(t, os.Rename(down, filepath.Join(directory, "another.sql")))
	_, stderr := f.run(t, 0, "--check")
	require.Contains(t, stderr, "Q048")
}

func TestVerifiedGenerationCanForceFreshOutputWithAWarmRecord(t *testing.T) {
	f := newGenerationFixture(t)
	t.Setenv(generationCacheVariable, "")
	f.run(t, 0)
	cache, err := os.UserCacheDir()
	require.NoError(t, err)
	paths, err := filepath.Glob(filepath.Join(cache, "seagull", "generation", "*", generationReceiptName))
	require.NoError(t, err)
	require.Len(t, paths, 1)
	before, err := os.Stat(paths[0])
	require.NoError(t, err)
	require.False(t, f.observedEmission(t, actingAsCLI, "--check"), "warm CLI checks reuse verified output")
	t.Setenv(generationCacheVariable, "off")
	for range 2 {
		require.True(t, f.observedEmission(t, actingAsCLI, "--check"), "each forced check must run the actual emitter")
	}
	f.run(t, 0)
	after, err := os.Stat(paths[0])
	require.NoError(t, err)
	require.Equal(t, before.ModTime(), after.ModTime())
}

func TestVerifiedGenerationPreservesCallerContextStages(t *testing.T) {
	f := newGenerationFixture(t)
	t.Setenv(generationCacheVariable, "")
	f.run(t, 0)
	stamp := func(s *settings) { s.generationIdentity = strings.Repeat("a", 64) }
	require.True(t, f.observedEmission(t, stamp, "--check"), "caller observers must see generation after a warm CLI write")
}

func (f generationFixture) observedEmission(t *testing.T, settings Option, flags ...string) bool {
	t.Helper()
	timer := assemble.NewStageTimer(observe.SystemClock())
	ctx := observe.ContextWithObserver(t.Context(), timer)
	var stderr bytes.Buffer
	command := append([]string{"generate"}, flags...)
	code := MainContext(ctx, command, WithDirectory(f.project), WithIO(nil, io.Discard, &stderr), settings)
	require.Equal(t, 0, code, stderr.String())
	for _, span := range timer.Stages() {
		if span.Stage == observe.StageEmit && span.Spans > 0 {
			return true
		}
	}
	return false
}
