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
	"io"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/migrate"
)

const foreignKeyRebuild = "PRAGMA foreign_keys = OFF;\nSTMT_0 copy;\nSTMT_1 drop;\nPRAGMA foreign_keys = ON;\n"

type foreignKeyRecorder struct {
	foreignKeys map[int]bool
	inside      map[int]bool
	enforced    map[string]bool
	executed    []string
	mu          sync.Mutex
	connections int
}

func newForeignKeyRecorder() *foreignKeyRecorder {
	return &foreignKeyRecorder{foreignKeys: map[int]bool{}, inside: map[int]bool{}, enforced: map[string]bool{}}
}

func (recorder *foreignKeyRecorder) open() *sql.DB {
	return sql.OpenDB(foreignKeyRecorderConnector{recorder: recorder})
}

func (recorder *foreignKeyRecorder) userStatements() []string {
	recorder.mu.Lock()
	defer recorder.mu.Unlock()
	var statements []string
	for _, statement := range recorder.executed {
		if strings.HasPrefix(statement, "STMT") || strings.HasPrefix(statement, "BEGIN") || strings.HasPrefix(statement, "COMMIT") {
			statements = append(statements, statement)
		}
	}
	return statements
}

func (recorder *foreignKeyRecorder) enforcedDuring(statement string) bool {
	recorder.mu.Lock()
	defer recorder.mu.Unlock()
	return recorder.enforced[statement]
}

func (recorder *foreignKeyRecorder) everyConnectionEnforces() bool {
	recorder.mu.Lock()
	defer recorder.mu.Unlock()
	for connection := 1; connection <= recorder.connections; connection++ {
		if !recorder.foreignKeys[connection] {
			return false
		}
	}
	return true
}

func (recorder *foreignKeyRecorder) connect() int {
	recorder.mu.Lock()
	defer recorder.mu.Unlock()
	recorder.connections++
	recorder.foreignKeys[recorder.connections] = true
	return recorder.connections
}

func (recorder *foreignKeyRecorder) exec(connection int, query string) {
	recorder.mu.Lock()
	defer recorder.mu.Unlock()
	recorder.executed = append(recorder.executed, query)
	switch {
	case strings.HasPrefix(query, "STMT"):
		recorder.enforced[query] = recorder.foreignKeys[connection]
	case strings.HasPrefix(query, "PRAGMA foreign_keys") && !recorder.inside[connection]:
		value := strings.TrimSpace(query[strings.Index(query, "=")+1:])
		recorder.foreignKeys[connection] = value == "ON" || value == "1"
	}
}

func (recorder *foreignKeyRecorder) setInside(connection int, inside bool, marker string) {
	recorder.mu.Lock()
	defer recorder.mu.Unlock()
	recorder.inside[connection] = inside
	recorder.executed = append(recorder.executed, marker)
}

func (recorder *foreignKeyRecorder) foreignKeysOf(connection int) int64 {
	recorder.mu.Lock()
	defer recorder.mu.Unlock()
	if recorder.foreignKeys[connection] {
		return 1
	}
	return 0
}

type foreignKeyRecorderConnector struct{ recorder *foreignKeyRecorder }

type foreignKeyRecorderConn struct {
	recorder *foreignKeyRecorder
	id       int
}

type foreignKeyRecorderTx struct{ conn *foreignKeyRecorderConn }

type foreignKeyRecorderRows struct {
	values []driver.Value
	done   bool
}

func (connector foreignKeyRecorderConnector) Connect(context.Context) (driver.Conn, error) {
	return &foreignKeyRecorderConn{recorder: connector.recorder, id: connector.recorder.connect()}, nil
}

func (connector foreignKeyRecorderConnector) Driver() driver.Driver { return connector }

func (foreignKeyRecorderConnector) Open(string) (driver.Conn, error) {
	return nil, errors.New("foreignKeyRecorder opens connections only through its connector")
}

func (*foreignKeyRecorderConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("foreignKeyRecorder does not prepare statements")
}

func (*foreignKeyRecorderConn) Close() error { return nil }

func (conn *foreignKeyRecorderConn) Begin() (driver.Tx, error) {
	return conn.BeginTx(context.Background(), driver.TxOptions{})
}

func (conn *foreignKeyRecorderConn) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	conn.recorder.setInside(conn.id, true, "BEGIN")
	return foreignKeyRecorderTx{conn: conn}, nil
}

func (conn *foreignKeyRecorderConn) ExecContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Result, error) {
	conn.recorder.exec(conn.id, query)
	return driver.RowsAffected(1), nil
}

func (conn *foreignKeyRecorderConn) QueryContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	if query != "PRAGMA foreign_keys" {
		return nil, fmt.Errorf("foreignKeyRecorder: unhandled query %q", query)
	}
	return &foreignKeyRecorderRows{values: []driver.Value{conn.recorder.foreignKeysOf(conn.id)}}, nil
}

func (tx foreignKeyRecorderTx) Commit() error {
	tx.conn.recorder.setInside(tx.conn.id, false, "COMMIT")
	return nil
}

func (tx foreignKeyRecorderTx) Rollback() error {
	tx.conn.recorder.setInside(tx.conn.id, false, "ROLLBACK")
	return nil
}

func (*foreignKeyRecorderRows) Columns() []string { return []string{"foreign_keys"} }

func (*foreignKeyRecorderRows) Close() error { return nil }

func (rows *foreignKeyRecorderRows) Next(destination []driver.Value) error {
	if rows.done {
		return io.EOF
	}
	copy(destination, rows.values)
	rows.done = true
	return nil
}

func TestSeedsRefuseTransactionControlAsMigrationsDo(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		backend Backend
		name    string
		content string
	}{
		{name: "BEGIN and COMMIT on SQLite", backend: SQLite(), content: "BEGIN;\nSTMT_0 a;\nCOMMIT;\n"},
		{name: "ROLLBACK on SQLite", backend: SQLite(), content: "STMT_0 a;\nROLLBACK;\n"},
		{name: "SAVEPOINT on PostgreSQL", backend: Postgres(WithLock(LockNone)), content: "STMT_0 a;\nSAVEPOINT before_b;\nSTMT_1 b;\n"},
		{name: "RELEASE on PostgreSQL", backend: Postgres(WithLock(LockNone)), content: "STMT_0 a;\nRELEASE SAVEPOINT before_b;\n"},
		{name: "START TRANSACTION on MySQL", backend: MySQL(WithLock(LockNone)), content: "START TRANSACTION;\nSTMT_0 a;\nCOMMIT;\n"},
		{name: "BEGIN on ClickHouse, whose seeds run without a transaction", backend: ClickHouse(), content: "BEGIN;\nSTMT_0 a;\n"},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			store := newHistoryFake()
			database := store.open()
			t.Cleanup(func() { _ = database.Close() })
			executor, err := NewSeedExecutor(database, testCase.backend)
			require.NoError(t, err)

			err = executor.ExecuteSeed(t.Context(), migrate.SeedRecord{Name: "wrapped", Checksum: "c", Content: []byte(testCase.content), Version: 4})

			require.ErrorIs(t, err, migrate.ErrTransactionControl)
			require.ErrorContains(t, err, "seed 4 (wrapped), statement")
			require.Empty(t, store.userStatements(), "nothing of a refused seed runs")
			require.Zero(t, store.transactionCount(), "a refused seed opens no transaction")
			require.False(t, store.ran("INSERT INTO sgl_seeds"), "a refused seed is not recorded")
		})
	}
}

func TestFilesChangingSessionSettingsKeepSeparateConnections(t *testing.T) {
	t.Parallel()
	database := newForeignKeyRecorder().open()
	t.Cleanup(func() { _ = database.Close() })
	backend := SQLite()
	executor, err := NewExecutor(database, backend)
	require.NoError(t, err)
	base := executor.runs.current()
	file, err := backend.engine.newStatementRun(t.Context(), seedOrigin(migrate.SeedRecord{}), []byte(foreignKeyRebuild), base.clock.Now())
	require.NoError(t, err)
	first, restoreFirst, err := file.pinSession(t.Context(), base)
	require.NoError(t, err)
	defer restoreFirst()
	second, restoreSecond, err := file.pinSession(t.Context(), base)
	require.NoError(t, err)
	defer restoreSecond()
	require.NotSame(t, first.runner, second.runner)
	require.Same(t, database, executor.runs.current().runner)
}

func TestSQLiteForeignKeyPragmaRunsOutsideTheTransactionForSeedsAndMigrations(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		run  func(ctx context.Context, database *sql.DB) error
		name string
	}{
		{
			name: "migration",
			run: func(ctx context.Context, database *sql.DB) error {
				executor, err := NewExecutor(database, SQLite(WithLock(LockNone)))
				if err != nil {
					return err
				}
				record := migrate.MigrationRecord{Name: "rebuild", Checksum: "c", Content: []byte(foreignKeyRebuild), Version: 2, SkipUpTo: -1}
				return executor.ExecuteMigration(ctx, record, migrate.MigrationDirectionUp, true)
			},
		},
		{
			name: "seed",
			run: func(ctx context.Context, database *sql.DB) error {
				executor, err := NewSeedExecutor(database, SQLite(WithLock(LockNone)))
				if err != nil {
					return err
				}
				return executor.ExecuteSeed(ctx, migrate.SeedRecord{Name: "rebuild", Checksum: "c", Content: []byte(foreignKeyRebuild), Version: 2})
			},
		},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			recorder := newForeignKeyRecorder()
			database := recorder.open()
			t.Cleanup(func() { _ = database.Close() })

			require.NoError(t, testCase.run(t.Context(), database))

			require.Equal(t, []string{"BEGIN", "STMT_0 copy", "STMT_1 drop", "COMMIT"}, recorder.userStatements(),
				"the statements run one at a time inside one transaction")
			require.False(t, recorder.enforcedDuring("STMT_0 copy"), "the PRAGMA took effect before the transaction")
			require.False(t, recorder.enforcedDuring("STMT_1 drop"), "the PRAGMA took effect before the transaction")
			require.True(t, recorder.everyConnectionEnforces(), "the connection's setting is restored afterwards")
		})
	}
}

func TestASQLiteSeedChangingForeignKeysBetweenStatementsIsRefused(t *testing.T) {
	t.Parallel()

	recorder := newForeignKeyRecorder()
	database := recorder.open()
	t.Cleanup(func() { _ = database.Close() })
	executor, err := NewSeedExecutor(database, SQLite(WithLock(LockNone)))
	require.NoError(t, err)

	err = executor.ExecuteSeed(t.Context(), migrate.SeedRecord{Name: "middle", Checksum: "c", Content: []byte("STMT_0 a;\nPRAGMA foreign_keys = OFF;\nSTMT_1 b;\n"), Version: 3})

	require.ErrorIs(t, err, migrate.ErrSettingInsideTransaction)
	require.ErrorContains(t, err, "seed 3 (middle), statement 2")
	require.NotContains(t, err.Error(), "no_transaction", "a seed has no no_transaction directive to suggest")
	require.Empty(t, recorder.userStatements())
	require.True(t, recorder.everyConnectionEnforces())
}

func TestASQLiteSeedWithoutSessionStatementsStillRunsAsOneBatch(t *testing.T) {
	t.Parallel()

	recorder := newForeignKeyRecorder()
	database := recorder.open()
	t.Cleanup(func() { _ = database.Close() })
	executor, err := NewSeedExecutor(database, SQLite(WithLock(LockNone)))
	require.NoError(t, err)
	content := "STMT_0 a;\nSTMT_1 b;\n"

	require.NoError(t, executor.ExecuteSeed(t.Context(), migrate.SeedRecord{Name: "batch", Checksum: "c", Content: []byte(content), Version: 1}))

	require.Equal(t, []string{"BEGIN", content, "COMMIT"}, recorder.userStatements(),
		"an engine whose driver runs a whole file takes the seed in one call")
}
