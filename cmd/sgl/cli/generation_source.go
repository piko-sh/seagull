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
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"hash"
	"io"
	"io/fs"
	"slices"
	"strconv"
	"strings"
)

// generationFS observes only the inputs selected by the generator's own readers.
type generationFS struct {
	fs.FS

	// owner collects observations from the source filesystem.
	owner *generationSnapshot

	// role identifies which configured source the filesystem serves.
	role string
}

// Stat reads file metadata and invalidates the snapshot on failure.
//
// Takes name (string) which identifies the source path.
//
// Returns fs.FileInfo which describes the path.
// Returns error when the filesystem lookup fails.
func (source generationFS) Stat(name string) (fs.FileInfo, error) {
	info, err := fs.Stat(source.FS, name)
	if err != nil {
		source.owner.note(generationDependency{}, false)
	}
	return info, err
}

// Open wraps an input file to record its contents as the generator reads them.
//
// Takes name (string) which identifies the source path.
//
// Returns fs.File which records reads and must be closed by the caller.
// Returns error when the source cannot be opened.
func (source generationFS) Open(name string) (fs.File, error) {
	file, err := source.FS.Open(name)
	if err != nil {
		source.owner.note(generationDependency{}, false)
		return nil, err
	}
	return &generationRead{File: file, owner: source.owner, digest: nil, path: generationPath{Role: source.role, Name: name},
		size: 0, eof: false, listed: false}, nil
}

// generationRead measures the bytes returned to the generator.
type generationRead struct {
	fs.File

	// owner records the completed read or listing.
	owner *generationSnapshot

	// digest hashes file contents as they are read.
	digest hash.Hash

	// path identifies the source and its relative filename.
	path generationPath

	// size counts the bytes read from the file.
	size int64

	// eof reports whether a read reached the end of the file.
	eof bool

	// listed reports whether ReadDir has been called.
	listed bool
}

// Read hashes the returned bytes and tracks whether the consumer read the whole file.
//
// Takes p ([]byte) which receives the file bytes.
//
// Returns int which counts the bytes copied into p.
// Returns error when the read fails, or io.EOF at the end of the file.
func (f *generationRead) Read(p []byte) (int, error) {
	if f.digest == nil {
		f.digest = sha256.New()
	}
	n, err := f.File.Read(p)
	_, _ = f.digest.Write(p[:n])
	f.size += int64(n)
	if errors.Is(err, io.EOF) {
		f.eof = true
	}
	return n, err
}

// ReadDir records a directory dependency only when the first listing is complete.
//
// Takes n (int) which limits the number of entries, or requests all entries when
// nonpositive.
//
// Returns []fs.DirEntry which lists the entries read.
// Returns error when the listing fails, or fs.ErrInvalid for an unsupported handle.
func (f *generationRead) ReadDir(n int) ([]fs.DirEntry, error) {
	dir, ok := f.File.(fs.ReadDirFile)
	if !ok {
		return nil, fs.ErrInvalid
	}
	entries, err := dir.ReadDir(n)
	complete := (err == nil || errors.Is(err, io.EOF)) && !f.listed && (n <= 0 || len(entries) < n)
	f.listed = true
	f.owner.note(generationDependency{generationPath: f.path, Size: int64(len(entries)), Digest: generationListing(entries), Directory: true}, complete)
	return entries, err
}

// Close closes the handle and invalidates the snapshot for incomplete reads.
//
// Returns error when closing the underlying handle fails.
func (f *generationRead) Close() error {
	err := f.File.Close()
	if f.digest != nil {
		f.owner.note(generationDependency{generationPath: f.path, Size: f.size, Digest: hex.EncodeToString(f.digest.Sum(nil)), Directory: false}, f.eof && err == nil)
	} else if err != nil || !f.listed {
		f.owner.note(generationDependency{}, false)
	}
	return err
}

// generationListing hashes entry names and types in name order without changing the
// caller's slice.
//
// Takes entries ([]fs.DirEntry) which lists the entries to hash.
//
// Returns string which holds the hexadecimal SHA-256 digest.
func generationListing(entries []fs.DirEntry) string {
	ordered := slices.Clone(entries)
	slices.SortFunc(ordered, func(a, b fs.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	digest := sha256.New()
	for _, entry := range ordered {
		frameGenerationInput(digest, []byte(entry.Name()))
		frameGenerationInput(digest, []byte(strconv.FormatUint(uint64(entry.Type()), 10)))
	}
	return hex.EncodeToString(digest.Sum(nil))
}
