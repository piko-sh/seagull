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
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"reflect"
	"runtime"
	"sync"

	"seagull.sh/seagull"
	"seagull.sh/seagull/cmd/internal/config"
)

const (
	// generationCacheVariable names the environment variable that disables receipt reuse
	// when set to "off".
	generationCacheVariable = "SGL_GENERATION_CACHE"

	// fallbackQueryBytes sets the minimum query size for hashing an unstamped Linux
	// executable.
	fallbackQueryBytes = 64 << 10
)

// generateTarget locks the output before generating or checking a database when the
// filesystem supports locking.
//
// Takes loaded (*project) which holds the project configuration.
// Takes database (*config.Database) which selects the database being generated.
// Takes options (generateFlags) which selects the generation mode.
//
// Returns bool which reports error diagnostics or an out-of-date result in check mode.
// Returns error when generation cannot finish.
func (inv *invocation) generateTarget(ctx context.Context, loaded *project, database *config.Database, options generateFlags) (bool, error) {
	lock, err := lockGenerationOutput(ctx, database.Go.Out, options.writes())
	if err != nil {
		return inv.generateWithoutLock(ctx, loaded, database, options, err)
	}
	defer lock.release()
	loaded, database, err = inv.currentGenerationTarget(loaded, database)
	if err != nil {
		return false, err
	}
	options.output = lock.directory
	var store generationStore
	defer store.close()
	return inv.generateDatabase(ctx, loaded, database, options, &store)
}

// generateWithoutLock runs uncached when locks are unsupported and reports other lock
// errors if a write is needed.
//
// Takes loaded (*project) which holds the project configuration.
// Takes database (*config.Database) which selects the database being generated.
// Takes options (generateFlags) which selects the generation mode.
// Takes err (error) which holds the lock failure.
//
// Returns bool which reports error diagnostics or an out-of-date result in check mode.
// Returns error when the command cannot finish.
func (inv *invocation) generateWithoutLock(ctx context.Context, loaded *project, database *config.Database, options generateFlags, err error) (bool, error) {
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	options.output = database.Go.Out
	if !errors.Is(err, errors.ErrUnsupported) {
		options.lockError = err
	}
	return inv.generateDatabase(ctx, loaded, database, options, nil)
}

// currentGenerationTarget reloads the project for a database after acquiring its output
// lock.
//
// Takes loaded (*project) which holds the project configuration.
// Takes database (*config.Database) which selects the database being generated.
//
// Returns *project which holds the current configuration.
// Returns *config.Database which selects the same generation target.
// Returns error when reloading fails or the generation target changed.
func (inv *invocation) currentGenerationTarget(loaded *project, database *config.Database) (*project, *config.Database, error) {
	fresh, err := config.Load(loaded.path)
	if err != nil {
		return nil, nil, inv.configurationError(err)
	}
	if reflect.DeepEqual(fresh, loaded.config) {
		return loaded, database, nil
	}
	current, err := inv.loadProject(database.Name)
	if err != nil {
		return nil, nil, err
	}
	target := current.databases[0]
	if target.Go.Out != database.Go.Out || current.path != loaded.path {
		return nil, nil, fmt.Errorf("database %q generation target changed during generation", database.Name)
	}
	return current, target, nil
}

// validGenerationIdentity reports whether a build identifier encodes a SHA-256 digest.
//
// Takes identity (string) which holds the candidate identifier.
//
// Returns bool which reports whether the encoding is valid.
func validGenerationIdentity(identity string) bool {
	if len(identity) != sha256.Size*2 {
		return false
	}
	_, err := hex.DecodeString(identity)
	return err == nil
}

// runningGenerationIdentity hashes Linux's running image once, including after an
// installer replaces the file that launched this process.
var runningGenerationIdentity = sync.OnceValue(func() string {
	file, err := os.Open("/proc/self/exe")
	if err != nil {
		return ""
	}
	defer func() { _ = file.Close() }()
	digest := sha256.New()
	if _, err := io.Copy(digest, file); err != nil {
		return ""
	}
	return hex.EncodeToString(digest.Sum(nil))
})

// generationBuild selects a build stamp or hashes the running Linux executable for large
// query inputs.
//
// Takes stamp (string) which holds the build stamp.
// Takes queryBytes (int) which counts the bytes of query SQL.
//
// Returns string which identifies the executable, or is empty if reuse is unavailable.
func generationBuild(stamp string, queryBytes int) string {
	if validGenerationIdentity(stamp) {
		return stamp
	}
	if runtime.GOOS == "linux" && queryBytes >= fallbackQueryBytes {
		return runningGenerationIdentity()
	}
	return ""
}

// worthRecordingGeneration checks whether a build and its query sources qualify for input
// tracking.
//
// Takes build (string) which holds the build stamp.
// Takes queries (fs.FS) which provides the query directory.
//
// Returns bool which reports whether generation should record source reads.
func worthRecordingGeneration(build string, queries fs.FS) bool {
	if validGenerationIdentity(build) {
		return true
	}
	if runtime.GOOS != "linux" {
		return false
	}
	root, err := queries.Open(".")
	if err != nil {
		return false
	}
	defer func() { _ = root.Close() }()
	dir, ok := root.(fs.ReadDirFile)
	if !ok {
		return false
	}
	const distinguishSingle = 2
	entries, err := dir.ReadDir(distinguishSingle)
	if err != nil && !errors.Is(err, io.EOF) {
		return false
	}
	if len(entries) != 1 {
		return len(entries) > 1
	}
	entry := entries[0]
	if !entry.Type().IsRegular() {
		return true
	}
	info, err := entry.Info()
	return err == nil && info.Size() >= fallbackQueryBytes
}

// reusableGeneration verifies a cached result or starts recording inputs for a writer.
//
// Takes loaded (*project) which holds the project configuration.
// Takes opened (*session) which provides the database session.
// Takes options (generateFlags) which selects the output path and generation mode.
// Takes store (*generationStore) which receives the receipt sandbox, or is nil to disable
// reuse.
//
// Returns *generationSnapshot which tracks a cache miss for a writer, or is nil.
// Returns bool which reports whether verification satisfied the request.
// Returns error when input tracking fails or the check is cancelled.
func (inv *invocation) reusableGeneration(ctx context.Context, loaded *project, opened *session, options generateFlags, store *generationStore) (*generationSnapshot, bool, error) {
	if store == nil || !inv.settings.processGeneration || os.Getenv(generationCacheVariable) == "off" ||
		options.timings || opened.database.SchemaFrom != "" || inv.generatorLogger.Enabled(ctx, slog.LevelWarn) ||
		len(inv.settings.dialects) != 0 || len(inv.settings.emitters) != 0 ||
		!worthRecordingGeneration(inv.settings.generationIdentity, opened.input.Queries) {
		return nil, false, nil
	}
	store.sandbox = openGenerationStore(options.output, options.writes(), loaded.config.Databases)
	if store.sandbox == nil {
		return nil, false, nil
	}
	snapshot, err := captureGeneration(loaded, opened)
	if err != nil {
		return nil, false, err
	}
	record := readGenerationReceipt(store.sandbox, snapshot.key)
	if record != nil && record.Build == generationBuild(inv.settings.generationIdentity, record.QueryBytes) && record.matches(ctx, opened.database, snapshot, options) {
		switch {
		case options.check:
			inv.reportUpToDate(opened.database)
		case options.writes():
			inv.reportGenerated(opened.database, record.Queries, len(record.Files), 0)
		}
		return nil, true, nil
	}
	if !options.writes() {
		return nil, false, ctx.Err()
	}
	err = snapshot.bind(loaded, opened)
	return snapshot, false, err
}

// recordGeneration saves a receipt for a successful generation with verifiable inputs.
//
// Takes snapshot (*generationSnapshot) which holds the observed reads, or is nil when
// tracking was disabled.
// Takes store (*generationStore) which provides access to the receipt directory.
// Takes result (*seagull.Result) which supplies the generated files and diagnostics.
func (inv *invocation) recordGeneration(ctx context.Context, snapshot *generationSnapshot, store *generationStore, result *seagull.Result) {
	if snapshot == nil || len(result.Diagnostics) != 0 || ctx.Err() != nil {
		return
	}
	inputs, size := snapshot.dependencies()
	if len(inputs) == 0 {
		return
	}
	build := generationBuild(inv.settings.generationIdentity, size)
	if build == "" {
		return
	}
	record := newGenerationReceipt(snapshot.key, build, result, inputs, size)
	if record != nil {
		record.publish(store.sandbox)
	}
}

// reportGenerated writes the generation summary.
//
// Takes database (*config.Database) which selects the database being generated.
// Takes queries (int) which counts generated queries.
// Takes files (int) which counts generated files.
// Takes changed (int) which counts files that changed.
func (inv *invocation) reportGenerated(database *config.Database, queries, files, changed int) {
	fmt.Fprintf(inv.streams.Stdout, "%s: %d queries, %d files in %s (%d changed)\n", database.Name, queries, files, inv.display(database.Go.Out), changed)
}

// reportUpToDate reports a successful check with identical managed outputs.
//
// Takes database (*config.Database) which selects the database being generated.
func (inv *invocation) reportUpToDate(database *config.Database) {
	fmt.Fprintf(inv.streams.Stdout, "%s: generated code is up to date\n", database.Name)
}
