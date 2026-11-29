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
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"piko.sh/safedisk"
	"seagull.sh/seagull/cmd/internal/config"
)

const (
	// generationPrivateDirectory grants only the owner access to a cache directory.
	generationPrivateDirectory = 0o700

	// generationPrivateFile grants only the owner read and write access to a receipt.
	generationPrivateFile = 0o600

	// generationGroupOther masks group and other permission bits.
	generationGroupOther = 0o077
)

// generationStore holds optional receipt storage outside every configured database root.
type generationStore struct {
	// sandbox provides access to the receipt directory when caching is available.
	sandbox safedisk.Sandbox
}

// openGenerationStore opens private receipt storage outside the configured project paths.
//
// Takes output (string) which names the resolved output directory.
// Takes writes (bool) which permits creating and updating the store.
// Takes databases ([]config.Database) which lists all configured databases.
//
// Returns safedisk.Sandbox which the caller must close, or is nil when storage is
// unavailable.
func openGenerationStore(output string, writes bool, databases []config.Database) safedisk.Sandbox {
	dir, err := generationStorePath(output, databases)
	if err != nil {
		return nil
	}
	mode := safedisk.ModeReadOnly
	if writes {
		if err := os.MkdirAll(dir, generationPrivateDirectory); err != nil {
			return nil
		}
		mode = safedisk.ModeReadWrite
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || runtime.GOOS != "windows" && info.Mode().Perm()&generationGroupOther != 0 {
		return nil
	}
	box, err := safedisk.NewSandbox(dir, mode)
	if err != nil {
		return nil
	}
	return box
}

// generationStorePath locates the cache for an output directory.
//
// Takes output (string) which names the resolved output directory.
// Takes databases ([]config.Database) which lists every database whose paths must exclude
// the cache.
//
// Returns string which names the directory under the user cache.
// Returns error when the location cannot be resolved or safely separated from project
// data.
func generationStorePath(output string, databases []config.Database) (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	if runtime.GOOS == "windows" {
		output = strings.ToLower(output)
	}
	dir := filepath.Join(base, "seagull", "generation", generationDigest([]byte(filepath.ToSlash(output))))
	location, err := canonicalOutput(dir)
	if err != nil {
		return "", err
	}
	for i := range databases {
		db := &databases[i]
		for _, path := range []string{db.Go.Out, db.Migrations, db.Queries, db.SchemaPath, db.Seeds} {
			if path != "" && !generationMetadataOutside(location, path) {
				return "", errGenerationUncached
			}
		}
	}
	return dir, nil
}

// generationMetadataOutside checks whether the cache lies outside a configured root.
//
// Takes location (string) which names the resolved cache directory.
// Takes root (string) which names the configured project path.
//
// Returns bool which reports whether the locations can be kept separate.
func generationMetadataOutside(location, root string) bool {
	directory, err := canonicalOutput(root)
	if err != nil {
		return false
	}
	relative, err := filepath.Rel(directory, location)
	return err != nil || relative != "." && !filepath.IsLocal(relative)
}

// close releases the receipt sandbox if one was opened.
func (s *generationStore) close() {
	if s.sandbox != nil {
		_ = s.sandbox.Close()
	}
}
