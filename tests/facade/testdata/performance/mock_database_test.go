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
package store

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
)

var errMockUnsupported = errors.New("the mock driver does not support this call")

var mockResult driver.Result = driver.RowsAffected(0)

type mockConnector struct {
	table *mockTable
}

func (connector mockConnector) Connect(context.Context) (driver.Conn, error) {
	return &mockSQLConn{table: connector.table}, nil
}

func (mockConnector) Driver() driver.Driver {
	return mockDatabaseDriver{}
}

type mockDatabaseDriver struct{}

func (mockDatabaseDriver) Open(name string) (driver.Conn, error) {
	return nil, errMockUnsupported
}

type mockSQLConn struct {
	table *mockTable

	rows mockDatabaseRows
}

func (conn *mockSQLConn) QueryContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	columns, rows := conn.table.result(query)
	conn.rows = mockDatabaseRows{columns: columns, rows: rows}
	return &conn.rows, nil
}

func (*mockSQLConn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	return mockResult, nil
}

func (*mockSQLConn) CheckNamedValue(value *driver.NamedValue) error {
	return nil
}

func (*mockSQLConn) Prepare(query string) (driver.Stmt, error) {
	return mockStatement{}, nil
}

func (*mockSQLConn) PrepareContext(_ context.Context, query string) (driver.Stmt, error) {
	return mockStatement{}, nil
}

func (*mockSQLConn) Begin() (driver.Tx, error) {
	return mockTransaction{}, nil
}

func (*mockSQLConn) BeginTx(_ context.Context, options driver.TxOptions) (driver.Tx, error) {
	return mockTransaction{}, nil
}

func (*mockSQLConn) Close() error {
	return nil
}

type mockDatabaseRows struct {
	columns []string

	rows [][]any
}

func (rows *mockDatabaseRows) Columns() []string {
	return rows.columns
}

func (rows *mockDatabaseRows) Close() error {
	rows.rows = nil
	return nil
}

func (rows *mockDatabaseRows) Next(dest []driver.Value) error {
	if len(rows.rows) == 0 {
		return io.EOF
	}
	for index, value := range rows.rows[0] {
		dest[index] = value
	}
	rows.rows = rows.rows[1:]
	return nil
}

type mockStatement struct{}

func (mockStatement) Close() error {
	return nil
}

func (mockStatement) NumInput() int {
	return -1
}

func (mockStatement) Exec(args []driver.Value) (driver.Result, error) {
	return mockResult, nil
}

func (mockStatement) ExecContext(_ context.Context, args []driver.NamedValue) (driver.Result, error) {
	return mockResult, nil
}

func (mockStatement) Query(args []driver.Value) (driver.Rows, error) {
	return nil, errMockUnsupported
}

type mockTransaction struct{}

func (mockTransaction) Commit() error {
	return nil
}

func (mockTransaction) Rollback() error {
	return nil
}

func openMockDatabase(forms mockForms) *sql.DB {
	return sql.OpenDB(mockConnector{table: newMockTable(forms)})
}
