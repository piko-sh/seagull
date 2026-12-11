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
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"hash"
	"io"
	"io/fs"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"

	"seagull.sh/seagull"
	"seagull.sh/seagull/cmd/internal/config"
	"seagull.sh/seagull/sdk/schema/schema_source_files"
)

const (
	// generationQueryRole identifies reads from the query directory.
	generationQueryRole = "query"

	// generationExternalSchemaRole identifies reads from the external schema path.
	generationExternalSchemaRole = "external_schema"
)

// errGenerationUncached indicates that the target needs ordinary generation.
var errGenerationUncached = errors.New("generation needs the ordinary source readers")

// generationSnapshot tracks the input data actually consumed by this generation.
type generationSnapshot struct {
	// roots maps each input role to its filesystem.
	roots map[string]fs.FS

	// observed holds the first complete read of each source path.
	observed map[generationPath]generationDependency

	// key identifies the project and its generation settings.
	key string

	// schemaName names the declared schema path, or is empty for migrations.
	schemaName string

	// externalSchemaName names the external schema path, or is empty when unset.
	externalSchemaName string

	// mu protects concurrent updates to observed and unavailable.
	mu sync.Mutex

	// unavailable marks a failed, incomplete or inconsistent read.
	unavailable bool
}

// generationPath describes one path relative to the filesystem of its source.
type generationPath struct {
	// Role identifies the query, migration or declared schema source.
	Role string

	// Name is the path relative to the source filesystem.
	Name string
}

// generationDependency records a complete read or directory listing.
type generationDependency struct {
	generationPath

	// Digest holds the hexadecimal SHA-256 of the file or directory listing.
	Digest string

	// Size counts file bytes or directory entries.
	Size int64

	// Directory reports whether the dependency is a directory listing.
	Directory bool
}

// frameGenerationInput hashes the length and contents of a field so adjacent fields
// remain distinct.
//
// Takes digest (hash.Hash) which receives the length and contents.
// Takes data ([]byte) which supplies the field bytes.
func frameGenerationInput(digest hash.Hash, data []byte) {
	var size [8]byte
	binary.BigEndian.PutUint64(size[:], uint64(len(data)))
	_, _ = digest.Write(size[:])
	_, _ = digest.Write(data)
}

// captureGeneration identifies the configured sources before recording their reads.
//
// Takes loaded (*project) which holds the project configuration.
// Takes opened (*session) which supplies the generation inputs.
//
// Returns *generationSnapshot which locates the sources and identifies the configuration.
// Returns error when configuration settings cannot be encoded.
func captureGeneration(loaded *project, opened *session) (*generationSnapshot, error) {
	database := opened.database
	effective := *database
	effective.Migrate = config.Migrate{}
	effective.Seeds = ""
	options, err := json.Marshal(&effective)
	if err != nil {
		return nil, err
	}
	directives, err := json.Marshal(loaded.config.Directives)
	if err != nil {
		return nil, err
	}
	digest := sha256.New()
	for _, setting := range []string{"sgl-generate-v2", seagull.CodegenVersion,
		strconv.Itoa(loaded.config.Version), loaded.path, opened.input.Package, opened.input.PackagePath} {
		frameGenerationInput(digest, []byte(setting))
	}
	frameGenerationInput(digest, options)
	frameGenerationInput(digest, directives)
	snap := &generationSnapshot{roots: map[string]fs.FS{generationQueryRole: opened.input.Queries}, observed: make(map[generationPath]generationDependency),
		key: hex.EncodeToString(digest.Sum(nil)), schemaName: "", externalSchemaName: "", mu: sync.Mutex{}, unavailable: false}
	if database.SchemaPath != "" {
		root, name := schemaFileLocation(database.SchemaPath)
		snap.schemaName = name
		snap.roots["schema"] = os.DirFS(root)
	} else {
		snap.roots["migration"] = opened.input.Migrations
	}
	if opened.input.ExternalSchemas != nil {
		snap.externalSchemaName = opened.input.ExternalSchemaDir
		snap.roots[generationExternalSchemaRole] = opened.input.ExternalSchemas
	}
	return snap, nil
}

// bind records reads from the SQL sources selected for generation.
//
// Takes loaded (*project) which holds the project configuration.
// Takes opened (*session) which receives the recording filesystems and generator.
//
// Returns error when the declared schema generator cannot be constructed.
func (s *generationSnapshot) bind(loaded *project, opened *session) error {
	observed := func(role string) fs.FS { return generationFS{FS: s.roots[role], owner: s, role: role} }
	opened.input.Queries = observed(generationQueryRole)
	if s.externalSchemaName != "" {
		opened.input.ExternalSchemas = observed(generationExternalSchemaRole)
		opened.input.ExternalSchemaDir = s.externalSchemaName
	}
	if s.schemaName == "" {
		opened.input.Migrations = observed("migration")
		return nil
	}
	assembled := loaded.assembled[opened.database]
	source := schema_source_files.New(observed("schema"), s.schemaName, opened.dialect)
	generator, err := assembled.generator.WithSchemaSource(source, []string{}...)
	if err == nil {
		opened.generator = generator
	}
	return err
}

// note declines a receipt if a read failed or one run saw conflicting data at a path.
//
// Takes d (generationDependency) which identifies the read and its contents.
// Takes good (bool) which reports whether the read completed successfully.
//
// Concurrent readers may record observations on the same snapshot.
func (s *generationSnapshot) note(d generationDependency, good bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !good {
		s.unavailable = true
		return
	}
	old, seen := s.observed[d.generationPath]
	if seen && old != d {
		s.unavailable = true
		return
	}
	s.observed[d.generationPath] = d
}

// dependencies collects the recorded inputs after all source readers have finished.
//
// Returns []generationDependency which lists inputs by role and path, or is nil after an
// incomplete snapshot.
// Returns int which counts the recorded query bytes.
func (s *generationSnapshot) dependencies() ([]generationDependency, int) {
	if s.unavailable || len(s.observed) == 0 {
		return nil, 0
	}
	inputs := make([]generationDependency, 0, len(s.observed))
	size := 0
	for _, d := range s.observed {
		inputs = append(inputs, d)
		if d.Role == generationQueryRole && !d.Directory {
			size += int(d.Size)
		}
	}
	slices.SortFunc(inputs, func(a, b generationDependency) int {
		return cmp.Or(strings.Compare(a.Role, b.Role), strings.Compare(a.Name, b.Name))
	})
	return inputs, size
}

// sourceFor confines each dependency to the configured source's ordinary discovery area.
//
// Takes d (generationDependency) which identifies the source role and relative path.
//
// Returns fs.FS which contains the dependency, or is nil for an invalid role or path.
func (s *generationSnapshot) sourceFor(d generationDependency) fs.FS {
	if !fs.ValidPath(d.Name) || strings.Contains(d.Name, "\\") {
		return nil
	}
	switch d.Role {
	case "migration", generationQueryRole:
		if strings.Contains(d.Name, "/") {
			return nil
		}
	case "schema":
		if d.Name != s.schemaName && path.Dir(d.Name) != s.schemaName {
			return nil
		}
	case generationExternalSchemaRole:
		if d.Name != s.externalSchemaName && path.Dir(d.Name) != s.externalSchemaName {
			return nil
		}
	default:
		return nil
	}
	return s.roots[d.Role]
}

// matches verifies the recorded inputs against the current source filesystems.
//
// Takes inputs ([]generationDependency) which lists the dependencies to verify.
// Takes buffer ([]byte) which provides scratch space for hashing file contents.
//
// Returns bool which is false for empty, invalid or changed inputs or cancellation.
func (s *generationSnapshot) matches(ctx context.Context, inputs []generationDependency, buffer []byte) bool {
	if len(inputs) == 0 {
		return false
	}
	for _, d := range inputs {
		source := s.sourceFor(d)
		if ctx.Err() != nil || source == nil || !d.matches(source, buffer) {
			return false
		}
	}
	return ctx.Err() == nil
}

// matches verifies the size and digest of a file or directory listing.
//
// Takes source (fs.FS) which contains the dependency.
// Takes buffer ([]byte) which provides scratch space for hashing file contents.
//
// Returns bool which reports whether the dependency matches.
func (d generationDependency) matches(source fs.FS, buffer []byte) bool {
	info, err := fs.Stat(source, d.Name)
	if err != nil || info.IsDir() != d.Directory || d.Size < 0 {
		return false
	}
	if d.Directory {
		if d.Size > maxDirectoryEntries {
			return false
		}
		return d.matchesDirectory(source)
	}
	if !info.Mode().IsRegular() || d.Size > maxSourceFileBytes || info.Size() != d.Size {
		return false
	}
	handle, err := source.Open(d.Name)
	if err != nil {
		return false
	}
	h := sha256.New()
	n, readErr := io.CopyBuffer(h, io.LimitReader(handle, d.Size+1), buffer)
	return errors.Join(readErr, handle.Close()) == nil && n == d.Size && hex.EncodeToString(h.Sum(nil)) == d.Digest
}

// matchesDirectory verifies the names and types in a directory listing.
//
// Takes source (fs.FS) which contains the directory.
//
// Returns bool which reports whether the listing matches the recorded count and digest.
func (d generationDependency) matchesDirectory(source fs.FS) bool {
	handle, err := source.Open(d.Name)
	if err != nil {
		return false
	}
	defer func() { _ = handle.Close() }()
	dir, ok := handle.(fs.ReadDirFile)
	if !ok {
		return false
	}
	entries, err := dir.ReadDir(int(d.Size) + 1)
	if err != nil && !errors.Is(err, io.EOF) {
		return false
	}
	return int64(len(entries)) == d.Size && generationListing(entries) == d.Digest
}
