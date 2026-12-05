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

package compile_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull"
)

func TestGeneratedPgxBulkCodecOwnership(t *testing.T) {
	target, emitter, ok := fuzzCompileTarget("postgres", "pgx")
	require.True(t, ok)
	const schema = "CREATE TABLE counters (id BIGINT PRIMARY KEY, label TEXT NOT NULL, small SMALLINT NOT NULL, tally INTEGER NOT NULL, ratio DOUBLE PRECISION NOT NULL, single REAL NOT NULL, large BIGINT NOT NULL);"
	const insert = "INSERT INTO counters (id, label, small, tally, ratio, single, large) VALUES ($1, $2, $3, $4, $5, $6, $7)"
	const queries = "-- sgl.query(CopyCounters, copyfrom)\n" + insert + ";\n-- sgl.query(AddCounters, batch)\n" + insert + ";\n-- sgl.query(UpsertCounters, batch)\n" + insert + " ON CONFLICT (id) DO UPDATE SET label=excluded.label;\n"
	files := generateTargetPackage(t.Context(), t, target, emitter, schema, queries, 3,
		seagull.WithTypeOverrides(seagull.TypeOverride{Column: "counters.large", GoName: "uint64"}))
	directory := t.TempDir()
	writePackage(t, directory, files)
	checksums, err := os.ReadFile("go.sum")
	require.NoError(t, err)
	writeTargetModule(t, directory, targetRequirements(t), checksums)
	witness, err := os.ReadFile(filepath.Join("testdata", "pgx_bulk", "codec_test.go"))
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(directory, "codec_test.go"), witness, 0o600))
	runGo(t, directory, []string{proxyOff}, "test", "-count=1", ".")
}
