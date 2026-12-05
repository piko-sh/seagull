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
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"io/fs"
	"math"
	"path/filepath"
	"strings"

	"piko.sh/safedisk"
	"seagull.sh/seagull"
	"seagull.sh/seagull/cmd/internal/config"
)

const (
	// generationReceiptName names the cache file for this receipt format.
	generationReceiptName = "outputs-v2"

	// generationReceiptLimit caps the size of a receipt in bytes.
	generationReceiptLimit = 4 << 20

	// generationBufferSize sets the scratch space for hashing files.
	generationBufferSize = 32 << 10
)

// generationReceipt records verified inputs and the outputs delivered to the writer.
type generationReceipt struct {
	// Key identifies the project and generation settings.
	Key string

	// Build identifies the executable that generated the files.
	Build string

	// Header marks managed files when checking for stale output.
	Header string

	// Inputs records the source files and directory listings used by generation.
	Inputs []generationDependency

	// Files lists the expected generated files.
	Files []generationFile

	// Queries counts the generated queries.
	Queries int

	// QueryBytes counts the bytes read from query files.
	QueryBytes int
}

// generationFile identifies a regular generated file by its contents.
type generationFile struct {
	// Digest holds the hexadecimal SHA-256 of the file contents.
	Digest string

	// Name is the basename inside the output directory.
	Name string

	// Size counts the bytes in the generated file.
	Size int64
}

// generationDigest returns the hexadecimal SHA-256 of the supplied bytes.
//
// Takes data ([]byte) which supplies the bytes to hash.
//
// Returns string which holds the hexadecimal digest.
func generationDigest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// readGenerationReceipt verifies and decodes a saved receipt.
//
// Takes store (safedisk.Sandbox) which provides access to the receipt directory.
// Takes key (string) which identifies the expected configuration.
//
// Returns *generationReceipt which is nil for a missing, unreadable, invalid or
// mismatched receipt.
func readGenerationReceipt(store safedisk.Sandbox, key string) *generationReceipt {
	info, err := store.Lstat(generationReceiptName)
	if err != nil || !info.Mode().IsRegular() || info.Size() > generationReceiptLimit {
		return nil
	}
	data, _, err := store.ReadFileLimit(generationReceiptName, generationReceiptLimit)
	if err != nil {
		return nil
	}
	checksum, body, found := bytes.Cut(data, []byte("\n"))
	if !found || len(checksum) != sha256.Size*2 || string(checksum) != generationDigest(body) {
		return nil
	}
	var record generationReceipt
	if json.Unmarshal(body, &record) != nil || record.Key != key || record.Queries < 0 || record.QueryBytes < 0 ||
		!validGenerationIdentity(record.Build) || record.Header == "" || len(record.Inputs) == 0 || len(record.Files) > maxDirectoryEntries {
		return nil
	}
	return &record
}

// newGenerationReceipt fingerprints the generated files for later verification.
//
// Takes key (string) which identifies the project settings.
// Takes build (string) which identifies the generator executable.
// Takes result (*seagull.Result) which supplies the generated files and query count.
// Takes inputs ([]generationDependency) which lists the source dependencies.
// Takes size (int) which counts the query bytes read.
//
// Returns *generationReceipt which is nil if any output file is empty.
func newGenerationReceipt(key, build string, result *seagull.Result, inputs []generationDependency, size int) *generationReceipt {
	r := &generationReceipt{Key: key, Build: build, Inputs: inputs, QueryBytes: size, Header: result.Header, Queries: result.QueryCount, Files: make([]generationFile, 0, len(result.Files))}
	for _, file := range result.Files {
		if len(file.Content) == 0 {
			return nil
		}
		r.Files = append(r.Files, generationFile{Name: file.Name, Size: int64(len(file.Content)), Digest: generationDigest(file.Content)})
	}
	return r
}

// publish atomically replaces the cached receipt when the record fits and writing
// succeeds.
//
// Takes store (safedisk.Sandbox) which provides access to the receipt directory.
func (r *generationReceipt) publish(store safedisk.Sandbox) {
	body, err := json.Marshal(r)
	if err != nil || len(body)+sha256.Size*2+1 > generationReceiptLimit {
		return
	}
	data := append([]byte(generationDigest(body)+"\n"), body...)
	tmp, err := store.CreateTemp(".", ".outputs-*")
	if err != nil {
		return
	}
	if err = tmp.Chmod(generationPrivateFile); err == nil {
		_, err = tmp.Write(data)
	}
	closed := tmp.Close()
	if err == nil && closed == nil && store.Rename(tmp.Name(), generationReceiptName) == nil {
		return
	}
	_ = store.Remove(tmp.Name())
}

// matches checks the recorded inputs, generated files and stale output.
//
// Takes database (*config.Database) which selects the database being generated.
// Takes snapshot (*generationSnapshot) which locates the current input sources.
// Takes options (generateFlags) which selects the output path and generation mode.
//
// Returns bool which reports whether generation can reuse the outputs.
func (r *generationReceipt) matches(ctx context.Context, database *config.Database, snapshot *generationSnapshot, options generateFlags) bool {
	buffer := make([]byte, generationBufferSize)
	if !snapshot.matches(ctx, r.Inputs, buffer) {
		return false
	}
	box, err := safedisk.NewSandbox(options.output, safedisk.ModeReadOnly)
	if err != nil {
		return false
	}
	defer func() { _ = box.Close() }()
	keep := make(map[string]bool, len(r.Files))

	for _, file := range r.Files {
		if ctx.Err() != nil || keep[file.Name] || !file.matches(box, options.writes(), buffer) {
			return false
		}
		keep[file.Name] = true
	}
	headers := append([]string{r.Header}, database.Go.LegacyHeaders...)
	stale, err := staleFiles(box, database.Go.Out, keep, headers, false)
	return err == nil && len(stale) == 0 && ctx.Err() == nil
}

// matches checks a generated file against its recorded size and digest.
//
// Takes box (safedisk.Sandbox) which confines the lookup to the output directory.
// Takes writes (bool) which also checks the output permissions.
// Takes buffer ([]byte) which provides scratch space for hashing file contents.
//
// Returns bool which reports whether the regular file matches.
func (f generationFile) matches(box safedisk.Sandbox, writes bool, buffer []byte) bool {
	if !fs.ValidPath(f.Name) || !filepath.IsLocal(f.Name) || f.Name == "." ||
		strings.ContainsAny(f.Name, "/\\") || f.Size <= 0 || f.Size == math.MaxInt64 || len(f.Digest) != sha256.Size*2 {
		return false
	}
	info, err := box.Lstat(f.Name)
	if err != nil || !info.Mode().IsRegular() || info.Size() != f.Size ||
		writes && info.Mode().Perm() != sourceFilePermissions {
		return false
	}
	handle, err := box.Open(f.Name)
	if err != nil {
		return false
	}
	h := sha256.New()
	n, readErr := io.CopyBuffer(h, io.LimitReader(handle, f.Size+1), buffer)
	closeErr := handle.Close()
	return readErr == nil && n == f.Size && closeErr == nil && hex.EncodeToString(h.Sum(nil)) == f.Digest
}
