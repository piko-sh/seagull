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

package source

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const (
	staticQuery  = "SELECT id FROM boats WHERE id = #1"
	dynamicQuery = "SELECT id FROM boats WHERE name = #1"
)

var errFakePrepareRefused = errors.New("the fake database refused to prepare the statement")

type queryRunner interface {
	ExecContext(ctx context.Context, query string, arguments ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, arguments ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, arguments ...any) *sql.Row
}

type fakeDatabase struct {
	prepareHook  func(ctx context.Context, query string) error
	refusedQuery string
	events       []string
	mu           sync.Mutex
}

func (database *fakeDatabase) setRefusedQuery(query string) {
	database.mu.Lock()
	defer database.mu.Unlock()
	database.refusedQuery = query
}

func (database *fakeDatabase) isRefused(query string) bool {
	database.mu.Lock()
	defer database.mu.Unlock()
	return database.refusedQuery != "" && query == database.refusedQuery
}

func (database *fakeDatabase) setPrepareHook(hook func(ctx context.Context, query string) error) {
	database.mu.Lock()
	defer database.mu.Unlock()
	database.prepareHook = hook
}

func (database *fakeDatabase) hook() func(ctx context.Context, query string) error {
	database.mu.Lock()
	defer database.mu.Unlock()
	return database.prepareHook
}

func (database *fakeDatabase) record(format string, arguments ...any) {
	database.mu.Lock()
	defer database.mu.Unlock()
	database.events = append(database.events, fmt.Sprintf(format, arguments...))
}

func (database *fakeDatabase) recorded() []string {
	database.mu.Lock()
	defer database.mu.Unlock()
	return slices.Clone(database.events)
}

func (database *fakeDatabase) Connect(context.Context) (driver.Conn, error) {
	return &fakeConnection{database: database}, nil
}

func (database *fakeDatabase) Driver() driver.Driver {
	return fakeDriver{database: database}
}

type fakeDriver struct {
	database *fakeDatabase
}

func (fake fakeDriver) Open(string) (driver.Conn, error) {
	return &fakeConnection{database: fake.database}, nil
}

type fakeConnection struct {
	database *fakeDatabase
}

func (connection *fakeConnection) Prepare(query string) (driver.Stmt, error) {
	return connection.PrepareContext(context.Background(), query)
}

func (connection *fakeConnection) PrepareContext(ctx context.Context, query string) (driver.Stmt, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if hook := connection.database.hook(); hook != nil {
		if err := hook(ctx, query); err != nil {
			return nil, err
		}
	}
	if connection.database.isRefused(query) {
		return nil, errFakePrepareRefused
	}
	connection.database.record("prepare %s", query)
	return &fakeStatement{database: connection.database, query: query}, nil
}

func (*fakeConnection) Close() error {
	return nil
}

func (*fakeConnection) Begin() (driver.Tx, error) {
	return nil, errors.New("the fake database begins transactions through BeginTx")
}

func (connection *fakeConnection) BeginTx(_ context.Context, options driver.TxOptions) (driver.Tx, error) {
	connection.database.record("begin read-only=%t", options.ReadOnly)
	return fakeTransaction{database: connection.database}, nil
}

func (connection *fakeConnection) ExecContext(_ context.Context, query string, arguments []driver.NamedValue) (driver.Result, error) {
	connection.database.record("direct exec %s %v", query, namedValues(arguments))
	return driver.RowsAffected(1), nil
}

func (connection *fakeConnection) QueryContext(_ context.Context, query string, arguments []driver.NamedValue) (driver.Rows, error) {
	if connection.database.isRefused(query) {
		return nil, errFakePrepareRefused
	}
	connection.database.record("direct query %s %v", query, namedValues(arguments))
	return &fakeRows{}, nil
}

func (connection *fakeConnection) Ping(context.Context) error {
	connection.database.record("ping")
	return nil
}

type fakeStatement struct {
	database *fakeDatabase
	query    string
}

func (statement *fakeStatement) Close() error {
	statement.database.record("close %s", statement.query)
	return nil
}

func (*fakeStatement) NumInput() int {
	return -1
}

func (statement *fakeStatement) Exec(arguments []driver.Value) (driver.Result, error) {
	statement.database.record("statement exec %s %v", statement.query, arguments)
	return driver.RowsAffected(1), nil
}

func (statement *fakeStatement) Query(arguments []driver.Value) (driver.Rows, error) {
	statement.database.record("statement query %s %v", statement.query, arguments)
	return &fakeRows{}, nil
}

type fakeTransaction struct {
	database *fakeDatabase
}

func (transaction fakeTransaction) Commit() error {
	transaction.database.record("commit")
	return nil
}

func (transaction fakeTransaction) Rollback() error {
	transaction.database.record("rollback")
	return nil
}

type fakeRows struct {
	served bool
}

func (*fakeRows) Columns() []string {
	return []string{"id"}
}

func (*fakeRows) Close() error {
	return nil
}

func (rows *fakeRows) Next(destination []driver.Value) error {
	if rows.served {
		return io.EOF
	}
	rows.served = true
	destination[0] = int64(1)
	return nil
}

func namedValues(arguments []driver.NamedValue) []driver.Value {
	values := make([]driver.Value, 0, len(arguments))
	for _, argument := range arguments {
		values = append(values, argument.Value)
	}
	return values
}

func openFakeDatabase(t testing.TB, refusedQuery string) (*sql.DB, *fakeDatabase) {
	t.Helper()
	fake := &fakeDatabase{refusedQuery: refusedQuery}
	database := sql.OpenDB(fake)
	database.SetMaxOpenConns(1)
	t.Cleanup(func() {
		require.NoError(t, database.Close())
	})
	return database, fake
}

func prepareStatically(t *testing.T, database *sql.DB, queries ...string) *PreparedDBTX {
	t.Helper()
	statements := make(map[string]*sql.Stmt, len(queries))
	for _, query := range queries {
		statement, err := database.PrepareContext(t.Context(), query)
		require.NoError(t, err)
		statements[query] = statement
	}
	return &PreparedDBTX{db: database, stmts: statements}
}

func countEvents(t *testing.T, fake *fakeDatabase, wanted ...string) []int {
	t.Helper()
	counts := make([]int, len(wanted))
	for _, event := range fake.recorded() {
		for index, candidate := range wanted {
			if event == candidate {
				counts[index]++
			}
		}
	}
	return counts
}

func cachedStatement(prepared *PreparedDBTX, query string) *sql.Stmt {
	statement, _, _, _ := prepared.lookup(query)
	return statement
}

type waitingContext struct {
	context.Context
	waiting chan struct{}
	once    sync.Once
}

func (waiting *waitingContext) Done() <-chan struct{} {
	waiting.once.Do(func() { close(waiting.waiting) })
	return waiting.Context.Done()
}

func useStaticQueries(t *testing.T, queries ...string) {
	t.Helper()
	original, names := sglStaticQueries, sglStatementNames
	t.Cleanup(func() {
		sglStaticQueries, sglStatementNames = original, names
	})
	sglStaticQueries = make([]sglStaticQuery, len(queries))
	for index, query := range queries {
		sglStaticQueries[index] = sglStaticQuery{name: fmt.Sprintf("Query%d", index), sql: query}
	}
	sglStatementNames = sync.OnceValue(sglNameStatements)
}

func runEveryRoute(t *testing.T, runner queryRunner, query string) {
	t.Helper()
	ctx := t.Context()

	result, err := runner.ExecContext(ctx, query, 7)
	require.NoError(t, err)
	affected, err := result.RowsAffected()
	require.NoError(t, err)
	require.Equal(t, int64(1), affected)

	rows, err := runner.QueryContext(ctx, query, 8)
	require.NoError(t, err)
	require.True(t, rows.Next())
	require.NoError(t, rows.Close())

	var id int64
	require.NoError(t, runner.QueryRowContext(ctx, query, 9).Scan(&id))
	require.Equal(t, int64(1), id)
}

func TestPrepareWithNoStaticQueriesPreparesNothing(t *testing.T) {
	t.Parallel()

	database, fake := openFakeDatabase(t, "")

	prepared, err := Prepare(t.Context(), database)
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, prepared.Close())
	})

	require.Same(t, database, prepared.UnderlyingDB())
	require.Empty(t, fake.recorded())
}

func TestPreparePreparesEveryStaticQueryOnce(t *testing.T) {
	useStaticQueries(t, staticQuery, "DELETE FROM boats WHERE id = #1")
	database, fake := openFakeDatabase(t, "")

	prepared, err := Prepare(t.Context(), database)
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, prepared.Close())
	})
	runEveryRoute(t, prepared, staticQuery)

	require.Equal(t, []string{
		"prepare " + staticQuery,
		"prepare DELETE FROM boats WHERE id = #1",
		"statement exec " + staticQuery + " [7]",
		"statement query " + staticQuery + " [8]",
		"statement query " + staticQuery + " [9]",
	}, fake.recorded())
}

func TestPrepareClosesThePreparedStatementsWhenAStaticQueryFailsToPrepare(t *testing.T) {
	useStaticQueries(t, staticQuery, "SELECT broken")
	database, fake := openFakeDatabase(t, "SELECT broken")

	prepared, err := Prepare(t.Context(), database)

	require.ErrorIs(t, err, errFakePrepareRefused)
	require.ErrorContains(t, err, "preparing the statement of query Query")
	require.Nil(t, prepared)
	require.Equal(t, []string{"prepare " + staticQuery, "close " + staticQuery}, fake.recorded())
}

func TestPrepareClosesEveryStatementPreparedBeforeTheOneThatFails(t *testing.T) {
	testCases := []struct {
		name    string
		queries []string
		closed  []string
		failing string
	}{
		{name: "the first query fails", queries: []string{"SELECT broken", staticQuery}, closed: nil, failing: "Query0"},
		{
			name:    "a later query fails",
			queries: []string{staticQuery, "DELETE FROM boats WHERE id = #1", "SELECT broken"},
			closed:  []string{"close " + staticQuery, "close DELETE FROM boats WHERE id = #1"},
			failing: "Query2",
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			useStaticQueries(t, testCase.queries...)
			database, fake := openFakeDatabase(t, "SELECT broken")

			prepared, err := Prepare(t.Context(), database)

			require.Nil(t, prepared)
			require.ErrorIs(t, err, errFakePrepareRefused)
			require.EqualError(t, err, "preparing the statement of query "+testCase.failing+": "+errFakePrepareRefused.Error(),
				"the error names the query whose statement failed")
			var closed []string
			for _, event := range fake.recorded() {
				if strings.HasPrefix(event, "close ") {
					closed = append(closed, event)
				}
			}
			require.ElementsMatch(t, testCase.closed, closed)
		})
	}
}

func TestPreparedDBTXCloseClosesEveryCachedStatementOnce(t *testing.T) {
	t.Parallel()

	database, fake := openFakeDatabase(t, "")
	prepared := prepareStatically(t, database, staticQuery, "DELETE FROM boats WHERE id = #1")

	require.NoError(t, prepared.Close())
	require.NoError(t, prepared.Close(), "a second close finds nothing left to close")

	require.ElementsMatch(t, []string{
		"prepare " + staticQuery, "prepare DELETE FROM boats WHERE id = #1",
		"close " + staticQuery, "close DELETE FROM boats WHERE id = #1",
	}, fake.recorded())
}

func TestPreparedDBTXRunsAStaticQueryThroughItsCachedStatement(t *testing.T) {
	t.Parallel()

	database, fake := openFakeDatabase(t, "")
	prepared := prepareStatically(t, database, staticQuery)

	runEveryRoute(t, prepared, staticQuery)

	require.Equal(t, []string{
		"prepare " + staticQuery,
		"statement exec " + staticQuery + " [7]",
		"statement query " + staticQuery + " [8]",
		"statement query " + staticQuery + " [9]",
	}, fake.recorded())
}

func TestPreparedDBTXRunsAnyOtherQueryDirectlyOnTheDatabase(t *testing.T) {
	t.Parallel()

	database, fake := openFakeDatabase(t, "")
	prepared := prepareStatically(t, database, staticQuery)

	runEveryRoute(t, prepared, dynamicQuery)

	require.Equal(t, []string{
		"prepare " + staticQuery,
		"direct exec " + dynamicQuery + " [7]",
		"direct query " + dynamicQuery + " [8]",
		"direct query " + dynamicQuery + " [9]",
	}, fake.recorded())
}

func TestPreparedDBTXRoutesQueriesInsideATransactionTheSameWay(t *testing.T) {
	t.Parallel()

	database, fake := openFakeDatabase(t, "")
	prepared := prepareStatically(t, database, staticQuery)

	transaction, err := prepared.BeginTx(t.Context(), nil)
	require.NoError(t, err)
	bound, ok := prepared.WrapDBTX(transaction).(*preparedTx)
	require.True(t, ok)
	runEveryRoute(t, bound, staticQuery)
	runEveryRoute(t, bound, dynamicQuery)
	require.NoError(t, transaction.Commit())

	require.Equal(t, []string{
		"prepare " + staticQuery,
		"begin read-only=false",
		"statement exec " + staticQuery + " [7]",
		"statement query " + staticQuery + " [8]",
		"statement query " + staticQuery + " [9]",
		"direct exec " + dynamicQuery + " [7]",
		"direct query " + dynamicQuery + " [8]",
		"direct query " + dynamicQuery + " [9]",
		"commit",
	}, fake.recorded())
}

func TestPreparedDBTXWrapDBTXLeavesAnythingButATransactionAsItIs(t *testing.T) {
	t.Parallel()

	database, _ := openFakeDatabase(t, "")
	prepared := prepareStatically(t, database)

	wrappedDatabase, ok := prepared.WrapDBTX(database).(*sql.DB)
	require.True(t, ok)
	require.Same(t, database, wrappedDatabase)

	wrappedPrepared, ok := prepared.WrapDBTX(prepared).(*PreparedDBTX)
	require.True(t, ok)
	require.Same(t, prepared, wrappedPrepared)

	require.Nil(t, prepared.WrapDBTX(nil))
}

func TestPreparedDBTXBeginTxPassesItsOptionsToTheDatabase(t *testing.T) {
	t.Parallel()

	database, fake := openFakeDatabase(t, "")
	prepared := prepareStatically(t, database)

	transaction, err := prepared.BeginTx(t.Context(), &sql.TxOptions{ReadOnly: true})
	require.NoError(t, err)
	require.NoError(t, transaction.Rollback())

	require.Equal(t, []string{"begin read-only=true", "rollback"}, fake.recorded())
}

func TestPreparedDBTXPingContextPingsTheDatabase(t *testing.T) {
	t.Parallel()

	database, fake := openFakeDatabase(t, "")
	prepared := prepareStatically(t, database)

	require.NoError(t, prepared.PingContext(t.Context()))

	require.Equal(t, []string{"ping"}, fake.recorded())
}

func TestPreparedDBTXCloseClosesItsStatementsAndFailsLaterCalls(t *testing.T) {
	t.Parallel()

	database, fake := openFakeDatabase(t, "")
	prepared := prepareStatically(t, database, staticQuery)

	require.NoError(t, prepared.Close())
	for _, query := range []string{staticQuery, dynamicQuery} {
		_, err := prepared.ExecContext(t.Context(), query, 7)
		require.ErrorIs(t, err, ErrSglPreparedClosed)
		_, err = prepared.QueryContext(t.Context(), query, 7)
		require.ErrorIs(t, err, ErrSglPreparedClosed)
		require.ErrorIs(t, prepared.QueryRowContext(t.Context(), query, 7).Err(), ErrSglPreparedClosed)
	}
	require.NoError(t, prepared.Close())

	require.Equal(t, []string{"prepare " + staticQuery, "close " + staticQuery}, fake.recorded())
}

func TestPreparedTransactionPreservesDoneErrorsAfterWarmCalls(t *testing.T) {
	for _, commit := range []bool{false, true} {
		database, _ := openFakeDatabase(t, "")
		prepared := prepareStatically(t, database, staticQuery)
		transaction, err := prepared.BeginTx(t.Context(), nil)
		require.NoError(t, err)
		bound, ok := prepared.WrapDBTX(transaction).(*preparedTx)
		require.True(t, ok)
		runEveryRoute(t, bound, staticQuery)
		if commit {
			require.NoError(t, transaction.Commit())
		} else {
			require.NoError(t, transaction.Rollback())
		}
		_, err = bound.ExecContext(t.Context(), staticQuery)
		require.ErrorIs(t, err, sql.ErrTxDone)
		_, err = bound.QueryContext(t.Context(), staticQuery)
		require.ErrorIs(t, err, sql.ErrTxDone)
		require.ErrorIs(t, bound.QueryRowContext(t.Context(), staticQuery).Err(), sql.ErrTxDone)
	}
}

func TestPreparedTransactionBindsEachStatementOnce(t *testing.T) {
	t.Parallel()

	database, _ := openFakeDatabase(t, "")
	prepared := prepareStatically(t, database, staticQuery)
	transaction, err := prepared.BeginTx(t.Context(), nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = transaction.Rollback() })
	bound, ok := prepared.WrapDBTX(transaction).(*preparedTx)
	require.True(t, ok)
	runEveryRoute(t, bound, staticQuery)
	runEveryRoute(t, bound, staticQuery)
	require.Nil(t, bound.statements, "a short transaction needs no map")
	require.NotNil(t, bound.inline[0].bound)
	require.Nil(t, bound.inline[1].bound)
}

func BenchmarkPreparedTransactionExec(b *testing.B) {
	database, _ := openFakeDatabase(b, "")
	prepared, err := Prepare(b.Context(), database)
	require.NoError(b, err)
	prepared.stmts[staticQuery], err = database.PrepareContext(b.Context(), staticQuery)
	require.NoError(b, err)
	transaction, err := prepared.BeginTx(b.Context(), nil)
	require.NoError(b, err)
	b.Cleanup(func() { _ = transaction.Rollback() })
	bound, ok := prepared.WrapDBTX(transaction).(*preparedTx)
	require.True(b, ok)
	b.ReportAllocs()
	for b.Loop() {
		if _, err := bound.ExecContext(b.Context(), staticQuery, 7); err != nil {
			b.Fatal(err)
		}
	}
}

func TestPrepareLazyWithNoStaticQueriesPreparesNothing(t *testing.T) {
	database, fake := openFakeDatabase(t, "")

	prepared := PrepareLazy(database)
	t.Cleanup(func() {
		require.NoError(t, prepared.Close())
	})

	require.Same(t, database, prepared.UnderlyingDB())
	require.Empty(t, fake.recorded())
	runEveryRoute(t, prepared, dynamicQuery)
	require.Equal(t, []string{
		"direct exec " + dynamicQuery + " [7]",
		"direct query " + dynamicQuery + " [8]",
		"direct query " + dynamicQuery + " [9]",
	}, fake.recorded())
}

func TestPrepareLazyDefersPreparationUntilFirstExecutionAndSkipsDynamicQueries(t *testing.T) {
	const unusedStaticQuery = "SELECT id FROM optional_tier WHERE id = #1"
	useStaticQueries(t, staticQuery, unusedStaticQuery)
	database, fake := openFakeDatabase(t, "")

	prepared := PrepareLazy(database)
	require.Empty(t, fake.recorded(), "PrepareLazy must not prepare queries upfront")

	runEveryRoute(t, prepared, staticQuery)
	runEveryRoute(t, prepared, dynamicQuery)
	require.NoError(t, prepared.Close())

	require.Equal(t, []string{
		"prepare " + staticQuery,
		"statement exec " + staticQuery + " [7]",
		"statement query " + staticQuery + " [8]",
		"statement query " + staticQuery + " [9]",
		"direct exec " + dynamicQuery + " [7]",
		"direct query " + dynamicQuery + " [8]",
		"direct query " + dynamicQuery + " [9]",
		"close " + staticQuery,
	}, fake.recorded())
}

func TestPrepareLazyRetriesAfterPrepareErrorOnceSchemaIsAvailable(t *testing.T) {
	const optionalQuery = "SELECT id FROM optional_tier WHERE id = #1"
	useStaticQueries(t, staticQuery, optionalQuery)
	database, fake := openFakeDatabase(t, optionalQuery)

	prepared := PrepareLazy(database)
	t.Cleanup(func() {
		require.NoError(t, prepared.Close())
	})

	runEveryRoute(t, prepared, staticQuery)

	_, err := prepared.ExecContext(t.Context(), optionalQuery, 1)
	require.ErrorIs(t, err, errFakePrepareRefused)
	rows, err := prepared.QueryContext(t.Context(), optionalQuery, 2)
	require.Nil(t, rows)
	require.ErrorIs(t, err, errFakePrepareRefused)
	var id int64
	require.ErrorIs(t, prepared.QueryRowContext(t.Context(), optionalQuery, 3).Scan(&id), errFakePrepareRefused)

	fake.setRefusedQuery("")
	runEveryRoute(t, prepared, optionalQuery)
	require.NoError(t, prepared.Close())

	require.ElementsMatch(t, []string{
		"prepare " + staticQuery,
		"statement exec " + staticQuery + " [7]",
		"statement query " + staticQuery + " [8]",
		"statement query " + staticQuery + " [9]",
		"prepare " + optionalQuery,
		"statement exec " + optionalQuery + " [7]",
		"statement query " + optionalQuery + " [8]",
		"statement query " + optionalQuery + " [9]",
		"close " + staticQuery,
		"close " + optionalQuery,
	}, fake.recorded())
}

func TestPrepareLazyDeduplicatesConcurrentFirstCallers(t *testing.T) {
	t.Run("single connection prepares and closes once across concurrent callers", func(t *testing.T) {
		useStaticQueries(t, staticQuery)
		database, fake := openFakeDatabase(t, "")

		var prepareCalls atomic.Int32
		started := make(chan struct{})
		release := make(chan struct{})
		var signalOnce sync.Once
		fake.setPrepareHook(func(context.Context, string) error {
			prepareCalls.Add(1)
			signalOnce.Do(func() { close(started) })
			<-release
			return nil
		})

		prepared := PrepareLazy(database)
		const workers = 16
		errs := make(chan error, workers)
		var wg sync.WaitGroup
		for worker := range workers {
			wg.Go(func() {
				switch worker % 3 {
				case 0:
					_, err := prepared.ExecContext(t.Context(), staticQuery, worker)
					errs <- err
				case 1:
					rows, err := prepared.QueryContext(t.Context(), staticQuery, worker)
					if err != nil {
						errs <- err
						return
					}
					errs <- rows.Close()
				default:
					var id int64
					errs <- prepared.QueryRowContext(t.Context(), staticQuery, worker).Scan(&id)
				}
			})
		}

		<-started
		require.Equal(t, int32(1), prepareCalls.Load(), "only one leader prepares while others wait")
		close(release)
		wg.Wait()
		close(errs)

		for err := range errs {
			require.NoError(t, err)
		}
		require.Equal(t, int32(1), prepareCalls.Load(), "concurrent first callers must share a single prepare")
		require.NoError(t, prepared.Close())
		require.Equal(t, []int{1, 1}, countEvents(t, fake, "prepare "+staticQuery, "close "+staticQuery))
	})

	t.Run("multi connection pool shares one cached statement and leaks none", func(t *testing.T) {
		useStaticQueries(t, staticQuery)
		database, fake := openFakeDatabase(t, "")
		database.SetMaxOpenConns(8)

		started := make(chan struct{})
		release := make(chan struct{})
		var signalOnce sync.Once
		var duringFirstPrepare atomic.Int32
		fake.setPrepareHook(func(context.Context, string) error {
			duringFirstPrepare.Add(1)
			signalOnce.Do(func() { close(started) })
			<-release
			return nil
		})

		prepared := PrepareLazy(database)
		const workers = 16
		errs := make(chan error, workers)
		var wg sync.WaitGroup
		for worker := range workers {
			wg.Go(func() {
				_, err := prepared.ExecContext(t.Context(), staticQuery, worker)
				errs <- err
			})
		}

		<-started
		require.Equal(t, int32(1), duringFirstPrepare.Load(), "only one leader calls db.PrepareContext")
		close(release)
		wg.Wait()
		close(errs)

		for err := range errs {
			require.NoError(t, err)
		}
		require.NoError(t, prepared.Close())
		counts := countEvents(t, fake, "prepare "+staticQuery, "close "+staticQuery)
		require.Equal(t, counts[0], counts[1], "every prepared driver statement must be closed")
	})
}

func TestPrepareLazyWaiterRetriesWhenTheLeadersCallerGoesAway(t *testing.T) {
	errDriverCancelled := errors.New("canceling statement due to user request")
	testCases := []struct {
		leaderErr error
		name      string
	}{
		{name: "the driver reports the context's error", leaderErr: nil},
		{name: "the driver reports its own error", leaderErr: errDriverCancelled},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			useStaticQueries(t, staticQuery)
			database, fake := openFakeDatabase(t, "")
			database.SetMaxOpenConns(4)

			var calls atomic.Int32
			leaderStarted := make(chan struct{})
			fake.setPrepareHook(func(ctx context.Context, _ string) error {
				if calls.Add(1) == 1 {
					close(leaderStarted)
					<-ctx.Done()
					if testCase.leaderErr != nil {
						return testCase.leaderErr
					}
					return ctx.Err()
				}
				return nil
			})

			prepared := PrepareLazy(database)
			t.Cleanup(func() { require.NoError(t, prepared.Close()) })

			leaderCtx, cancelLeader := context.WithCancel(t.Context())
			defer cancelLeader()
			waiterCtx := &waitingContext{Context: t.Context(), waiting: make(chan struct{}), once: sync.Once{}}

			leaderErr := make(chan error, 1)
			waiterErr := make(chan error, 1)
			var wg sync.WaitGroup
			wg.Go(func() {
				_, err := prepared.ExecContext(leaderCtx, staticQuery, 1)
				leaderErr <- err
			})
			<-leaderStarted
			wg.Go(func() {
				_, err := prepared.ExecContext(waiterCtx, staticQuery, 2)
				waiterErr <- err
			})
			<-waiterCtx.waiting
			cancelLeader()
			wg.Wait()

			err := <-leaderErr
			require.Error(t, err)
			require.Contains(t, err.Error(), "preparing the statement of query Query0")
			require.NoError(t, <-waiterErr)
			require.Equal(t, int32(2), calls.Load(), "the waiter prepares once the leader gives up")
			require.NotNil(t, cachedStatement(prepared, staticQuery))
		})
	}
}

func TestPrepareLazyCancelledWaiterStopsWaitingWithoutCancellingTheLeader(t *testing.T) {
	useStaticQueries(t, staticQuery)
	database, fake := openFakeDatabase(t, "")
	database.SetMaxOpenConns(4)

	leaderStarted := make(chan struct{})
	releaseLeader := make(chan struct{})
	fake.setPrepareHook(func(context.Context, string) error {
		close(leaderStarted)
		<-releaseLeader
		return nil
	})

	prepared := PrepareLazy(database)
	t.Cleanup(func() { require.NoError(t, prepared.Close()) })

	leaderErr := make(chan error, 1)
	var wg sync.WaitGroup
	wg.Go(func() {
		_, err := prepared.ExecContext(t.Context(), staticQuery, 1)
		leaderErr <- err
	})
	<-leaderStarted

	waiterCtx, cancelWaiter := context.WithCancel(t.Context())
	cancelWaiter()
	_, err := prepared.ExecContext(waiterCtx, staticQuery, 2)
	require.ErrorIs(t, err, context.Canceled)

	close(releaseLeader)
	wg.Wait()
	require.NoError(t, <-leaderErr)
	require.NotNil(t, cachedStatement(prepared, staticQuery))
}

func TestPrepareLazyNamesTheQueryWhoseStatementFailedToPrepare(t *testing.T) {
	useStaticQueries(t, staticQuery)
	database, fake := openFakeDatabase(t, staticQuery)

	prepared := PrepareLazy(database)
	t.Cleanup(func() { require.NoError(t, prepared.Close()) })

	_, err := prepared.ExecContext(t.Context(), staticQuery, 1)
	require.ErrorIs(t, err, errFakePrepareRefused)
	require.Contains(t, err.Error(), "preparing the statement of query Query0")

	var id int64
	require.ErrorIs(t, prepared.QueryRowContext(t.Context(), staticQuery, 2).Scan(&id), errFakePrepareRefused)
	require.Equal(t, []int{0}, countEvents(t, fake, "prepare "+staticQuery))
}

func TestPrepareLazyCloseConcurrentWithInFlightPrepareLeaksNoStatement(t *testing.T) {
	useStaticQueries(t, staticQuery)
	database, fake := openFakeDatabase(t, "")
	database.SetMaxOpenConns(4)

	started := make(chan struct{})
	release := make(chan struct{})
	fake.setPrepareHook(func(context.Context, string) error {
		close(started)
		<-release
		return nil
	})

	prepared := PrepareLazy(database)
	execErr := make(chan error, 1)
	var wg sync.WaitGroup
	wg.Go(func() {
		_, err := prepared.ExecContext(t.Context(), staticQuery, 7)
		execErr <- err
	})

	<-started
	require.NoError(t, prepared.Close())
	close(release)
	wg.Wait()

	require.ErrorIs(t, <-execErr, ErrSglPreparedClosed)
	require.Nil(t, cachedStatement(prepared, staticQuery))
	require.Equal(t, []string{"prepare " + staticQuery, "close " + staticQuery}, fake.recorded())
}

func TestPrepareLazyCloseIsIdempotentAndRefusesFurtherLazyPrepares(t *testing.T) {
	const (
		secondStatic = "DELETE FROM boats WHERE id = #1"
		thirdStatic  = "UPDATE boats SET id = #1"
	)
	useStaticQueries(t, staticQuery, secondStatic, thirdStatic)
	database, fake := openFakeDatabase(t, "")

	prepared := PrepareLazy(database)
	_, err := prepared.ExecContext(t.Context(), staticQuery, 1)
	require.NoError(t, err)
	_, err = prepared.ExecContext(t.Context(), secondStatic, 2)
	require.NoError(t, err)

	require.NoError(t, prepared.Close())
	require.NoError(t, prepared.Close(), "a second close must be idempotent")

	for _, query := range []string{staticQuery, thirdStatic} {
		_, err = prepared.ExecContext(t.Context(), query, 3)
		require.ErrorIs(t, err, ErrSglPreparedClosed)
	}

	var prepareEvents, closeEvents []string
	for _, event := range fake.recorded() {
		if strings.HasPrefix(event, "prepare ") {
			prepareEvents = append(prepareEvents, event)
		}
		if strings.HasPrefix(event, "close ") {
			closeEvents = append(closeEvents, event)
		}
	}
	require.ElementsMatch(t, []string{"prepare " + staticQuery, "prepare " + secondStatic}, prepareEvents)
	require.ElementsMatch(t, []string{"close " + staticQuery, "close " + secondStatic}, closeEvents)
}

func TestPreparedDBTXCloseJoinsTheErrorsOfEveryStatementItCloses(t *testing.T) {
	const secondStatic = "DELETE FROM boats WHERE id = #1"
	database, _ := openFakeDatabase(t, "")

	transaction, err := database.BeginTx(t.Context(), nil)
	require.NoError(t, err)
	require.NoError(t, transaction.Rollback())
	realStmt, err := database.PrepareContext(t.Context(), staticQuery)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, realStmt.Close()) })
	stickyFirst := transaction.StmtContext(t.Context(), realStmt)
	stickySecond := transaction.StmtContext(t.Context(), realStmt)
	failing := &PreparedDBTX{
		db: database,
		stmts: map[string]*sql.Stmt{
			staticQuery:  stickyFirst,
			secondStatic: stickySecond,
		},
	}
	closeErr := failing.Close()
	require.ErrorIs(t, closeErr, sql.ErrTxDone)
	var joined interface{ Unwrap() []error }
	require.ErrorAs(t, closeErr, &joined)
	require.Len(t, joined.Unwrap(), 2)
	require.NoError(t, failing.Close(), "a second close after error must be idempotent")
}

func TestPrepareLazyRunsAColdQueryDirectlyInATransactionAndPreparesItInTheBackground(t *testing.T) {
	const coldStatic = "DELETE FROM boats WHERE id = #1"
	useStaticQueries(t, staticQuery, coldStatic)
	database, fake := openFakeDatabase(t, "")
	prepared := PrepareLazy(database)
	t.Cleanup(func() { require.NoError(t, prepared.Close()) })

	_, err := prepared.ExecContext(t.Context(), staticQuery, 1)
	require.NoError(t, err)

	transaction, err := prepared.BeginTx(t.Context(), nil)
	require.NoError(t, err)
	bound, ok := prepared.WrapDBTX(transaction).(*preparedTx)
	require.True(t, ok)

	runEveryRoute(t, bound, staticQuery)
	runEveryRoute(t, bound, coldStatic)
	runEveryRoute(t, bound, dynamicQuery)
	require.Nil(t, bound.statements, "a short transaction needs no map")
	require.NotNil(t, bound.inline[0].bound)
	require.Nil(t, bound.inline[1].bound)
	require.Contains(t, fake.recorded(), "direct exec "+coldStatic+" [7]", "a cold query runs directly on the transaction")
	require.NoError(t, transaction.Commit())

	require.Eventually(t, func() bool { return cachedStatement(prepared, coldStatic) != nil }, time.Second, time.Millisecond,
		"the background preparation fills the shared cache once the connection is free")

	for _, query := range []string{staticQuery, coldStatic} {
		_, err = bound.ExecContext(t.Context(), query)
		require.ErrorIs(t, err, sql.ErrTxDone)
		_, err = bound.QueryContext(t.Context(), query)
		require.ErrorIs(t, err, sql.ErrTxDone)
		require.ErrorIs(t, bound.QueryRowContext(t.Context(), query).Err(), sql.ErrTxDone)
	}

	require.NoError(t, prepared.Close())
	require.Equal(t, []int{1}, countEvents(t, fake, "prepare "+coldStatic), "the cold query is prepared once, in the background")
}

func TestPrepareLazyCloseCancelsABackgroundPreparationAndWaitsForIt(t *testing.T) {
	useStaticQueries(t, staticQuery)
	database, fake := openFakeDatabase(t, "")
	database.SetMaxOpenConns(4)

	started := make(chan struct{})
	var cause atomic.Value
	fake.setPrepareHook(func(ctx context.Context, _ string) error {
		close(started)
		<-ctx.Done()
		cause.Store(context.Cause(ctx))
		return ctx.Err()
	})
	prepared := PrepareLazy(database)

	transaction, err := prepared.BeginTx(t.Context(), nil)
	require.NoError(t, err)
	bound, ok := prepared.WrapDBTX(transaction).(*preparedTx)
	require.True(t, ok)
	_, err = bound.ExecContext(t.Context(), staticQuery, 1)
	require.NoError(t, err)
	<-started

	require.NoError(t, prepared.Close())
	require.ErrorIs(t, cause.Load().(error), ErrSglPreparedClosed)
	require.Nil(t, cachedStatement(prepared, staticQuery))
	require.Empty(t, prepared.inflight)
	require.NoError(t, transaction.Rollback())
	require.Equal(t, []int{0}, countEvents(t, fake, "prepare "+staticQuery))
}

func TestPrepareLazyBackgroundPreparationTimesOut(t *testing.T) {
	useStaticQueries(t, staticQuery)
	database, fake := openFakeDatabase(t, "")
	database.SetMaxOpenConns(4)

	var cause atomic.Value
	fake.setPrepareHook(func(ctx context.Context, _ string) error {
		<-ctx.Done()
		cause.Store(context.Cause(ctx))
		return ctx.Err()
	})
	prepared := PrepareLazy(database, nil, WithWarmTimeout(time.Millisecond), WithWarmTimeout(0))
	t.Cleanup(func() { require.NoError(t, prepared.Close()) })
	require.Equal(t, time.Millisecond, prepared.warmTimeout)

	transaction, err := prepared.BeginTx(t.Context(), nil)
	require.NoError(t, err)
	bound, ok := prepared.WrapDBTX(transaction).(*preparedTx)
	require.True(t, ok)
	_, err = bound.ExecContext(t.Context(), staticQuery, 1)
	require.NoError(t, err)
	require.NoError(t, transaction.Rollback())

	prepared.warming.Wait()
	require.ErrorIs(t, cause.Load().(error), errSglWarmTimedOut)
	require.Nil(t, cachedStatement(prepared, staticQuery))
	require.Empty(t, prepared.inflight)
}

func TestPrepareLazyBackgroundPreparationSurvivesADriverPanic(t *testing.T) {
	useStaticQueries(t, staticQuery)
	database, fake := openFakeDatabase(t, "")
	database.SetMaxOpenConns(4)

	var calls atomic.Int32
	fake.setPrepareHook(func(context.Context, string) error {
		if calls.Add(1) == 1 {
			panic("driver failure")
		}
		return nil
	})
	prepared := PrepareLazy(database)
	t.Cleanup(func() { require.NoError(t, prepared.Close()) })

	transaction, err := prepared.BeginTx(t.Context(), nil)
	require.NoError(t, err)
	bound, ok := prepared.WrapDBTX(transaction).(*preparedTx)
	require.True(t, ok)
	_, err = bound.ExecContext(t.Context(), staticQuery, 1)
	require.NoError(t, err)
	require.NoError(t, transaction.Rollback())

	prepared.warming.Wait()
	require.Nil(t, cachedStatement(prepared, staticQuery))
	_, err = prepared.ExecContext(t.Context(), staticQuery, 2)
	require.NoError(t, err)
	require.NotNil(t, cachedStatement(prepared, staticQuery))
}

type requestKey struct{}

func beginBound(t *testing.T, prepared *PreparedDBTX, database *sql.DB) (*preparedTx, *sql.Tx) {
	t.Helper()
	transaction, err := database.BeginTx(t.Context(), nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = transaction.Rollback() })
	bound, ok := prepared.WrapDBTX(transaction).(*preparedTx)
	require.True(t, ok)
	return bound, transaction
}

func TestPreparedTransactionBindsAgainAfterACancelledCall(t *testing.T) {
	t.Parallel()

	calls := []struct {
		name string
		run  func(ctx context.Context, runner queryRunner) error
	}{
		{name: "exec", run: func(ctx context.Context, runner queryRunner) error {
			_, err := runner.ExecContext(ctx, staticQuery, 7)
			return err
		}},
		{name: "query", run: func(ctx context.Context, runner queryRunner) error {
			rows, err := runner.QueryContext(ctx, staticQuery, 7)
			if err != nil {
				return err
			}
			return rows.Close()
		}},
		{name: "query row", run: func(ctx context.Context, runner queryRunner) error {
			var id int64
			return runner.QueryRowContext(ctx, staticQuery, 7).Scan(&id)
		}},
	}
	for _, call := range calls {
		t.Run(call.name, func(t *testing.T) {
			t.Parallel()

			database, fake := openFakeDatabase(t, "")
			bound, _ := beginBound(t, prepareStatically(t, database, staticQuery), database)
			cancelled, cancel := context.WithCancel(t.Context())
			cancel()

			require.ErrorIs(t, call.run(cancelled, bound), context.Canceled)
			require.NoError(t, call.run(t.Context(), bound))
			require.Contains(t, fake.recorded()[len(fake.recorded())-1], "statement ")
		})
	}
}

func TestPreparedTransactionOfAnotherPoolRunsUnprepared(t *testing.T) {
	t.Parallel()

	database, _ := openFakeDatabase(t, "")
	other, fake := openFakeDatabase(t, "")
	bound, _ := beginBound(t, prepareStatically(t, database, staticQuery), other)

	runEveryRoute(t, bound, staticQuery)

	require.Equal(t, []string{
		"begin read-only=false",
		"direct exec " + staticQuery + " [7]",
		"direct query " + staticQuery + " [8]",
		"direct query " + staticQuery + " [9]",
	}, fake.recorded())
}

func TestPreparedTransactionKeepsStatementsPastTheInlineOnes(t *testing.T) {
	t.Parallel()

	queries := make([]string, 5)
	for index := range queries {
		queries[index] = fmt.Sprintf("SELECT id FROM boats WHERE berth = %d", index)
	}
	database, _ := openFakeDatabase(t, "")
	prepared := prepareStatically(t, database, queries...)
	bound, _ := beginBound(t, prepared, database)
	first := make([]*sql.Stmt, len(queries))
	for index, query := range queries {
		var fresh bool
		first[index], fresh = bound.bind(t.Context(), query)
		require.NotNil(t, first[index])
		require.True(t, fresh)
	}
	require.Len(t, bound.statements, len(queries)-len(bound.inline))
	for index, query := range queries {
		again, fresh := bound.bind(t.Context(), query)
		require.Same(t, first[index], again)
		require.False(t, fresh)
	}

	for _, forgotten := range []int{0, 4} {
		bound.forget(first[forgotten])
		again, fresh := bound.bind(t.Context(), queries[forgotten])
		require.NotSame(t, first[forgotten], again)
		require.True(t, fresh)
	}
	for _, kept := range []int{1, 2, 3} {
		again, _ := bound.bind(t.Context(), queries[kept])
		require.Same(t, first[kept], again)
	}
}

func TestPreparedTransactionFinishesAfterTheWrapperCloses(t *testing.T) {
	t.Parallel()

	database, _ := openFakeDatabase(t, "")
	prepared := prepareStatically(t, database, staticQuery)
	bound, transaction := beginBound(t, prepared, database)
	require.NoError(t, prepared.Close())

	runEveryRoute(t, bound, staticQuery)
	require.NoError(t, transaction.Commit())
}

func TestPreparedRefusesATransactionWrappedAfterItCloses(t *testing.T) {
	t.Parallel()

	database, _ := openFakeDatabase(t, "")
	prepared := prepareStatically(t, database, staticQuery)
	require.NoError(t, prepared.Close())
	bound, transaction := beginBound(t, prepared, database)

	_, err := bound.ExecContext(t.Context(), staticQuery, 7)
	require.ErrorIs(t, err, ErrSglPreparedClosed)
	rows, err := bound.QueryContext(t.Context(), staticQuery, 8)
	require.ErrorIs(t, err, ErrSglPreparedClosed)
	require.Nil(t, rows)
	require.ErrorIs(t, bound.QueryRowContext(t.Context(), staticQuery, 9).Err(), ErrSglPreparedClosed)
	require.NoError(t, transaction.Rollback())
}

func TestPrepareLazyWarmsColdQueriesWithOneGoroutine(t *testing.T) {
	queries := make([]string, 40)
	for index := range queries {
		queries[index] = fmt.Sprintf("SELECT id FROM boats WHERE berth = %d", index)
	}
	useStaticQueries(t, queries...)
	database, _ := openFakeDatabase(t, "")
	prepared := PrepareLazy(database)
	bound, transaction := beginBound(t, prepared, database)
	before := runtime.NumGoroutine()

	for _, query := range queries {
		_, err := bound.ExecContext(t.Context(), query, 7)
		require.NoError(t, err)
	}

	require.LessOrEqual(t, runtime.NumGoroutine(), before+1)
	require.NoError(t, transaction.Commit())
	require.Eventually(t, func() bool {
		for _, query := range queries {
			if cachedStatement(prepared, query) == nil {
				return false
			}
		}
		return true
	}, 5*time.Second, time.Millisecond, "every queued statement is prepared")
	require.NoError(t, prepared.Close())
}

func TestPrepareLazyWarmsWithoutTheValuesOfTheRequest(t *testing.T) {
	useStaticQueries(t, staticQuery)
	database, fake := openFakeDatabase(t, "")
	seen := make(chan any, 1)
	fake.setPrepareHook(func(ctx context.Context, _ string) error {
		seen <- ctx.Value(requestKey{})
		return nil
	})
	prepared := PrepareLazy(database)
	bound, transaction := beginBound(t, prepared, database)

	_, err := bound.ExecContext(context.WithValue(t.Context(), requestKey{}, "request"), staticQuery, 7)
	require.NoError(t, err)
	require.NoError(t, transaction.Commit())

	require.Nil(t, <-seen)
	require.NoError(t, prepared.Close())
}

func TestPrepareLazyHandlesShareTheirStatementNames(t *testing.T) {
	useStaticQueries(t, staticQuery, dynamicQuery)
	database, _ := openFakeDatabase(t, "")

	one, two := PrepareLazy(database), PrepareLazy(database)
	one.lazy["added"] = "Added"

	require.Equal(t, "Added", two.lazy["added"])
}

func TestPreparedDBTXQueryRowContextReportsThePreparationErrorOnce(t *testing.T) {
	useStaticQueries(t, staticQuery)
	database, fake := openFakeDatabase(t, "")
	prepared := PrepareLazy(database)
	attempts := 0
	fake.setPrepareHook(func(context.Context, string) error {
		attempts++
		return errFakePrepareRefused
	})

	var id int64
	err := prepared.QueryRowContext(t.Context(), staticQuery, 7).Scan(&id)

	require.ErrorIs(t, err, errFakePrepareRefused)
	require.ErrorContains(t, err, "preparing the statement of query Query0")
	require.Equal(t, 1, attempts)
	require.Empty(t, fake.recorded(), "the query is not sent again without preparation")
}
