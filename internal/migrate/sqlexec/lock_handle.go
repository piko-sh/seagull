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
	"fmt"
)

// lockWorkPolicy selects the connection used for work while a lock is held.
type lockWorkPolicy uint8

const (
	// pooledWork uses the pool unless the run needs a stable current schema.
	pooledWork lockWorkPolicy = iota

	// sharedWork can execute on the connection holding a session-level lock.
	sharedWork

	// dedicatedWork needs a second connection beside an open locking transaction.
	dedicatedWork
)

// lockHandle is what one acquisition of a lock holds. The executor keeps it and passes it
// back to Release, so lock strategies hold no per-acquisition state and one Backend can
// serve any number of executors at once.
type lockHandle struct {
	// connection is the session that holds the lock, or nil when the lock pins none.
	connection *sql.Conn

	// transaction is the open transaction that holds a row lock, or nil for session locks.
	// Work cannot share a session whose transaction holds the lock, so the executor pins a
	// second connection for it.
	transaction *sql.Tx

	// database identifies the pool used to release a lease and is nil for session and row
	// locks.
	database *sql.DB

	// cancel ends the lock transaction and its session, and is nil for session locks.
	// Release calls it when the commit outlasts lockReleaseTimeout, and always once the
	// commit is done.
	cancel context.CancelCauseFunc

	// lost ends, with a cause that wraps ErrLockLost, once a renewal finds that the lock is
	// no longer held. It is nil for locks that are not renewed.
	lost context.Context

	// confirm checks that the lock is still held before each migration or seed, returning an
	// error that wraps ErrLockLost when it is not. It is nil for locks which need no check.
	confirm func(ctx context.Context) error

	// name is the lock name resolved at acquisition, so release names the same lock even if
	// the session's schema changed meanwhile.
	name string

	// discard asks Release to close the session rather than return it to the pool, as the
	// run that held the lock worked on it and may have changed its settings.
	discard bool

	// work selects how this acquisition can run SQL beside its lock.
	work lockWorkPolicy
}

// sessionLockHandle makes the locking connection available to the run.
//
// Takes connection (*sql.Conn) which holds the session-level lock.
// Takes name (string) which identifies it at release.
//
// Returns lockHandle for the acquired lock.
func sessionLockHandle(connection *sql.Conn, name string) lockHandle {
	return lockHandle{work: sharedWork, connection: connection, transaction: nil, database: nil, cancel: nil, lost: nil, confirm: nil, name: name, discard: false}
}

// tableLockHandle keeps work off the locking transaction and checks its ownership.
//
// Takes connection (*sql.Conn) which holds the transaction.
// Takes transaction (*sql.Tx) which holds the row lock.
// Takes cancel (context.CancelCauseFunc) which ends the transaction context.
// Takes name (string) which identifies the lock at release.
//
// Returns lockHandle for the acquired table lock.
func tableLockHandle(connection *sql.Conn, transaction *sql.Tx, cancel context.CancelCauseFunc, name string) lockHandle {
	handle := sessionLockHandle(connection, name)
	handle.work = dedicatedWork
	handle.transaction = transaction
	handle.cancel = cancel
	handle.confirm = func(ctx context.Context) error {
		checkContext, cancelCheck := context.WithTimeoutCause(context.WithoutCancel(ctx), lockCheckTimeout, errLockCheckTimeout)
		defer cancelCheck()
		if _, err := transaction.ExecContext(checkContext, lockCheckSQL); err != nil {
			return fmt.Errorf("%w: %w", ErrLockLost, withContextCause(checkContext, err))
		}
		return nil
	}
	return handle
}

// whileLockHeld derives a run context that is cancelled with the lock's cause if the lock
// is lost.
//
// Losing the lock rolls back a transaction started with the context and cancels active
// statements when the driver supports cancellation.
//
// Takes handle (lockHandle) which is what the run's lock holds.
//
// Returns context.Context which is the run's context, or ctx itself for a lock that
// cannot be lost while held.
// Returns func(error) error which stops watching the lock and returns the run's error,
// wrapped with the lost cause when losing the lock ended the run.
func whileLockHeld(ctx context.Context, handle lockHandle) (context.Context, func(error) error) {
	if handle.lost == nil {
		return ctx, func(err error) error { return err }
	}
	run, cancel := context.WithCancelCause(ctx)
	stopWatching := context.AfterFunc(handle.lost, func() { cancel(context.Cause(handle.lost)) })
	return run, func(err error) error {
		stopWatching()
		lost := errors.Is(context.Cause(run), ErrLockLost)
		cancel(nil)
		if err == nil || !lost {
			return err
		}
		return withContextCause(run, err)
	}
}

// discardConnection closes a pinned connection without returning its session to the pool,
// so a session that may still hold a lock is ended rather than reused.
//
// Takes connection (*sql.Conn) which is the connection to discard.
func discardConnection(connection *sql.Conn) {
	_ = connection.Raw(func(any) error { return driver.ErrBadConn })
}

// finishSession returns a healthy session to the pool, or discards one whose last lock
// statement failed or that a run asked to end.
//
// Takes handle (lockHandle) which holds the pinned connection.
// Takes failure (error) which is the lock statement's failure, or nil.
//
// Returns error which is the close failure of a healthy session.
func finishSession(handle lockHandle, failure error) error {
	if failure != nil || handle.discard {
		discardConnection(handle.connection)
		return nil
	}
	return handle.connection.Close()
}
