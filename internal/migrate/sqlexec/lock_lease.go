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
	"errors"
	"fmt"
	"log/slog"
	"sync/atomic"
	"time"

	"seagull.sh/seagull/internal/logging"
	"seagull.sh/seagull/internal/migrate"
	"seagull.sh/seagull/internal/panicguard"
)

const (
	// leaseTerm is how long a lease lasts without renewal, after which another run may take
	// the lock from a run that stopped without releasing it.
	leaseTerm = 2 * time.Minute

	// leaseRenewal is how often a held lease is renewed, well within its term.
	leaseRenewal = 20 * time.Second

	// leaseClockSkew is how far the clocks of processes sharing a lease may disagree. A run
	// takes over a lease only once it is this far past its expiry, and a holder treats its
	// own lease as expiring this much early, so neither acts on a clock that runs ahead.
	leaseClockSkew = 30 * time.Second

	// leasePollMinimum is the first wait between attempts to take a held lease.
	leasePollMinimum = 25 * time.Millisecond

	// leasePollMaximum caps the growing wait between attempts.
	leasePollMaximum = 500 * time.Millisecond

	// leaseOwnerBytes is how many random bytes identify one acquisition's lease.
	leaseOwnerBytes = 16

	// leaseInsertAttempts bounds the inserts one attempt makes. A lease cleared from an
	// ended run, or released between an insert and the read of its holder, is retried at
	// once rather than after a poll.
	leaseInsertAttempts = 3
)

// errLeaseReleased is the cause given to the renewal's context when its lease is
// released.
var errLeaseReleased = errors.New("the lease was released")

// leaseLock serialises runs on engines without session locks.
//
// A row with the lease owner and expiry holds the lock. The lease renews during a run. An
// expired lease can be taken over, as can one held by a process that ended in the same
// machine and PID namespace.
type leaseLock struct {
	// placeholder renders the engine's bind parameters.
	placeholder func(int) string

	// now reads this process's clock. newLeaseLock sets it to time.Now.
	now func() time.Time

	// table is the validated lock table name.
	table string

	// label names the lock in errors and log records.
	label string

	// createSQL creates the lease table.
	createSQL string

	// expireSQL deletes an expired lease, given the time now in Unix milliseconds.
	expireSQL string

	// insertSQL takes the lease, given its owner and expiry.
	insertSQL string

	// holderSQL reads the owner of the held lease.
	holderSQL string

	// renewSQL extends a lease, given its new expiry and its owner.
	renewSQL string

	// deleteSQL deletes a lease, given its owner.
	deleteSQL string

	// term is how long the lease lasts without renewal. newLeaseLock sets it to leaseTerm.
	term time.Duration

	// renewal is how often a held lease is renewed. newLeaseLock sets it to leaseRenewal.
	renewal time.Duration

	// skew is how far clocks sharing the lease may disagree. newLeaseLock sets it to
	// leaseClockSkew.
	skew time.Duration
}

// newLeaseLock returns a lease lock on a table.
//
// Takes table (string) which is the validated lock table name.
// Takes label (string) which names the lock in errors.
// Takes placeholder (func(int) string) which renders bind parameters.
//
// Returns *leaseLock which is the lock.
func newLeaseLock(table, label string, placeholder func(int) string) *leaseLock {
	return &leaseLock{
		placeholder: placeholder,
		table:       table,
		label:       label,
		createSQL:   "CREATE TABLE IF NOT EXISTS " + table + " (id INTEGER PRIMARY KEY, owner VARCHAR(64) NOT NULL, expires_at BIGINT NOT NULL)",
		expireSQL:   "DELETE FROM " + table + " WHERE id = 1 AND expires_at < " + placeholder(1),
		insertSQL:   "INSERT INTO " + table + " (id, owner, expires_at) VALUES (1, " + placeholder(1) + ", " + placeholder(2) + ")",
		holderSQL:   "SELECT owner FROM " + table + " WHERE id = 1",
		renewSQL:    "UPDATE " + table + " SET expires_at = " + placeholder(1) + " WHERE id = 1 AND owner = " + placeholder(2),
		deleteSQL:   "DELETE FROM " + table + " WHERE id = 1 AND owner = " + placeholder(1),
		term:        leaseTerm,
		renewal:     leaseRenewal,
		skew:        leaseClockSkew,
		now:         time.Now,
	}
}

// Acquire takes the lease, waiting while another run holds an unexpired one.
//
// Takes database (*sql.DB) which is the pool to lock through.
//
// Returns lockHandle which holds the owner and the function that stops the renewal.
// Returns error when the table cannot be used or ctx ends first, carrying ctx's cause.
func (lock *leaseLock) Acquire(ctx context.Context, database *sql.DB) (lockHandle, error) {
	wait := leasePollMinimum
	for {
		handle, taken, err := lock.attempt(ctx, database)
		if err != nil || taken {
			return handle, withContextCause(ctx, err)
		}
		if !waitFor(ctx, wait) {
			return lockHandle{}, fmt.Errorf("waiting for the %s lease: %w", lock.label, context.Cause(ctx))
		}
		wait = min(wait*2, leasePollMaximum)
	}
}

// TryAcquire takes the lease only when no other run holds an unexpired one.
//
// Takes database (*sql.DB) which is the pool to lock through.
//
// Returns lockHandle which holds the owner and the function that stops the renewal.
// Returns error which wraps migrate.ErrLockNotAcquired when another run holds the lease.
func (lock *leaseLock) TryAcquire(ctx context.Context, database *sql.DB) (lockHandle, error) {
	handle, taken, err := lock.attempt(ctx, database)
	if err != nil {
		return lockHandle{}, withContextCause(ctx, err)
	}
	if !taken {
		return lockHandle{}, fmt.Errorf("%s lease: %w", lock.label, migrate.ErrLockNotAcquired)
	}
	return handle, nil
}

// Release stops renewing the lease, waits for the renewal to end, and deletes the lease
// if it is still this run's. The delete runs on a context detached from ctx's
// cancellation, so a cancelled run still frees the lock rather than holding it until the
// lease expires.
//
// Takes handle (lockHandle) which is what the acquisition returned.
//
// Returns error when the lease cannot be deleted.
func (lock *leaseLock) Release(ctx context.Context, handle lockHandle) error {
	if handle.cancel != nil {
		handle.cancel(errLeaseReleased)
	}
	if handle.database == nil {
		return nil
	}
	releaseContext, cancel := detachContextForRelease(ctx)
	defer cancel()
	if _, err := handle.database.ExecContext(releaseContext, lock.deleteSQL, handle.name); err != nil {
		return fmt.Errorf("releasing the %s lease: %w", lock.label, withContextCause(releaseContext, err))
	}
	return nil
}

// attempt makes one attempt to take the lease. It removes an expired lease, then inserts
// its own, which the table's key admits only when no lease is held.
//
// Takes database (*sql.DB) which is the pool to lock through.
//
// Returns lockHandle which holds the lease when taken.
// Returns bool which is true when the lease was taken.
// Returns error when the table cannot be created, read or written.
func (lock *leaseLock) attempt(ctx context.Context, database *sql.DB) (lockHandle, bool, error) {
	if err := ensureTable(ctx, database, lock.table, lock.createSQL); err != nil {
		return lockHandle{}, false, fmt.Errorf("creating the %s lease table: %w", lock.label, err)
	}
	if _, err := database.ExecContext(ctx, lock.expireSQL, lock.now().Add(-lock.skew).UnixMilli()); err != nil {
		return lockHandle{}, false, fmt.Errorf("clearing an expired %s lease: %w", lock.label, err)
	}
	owner, err := leaseOwner()
	if err != nil {
		return lockHandle{}, false, err
	}
	for attempt := range leaseInsertAttempts {
		expiresAt := lock.expiry()
		holder, insertError := lock.insert(ctx, database, owner, expiresAt)
		switch {
		case insertError == nil && holder == "":
			return lock.startRenewal(ctx, database, owner, expiresAt), true, nil
		case errors.Is(insertError, sql.ErrNoRows) && attempt+1 < leaseInsertAttempts:
			continue
		case insertError != nil:
			return lockHandle{}, false, insertError
		}
		cleared, clearError := lock.clearEndedHolder(ctx, database, holder)
		if clearError != nil || !cleared {
			return lockHandle{}, false, clearError
		}
	}
	return lockHandle{}, false, nil
}

// insert inserts this run's lease and, when the insert fails, reads who holds the lease.
//
// Takes database (*sql.DB) which is the pool to lock through.
// Takes owner (string) which identifies this run's lease.
// Takes expiresAt (time.Time) which is when the lease expires unless renewed.
//
// Returns string which is empty when the lease was taken, and the holder's owner when
// another run holds it.
// Returns error when the insert failed and no other holder can be read. It wraps
// sql.ErrNoRows when the lease was free by the time it was read.
func (lock *leaseLock) insert(ctx context.Context, database *sql.DB, owner string, expiresAt time.Time) (string, error) {
	_, insertError := database.ExecContext(ctx, lock.insertSQL, owner, expiresAt.UnixMilli())
	if insertError == nil {
		return "", nil
	}
	var holder string
	readError := database.QueryRowContext(ctx, lock.holderSQL).Scan(&holder)
	if readError == nil && holder != "" && holder != owner {
		return holder, nil
	}
	return "", fmt.Errorf("taking the %s lease: %w", lock.label, errors.Join(insertError, readError))
}

// clearEndedHolder deletes a lease whose holder is known to have ended, such as a run
// killed on this machine, so the next insert takes it rather than waiting out its term.
// The delete names the holder, so a lease another run took meanwhile stays.
//
// Takes database (*sql.DB) which is the pool to lock through.
// Takes holder (string) which is the lease's owner.
//
// Returns bool which is true when the lease was cleared.
// Returns error when the lease cannot be deleted.
func (lock *leaseLock) clearEndedHolder(ctx context.Context, database *sql.DB, holder string) (bool, error) {
	if !leaseHolderGone(holder) {
		return false, nil
	}
	if _, err := database.ExecContext(ctx, lock.deleteSQL, holder); err != nil {
		return false, fmt.Errorf("clearing the %s lease of an ended run: %w", lock.label, err)
	}
	return true, nil
}

// startRenewal starts the goroutine that renews a taken lease, and returns the handle
// whose cancel function stops it and waits for it to end.
//
// The handle's lost context ends when a renewal finds that another run took the lease,
// and its confirm function checks the lease before each migration or seed. Release ends
// only the renewal and leaves the lost context as it is.
//
// Takes database (*sql.DB) which is the pool the lease was taken through.
// Takes owner (string) which identifies this run's lease.
// Takes expiresAt (time.Time) which is when the lease expires unless renewed.
//
// Returns lockHandle which holds the lease.
func (lock *leaseLock) startRenewal(ctx context.Context, database *sql.DB, owner string, expiresAt time.Time) lockHandle {
	lost, lose := context.WithCancelCause(context.WithoutCancel(ctx))
	hold := &leaseHold{lock: lock, database: database, lost: lost, lose: lose, owner: owner, expiresAt: atomic.Int64{}}
	hold.expiresAt.Store(expiresAt.UnixMilli())
	renewal, cancel := context.WithCancelCause(lost)
	done := make(chan struct{})
	go func() {
		defer close(done)
		hold.renew(renewal)
	}()
	stop := func(cause error) {
		cancel(cause)
		<-done
	}
	return lockHandle{
		work: pooledWork, connection: nil, transaction: nil, database: database, cancel: stop, lost: lost, confirm: hold.confirm, name: owner, discard: false,
	}
}

// leaseHold is one acquisition of a lease, shared by its renewal and by the check a run
// makes before each migration or seed.
type leaseHold struct {
	// lost ends, with a cause that wraps ErrLockLost, once a renewal finds that another run
	// took the lease.
	lost context.Context

	// lock is the lease lock the hold was taken from.
	lock *leaseLock

	// database is the pool the lease was taken through.
	database *sql.DB

	// lose ends lost with its cause.
	lose context.CancelCauseFunc

	// owner identifies this run's lease.
	owner string

	// expiresAt is when the lease expires as last written, in Unix milliseconds.
	expiresAt atomic.Int64
}

// renew extends the lease every renewal interval until the context ends or the lease is
// lost.
//
// A renewal that fails is logged and tried again at the next tick. It does not stop the
// run, as a renewal fails for as long as the run holds a database's only write lock, as
// on SQLite, when no other run can take the lease over either. A renewal that finds
// another run holds the lease ends the lost context, which cancels the migration or seed
// in progress, and the renewal with it.
func (hold *leaseHold) renew(ctx context.Context) {
	ctx, logger := logging.From(ctx)
	ticker := time.NewTicker(hold.lock.renewal)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		if err := hold.extend(ctx); err != nil && ctx.Err() == nil {
			logger.WarnContext(ctx, "renewing the lease failed, so it is tried again at the next renewal",
				slog.String("lock", hold.lock.label), logging.ErrAttr(err))
		}
	}
}

// confirm checks that the run still holds its lease before a migration or seed.
//
// A lease more than the clock skew within its term is held, as no other run can take it
// over yet. A lease nearer its expiry may have been taken over by a run whose clock is
// ahead, so it is renewed first. The renewal runs on a context detached from ctx's
// cancellation and bounded by lockCheckTimeout, so a run that is stopping is not reported
// as having lost its lock.
//
// Returns error which wraps ErrLockLost when another run took the lease, or when the
// lease expired and cannot be renewed.
func (hold *leaseHold) confirm(ctx context.Context) error {
	if hold.lost.Err() != nil {
		return context.Cause(hold.lost)
	}
	if hold.lock.now().Add(hold.lock.skew).UnixMilli() < hold.expiresAt.Load() {
		return nil
	}
	renewContext, cancel := context.WithTimeoutCause(context.WithoutCancel(ctx), lockCheckTimeout, errLockCheckTimeout)
	defer cancel()
	if err := hold.extend(renewContext); err != nil {
		return fmt.Errorf("%w: the %s lease expired and could not be renewed: %w", ErrLockLost, hold.lock.label, withContextCause(renewContext, err))
	}
	if hold.lost.Err() != nil {
		return context.Cause(hold.lost)
	}
	return nil
}

// extend renews the lease once and records its new expiry, ending the lost context when
// another run holds the lease.
//
// Returns error when the renewal fails.
func (hold *leaseHold) extend(ctx context.Context) error {
	renewedUntil := hold.lock.expiry()
	held, err := hold.lock.extend(ctx, hold.database, hold.owner, renewedUntil)
	switch {
	case err != nil:
		return err
	case !held:
		_, logger := logging.From(ctx)
		logger.ErrorContext(ctx, "another run took the lease, so this run stops", slog.String("lock", hold.lock.label))
		hold.lose(fmt.Errorf("%w: another run took the %s lease", ErrLockLost, hold.lock.label))
	default:
		hold.expiresAt.Store(renewedUntil.UnixMilli())
	}
	return nil
}

// expiry returns when a lease taken or renewed now expires, to the millisecond the lease
// table records, so the run treats its lease as expired no later than other runs do.
//
// Returns time.Time which is the expiry.
func (lock *leaseLock) expiry() time.Time {
	return time.UnixMilli(lock.now().Add(lock.term).UnixMilli())
}

// extend runs one renewal of a lease, turning a panic in the driver into an error.
//
// Takes database (*sql.DB) which is the pool the lease was taken through.
// Takes owner (string) which identifies this run's lease.
// Takes expiresAt (time.Time) which is the lease's new expiry.
//
// Returns bool which is false only when the renewal found no lease of this owner. A
// driver that cannot count the rows changed leaves the lease taken as held.
// Returns error when the renewal fails.
func (lock *leaseLock) extend(ctx context.Context, database *sql.DB, owner string, expiresAt time.Time) (bool, error) {
	return panicguard.RunValue(ctx, "renewing the "+lock.label+" lease", func() (bool, error) {
		result, err := database.ExecContext(ctx, lock.renewSQL, expiresAt.UnixMilli(), owner)
		if err != nil {
			return true, err
		}
		if updated, countError := result.RowsAffected(); countError == nil {
			return updated > 0, nil
		}
		return true, nil
	})
}

// leaseLocks builds the migration and seed lease locks of an engine with no session
// locks.
//
// Takes placeholder (func(int) string) which renders bind parameters.
//
// Returns lockFactory which builds the pair for a backend's names.
func leaseLocks(placeholder func(int) string) lockFactory {
	return func(names Names) lockPair {
		return lockPair{
			migration: newLeaseLock(names.MigrationLease, "migration", placeholder),
			seed:      newLeaseLock(names.SeedLease, "seed", placeholder),
		}
	}
}

// waitFor waits for a duration or until ctx ends, whichever comes first.
//
// Takes wait (time.Duration) which is how long to wait.
//
// Returns bool which is true when the wait elapsed and false when ctx ended first.
func waitFor(ctx context.Context, wait time.Duration) bool {
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
