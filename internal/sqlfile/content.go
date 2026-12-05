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

package sqlfile

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"

	"seagull.sh/seagull/internal/sqllex"
)

var (
	// crlf is a Windows line ending.
	crlf = []byte("\r\n")

	// lf is the line ending a CRLF is normalised to.
	lf = []byte("\n")
)

// readContent strips a leading byte order mark and computes checksums for migration
// history.
//
// The content retains its original line endings. The current SHA-256 checksum treats CRLF
// as LF, while the legacy checksum covers the original bytes.
//
// Takes raw ([]byte) which holds the file's bytes as written.
//
// Returns []byte which aliases the input after any leading byte order mark.
// Returns string which is the normalised SHA-256 checksum.
// Returns string which is the original checksum when normalisation changed the bytes, or
// empty otherwise.
func readContent(raw []byte) (content []byte, checksum, legacy string) {
	content = TrimByteOrderMark(raw)
	normalised := bytes.ReplaceAll(content, crlf, lf)
	checksum = computeChecksum(normalised)
	if len(normalised) == len(raw) {
		return content, checksum, ""
	}
	return content, checksum, computeChecksum(raw)
}

// TrimByteOrderMark returns a file's bytes without a leading byte order mark.
//
// Takes raw ([]byte) which holds the bytes as written.
//
// Returns []byte which shares raw's storage.
func TrimByteOrderMark(raw []byte) []byte {
	return bytes.TrimPrefix(raw, []byte(sqllex.ByteOrderMark))
}

// computeChecksum returns the SHA-256 hex digest of the given content.
//
// Takes content ([]byte) which holds the raw bytes to hash.
//
// Returns string which is the hex-encoded SHA-256 digest.
func computeChecksum(content []byte) string {
	hash := sha256.Sum256(content)
	return hex.EncodeToString(hash[:])
}
