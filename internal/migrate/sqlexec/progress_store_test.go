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
	"maps"
	"slices"
	"strings"
	"sync"
	"time"
)

var errConnectionLost = errors.New("connection lost")

type progressRow struct {
	appliedAt       time.Time
	rawAppliedAt    driver.Value
	lastStatement   *int64
	splitterVersion *int64
	statementsHash  *string
	downChecksum    *string
	name            string
	checksum        string
	durationMs      int64
	dirty           bool
	rollingBack     bool
}

type seedProgressRow struct {
	checksum string
	last     int64
}

type historyFake struct {
	mu                sync.Mutex
	rows              map[int64]progressRow
	seedProgress      map[int64]seedProgressRow
	migrationProgress map[int64]seedProgressRow
	progressFailures  map[int64]error
	failures          map[string]error
	executed          []string
	transactions      int
	tableExists       bool
	lost              bool
	replacing         bool
	rollbackError     error
	loseConnectionOn  string
}

func newHistoryFake() *historyFake {
	return &historyFake{rows: map[int64]progressRow{}, failures: map[string]error{}}
}

type progressConnector struct{ store *historyFake }

type progressDriver struct{}

type progressConn struct{ store *historyFake }

type progressTx struct{ store *historyFake }

type progressRows struct {
	columns []string
	values  [][]driver.Value
	cursor  int
}

func (store *historyFake) open() *sql.DB {
	return sql.OpenDB(progressConnector{store: store})
}

func (store *historyFake) createTable() {
	store.mu.Lock()
	defer store.mu.Unlock()
	store.tableExists = true
}

func (store *historyFake) setRow(version int64, row progressRow) {
	store.mu.Lock()
	defer store.mu.Unlock()
	store.rows[version] = row
}

func (store *historyFake) row(version int64) (progressRow, bool) {
	store.mu.Lock()
	defer store.mu.Unlock()
	row, exists := store.rows[version]
	return row, exists
}

func (store *historyFake) failOn(statement string, err error) {
	store.mu.Lock()
	defer store.mu.Unlock()
	store.failures[statement] = err
}

func (store *historyFake) failMigrationProgress(last int64, err error) {
	store.mu.Lock()
	defer store.mu.Unlock()
	if store.progressFailures == nil {
		store.progressFailures = make(map[int64]error)
	}
	store.progressFailures[last] = err
}

func (store *historyFake) loseConnectionAt(statement string) {
	store.mu.Lock()
	defer store.mu.Unlock()
	store.loseConnectionOn = statement
}

func (store *historyFake) emulateReplacingMergeTree() {
	store.mu.Lock()
	defer store.mu.Unlock()
	store.replacing = true
}

func (store *historyFake) failRollbacks(err error) {
	store.mu.Lock()
	defer store.mu.Unlock()
	store.rollbackError = err
}

func (store *historyFake) ran(prefix string) bool {
	store.mu.Lock()
	defer store.mu.Unlock()
	return slices.ContainsFunc(store.executed, func(statement string) bool { return strings.HasPrefix(statement, prefix) })
}

func (store *historyFake) reconnect() {
	store.mu.Lock()
	defer store.mu.Unlock()
	store.lost = false
	store.loseConnectionOn = ""
}

func (store *historyFake) userStatements() []string {
	store.mu.Lock()
	defer store.mu.Unlock()
	var statements []string
	for _, statement := range store.executed {
		if strings.HasPrefix(statement, "STMT") || strings.HasPrefix(statement, "CREATE INDEX") || strings.HasPrefix(statement, "CREATE MATERIALIZED") {
			statements = append(statements, statement)
		}
	}
	return statements
}

func (store *historyFake) executedStatements() []string {
	store.mu.Lock()
	defer store.mu.Unlock()
	return append([]string(nil), store.executed...)
}

func (store *historyFake) resetExecuted() {
	store.mu.Lock()
	defer store.mu.Unlock()
	store.executed = nil
}

func (store *historyFake) transactionCount() int {
	store.mu.Lock()
	defer store.mu.Unlock()
	return store.transactions
}

func (store *historyFake) exec(query string, arguments []driver.NamedValue) (driver.Result, error) {
	store.mu.Lock()
	defer store.mu.Unlock()
	if store.lost {
		return nil, errConnectionLost
	}
	store.executed = append(store.executed, query)
	if query == store.loseConnectionOn {
		store.lost = true
		return nil, errConnectionLost
	}
	if err, failing := store.failures[query]; failing {
		delete(store.failures, query)
		return nil, err
	}
	switch {
	case strings.HasPrefix(query, "INSERT INTO sgl_seeds_progress"):
		if store.seedProgress == nil {
			store.seedProgress = make(map[int64]seedProgressRow)
		}
		store.seedProgress[valueInt64(arguments, 0)] = seedProgressRow{checksum: valueString(arguments, 1), last: valueInt64(arguments, 2)}
	case strings.HasPrefix(query, "SET "):
	case strings.HasPrefix(query, "TRUNCATE TABLE sgl_seeds_progress"):
		store.seedProgress = nil
	case strings.HasPrefix(query, "INSERT INTO sgl_migrations_progress"):
		if err, failing := store.progressFailures[valueInt64(arguments, 2)]; failing {
			delete(store.progressFailures, valueInt64(arguments, 2))
			return nil, err
		}
		if store.migrationProgress == nil {
			store.migrationProgress = make(map[int64]seedProgressRow)
		}
		store.migrationProgress[valueInt64(arguments, 0)] = seedProgressRow{checksum: valueString(arguments, 1), last: valueInt64(arguments, 2)}
	case strings.HasPrefix(query, "CREATE TABLE IF NOT EXISTS sgl_migrations_progress"):
	case strings.HasPrefix(query, "CREATE TABLE IF NOT EXISTS sgl_migrations"):
		store.tableExists = true
	case strings.HasPrefix(query, "INSERT INTO sgl_migrations"):
		return store.insert(arguments)
	case strings.HasPrefix(query, "UPDATE sgl_migrations SET last_statement"):
		return store.updateProgress(arguments)
	case strings.HasPrefix(query, "UPDATE sgl_migrations SET dirty = TRUE"):
		return store.markRollingBack(arguments)
	case strings.HasPrefix(query, "UPDATE sgl_migrations SET dirty"):
		row := store.rows[valueInt64(arguments, 2)]
		row.dirty = valueBool(arguments, 0)
		store.rows[valueInt64(arguments, 2)] = row
	case strings.HasPrefix(query, "UPDATE sgl_migrations SET name"):
		return store.rewrite(arguments)
	case strings.HasPrefix(query, "DELETE FROM sgl_migrations"), strings.HasPrefix(query, "ALTER TABLE sgl_migrations DELETE"):
		delete(store.rows, valueInt64(arguments, 0))
	}
	return driver.RowsAffected(1), nil
}

func (store *historyFake) insert(arguments []driver.NamedValue) (driver.Result, error) {
	version := valueInt64(arguments, 0)
	var appliedAt time.Time
	if value, isTime := arguments[3].Value.(time.Time); isTime {
		appliedAt = value
	}
	if existing, exists := store.rows[version]; exists {
		if !store.replacing {
			return nil, errors.New("UNIQUE constraint failed: sgl_migrations.version")
		}
		if appliedAt.Before(existing.appliedAt) {
			return driver.RowsAffected(1), nil
		}
	}
	store.rows[version] = progressRow{
		appliedAt:       appliedAt,
		name:            valueString(arguments, 1),
		checksum:        valueString(arguments, 2),
		durationMs:      valueInt64(arguments, 4),
		downChecksum:    valueOptionalString(arguments, 5),
		lastStatement:   valueOptionalInt64(arguments, 6),
		dirty:           valueBool(arguments, 7),
		splitterVersion: valueOptionalInt64(arguments, 8),
		statementsHash:  valueOptionalString(arguments, 9),
	}
	return driver.RowsAffected(1), nil
}

func (store *historyFake) markRollingBack(arguments []driver.NamedValue) (driver.Result, error) {
	version := valueInt64(arguments, 0)
	row, exists := store.rows[version]
	if !exists {
		return driver.RowsAffected(0), nil
	}
	row.dirty = true
	row.rollingBack = true
	row.lastStatement = new(int64(-1))
	row.statementsHash = nil
	store.rows[version] = row
	return driver.RowsAffected(1), nil
}

func (store *historyFake) rewrite(arguments []driver.NamedValue) (driver.Result, error) {
	version := valueInt64(arguments, 7)
	row, exists := store.rows[version]
	if !exists {
		return driver.RowsAffected(0), nil
	}
	row.name = valueString(arguments, 0)
	row.checksum = valueString(arguments, 1)
	row.downChecksum = valueOptionalString(arguments, 2)
	row.dirty = valueBool(arguments, 3)
	row.lastStatement = valueOptionalInt64(arguments, 4)
	row.splitterVersion = valueOptionalInt64(arguments, 5)
	row.statementsHash = valueOptionalString(arguments, 6)
	row.rollingBack = false
	store.rows[version] = row
	return driver.RowsAffected(1), nil
}

func (store *historyFake) updateProgress(arguments []driver.NamedValue) (driver.Result, error) {
	version := valueInt64(arguments, 3)
	row, exists := store.rows[version]
	if !exists {
		return driver.RowsAffected(0), nil
	}
	row.lastStatement = valueOptionalInt64(arguments, 0)
	row.splitterVersion = valueOptionalInt64(arguments, 1)
	row.statementsHash = valueOptionalString(arguments, 2)
	store.rows[version] = row
	return driver.RowsAffected(1), nil
}

func (store *historyFake) query(query string, arguments []driver.NamedValue) (driver.Rows, error) {
	store.mu.Lock()
	defer store.mu.Unlock()
	if store.lost {
		return nil, errConnectionLost
	}
	store.executed = append(store.executed, query)
	switch {
	case strings.HasPrefix(query, "SELECT checksum, last_statement FROM sgl_seeds_progress"):
		row, found := store.seedProgress[valueInt64(arguments, 0)]
		if !found {
			return &progressRows{columns: []string{"checksum", "last_statement"}}, nil
		}
		return &progressRows{columns: []string{"checksum", "last_statement"}, values: [][]driver.Value{{row.checksum, row.last}}}, nil
	case strings.HasPrefix(query, "SELECT checksum, last_statement FROM sgl_migrations_progress"):
		row, found := store.migrationProgress[valueInt64(arguments, 0)]
		if !found {
			return &progressRows{columns: []string{"checksum", "last_statement"}}, nil
		}
		return &progressRows{columns: []string{"checksum", "last_statement"}, values: [][]driver.Value{{row.checksum, row.last}}}, nil
	case query == MySQL().engine.currentSchemaSQL:
		return &progressRows{columns: []string{"database"}, values: [][]driver.Value{{nil}}}, nil
	case strings.Contains(query, "sqlite_master"), strings.Contains(query, "information_schema.tables"):
		exists := int64(0)
		if store.tableExists {
			exists = 1
		}
		return &progressRows{columns: []string{"count"}, values: [][]driver.Value{{exists}}}, nil
	case !store.tableExists:
		return nil, errors.New("no such table: sgl_migrations")
	case strings.HasSuffix(query, "WHERE 1 = 0"):
		return &progressRows{columns: []string{"1"}}, nil
	case strings.HasPrefix(query, "SELECT count(*) FROM sgl_migrations"):
		count := int64(0)
		if _, exists := store.rows[valueInt64(arguments, 0)]; exists {
			count = 1
		}
		return &progressRows{columns: []string{"count"}, values: [][]driver.Value{{count}}}, nil
	case strings.HasPrefix(query, "SELECT version, name"):
		return store.historyRows(query)
	case strings.HasPrefix(query, "SELECT applied_at, duration_ms FROM sgl_migrations"):
		row := store.rows[valueInt64(arguments, 0)]
		var appliedAt driver.Value = row.appliedAt
		if row.rawAppliedAt != nil {
			appliedAt = row.rawAppliedAt
		}
		return &progressRows{columns: []string{"applied_at", "duration_ms"}, values: [][]driver.Value{{appliedAt, row.durationMs}}}, nil
	}
	return nil, fmt.Errorf("historyFake: unhandled query %q", query)
}

func (store *historyFake) historyRows(query string) (driver.Rows, error) {
	rows := &progressRows{columns: historyColumns}
	for _, version := range slices.Sorted(maps.Keys(store.rows)) {
		row := store.rows[version]
		values := []driver.Value{
			version, row.name, row.checksum, time.Unix(0, 0).UTC(), int64(1), optionalValue(row.downChecksum), optionalValue(row.lastStatement), row.dirty,
			optionalValue(row.splitterVersion), optionalValue(row.statementsHash), row.rollingBack,
		}
		rows.values = append(rows.values, values)
	}
	return rows, nil
}

func (connector progressConnector) Connect(context.Context) (driver.Conn, error) {
	return &progressConn{store: connector.store}, nil
}

func (progressConnector) Driver() driver.Driver { return progressDriver{} }

func (progressDriver) Open(string) (driver.Conn, error) {
	return nil, errors.New("progressDriver opens connections only through its connector")
}

func (*progressConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("progressConn does not prepare statements")
}

func (*progressConn) Close() error { return nil }

func (conn *progressConn) Begin() (driver.Tx, error) {
	return conn.BeginTx(context.Background(), driver.TxOptions{})
}

func (conn *progressConn) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	conn.store.mu.Lock()
	defer conn.store.mu.Unlock()
	conn.store.transactions++
	return progressTx{store: conn.store}, nil
}

func (conn *progressConn) ExecContext(_ context.Context, query string, arguments []driver.NamedValue) (driver.Result, error) {
	return conn.store.exec(query, arguments)
}

func (conn *progressConn) QueryContext(_ context.Context, query string, arguments []driver.NamedValue) (driver.Rows, error) {
	return conn.store.query(query, arguments)
}

func (progressTx) Commit() error { return nil }

func (tx progressTx) Rollback() error {
	tx.store.mu.Lock()
	defer tx.store.mu.Unlock()
	return tx.store.rollbackError
}

func (rows *progressRows) Columns() []string { return rows.columns }

func (*progressRows) Close() error { return nil }

func (rows *progressRows) Next(destination []driver.Value) error {
	if rows.cursor >= len(rows.values) {
		return io.EOF
	}
	copy(destination, rows.values[rows.cursor])
	rows.cursor++
	return nil
}

func optionalValue[T any](value *T) driver.Value {
	if value == nil {
		return nil
	}
	return *value
}

func valueInt64(arguments []driver.NamedValue, position int) int64 {
	if pointer := valueOptionalInt64(arguments, position); pointer != nil {
		return *pointer
	}
	return 0
}

func valueOptionalInt64(arguments []driver.NamedValue, position int) *int64 {
	if position >= len(arguments) {
		return nil
	}
	if value, ok := arguments[position].Value.(int64); ok {
		return &value
	}
	return nil
}

func valueString(arguments []driver.NamedValue, position int) string {
	if pointer := valueOptionalString(arguments, position); pointer != nil {
		return *pointer
	}
	return ""
}

func valueOptionalString(arguments []driver.NamedValue, position int) *string {
	if position >= len(arguments) {
		return nil
	}
	if value, ok := arguments[position].Value.(string); ok {
		return &value
	}
	return nil
}

func valueBool(arguments []driver.NamedValue, position int) bool {
	if position >= len(arguments) {
		return false
	}
	value, ok := arguments[position].Value.(bool)
	return ok && value
}
