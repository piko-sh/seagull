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

package harness

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/sdk/migrate"
)

// appendOnlyKillGate names the SQLite file locked across the child's third statement.
const appendOnlyKillGate = "SEAGULL_MIGRATION_KILL_GATE"

// blockedEffect and finalEffect identify the writes just after the durable cursor.
const (
	blockedEffect = 3

	finalEffect = 4
)

// sqliteAppendOnlyBackend constructs a custom backend solely from the public API. Its
// progress view reads the last event for a version and inserts only into the journal.
//
// Returns migrate.Backend which executes each SQLite statement outside a transaction.
func sqliteAppendOnlyBackend() migrate.Backend {
	var spec migrate.BackendSpec
	spec.Name = "append-only SQLite test"
	spec.DefaultLock = migrate.LockNone
	spec.AppendOnlyHistory = true
	spec.Placeholder = func(int) string { return "?" }
	spec.TableExists = func(mark string) string { return "SELECT count(*) FROM sqlite_master WHERE name = " + mark }
	spec.CreateHistoryTable = func(table string) string {
		return "CREATE TABLE IF NOT EXISTS " + table +
			" (version INTEGER PRIMARY KEY, name TEXT NOT NULL, checksum TEXT NOT NULL, applied_at TEXT DEFAULT CURRENT_TIMESTAMP, duration_ms INTEGER NOT NULL," +
			" down_checksum TEXT, last_statement INTEGER, dirty INTEGER DEFAULT 0, splitter_version INTEGER, statements_hash TEXT, rolling_back INTEGER)"
	}
	spec.CreateSeedTable = func(table string) string {
		return "CREATE TABLE IF NOT EXISTS " + table +
			" (version INTEGER PRIMARY KEY, name TEXT, checksum TEXT, applied_at TEXT DEFAULT CURRENT_TIMESTAMP, duration_ms INTEGER)"
	}
	spec.InsertSeed = func(table, version, name, checksum, duration string) string {
		return fmt.Sprintf("INSERT OR IGNORE INTO %s (version,name,checksum,duration_ms) VALUES (%s,%s,%s,%s)", table, version, name, checksum, duration)
	}
	spec.CreateProgressTable = func(table string) string {
		return fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %[1]s_events (
 version INTEGER NOT NULL, checksum TEXT NOT NULL, last_statement INTEGER NOT NULL, recorded_at TEXT DEFAULT CURRENT_TIMESTAMP);
CREATE VIEW IF NOT EXISTS %[1]s AS SELECT version,checksum,last_statement,recorded_at FROM %[1]s_events e
 WHERE e.rowid = (SELECT max(latest.rowid) FROM %[1]s_events latest WHERE latest.version=e.version);
CREATE TRIGGER IF NOT EXISTS %[1]s_append INSTEAD OF INSERT ON %[1]s BEGIN
 INSERT INTO %[1]s_events(version,checksum,last_statement) VALUES (NEW.version,NEW.checksum,NEW.last_statement);
END;`, table)
	}
	return migrate.CustomBackend(spec)
}

// appendOnlyKillFiles supplies four independently numbered effects, with the third
// written to a separate database that the parent keeps write-locked until after killing
// the child.
//
// Returns fstest.MapFS which the child and recovery use unchanged.
func appendOnlyKillFiles() fstest.MapFS {
	return fstest.MapFS{"migrations/0001_effects.up.sql": {Data: []byte(`INSERT INTO kill_log VALUES (1);
INSERT INTO kill_log VALUES (2);
INSERT INTO gate.effects VALUES (3);
INSERT INTO kill_log VALUES (4);`)}}
}

// attachKillGate attaches the gate database to the SQLite migration connection.
//
// The busy timeout lets the child's third statement wait on the parent's lock until the
// parent kills the child.
//
// Takes t (*testing.T) which reports connection errors.
// Takes database (*sql.DB) which supplies the migration connection.
// Takes gate (string) which is the path to the attached database.
func attachKillGate(t *testing.T, database *sql.DB, gate string) {
	t.Helper()
	waitWhileLocked(t, database)
	_, err := database.ExecContext(t.Context(), "ATTACH DATABASE ? AS gate", gate)
	require.NoError(t, err)
}

// waitWhileLocked configures a 60-second busy timeout on a single SQLite connection.
//
// SQLite applies the timeout per connection. The one-connection pool lets the parent's
// progress reads and the child's writes wait for locks on their configured connections.
//
// Takes t (*testing.T) which reports connection errors.
// Takes database (*sql.DB) which supplies the connection used by the test.
func waitWhileLocked(t *testing.T, database *sql.DB) {
	t.Helper()
	database.SetMaxOpenConns(1)
	_, err := database.ExecContext(t.Context(), "PRAGMA busy_timeout = 60000")
	require.NoError(t, err)
}

// checkAppendOnlyKill verifies that a killed migration resumes from its committed cursor.
//
// The test counts the stored effects before the kill and after recovery to detect
// duplicate or missing writes.
//
// Takes t (*testing.T) which owns the process and databases.
// Takes suite (NativeFuzzSuite) which opens a file-backed SQLite database.
// Takes childTest (string) which names the test that runs the child migrator.
//
// Concurrency: A goroutine waits for the child while the parent polls the cursor. The
// parent keeps the gate locked until the child exits and joins the waiter on cleanup.
func checkAppendOnlyKill(t *testing.T, suite NativeFuzzSuite, childTest string) {
	t.Helper()
	ctx, cancel := withBudget(t.Context(), BudgetKill, errFuzzInputDeadline)
	defer cancel()
	database, connection := suite.OpenNative(t)
	waitWhileLocked(t, database)
	createKillLog(ctx, t, suite, connection)
	gate := filepath.Join(t.TempDir(), "gate.db")
	lockDB, err := sql.Open(suite.Driver.Name, gate)
	require.NoError(t, err)
	defer func() { _ = lockDB.Close() }()
	_, err = lockDB.ExecContext(ctx, "CREATE TABLE effects(n INTEGER NOT NULL)")
	require.NoError(t, err)
	tx, err := lockDB.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(ctx, "INSERT INTO effects VALUES(0)")
	require.NoError(t, err)

	child := exec.CommandContext(ctx, os.Args[0], "-test.run=^"+childTest+"$", "-test.count=1") //nolint:gosec // re-runs only this test binary
	child.Env = append(os.Environ(), killChildEnvironment+"="+connection, appendOnlyKillGate+"="+gate)
	var output bytes.Buffer
	child.Stdout, child.Stderr = &output, &output
	require.NoError(t, child.Start())
	done := make(chan struct{})
	var waitErr error
	go func() { waitErr = child.Wait(); close(done) }()
	defer func() { _ = child.Process.Kill(); <-done }()
	names := sqliteAppendOnlyBackend().Names()
	progress := names.MigrationProgress()
	waitForKillCursor(ctx, t, database, progress, done, &output)
	require.Equal(t, map[int64]int{1: 1, 2: 1}, countEffects(loggedValues(ctx, t, database, "kill_log")))
	require.NoError(t, child.Process.Kill())
	<-done
	var killed *exec.ExitError
	require.ErrorAs(t, waitErr, &killed)
	require.False(t, killed.Success())
	require.NoError(t, tx.Rollback())

	attachKillGate(t, database, gate)
	recovery, err := migrate.NewMigrator(database, sqliteAppendOnlyBackend(), appendOnlyKillFiles(), "migrations")
	require.NoError(t, err)
	for _, want := range []int{1, 0} {
		applied, runErr := recovery.Up(ctx)
		require.NoError(t, runErr)
		require.Equal(t, want, applied)
	}
	require.Equal(t, map[int64]int{1: 1, 2: 1, finalEffect: 1}, countEffects(loggedValues(ctx, t, database, "kill_log")))
	require.Equal(t, map[int64]int{blockedEffect: 1}, countEffects(loggedValues(ctx, t, database, "gate.effects")))
	require.Equal(t, []int64{0, 1, 2, blockedEffect, -1}, readKillJournal(ctx, t, database, progress))
	var clean int
	require.NoError(t, database.QueryRowContext(ctx, "SELECT count(*) FROM "+names.History+" WHERE version=1 AND dirty=0 AND last_statement IS NULL").Scan(&clean))
	require.Equal(t, 1, clean)
}

// waitForKillCursor observes the child's committed cursor on the parent's own connection.
// Any early child exit fails the case, and a kill never relies on a fixed startup delay.
//
// Takes t (*testing.T) which reports errors.
// Takes database (*sql.DB) and progress (string) which locate the cursor.
// Takes done (<-chan struct{}) and output (*bytes.Buffer) which report an early child
// exit.
func waitForKillCursor(ctx context.Context, t *testing.T, database *sql.DB, progress string, done <-chan struct{}, output *bytes.Buffer) {
	t.Helper()
	const poll = 10 * time.Millisecond
	ticker := time.NewTicker(poll)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			t.Fatalf("child exited before its cursor was observed: %s", output.String())
		case <-ctx.Done():
			t.Fatalf("waiting for persisted migration cursor: %v", ctx.Err())
		case <-ticker.C:
			var exists, last int
			require.NoError(t, database.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master WHERE type='view' AND name=?", progress).Scan(&exists))
			if exists == 0 {
				continue
			}
			err := database.QueryRowContext(ctx, "SELECT last_statement FROM "+progress+" WHERE version=1").Scan(&last)
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			require.NoError(t, err)
			if last == 1 {
				return
			}
			require.Less(t, last, 1, "child passed the locked statement")
		}
	}
}

// readKillJournal reads every checkpoint in physical insertion order.
//
// Takes t (*testing.T) which reports SQL errors.
// Takes database (*sql.DB) and progress (string) which locate the journal.
//
// Returns []int64 which contains the completed statement indexes and the final marker.
func readKillJournal(ctx context.Context, t *testing.T, database *sql.DB, progress string) []int64 {
	t.Helper()
	// #nosec G202 -- The private fixture backend supplies the journal table name.
	rows, err := database.QueryContext(ctx, "SELECT last_statement FROM "+progress+"_events WHERE version=1 ORDER BY rowid")
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	var journal []int64
	for rows.Next() {
		var last int64
		require.NoError(t, rows.Scan(&last))
		journal = append(journal, last)
	}
	require.NoError(t, rows.Err())
	return journal
}
