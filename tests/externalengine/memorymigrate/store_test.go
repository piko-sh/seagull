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

package memorymigrate_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/sdk/migrate"
	"seagull.sh/seagull/tests/externalengine/memorymigrate"
)

var (
	errRefused = errors.New("refused")
)

func moment() time.Time {
	return time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
}

func newStore(t *testing.T, execute memorymigrate.Execute) *memorymigrate.Store {
	t.Helper()
	store, err := memorymigrate.New(execute, moment)
	require.NoError(t, err)
	return store
}

func accept(context.Context, string) error { return nil }

func refuse(context.Context, string) error { return errRefused }

func TestNewRefusesAMissingFunction(t *testing.T) {
	_, withoutExecute := memorymigrate.New(nil, moment)
	_, withoutClock := memorymigrate.New(accept, nil)

	require.Error(t, withoutExecute)
	require.Error(t, withoutClock)
}

func TestTheMigrationLockIsExclusive(t *testing.T) {
	store := newStore(t, accept)

	require.NoError(t, store.AcquireLock(t.Context()))
	require.ErrorIs(t, store.TryAcquireLock(t.Context()), migrate.ErrLockNotAcquired)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	require.ErrorIs(t, store.AcquireLock(ctx), context.Canceled)
	require.NoError(t, store.ReleaseLock(t.Context()))
	require.Error(t, store.ReleaseLock(t.Context()))
	require.NoError(t, store.TryAcquireLock(t.Context()))
	require.ErrorIs(t, store.TryAcquireLock(ctx), context.Canceled)
}

func TestTheSeedLockIsExclusive(t *testing.T) {
	store := newStore(t, accept)

	require.NoError(t, store.AcquireSeedLock(t.Context()))
	require.ErrorIs(t, store.TryAcquireSeedLock(t.Context()), migrate.ErrLockNotAcquired)
	require.NoError(t, store.ReleaseSeedLock(t.Context()))
	require.NoError(t, store.ReleaseSeedLock(t.Context()))
}

func TestAFailedMigrationLeavesTheHistoryAlone(t *testing.T) {
	store := newStore(t, refuse)
	record := migrate.MigrationRecord{Name: "users", Checksum: "a", DownChecksum: "", StatementsHash: "", Content: []byte("CREATE TABLE users (id INT64)"), Version: 1, SkipUpTo: 0, SplitterVersion: 0, Dirty: false}

	require.ErrorIs(t, store.ExecuteMigration(t.Context(), record, migrate.MigrationDirectionUp, true), errRefused)
	require.ErrorIs(t, store.ExecuteSeed(t.Context(), migrate.SeedRecord{Name: "users", Checksum: "a", Content: nil, Version: 1}), errRefused)
	applied, err := store.AppliedVersions(t.Context())
	require.NoError(t, err)
	assert.Empty(t, applied)
}

func TestTheSeedHistoryClears(t *testing.T) {
	store := newStore(t, accept)
	require.NoError(t, store.EnsureSeedTable(t.Context()))
	require.NoError(t, store.ExecuteSeed(t.Context(), migrate.SeedRecord{Name: "users", Checksum: "a", Content: nil, Version: 1}))

	require.NoError(t, store.ClearSeedHistory(t.Context()))

	seeds, err := store.AppliedSeeds(t.Context())
	require.NoError(t, err)
	assert.Empty(t, seeds)
}

func TestTheHistoryStopsOnceTheContextIsDone(t *testing.T) {
	store := newStore(t, accept)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, versionsErr := store.AppliedVersions(ctx)
	_, seedsErr := store.AppliedSeeds(ctx)

	require.ErrorIs(t, versionsErr, context.Canceled)
	require.ErrorIs(t, seedsErr, context.Canceled)
	require.ErrorIs(t, store.ClearSeedHistory(ctx), context.Canceled)
	require.ErrorIs(t, store.EnsureMigrationTable(ctx), context.Canceled)
}

func TestAMigrationIsRecordedThenReverted(t *testing.T) {
	store := newStore(t, accept)
	require.NoError(t, store.EnsureMigrationTable(t.Context()))
	first := migrate.MigrationRecord{Name: "users", Checksum: "a", DownChecksum: "b", StatementsHash: "", Content: nil, Version: 2, SkipUpTo: 0, SplitterVersion: 0, Dirty: false}
	second := first
	second.Version = 1

	require.NoError(t, store.ExecuteMigration(t.Context(), first, migrate.MigrationDirectionUp, true))
	require.NoError(t, store.ExecuteMigration(t.Context(), second, migrate.MigrationDirectionUp, true))
	applied, err := store.AppliedVersions(t.Context())
	require.NoError(t, err)
	require.Len(t, applied, 2)
	assert.Equal(t, int64(1), applied[0].Version)
	assert.Equal(t, moment(), applied[1].AppliedAt)

	require.NoError(t, store.ExecuteMigration(t.Context(), first, migrate.MigrationDirectionDown, true))
	applied, err = store.AppliedVersions(t.Context())
	require.NoError(t, err)
	assert.Len(t, applied, 1)
}
