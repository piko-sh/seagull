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
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestContentChecksumsIgnoreLineEndingsAndByteOrderMarks(t *testing.T) {
	t.Parallel()
	plain := []byte("CREATE TABLE boats (id int);\nCREATE TABLE ports (id int);\n")
	windows := []byte("CREATE TABLE boats (id int);\r\nCREATE TABLE ports (id int);\r\n")
	marked := append([]byte{0xEF, 0xBB, 0xBF}, plain...)

	plainContent, plainChecksum, plainLegacy := readContent(plain)
	windowsContent, windowsChecksum, windowsLegacy := readContent(windows)
	markedContent, markedChecksum, markedLegacy := readContent(marked)

	assert.Equal(t, computeChecksum(plain), plainChecksum, "content without CRLF or a byte order mark hashes as before")
	assert.Empty(t, plainLegacy)
	assert.Equal(t, plainChecksum, windowsChecksum, "CRLF line endings do not change the checksum")
	assert.Equal(t, plainChecksum, markedChecksum, "a byte order mark does not change the checksum")
	assert.Equal(t, computeChecksum(windows), windowsLegacy, "the bytes as written keep the checksum earlier releases recorded")
	assert.Equal(t, computeChecksum(marked), markedLegacy)
	assert.Equal(t, plain, plainContent)
	assert.Equal(t, windows, windowsContent, "the content keeps its line endings, as the engine runs what the file says")
	assert.Equal(t, plain, markedContent, "the content carries no byte order mark")
}

func TestTrimByteOrderMarkKeepsRemainingBytes(t *testing.T) {
	t.Parallel()
	const mark = "\xef\xbb\xbf"
	for _, text := range []string{"", "a", "line\r\n" + mark + "text"} {
		assert.Equal(t, text, string(TrimByteOrderMark([]byte(text))))
		assert.Equal(t, text, string(TrimByteOrderMark([]byte(mark+text))))
	}
	assert.Equal(t, mark+"a", string(TrimByteOrderMark([]byte(mark+mark+"a"))))
}

func TestMatchesChecksumAcceptsTheChecksumEarlierReleasesRecorded(t *testing.T) {
	t.Parallel()
	content := []byte("CREATE TABLE boats (id int);\r\n")
	var file MigrationFile
	file.Content, file.Checksum, file.LegacyChecksum = readContent(content)

	assert.True(t, file.MatchesChecksum(file.Checksum))
	assert.True(t, file.MatchesChecksum(computeChecksum(content)), "a history recorded from the raw bytes still matches")
	assert.False(t, file.MatchesChecksum(computeChecksum([]byte("CREATE TABLE ports (id int);\n"))))
	seed := SeedFile{Checksum: file.Checksum, LegacyChecksum: file.LegacyChecksum}
	assert.True(t, seed.MatchesChecksum(computeChecksum(content)))
}

func TestMatchesChecksumNeverMatchesAnEmptyLegacyChecksum(t *testing.T) {
	t.Parallel()
	file := MigrationFile{Checksum: computeChecksum([]byte("SELECT 1;\n"))}

	assert.False(t, file.MatchesChecksum(""), "an empty recorded checksum matches no file")
	assert.True(t, file.MatchesChecksum(file.Checksum))
}
