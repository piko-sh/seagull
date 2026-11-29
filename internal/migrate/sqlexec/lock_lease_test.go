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
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/migrate"
	"seagull.sh/seagull/internal/migrate/sqlexec/backendspec"
)

var errLeaseRowTaken = errors.New("UNIQUE constraint failed: lease.id")

type leaseTable struct {
	owner          string
	mu             sync.Mutex
	expiresAt      int64
	created        bool
	held           bool
	refuseInserts  bool
	refuseRenewals bool
}

type leaseConnector struct{ table *leaseTable }

type leaseConn struct{ table *leaseTable }

type leaseRows struct {
	values []string
	cursor int
}

type leaseResult int64

func (connector leaseConnector) Connect(context.Context) (driver.Conn, error) {
	return leaseConn(connector), nil
}

func (leaseConnector) Driver() driver.Driver { return nil }

func (leaseConn) Prepare(string) (driver.Stmt, error) { return nil, driver.ErrSkip }

func (leaseConn) Close() error { return nil }

func (leaseConn) Begin() (driver.Tx, error) { return nil, driver.ErrSkip }

func (conn leaseConn) ExecContext(_ context.Context, query string, arguments []driver.NamedValue) (driver.Result, error) {
	table := conn.table
	table.mu.Lock()
	defer table.mu.Unlock()
	millis := func(index int) int64 { return namedInt64(arguments, index) }
	text := func(index int) string { return namedString(arguments, index) }
	switch {
	case strings.HasPrefix(query, "CREATE TABLE"):
		table.created = true
		return leaseResult(0), nil
	case strings.Contains(query, "expires_at <"):
		if table.held && table.expiresAt < millis(0) {
			table.held = false
			return leaseResult(1), nil
		}
		return leaseResult(0), nil
	case strings.HasPrefix(query, "INSERT"):
		if table.held || table.refuseInserts {
			return nil, errLeaseRowTaken
		}
		table.held, table.owner, table.expiresAt = true, text(0), millis(1)
		return leaseResult(1), nil
	case strings.HasPrefix(query, "UPDATE"):
		if table.refuseRenewals {
			return nil, errors.New("database is locked")
		}
		if !table.held || table.owner != text(1) {
			return leaseResult(0), nil
		}
		table.expiresAt = millis(0)
		return leaseResult(1), nil
	case strings.HasPrefix(query, "DELETE"):
		if !table.held || table.owner != text(0) {
			return leaseResult(0), nil
		}
		table.held = false
		return leaseResult(1), nil
	}
	return nil, errors.New("unexpected statement: " + query)
}

func (conn leaseConn) QueryContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	table := conn.table
	table.mu.Lock()
	defer table.mu.Unlock()
	switch {
	case strings.HasPrefix(query, "SELECT 1"):
		if !table.created {
			return nil, errors.New("no such table")
		}
		return &leaseRows{}, nil
	case strings.HasPrefix(query, "SELECT owner"):
		if !table.held {
			return &leaseRows{}, nil
		}
		return &leaseRows{values: []string{table.owner}}, nil
	}
	return nil, errors.New("unexpected query: " + query)
}

func (*leaseRows) Columns() []string { return []string{"owner"} }

func (*leaseRows) Close() error { return nil }

func (rows *leaseRows) Next(destination []driver.Value) error {
	if rows.cursor >= len(rows.values) {
		return io.EOF
	}
	destination[0] = rows.values[rows.cursor]
	rows.cursor++
	return nil
}

func (result leaseResult) RowsAffected() (int64, error) { return int64(result), nil }

func (leaseResult) LastInsertId() (int64, error) { return 0, nil }

func (table *leaseTable) state() (owner string, held bool) {
	table.mu.Lock()
	defer table.mu.Unlock()
	return table.owner, table.held
}

func (table *leaseTable) takeOver(owner string) {
	table.mu.Lock()
	defer table.mu.Unlock()
	table.owner = owner
}

func (table *leaseTable) failRenewals(fail bool) {
	table.mu.Lock()
	defer table.mu.Unlock()
	table.refuseRenewals = fail
}

func (table *leaseTable) expiry() time.Time {
	table.mu.Lock()
	defer table.mu.Unlock()
	return time.UnixMilli(table.expiresAt)
}

func newQuickLeaseLock(term, renewal time.Duration) *leaseLock {
	lock := newLeaseLock("sgl_migration_lock_lease", "migration", backendspec.QuestionPlaceholder)
	lock.term, lock.renewal, lock.skew = term, renewal, 0
	return lock
}

func awaitLostLease(t *testing.T, handle lockHandle) error {
	t.Helper()
	select {
	case <-handle.lost.Done():
		return context.Cause(handle.lost)
	case <-time.After(10 * time.Second):
		require.FailNow(t, "the lease was never reported lost")
		return nil
	}
}

func openLeaseDatabase(t *testing.T) (*sql.DB, *leaseTable) {
	t.Helper()
	table := &leaseTable{}
	database := sql.OpenDB(leaseConnector{table: table})
	t.Cleanup(func() { require.NoError(t, database.Close()) })
	return database, table
}

func TestLeaseLockSerialisesRunsAndReleases(t *testing.T) {
	t.Parallel()

	database, table := openLeaseDatabase(t)
	lock := newLeaseLock("sgl_migration_lock_lease", "migration", backendspec.QuestionPlaceholder)

	handle, err := lock.Acquire(t.Context(), database)
	require.NoError(t, err)
	owner, held := table.state()
	require.True(t, held)
	require.Equal(t, handle.name, owner)

	_, err = lock.TryAcquire(t.Context(), database)
	require.ErrorIs(t, err, migrate.ErrLockNotAcquired)

	require.NoError(t, lock.Release(t.Context(), handle))
	_, held = table.state()
	require.False(t, held, "a released lease frees the lock")

	other, err := lock.TryAcquire(t.Context(), database)
	require.NoError(t, err)
	require.NoError(t, lock.Release(t.Context(), other))
}

func TestLeaseLockReleaseOnCancelledContextStillDeletes(t *testing.T) {
	t.Parallel()

	database, table := openLeaseDatabase(t)
	lock := newLeaseLock("sgl_seed_lock_lease", "seed", backendspec.QuestionPlaceholder)
	handle, err := lock.Acquire(t.Context(), database)
	require.NoError(t, err)

	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	require.NoError(t, lock.Release(cancelled, handle))
	_, held := table.state()
	require.False(t, held, "a cancelled run still frees its lease")
}

func TestLeaseLockTakesOverAnExpiredLease(t *testing.T) {
	t.Parallel()

	database, table := openLeaseDatabase(t)
	table.created, table.held, table.owner, table.expiresAt = true, true, "stale", time.Now().Add(-time.Minute).UnixMilli()
	lock := newLeaseLock("sgl_migration_lock_lease", "migration", backendspec.QuestionPlaceholder)

	handle, err := lock.TryAcquire(t.Context(), database)
	require.NoError(t, err)
	owner, held := table.state()
	require.True(t, held)
	require.NotEqual(t, "stale", owner)
	require.NoError(t, lock.Release(t.Context(), handle))
}

func TestLeaseLockToleratesAClockThatRunsAhead(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		ahead    time.Duration
		takeOver bool
	}{
		{name: "a clock ahead by less than the skew cannot take an unexpired lease", ahead: leaseTerm + leaseClockSkew/2, takeOver: false},
		{name: "a lease past its expiry by more than the skew is taken over", ahead: leaseTerm + leaseClockSkew + time.Second, takeOver: true},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			database, table := openLeaseDatabase(t)
			taken := time.Now()
			table.created, table.held, table.owner, table.expiresAt = true, true, "holder", taken.Add(leaseTerm).UnixMilli()
			lock := newLeaseLock("sgl_migration_lock_lease", "migration", backendspec.QuestionPlaceholder)
			lock.now = func() time.Time { return taken.Add(testCase.ahead) }

			handle, err := lock.TryAcquire(t.Context(), database)

			owner, _ := table.state()
			if !testCase.takeOver {
				require.ErrorIs(t, err, migrate.ErrLockNotAcquired)
				require.Equal(t, "holder", owner)
				return
			}
			require.NoError(t, err)
			require.NotEqual(t, "holder", owner)
			require.NoError(t, lock.Release(t.Context(), handle))
		})
	}
}

func TestLeaseLockReportsAnInsertThatFailsWithNoHolder(t *testing.T) {
	t.Parallel()

	database, table := openLeaseDatabase(t)
	table.refuseInserts = true
	lock := newLeaseLock("sgl_migration_lock_lease", "migration", backendspec.QuestionPlaceholder)

	_, err := lock.Acquire(t.Context(), database)
	require.ErrorIs(t, err, errLeaseRowTaken, "an insert that fails with no lease held is an error, not a wait")
	require.NotErrorIs(t, err, migrate.ErrLockNotAcquired)
}

func TestLeaseLockAcquireStopsWhenContextEnds(t *testing.T) {
	t.Parallel()

	database, table := openLeaseDatabase(t)
	table.created, table.held, table.owner, table.expiresAt = true, true, "other", time.Now().Add(time.Hour).UnixMilli()
	lock := newLeaseLock("sgl_migration_lock_lease", "migration", backendspec.QuestionPlaceholder)

	cause := errors.New("the run was stopped")
	ctx, cancel := context.WithCancelCause(t.Context())
	cancel(cause)
	_, err := lock.Acquire(ctx, database)
	require.ErrorIs(t, err, cause)
}

func TestLeaseLockExtendReportsALostLease(t *testing.T) {
	t.Parallel()

	database, table := openLeaseDatabase(t)
	lock := newLeaseLock("sgl_migration_lock_lease", "migration", backendspec.QuestionPlaceholder)
	handle, err := lock.Acquire(t.Context(), database)
	require.NoError(t, err)

	held, err := lock.extend(t.Context(), database, handle.name, lock.expiry())
	require.NoError(t, err)
	require.True(t, held)

	table.takeOver("another run")
	held, err = lock.extend(t.Context(), database, handle.name, lock.expiry())
	require.NoError(t, err)
	require.False(t, held, "a lease another run holds is no longer this run's")
	require.NoError(t, lock.Release(t.Context(), handle))
}

func TestLeaseLockTakenOverByAnotherRunIsReportedLost(t *testing.T) {
	t.Parallel()

	database, table := openLeaseDatabase(t)
	lock := newQuickLeaseLock(time.Minute, 5*time.Millisecond)
	handle, err := lock.Acquire(t.Context(), database)
	require.NoError(t, err)
	require.NoError(t, handle.confirm(t.Context()))

	table.takeOver("another run")

	require.ErrorIs(t, awaitLostLease(t, handle), ErrLockLost)
	require.ErrorIs(t, handle.confirm(t.Context()), ErrLockLost, "the run stops before its next migration")
	require.NoError(t, lock.Release(t.Context(), handle))
	owner, held := table.state()
	require.True(t, held, "releasing a lost lease leaves the other run's lease alone")
	require.Equal(t, "another run", owner)
}

func TestLeaseLockPastItsTermIsConfirmedByRenewingIt(t *testing.T) {
	t.Parallel()

	tests := []struct {
		arrange func(table *leaseTable)
		name    string
		wantErr bool
	}{
		{name: "a lease no other run took is renewed and stays held", arrange: func(*leaseTable) {}},
		{name: "a lease the database will not renew may have been taken over", arrange: func(table *leaseTable) { table.failRenewals(true) }, wantErr: true},
		{name: "a lease another run took over is lost", arrange: func(table *leaseTable) { table.takeOver("another run") }, wantErr: true},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			database, table := openLeaseDatabase(t)
			lock := newQuickLeaseLock(50*time.Millisecond, time.Hour)
			handle, err := lock.Acquire(t.Context(), database)
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, lock.Release(context.Background(), handle)) })
			taken := table.expiry()
			require.NoError(t, handle.confirm(t.Context()), "a lease within its term is held")

			time.Sleep(80 * time.Millisecond)
			testCase.arrange(table)
			err = handle.confirm(t.Context())

			if testCase.wantErr {
				require.ErrorIs(t, err, ErrLockLost)
				return
			}
			require.NoError(t, err)
			require.True(t, table.expiry().After(taken), "the lease was renewed")
		})
	}
}

func TestLeaseLockRenewedWithinItsTermIsNotReportedLost(t *testing.T) {
	t.Parallel()

	database, _ := openLeaseDatabase(t)
	lock := newQuickLeaseLock(200*time.Millisecond, 10*time.Millisecond)
	handle, err := lock.Acquire(t.Context(), database)
	require.NoError(t, err)

	time.Sleep(500 * time.Millisecond)
	require.NoError(t, handle.confirm(t.Context()), "renewals keep the lease past its first term")
	require.NoError(t, lock.Release(t.Context(), handle))
	require.NoError(t, handle.confirm(t.Context()), "a released lease is not reported lost")
}
