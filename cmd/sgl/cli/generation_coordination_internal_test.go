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
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestGenerationOutputProcess(t *testing.T) {
	if os.Getenv("SGL_TEST_LOCKED_CHILD") != "1" {
		t.Skip("child process only")
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	timer := time.AfterFunc(200*time.Millisecond, cancel)
	defer timer.Stop()
	var stderr bytes.Buffer
	args := []string{"generate"}
	switch os.Getenv("SGL_TEST_LOCKED_FLAG") {
	case "--check":
		args = append(args, "--check")
	case "--dry-run":
		args = append(args, "--dry-run")
	}
	status := MainContext(ctx, args, WithIO(nil, io.Discard, &stderr))
	require.Equal(t, exitInterrupted, status, "%s", stderr.String())
	require.ErrorIs(t, ctx.Err(), context.Canceled)
}

func TestGenerationOutputOrdersAcrossCacheRootsAndFirstCreation(t *testing.T) {
	f := newGenerationFixture(t)
	conf := filepath.Join(f.project, "sgl.yaml")
	raw, err := os.ReadFile(conf)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(conf, bytes.ReplaceAll(raw, []byte("out: store"), []byte("out: nested/store")), 0o600))
	output := filepath.Join(f.project, "nested", "store")
	first, err := lockGenerationOutput(t.Context(), output, true)
	require.NoError(t, err)
	defer first.release()
	executable, err := os.Executable()
	require.NoError(t, err)
	otherCache := t.TempDir()
	nonDirectory := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(nonDirectory, nil, 0o600))
	nonCache := filepath.Join(nonDirectory, "cache")
	for i, tc := range []struct {
		cache, flag string
		make        string
	}{{otherCache, "", ""}, {nonCache, "", filepath.Dir(output)}, {nonCache, "--dry-run", output}, {otherCache, "--check", ""}} {
		if tc.make != "" {
			require.NoError(t, os.MkdirAll(tc.make, 0o700))
		}
		child := exec.CommandContext(t.Context(), executable, "-test.run=^TestGenerationOutputProcess$", "-test.count=1")
		child.Dir = f.project
		child.Env = append(os.Environ(), "SGL_TEST_LOCKED_CHILD=1", "SGL_TEST_LOCKED_FLAG="+tc.flag, "XDG_CACHE_HOME="+tc.cache, "LOCALAPPDATA="+tc.cache, "HOME="+tc.cache)
		log, err := child.CombinedOutput()
		require.NoError(t, err, "child %d: %s", i, log)
	}
	entries, err := os.ReadDir(output)
	require.NoError(t, err)
	require.Empty(t, entries)
	entries, err = os.ReadDir(otherCache)
	require.NoError(t, err)
	require.Empty(t, entries)
}

type generationReportWait struct {
	ready  chan struct{}
	resume chan struct{}
	once   sync.Once
}

func (w *generationReportWait) Write(data []byte) (int, error) {
	w.once.Do(func() { close(w.ready); <-w.resume })
	return len(data), nil
}

func TestGenerationOutputTwoCLIProcessesUseDifferentCaches(t *testing.T) {
	f := newGenerationFixture(t)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	pause := &generationReportWait{ready: make(chan struct{}), resume: make(chan struct{})}
	var resume sync.Once
	defer resume.Do(func() { close(pause.resume) })
	results := make(chan int, 1)
	var stderr bytes.Buffer
	go func() {
		results <- MainContext(ctx, []string{"generate"}, WithDirectory(f.project), WithIO(nil, pause, &stderr), actingAsCLI)
	}()
	select {
	case <-pause.ready:
	case status := <-results:
		t.Fatalf("first writer ended %d: %s", status, stderr.String())
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	require.FileExists(t, filepath.Join(f.output, "read.sql.go"))
	executable, err := os.Executable()
	require.NoError(t, err)
	cache := t.TempDir()
	child := exec.CommandContext(ctx, executable, "-test.run=^TestGenerationOutputProcess$", "-test.count=1")
	child.Dir = f.project
	child.Env = append(os.Environ(), "SGL_TEST_LOCKED_CHILD=1", "SGL_TEST_LOCKED_FLAG=", "XDG_CACHE_HOME="+cache, "LOCALAPPDATA="+cache, "HOME="+cache)
	data, err := child.CombinedOutput()
	require.NoError(t, err, "competing CLI: %s", data)
	resume.Do(func() { close(pause.resume) })
	require.Equal(t, exitOK, <-results, "%s", stderr.String())
}

type generationWaitContext struct {
	context.Context
	retried  chan struct{}
	resume   chan struct{}
	attempts int
}

func (ctx *generationWaitContext) Err() error {
	ctx.attempts++
	if ctx.attempts == 2 {
		close(ctx.retried)
		select {
		case <-ctx.resume:
		case <-ctx.Done():
		}
	}
	return ctx.Context.Err()
}

func TestGenerationOutputReresolvesAnAliasWhileWaiting(t *testing.T) {
	for _, part := range []string{"output", "parent"} {
		t.Run(part, func(t *testing.T) {
			root := t.TempDir()
			first, second := filepath.Join(root, "first"), filepath.Join(root, "second")
			for _, d := range []string{first, second} {
				require.NoError(t, os.MkdirAll(filepath.Join(d, "store"), 0o700))
			}
			alias := filepath.Join(root, "alias")
			requested := alias
			before, after := first, second
			if part == "parent" {
				requested = filepath.Join(alias, "store")
			} else {
				before = filepath.Join(first, "store")
				after = filepath.Join(second, "store")
			}
			if err := os.Symlink(before, alias); err != nil {
				t.Skipf("symlink unavailable: %v", err)
			}
			held, err := lockGenerationOutput(t.Context(), requested, true)
			require.NoError(t, err)
			defer held.release()
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			waiter := &generationWaitContext{Context: ctx, retried: make(chan struct{}), resume: make(chan struct{})}
			type outcome struct {
				target *generationOutput
				err    error
			}
			reply := make(chan outcome, 1)
			go func() { guard, err := lockGenerationOutput(waiter, requested, true); reply <- outcome{guard, err} }()
			select {
			case <-waiter.retried:
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			require.NoError(t, os.Remove(alias))
			require.NoError(t, os.Symlink(after, alias))
			close(waiter.resume)
			result := <-reply
			require.NoError(t, result.err)
			defer result.target.release()
			expected, err := filepath.EvalSymlinks(filepath.Join(second, "store"))
			require.NoError(t, err)
			require.Equal(t, expected, result.target.directory)
			require.NoError(t, os.Remove(alias))
			require.NoError(t, os.Symlink(before, alias))
			require.NoError(t, os.WriteFile(filepath.Join(result.target.directory, "marker"), nil, 0o600))
			require.NoFileExists(t, filepath.Join(first, "store", "marker"))
			require.FileExists(t, filepath.Join(second, "store", "marker"))
		})
	}
}

func TestGenerationOutputInvalidDirectoryPreservesSourceDiagnostics(t *testing.T) {
	f := newGenerationFixture(t)
	require.NoError(t, os.WriteFile(f.output, []byte("ordinary file"), 0o600))
	require.NoError(t, os.WriteFile(f.migration, []byte("CREATE TABLE broken (;"), 0o600))
	_, stderr := f.run(t, 1)
	require.Contains(t, stderr, "no code written")
	require.NotContains(t, stderr, "coordinating")
	contents, err := os.ReadFile(f.output)
	require.NoError(t, err)
	require.Equal(t, "ordinary file", string(contents))
}

func TestGenerationOutputUnavailableAndDeniedLocks(t *testing.T) {
	for _, cause := range []error{errors.ErrUnsupported, fs.ErrPermission} {
		t.Run(cause.Error(), func(t *testing.T) {
			f := newGenerationFixture(t)
			settings := newSettings([]Option{WithDirectory(f.project), WithIO(nil, io.Discard, io.Discard)})
			inv, _, err := newInvocation(settings, []string{"generate"})
			require.NoError(t, err)
			loaded, err := inv.loadProject("inventory")
			require.NoError(t, err)
			findings, err := inv.generateWithoutLock(t.Context(), loaded, loaded.databases[0], generateFlags{}, cause)
			require.False(t, findings)
			if errors.Is(cause, errors.ErrUnsupported) {
				require.NoError(t, err)
				require.FileExists(t, filepath.Join(f.output, "read.sql.go"))
			} else {
				require.ErrorIs(t, err, cause)
				require.NoDirExists(t, f.output)
			}
			entries, err := os.ReadDir(f.cache)
			require.NoError(t, err)
			require.Empty(t, entries)
		})
	}
}

func TestGenerationOutputSearchOnlyAncestor(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("requires Unix permissions for an unprivileged user")
	}
	f := newGenerationFixture(t)
	private := filepath.Join(f.project, "searchable")
	output := filepath.Join(private, "store")
	require.NoError(t, os.MkdirAll(output, 0o700))
	require.NoError(t, os.Chmod(private, 0o100))
	t.Cleanup(func() { _ = os.Chmod(private, 0o700) })
	cfg := filepath.Join(f.project, "sgl.yaml")
	d, err := os.ReadFile(cfg)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(cfg, bytes.ReplaceAll(d, []byte("out: store"), []byte("out: searchable/store")), 0o600))
	f.run(t, 0)
	require.FileExists(t, filepath.Join(output, "read.sql.go"))
}

func TestGenerationStoreExcludesUnselectedDatabaseRoots(t *testing.T) {
	f := newGenerationFixture(t)
	other := filepath.Join(f.project, "sibling")
	require.NoError(t, os.Mkdir(other, 0o700))
	conf := filepath.Join(f.project, "sgl.yaml")
	data, err := os.ReadFile(conf)
	require.NoError(t, err)
	_, db, ok := strings.Cut(string(data), "databases:\n")
	require.True(t, ok)
	sibling := strings.NewReplacer("name: inventory", "name: sibling", "out: store", "out: sibling/store", "queries: queries", "queries: sibling").Replace(db)
	require.NoError(t, os.WriteFile(conf, append(data, []byte(sibling)...), 0o600))
	t.Setenv("XDG_CACHE_HOME", other)
	t.Setenv("LOCALAPPDATA", other)
	t.Setenv("HOME", other)
	f.run(t, 0, "--database", "inventory")
	require.FileExists(t, filepath.Join(f.output, "read.sql.go"))
	entries, err := os.ReadDir(other)
	require.NoError(t, err)
	require.Empty(t, entries)
}
