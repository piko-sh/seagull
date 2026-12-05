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

package sqlexec

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/migrate"
)

type leasedStore struct {
	lease    *leaseTable
	history  *historyFake
	started  chan struct{}
	finish   chan struct{}
	blocking string
	once     sync.Once
}

type leasedConnector struct{ store *leasedStore }

type leasedConn struct {
	*progressConn
	store *leasedStore
}

func (connector leasedConnector) Connect(context.Context) (driver.Conn, error) {
	return &leasedConn{progressConn: &progressConn{store: connector.store.history}, store: connector.store}, nil
}

func (leasedConnector) Driver() driver.Driver { return progressDriver{} }

func (conn *leasedConn) ExecContext(ctx context.Context, query string, arguments []driver.NamedValue) (driver.Result, error) {
	if strings.Contains(query, "_lease") {
		return leaseConn{table: conn.store.lease}.ExecContext(ctx, query, arguments)
	}
	if query == conn.store.blocking {
		conn.store.once.Do(func() { close(conn.store.started) })
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-conn.store.finish:
			return driver.RowsAffected(0), nil
		}
	}
	return conn.progressConn.ExecContext(ctx, query, arguments)
}

func (conn *leasedConn) QueryContext(ctx context.Context, query string, arguments []driver.NamedValue) (driver.Rows, error) {
	if strings.Contains(query, "_lease") {
		return leaseConn{table: conn.store.lease}.QueryContext(ctx, query, arguments)
	}
	return conn.progressConn.QueryContext(ctx, query, arguments)
}

func newLeasedExecutor(t *testing.T, lock *leaseLock, blocking string, options ...ExecutorOption) (*Executor, *leasedStore) {
	t.Helper()
	database, store := newLeasedStore(t, blocking)
	backend := SQLite()
	backend.migrationLock = lock
	executor, err := NewExecutor(database, backend, options...)
	require.NoError(t, err)
	require.NoError(t, executor.AcquireLock(t.Context()))
	t.Cleanup(func() { _ = executor.ReleaseLock(context.Background()) })
	require.NoError(t, executor.EnsureMigrationTable(t.Context()))
	return executor, store
}

func newLeasedStore(t *testing.T, blocking string) (*sql.DB, *leasedStore) {
	t.Helper()
	store := &leasedStore{lease: &leaseTable{}, history: newHistoryFake(), started: make(chan struct{}), finish: make(chan struct{}), blocking: blocking}
	database := sql.OpenDB(leasedConnector{store: store})
	t.Cleanup(func() { _ = database.Close() })
	return database, store
}

func whileBlocked(t *testing.T, store *leasedStore, run func() error, meanwhile func()) error {
	t.Helper()
	result := make(chan error, 1)
	go func() { result <- run() }()
	select {
	case <-store.started:
	case <-time.After(10 * time.Second):
		require.FailNow(t, "the run never reached its blocking statement")
	}
	meanwhile()
	select {
	case err := <-result:
		return err
	case <-time.After(10 * time.Second):
		require.FailNow(t, "the run never finished")
		return nil
	}
}

func takeOverOnceBlocked(t *testing.T, store *leasedStore, run func() error) error {
	t.Helper()
	return whileBlocked(t, store, run, func() { store.lease.takeOver("another run") })
}

func runUntilLeaseLost(t *testing.T, executor *Executor, store *leasedStore, useTransaction bool) error {
	t.Helper()
	return takeOverOnceBlocked(t, store, func() error {
		return executor.ExecuteMigration(t.Context(), boatsRecord(), migrate.MigrationDirectionUp, useTransaction)
	})
}

func TestLostLeaseRollsBackTheMigrationInProgress(t *testing.T) {
	t.Parallel()

	executor, store := newLeasedExecutor(t, newQuickLeaseLock(time.Minute, 5*time.Millisecond), "STMT_2 col2")

	err := runUntilLeaseLost(t, executor, store, true)
	require.ErrorIs(t, err, ErrLockLost)
	require.ErrorIs(t, err, context.Canceled)
	_, recorded := store.history.row(1)
	assert.False(t, recorded, "the migration's transaction rolled back")
	assert.NotContains(t, store.history.userStatements(), "STMT_3 col3", "no statement runs after the lease is lost")
}

func TestLostLeaseStopsAMigrationOutsideATransactionAtItsCheckpoint(t *testing.T) {
	t.Parallel()

	executor, store := newLeasedExecutor(t, newQuickLeaseLock(time.Minute, 5*time.Millisecond), "STMT_2 col2", WithProgressBatchSize(10))

	err := runUntilLeaseLost(t, executor, store, false)
	require.ErrorIs(t, err, ErrLockLost)
	row, recorded := store.history.row(1)
	require.True(t, recorded)
	assert.True(t, row.dirty)
	require.NotNil(t, row.lastStatement)
	assert.Equal(t, int64(1), *row.lastStatement, "the run records the statements it completed before it stopped")
	assert.NotContains(t, store.history.userStatements(), "STMT_3 col3", "no statement runs after the lease is lost")
}

func TestLostLeaseRefusesTheNextMigration(t *testing.T) {
	t.Parallel()

	executor, store := newLeasedExecutor(t, newQuickLeaseLock(time.Minute, 5*time.Millisecond), "STMT_2 col2")
	require.Error(t, runUntilLeaseLost(t, executor, store, true))
	store.history.resetExecuted()

	next := boatsRecord()
	next.Version = 2
	err := executor.ExecuteMigration(t.Context(), next, migrate.MigrationDirectionUp, true)
	require.ErrorIs(t, err, ErrLockLost)
	assert.False(t, slices.ContainsFunc(store.history.executedStatements(), func(statement string) bool {
		return strings.HasPrefix(statement, "STMT")
	}), "a migration after the lease is lost runs nothing")
}

func TestLostLeaseRefusesToForceOrRepairAMigration(t *testing.T) {
	t.Parallel()

	executor, store := newLeasedExecutor(t, newQuickLeaseLock(time.Minute, 5*time.Millisecond), "STMT_2 col2")
	require.Error(t, runUntilLeaseLost(t, executor, store, true))
	store.history.resetExecuted()

	next := boatsRecord()
	next.Version = 2
	require.ErrorIs(t, executor.RecordApplied(t.Context(), next), ErrLockLost)
	require.ErrorIs(t, executor.RecordProgress(t.Context(), next, 1), ErrLockLost)
	require.ErrorIs(t, executor.EnsureMigrationTable(t.Context()), ErrLockLost)
	assert.Empty(t, store.history.executedStatements(), "forcing or repairing after the lease is lost writes nothing")
}

func TestLostLeaseRollsBackTheSeedInProgress(t *testing.T) {
	t.Parallel()

	content := "INSERT INTO boats VALUES (1)"
	database, store := newLeasedStore(t, content)
	backend := SQLite()
	backend.seedLock = newQuickLeaseLock(time.Minute, 5*time.Millisecond)
	seeder, err := NewSeedExecutor(database, backend)
	require.NoError(t, err)
	require.NoError(t, seeder.AcquireSeedLock(t.Context()))
	t.Cleanup(func() { _ = seeder.ReleaseSeedLock(context.Background()) })
	require.NoError(t, seeder.EnsureSeedTable(t.Context()))

	err = takeOverOnceBlocked(t, store, func() error {
		return seeder.ExecuteSeed(t.Context(), migrate.SeedRecord{Name: "boats", Checksum: "seed-sum", Content: []byte(content), Version: 1})
	})
	require.ErrorIs(t, err, ErrLockLost)
	assert.False(t, store.history.ran("INSERT INTO sgl_seeds"), "the seed is not recorded")

	require.ErrorIs(t, seeder.EnsureSeedTable(t.Context()), ErrLockLost)
	err = seeder.ExecuteSeed(t.Context(), migrate.SeedRecord{Name: "harbours", Checksum: "other-sum", Content: []byte("INSERT INTO harbours VALUES (1)"), Version: 2})
	require.ErrorIs(t, err, ErrLockLost)
	assert.False(t, store.history.ran("INSERT INTO harbours"), "a seed after the lease is lost runs nothing")
}

func TestMigrationOutlastingItsLeaseTermWhileRenewalsFailFinishes(t *testing.T) {
	t.Parallel()

	executor, store := newLeasedExecutor(t, newQuickLeaseLock(50*time.Millisecond, 5*time.Millisecond), "STMT_2 col2")

	err := whileBlocked(t, store, func() error {
		return executor.ExecuteMigration(t.Context(), boatsRecord(), migrate.MigrationDirectionUp, true)
	}, func() {
		store.lease.failRenewals(true)
		time.Sleep(100 * time.Millisecond)
		store.lease.failRenewals(false)
		close(store.finish)
	})

	require.NoError(t, err, "renewals the database refused while the migration ran, as SQLite does under a write lock, do not stop it")
	_, recorded := store.history.row(1)
	require.True(t, recorded)

	next := boatsRecord()
	next.Version = 2
	require.NoError(t, executor.ExecuteMigration(t.Context(), next, migrate.MigrationDirectionUp, true), "the next migration runs once the lease is renewed")
}

func TestMigrationAfterItsLeaseExpiredUnrenewedIsRefused(t *testing.T) {
	t.Parallel()

	executor, store := newLeasedExecutor(t, newQuickLeaseLock(50*time.Millisecond, time.Hour), "")
	store.lease.failRenewals(true)
	time.Sleep(80 * time.Millisecond)

	err := executor.ExecuteMigration(t.Context(), boatsRecord(), migrate.MigrationDirectionUp, true)
	require.ErrorIs(t, err, ErrLockLost)
	assert.Empty(t, store.history.userStatements(), "a migration whose lease may have been taken over runs nothing")
}
