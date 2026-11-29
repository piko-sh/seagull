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

package migrate

import (
	"context"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	postgres_lexical "seagull.sh/seagull/internal/dialect/postgres/lexical"
	"seagull.sh/seagull/internal/sqllex"
)

type directiveCountingExecutor struct {
	*mockMigrationExecutor
	reads int
}

func (executor *directiveCountingExecutor) LexicalRules() sqllex.Rules {
	executor.reads++
	return postgres_lexical.Rules()
}

func TestMigrationTransactionModesFollowTheFilesSelectedUnderLock(t *testing.T) {
	t.Parallel()

	const outside = "-- sgl.migration(no_transaction: true)\nSELECT 1;"
	const inside = "SELECT 2;"
	files := fstest.MapFS{
		"m/001_first.up.sql":    {Data: []byte(outside)},
		"m/001_first.down.sql":  {Data: []byte(inside)},
		"m/002_second.up.sql":   {Data: []byte(inside)},
		"m/002_second.down.sql": {Data: []byte(outside)},
		"m/003_later.up.sql":    {Data: []byte("-- sgl.migration(no_transaction: invalid)\nSELECT 3;")},
	}
	history := []AppliedMigration{
		{Version: 1, Checksum: testChecksum([]byte(outside)), DownChecksum: testChecksum([]byte(inside))},
		{Version: 2, Checksum: testChecksum([]byte(inside)), DownChecksum: testChecksum([]byte(outside))},
	}

	reads := 0
	var modes []bool
	var versions []int64
	executor := &directiveCountingExecutor{mockMigrationExecutor: &mockMigrationExecutor{
		appliedVersionsFn: func(context.Context) ([]AppliedMigration, error) {
			reads++
			switch reads {
			case 1:
				return history[:1], nil
			case 2:
				return nil, nil
			default:
				return history, nil
			}
		},
		executeMigrationFn: func(_ context.Context, record MigrationRecord, _ MigrationDirection, useTransaction bool) error {
			versions = append(versions, record.Version)
			modes = append(modes, useTransaction)
			return nil
		},
	}}
	migrator, err := New(executor, files, "m")
	require.NoError(t, err)
	applied, err := migrator.UpTo(t.Context(), 2)
	require.NoError(t, err)
	require.Equal(t, 2, applied)
	assert.LessOrEqual(t, executor.reads, 2, "each selected up file needs its directive checked at most once")
	executor.reads = 0
	rolledBack, err := migrator.Down(t.Context(), 2)
	require.NoError(t, err)
	require.Equal(t, 2, rolledBack)
	assert.LessOrEqual(t, executor.reads, 2, "each selected down file needs its directive checked at most once")
	assert.Equal(t, []int64{1, 2, 2, 1}, versions)
	assert.Equal(t, []bool{false, true, false, true}, modes)
}

func TestAnInvalidMigrationNewlyPendingAtLockTimeStopsTheRun(t *testing.T) {
	t.Parallel()

	const malformed = "-- sgl.migration(no_transaction: invalid)\nSELECT 1;"
	files := fstest.MapFS{
		"m/001_first.up.sql":  {Data: []byte(malformed)},
		"m/002_second.up.sql": {Data: []byte("SELECT 2;")},
	}
	historyReads, executions := 0, 0
	executor := &mockMigrationExecutor{
		appliedVersionsFn: func(context.Context) ([]AppliedMigration, error) {
			historyReads++
			if historyReads == 1 {
				return []AppliedMigration{{Version: 1, Checksum: testChecksum([]byte(malformed))}}, nil
			}
			return nil, nil
		},
		executeMigrationFn: func(context.Context, MigrationRecord, MigrationDirection, bool) error {
			executions++
			return nil
		},
	}
	migrator, err := New(executor, files, "m")
	require.NoError(t, err)
	count, err := migrator.Up(t.Context())
	require.ErrorIs(t, err, ErrMalformedDirective)
	assert.Zero(t, count)
	assert.Zero(t, executions)

	files["m/001_first.up.sql"] = &fstest.MapFile{Data: []byte("SELECT 1;")}
	count, err = migrator.Up(t.Context())
	require.NoError(t, err)
	assert.Equal(t, 2, count)
	assert.Equal(t, 2, executions)
}
