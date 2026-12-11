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

package helpergen

import (
	"go/ast"
)

// databasesqlPreparedTemplate generates
// internal/emit/databasesql/internal/source/prepared.go.
var databasesqlPreparedTemplate = Template{
	Declarations: databasesqlPreparedDeclarations,
	Path:         "internal/emit/databasesql/internal/source/prepared.go",
	Package:      "source",
	Imports: []string{
		"context",
		"database/sql",
		"errors",
		"fmt",
		"sync",
		"time",
	},
	Ignored: false,
}

// databasesqlPreparedDeclarations builds the declarations of prepared.go.
//
// Returns []ast.Decl which holds them in source order.
func databasesqlPreparedDeclarations() []ast.Decl {
	return []ast.Decl{
		databasesqlPreparedConstants(),
		databasesqlPreparedErrors(),
		databasesqlPreparedSglStaticQuery(),
		databasesqlPreparedSglPrepareCall(),
		databasesqlPreparedSglStaticQueries(),
		databasesqlPreparedPreparedDBTX(),
		databasesqlPreparedPrepareLazyOption(),
		databasesqlPreparedWithWarmTimeout(),
		databasesqlPreparedPreparedDBTXExecContext(),
		databasesqlPreparedPreparedDBTXQueryContext(),
		databasesqlPreparedPreparedDBTXQueryRowContext(),
		databasesqlPreparedPreparedDBTXBeginTx(),
		databasesqlPreparedPreparedDBTXPingContext(),
		databasesqlPreparedPreparedDBTXUnderlyingDB(),
		databasesqlPreparedPreparedDBTXClose(),
		databasesqlPreparedPreparedDBTXWrapDBTX(),
		databasesqlPreparedPreparedDBTXLookup(),
		databasesqlPreparedPreparedDBTXStatementFor(),
		databasesqlPreparedPreparedDBTXPrepareLazyStatement(),
		databasesqlPreparedPreparedDBTXWaitForPrepare(),
		databasesqlPreparedPreparedDBTXFinishPrepare(),
		databasesqlPreparedPreparedDBTXWarm(),
		databasesqlPreparedPreparedDBTXWarmStatement(),
		databasesqlPreparedPreparedDBTXCompletePrepare(),
		databasesqlPreparedPreparedTx(),
		databasesqlPreparedPreparedTxExecContext(),
		databasesqlPreparedPreparedTxQueryContext(),
		databasesqlPreparedPreparedTxQueryRowContext(),
		databasesqlPreparedPreparedTxBind(),
		databasesqlPreparedPreparedTxBindCached(),
		databasesqlPreparedPrepare(),
		databasesqlPreparedPrepareLazy(),
		databasesqlPreparedSglPreparedQueries(),
		databasesqlPreparedSglCloseStatements(),
		databasesqlPreparedSglEndedWith(),
	}
}

// databasesqlPreparedConstants builds the sglStatementClosed and sglWarmTimeout
// declarations.
//
// Returns ast.Decl which declares them.
func databasesqlPreparedConstants() ast.Decl {
	return group(
		"const",
		value("sglStatementClosed", nil, str("sql: statement is closed")),
		value("sglWarmTimeout", nil, op(num("30"), "*", sel("time.Second"))),
	)
}

// databasesqlPreparedErrors builds the errSglPreparedClosed and errSglWarmTimedOut
// declarations.
//
// Returns ast.Decl which declares them.
func databasesqlPreparedErrors() ast.Decl {
	return group(
		"var",
		value("errSglPreparedClosed", nil, calls("errors.New", str("the prepared statements are closed"))),
		value("errSglWarmTimedOut", nil, calls("errors.New", str("preparing a statement in the background timed out"))),
	)
}

// databasesqlPreparedSglStaticQuery builds the sglStaticQuery declaration.
//
// Returns ast.Decl which declares it.
func databasesqlPreparedSglStaticQuery() ast.Decl {
	return single(
		"type",
		named("sglStaticQuery", "", structure(field("name", id("string")), field("sql", id("string")))),
	)
}

// databasesqlPreparedSglPrepareCall builds the sglPrepareCall declaration.
//
// Returns ast.Decl which declares it.
func databasesqlPreparedSglPrepareCall() ast.Decl {
	return single(
		"type",
		named(
			"sglPrepareCall",
			"",
			structure(
				field("err", id("error")),
				field("done", typ("chan struct{}")),
				field("stmt", typ("*sql.Stmt")),
				field("cancel", typ("context.CancelCauseFunc")),
				field("leaderCancelled", id("bool")),
			),
		),
	)
}

// databasesqlPreparedSglStaticQueries builds the sglStaticQueries declaration.
//
// Returns ast.Decl which declares it.
func databasesqlPreparedSglStaticQueries() ast.Decl {
	return directed(
		single("var", value("sglStaticQueries", nil, composite(typ("[]sglStaticQuery")))),
		"inline staticQueries",
	)
}

// databasesqlPreparedPreparedDBTX builds the PreparedDBTX declaration.
//
// Returns ast.Decl which declares it.
func databasesqlPreparedPreparedDBTX() ast.Decl {
	return single(
		"type",
		named(
			"PreparedDBTX",
			"",
			structure(
				field("db", typ("*sql.DB")),
				field("stmts", typ("map[string]*sql.Stmt")),
				field("lazy", typ("map[string]string")),
				field("inflight", typ("map[string]*sglPrepareCall")),
				field("warming", typ("sync.WaitGroup")),
				field("warmTimeout", typ("time.Duration")),
				field("mu", typ("sync.RWMutex")),
				field("closed", id("bool")),
			),
		),
	)
}

// databasesqlPreparedPrepareLazyOption builds the PrepareLazyOption declaration.
//
// Returns ast.Decl which declares it.
func databasesqlPreparedPrepareLazyOption() ast.Decl {
	return single("type", named("PrepareLazyOption", "", typ("func(*PreparedDBTX)")))
}

// databasesqlPreparedWithWarmTimeout builds the WithWarmTimeout declaration.
//
// Returns ast.Decl which declares it.
func databasesqlPreparedWithWarmTimeout() ast.Decl {
	return function(
		"WithWarmTimeout",
		"func(timeout time.Duration) PrepareLazyOption",
		ret(
			closure(
				"func(prepared *PreparedDBTX)",
				when(op(id("timeout"), ">", num("0")), set(sel("prepared.warmTimeout"), id("timeout"))),
			),
		),
	)
}

// databasesqlPreparedPreparedDBTXExecContext builds the PreparedDBTX.ExecContext
// declaration.
//
// Returns ast.Decl which declares it.
func databasesqlPreparedPreparedDBTXExecContext() ast.Decl {
	return method(
		"prepared *PreparedDBTX",
		"ExecContext",
		"func(ctx context.Context, query string, arguments ...any) (sql.Result, error)",
		define("statement, err", calls("prepared.statementFor", id("ctx"), id("query"))),
		when(op(id("err"), "!=", id("nil")), ret(id("nil"), id("err"))),
		when(
			op(id("statement"), "==", id("nil")),
			ret(spread(calls("prepared.db.ExecContext", id("ctx"), id("query"), id("arguments")))),
		),
		define("result, execErr", spread(calls("statement.ExecContext", id("ctx"), id("arguments")))),
		when(
			calls("sglEndedWith", id("execErr")),
			ret(spread(calls("prepared.db.ExecContext", id("ctx"), id("query"), id("arguments")))),
		),
		ret(id("result"), id("execErr")),
	)
}

// databasesqlPreparedPreparedDBTXQueryContext builds the PreparedDBTX.QueryContext
// declaration.
//
// Returns ast.Decl which declares it.
func databasesqlPreparedPreparedDBTXQueryContext() ast.Decl {
	return method(
		"prepared *PreparedDBTX",
		"QueryContext",
		"func(ctx context.Context, query string, arguments ...any) (*sql.Rows, error)",
		define("statement, err", calls("prepared.statementFor", id("ctx"), id("query"))),
		when(op(id("err"), "!=", id("nil")), ret(id("nil"), id("err"))),
		when(
			op(id("statement"), "==", id("nil")),
			ret(spread(calls("prepared.db.QueryContext", id("ctx"), id("query"), id("arguments")))),
		),
		define("rows, queryErr", spread(calls("statement.QueryContext", id("ctx"), id("arguments")))),
		when(
			calls("sglEndedWith", id("queryErr")),
			ret(spread(calls("prepared.db.QueryContext", id("ctx"), id("query"), id("arguments")))),
		),
		ret(id("rows"), id("queryErr")),
	)
}

// databasesqlPreparedPreparedDBTXQueryRowContext builds the PreparedDBTX.QueryRowContext
// declaration.
//
// A *sql.Row cannot carry a preparation error. If preparation fails, QueryRowContext runs
// the query directly so Scan can report any execution error.
//
// Returns ast.Decl which declares it.
func databasesqlPreparedPreparedDBTXQueryRowContext() ast.Decl {
	return method(
		"prepared *PreparedDBTX",
		"QueryRowContext",
		"func(ctx context.Context, query string, arguments ...any) *sql.Row",
		define("statement, err", calls("prepared.statementFor", id("ctx"), id("query"))),
		when(
			op(op(id("err"), "!=", id("nil")), "||", op(id("statement"), "==", id("nil"))),
			ret(spread(calls("prepared.db.QueryRowContext", id("ctx"), id("query"), id("arguments")))),
		),
		define("row", spread(calls("statement.QueryRowContext", id("ctx"), id("arguments")))),
		when(
			calls("sglEndedWith", calls("row.Err")),
			ret(spread(calls("prepared.db.QueryRowContext", id("ctx"), id("query"), id("arguments")))),
		),
		ret(id("row")),
	)
}

// databasesqlPreparedPreparedDBTXBeginTx builds the PreparedDBTX.BeginTx declaration.
//
// Returns ast.Decl which declares it.
func databasesqlPreparedPreparedDBTXBeginTx() ast.Decl {
	return method(
		"prepared *PreparedDBTX",
		"BeginTx",
		"func(ctx context.Context, options *sql.TxOptions) (*sql.Tx, error)",
		ret(calls("prepared.db.BeginTx", id("ctx"), id("options"))),
	)
}

// databasesqlPreparedPreparedDBTXPingContext builds the PreparedDBTX.PingContext
// declaration.
//
// Returns ast.Decl which declares it.
func databasesqlPreparedPreparedDBTXPingContext() ast.Decl {
	return method(
		"prepared *PreparedDBTX",
		"PingContext",
		"func(ctx context.Context) error",
		ret(calls("prepared.db.PingContext", id("ctx"))),
	)
}

// databasesqlPreparedPreparedDBTXUnderlyingDB builds the PreparedDBTX.UnderlyingDB
// declaration.
//
// Returns ast.Decl which declares it.
func databasesqlPreparedPreparedDBTXUnderlyingDB() ast.Decl {
	return method("prepared *PreparedDBTX", "UnderlyingDB", "func() *sql.DB", ret(sel("prepared.db")))
}

// databasesqlPreparedPreparedDBTXClose builds the PreparedDBTX.Close declaration.
//
// Close disables caching and cancels and waits for background preparations before closing
// cached statements. It leaves the underlying database open.
//
// Returns ast.Decl which declares it.
func databasesqlPreparedPreparedDBTXClose() ast.Decl {
	return method(
		"prepared *PreparedDBTX",
		"Close",
		"func() error",
		do(calls("prepared.mu.Lock")),
		set(sel("prepared.closed"), id("true")),
		define("stmts", sel("prepared.stmts")),
		set(sel("prepared.stmts"), calls("make", typ("map[string]*sql.Stmt"))),
		each(
			id("_"),
			id("call"),
			":=",
			sel("prepared.inflight"),
			when(op(sel("call.cancel"), "!=", id("nil")), do(calls("call.cancel", id("errSglPreparedClosed")))),
		),
		do(calls("prepared.mu.Unlock")),
		do(calls("prepared.warming.Wait")),
		ret(calls("sglCloseStatements", id("stmts"))),
	)
}

// databasesqlPreparedPreparedDBTXWrapDBTX builds the PreparedDBTX.WrapDBTX declaration.
//
// Returns ast.Decl which declares it.
func databasesqlPreparedPreparedDBTXWrapDBTX() ast.Decl {
	return method(
		"prepared *PreparedDBTX",
		"WrapDBTX",
		"func(inner any) any",
		define("transaction, ok", assert(id("inner"), typ("*sql.Tx"))),
		when(un("!", id("ok")), ret(id("inner"))),
		ret(
			un(
				"&",
				composite(
					id("preparedTx"),
					kv(id("source"), id("prepared")),
					kv(id("transaction"), id("transaction")),
					kv(id("statements"), id("nil")),
					kv(id("mu"), composite(typ("sync.Mutex"))),
				),
			),
		),
	)
}

// databasesqlPreparedPreparedDBTXLookup builds the PreparedDBTX.lookup declaration.
//
// Returns ast.Decl which declares it.
func databasesqlPreparedPreparedDBTXLookup() ast.Decl {
	return method(
		"prepared *PreparedDBTX",
		"lookup",
		"func(query string) (statement *sql.Stmt, name string, canPrepare bool)",
		do(calls("prepared.mu.RLock")),
		later(calls("prepared.mu.RUnlock")),
		set(id("statement"), index(sel("prepared.stmts"), id("query"))),
		when(
			op(op(id("statement"), "!=", id("nil")), "||", sel("prepared.closed")),
			ret(id("statement"), str(""), id("false")),
		),
		assign(exprs(id("name"), id("canPrepare")), "=", index(sel("prepared.lazy"), id("query"))),
		ret(id("nil"), id("name"), id("canPrepare")),
	)
}

// databasesqlPreparedPreparedDBTXStatementFor builds the PreparedDBTX.statementFor
// declaration.
//
// Returns ast.Decl which declares it.
func databasesqlPreparedPreparedDBTXStatementFor() ast.Decl {
	return method(
		"prepared *PreparedDBTX",
		"statementFor",
		"func(ctx context.Context, query string) (*sql.Stmt, error)",
		define("statement, name, canPrepare", calls("prepared.lookup", id("query"))),
		when(un("!", id("canPrepare")), ret(id("statement"), id("nil"))),
		ret(calls("prepared.prepareLazyStatement", id("ctx"), id("query"), id("name"))),
	)
}

// databasesqlPreparedPreparedDBTXPrepareLazyStatement builds the
// PreparedDBTX.prepareLazyStatement declaration.
//
// Returns ast.Decl which declares it.
func databasesqlPreparedPreparedDBTXPrepareLazyStatement() ast.Decl {
	return method(
		"prepared *PreparedDBTX",
		"prepareLazyStatement",
		"func(ctx context.Context, query, name string) (*sql.Stmt, error)",
		loop(
			nil,
			nil,
			nil,
			do(calls("prepared.mu.Lock")),
			when(sel("prepared.closed"), do(calls("prepared.mu.Unlock")), ret(id("nil"), id("nil"))),
			branch(
				define("existing", index(sel("prepared.stmts"), id("query"))),
				op(id("existing"), "!=", id("nil")),
				stmts(do(calls("prepared.mu.Unlock")), ret(id("existing"), id("nil"))),
				nil,
			),
			branch(
				define("call", index(sel("prepared.inflight"), id("query"))),
				op(id("call"), "!=", id("nil")),
				stmts(
					do(calls("prepared.mu.Unlock")),
					define("statement, retry, err", calls("prepared.waitForPrepare", id("ctx"), id("call"))),
					when(id("retry"), jump("continue", "")),
					ret(id("statement"), id("err")),
				),
				nil,
			),
			define("call", databasesqlPreparedNewCall(id("nil"))),
			when(
				op(sel("prepared.inflight"), "==", id("nil")),
				set(sel("prepared.inflight"), calls("make", typ("map[string]*sglPrepareCall"))),
			),
			set(index(sel("prepared.inflight"), id("query")), id("call")),
			do(calls("prepared.mu.Unlock")),
			ret(calls("prepared.finishPrepare", id("ctx"), id("query"), id("name"), id("call"))),
		),
	)
}

// databasesqlPreparedPreparedDBTXWaitForPrepare builds the PreparedDBTX.waitForPrepare
// declaration.
//
// A waiter with an active context can retry when a preparation returns no statement and
// the preparing context ended. The retry depends on the context even if the driver
// reports a different error.
//
// Returns ast.Decl which declares it.
func databasesqlPreparedPreparedDBTXWaitForPrepare() ast.Decl {
	return method(
		"prepared *PreparedDBTX",
		"waitForPrepare",
		"func(ctx context.Context, call *sglPrepareCall) (*sql.Stmt, bool, error)",
		selectStmt(
			commClause(
				do(un("<-", sel("call.done"))),
				when(op(sel("call.stmt"), "!=", id("nil")), ret(sel("call.stmt"), id("false"), id("nil"))),
				when(
					sel("call.leaderCancelled"),
					when(op(calls("ctx.Err"), "!=", id("nil")), ret(id("nil"), id("false"), calls("ctx.Err"))),
					ret(id("nil"), id("true"), id("nil")),
				),
				ret(id("nil"), id("false"), sel("call.err")),
			),
			commClause(
				do(un("<-", calls("ctx.Done"))),
				ret(id("nil"), id("false"), calls("ctx.Err")),
			),
		),
	)
}

// databasesqlPreparedPreparedDBTXFinishPrepare builds the PreparedDBTX.finishPrepare
// declaration.
//
// Foreground preparation releases waiters even when a driver panic unwinds the call.
//
// Returns ast.Decl which declares it.
func databasesqlPreparedPreparedDBTXFinishPrepare() ast.Decl {
	return method(
		"prepared *PreparedDBTX",
		"finishPrepare",
		"func(ctx context.Context, query, name string, call *sglPrepareCall) (statement *sql.Stmt, err error)",
		later(
			call(
				closure(
					"func()",
					assign(
						exprs(id("statement"), id("err")),
						"=",
						calls(
							"prepared.completePrepare",
							id("query"),
							id("name"),
							id("call"),
							id("statement"),
							id("err"),
							op(calls("ctx.Err"), "!=", id("nil")),
						),
					),
				),
			),
		),
		ret(calls("prepared.db.PrepareContext", id("ctx"), id("query"))),
	)
}

// databasesqlPreparedPreparedDBTXWarm builds the PreparedDBTX.warm declaration.
//
// Only one preparation per static query may run at a time. Background preparation can
// outlive the triggering call and is cancelled and awaited by Close.
//
// Returns ast.Decl which declares it.
func databasesqlPreparedPreparedDBTXWarm() ast.Decl {
	return method(
		"prepared *PreparedDBTX",
		"warm",
		"func(ctx context.Context, query string)",
		do(calls("prepared.mu.Lock")),
		later(calls("prepared.mu.Unlock")),
		define("name, lazy", index(sel("prepared.lazy"), id("query"))),
		when(
			op(
				op(
					op(sel("prepared.closed"), "||", un("!", id("lazy"))),
					"||",
					op(index(sel("prepared.stmts"), id("query")), "!=", id("nil")),
				),
				"||",
				op(index(sel("prepared.inflight"), id("query")), "!=", id("nil")),
			),
			ret(),
		),
		define("detached, cancel", calls("context.WithCancelCause", calls("context.WithoutCancel", id("ctx")))),
		define("call", databasesqlPreparedNewCall(id("cancel"))),
		when(
			op(sel("prepared.inflight"), "==", id("nil")),
			set(sel("prepared.inflight"), calls("make", typ("map[string]*sglPrepareCall"))),
		),
		set(index(sel("prepared.inflight"), id("query")), id("call")),
		do(
			calls(
				"prepared.warming.Go",
				closure(
					"func()",
					do(calls("prepared.warmStatement", id("detached"), id("query"), id("name"), id("call"))),
				),
			),
		),
	)
}

// databasesqlPreparedPreparedDBTXWarmStatement builds the PreparedDBTX.warmStatement
// declaration.
//
// A driver panic becomes a preparation error. The background call still releases waiters
// and lets Close finish.
//
// Returns ast.Decl which declares it.
func databasesqlPreparedPreparedDBTXWarmStatement() ast.Decl {
	return method(
		"prepared *PreparedDBTX",
		"warmStatement",
		"func(ctx context.Context, query, name string, call *sglPrepareCall)",
		define(
			"timed, stop",
			calls("context.WithTimeoutCause", id("ctx"), sel("prepared.warmTimeout"), id("errSglWarmTimedOut")),
		),
		local(single("var", value("statement", typ("*sql.Stmt")))),
		local(single("var", value("err", id("error")))),
		later(
			call(
				closure(
					"func()",
					branch(
						define("recovered", calls("recover")),
						op(id("recovered"), "!=", id("nil")),
						stmts(
							set(id("statement"), id("nil")),
							set(id("err"), calls("fmt.Errorf", str("panic: %v"), id("recovered"))),
						),
						nil,
					),
					define("cancelled", op(calls("timed.Err"), "!=", id("nil"))),
					do(calls("stop")),
					do(calls("call.cancel", id("nil"))),
					assign(
						exprs(id("_"), id("_")),
						"=",
						calls(
							"prepared.completePrepare",
							id("query"),
							id("name"),
							id("call"),
							id("statement"),
							id("err"),
							id("cancelled"),
						),
					),
				),
			),
		),
		assign(exprs(id("statement"), id("err")), "=", calls("prepared.db.PrepareContext", id("timed"), id("query"))),
	)
}

// databasesqlPreparedPreparedDBTXCompletePrepare builds the PreparedDBTX.completePrepare
// declaration.
//
// Returns ast.Decl which declares it.
func databasesqlPreparedPreparedDBTXCompletePrepare() ast.Decl {
	return method(
		"prepared *PreparedDBTX",
		"completePrepare",
		"func(query, name string, call *sglPrepareCall, statement *sql.Stmt, err error, cancelled bool) (*sql.Stmt, error)",
		when(
			op(id("err"), "!=", id("nil")),
			set(id("err"), calls("fmt.Errorf", str("preparing the statement of query %s: %w"), id("name"), id("err"))),
		),
		local(single("var", value("discard", typ("*sql.Stmt")))),
		do(calls("prepared.mu.Lock")),
		do(calls("delete", sel("prepared.inflight"), id("query"))),
		when(
			op(op(id("err"), "==", id("nil")), "&&", op(id("statement"), "!=", id("nil"))),
			branch(
				nil,
				sel("prepared.closed"),
				stmts(set(id("discard"), id("statement")), set(id("statement"), id("nil"))),
				block(set(index(sel("prepared.stmts"), id("query")), id("statement"))),
			),
		),
		do(calls("prepared.mu.Unlock")),
		when(op(id("discard"), "!=", id("nil")), set(id("_"), calls("discard.Close"))),
		set(sel("call.stmt"), id("statement")),
		set(sel("call.err"), id("err")),
		set(sel("call.leaderCancelled"), id("cancelled")),
		do(calls("close", sel("call.done"))),
		ret(id("statement"), id("err")),
	)
}

// databasesqlPreparedNewCall builds the expression of a new in-flight preparation.
//
// Takes cancel (ast.Expr) which is the preparation's cancel function, or nil.
//
// Returns ast.Expr which builds the call.
func databasesqlPreparedNewCall(cancel ast.Expr) ast.Expr {
	return un(
		"&",
		composite(
			id("sglPrepareCall"),
			kv(id("err"), id("nil")),
			kv(id("done"), calls("make", typ("chan struct{}"))),
			kv(id("stmt"), id("nil")),
			kv(id("cancel"), cancel),
			kv(id("leaderCancelled"), id("false")),
		),
	)
}

// databasesqlPreparedPreparedTx builds the preparedTx declaration.
//
// Returns ast.Decl which declares it.
func databasesqlPreparedPreparedTx() ast.Decl {
	return single(
		"type",
		named(
			"preparedTx",
			"",
			structure(
				field("source", typ("*PreparedDBTX")),
				field("transaction", typ("*sql.Tx")),
				field("statements", typ("map[*sql.Stmt]*sql.Stmt")),
				field("mu", typ("sync.Mutex")),
			),
		),
	)
}

// databasesqlPreparedPreparedTxExecContext builds the preparedTx.ExecContext declaration.
//
// Returns ast.Decl which declares it.
func databasesqlPreparedPreparedTxExecContext() ast.Decl {
	return method(
		"bound *preparedTx",
		"ExecContext",
		"func(ctx context.Context, query string, arguments ...any) (sql.Result, error)",
		define("statement", calls("bound.bind", id("ctx"), id("query"))),
		when(
			op(id("statement"), "==", id("nil")),
			ret(spread(calls("bound.transaction.ExecContext", id("ctx"), id("query"), id("arguments")))),
		),
		define("result, execErr", spread(calls("statement.ExecContext", id("ctx"), id("arguments")))),
		when(
			calls("sglEndedWith", id("execErr")),
			ret(spread(calls("bound.transaction.ExecContext", id("ctx"), id("query"), id("arguments")))),
		),
		ret(id("result"), id("execErr")),
	)
}

// databasesqlPreparedPreparedTxQueryContext builds the preparedTx.QueryContext
// declaration.
//
// Returns ast.Decl which declares it.
func databasesqlPreparedPreparedTxQueryContext() ast.Decl {
	return method(
		"bound *preparedTx",
		"QueryContext",
		"func(ctx context.Context, query string, arguments ...any) (*sql.Rows, error)",
		define("statement", calls("bound.bind", id("ctx"), id("query"))),
		when(
			op(id("statement"), "==", id("nil")),
			ret(spread(calls("bound.transaction.QueryContext", id("ctx"), id("query"), id("arguments")))),
		),
		define("rows, queryErr", spread(calls("statement.QueryContext", id("ctx"), id("arguments")))),
		when(
			calls("sglEndedWith", id("queryErr")),
			ret(spread(calls("bound.transaction.QueryContext", id("ctx"), id("query"), id("arguments")))),
		),
		ret(id("rows"), id("queryErr")),
	)
}

// databasesqlPreparedPreparedTxQueryRowContext builds the preparedTx.QueryRowContext
// declaration.
//
// Returns ast.Decl which declares it.
func databasesqlPreparedPreparedTxQueryRowContext() ast.Decl {
	return method(
		"bound *preparedTx",
		"QueryRowContext",
		"func(ctx context.Context, query string, arguments ...any) *sql.Row",
		define("statement", calls("bound.bind", id("ctx"), id("query"))),
		when(
			op(id("statement"), "==", id("nil")),
			ret(spread(calls("bound.transaction.QueryRowContext", id("ctx"), id("query"), id("arguments")))),
		),
		define("row", spread(calls("statement.QueryRowContext", id("ctx"), id("arguments")))),
		when(
			calls("sglEndedWith", calls("row.Err")),
			ret(spread(calls("bound.transaction.QueryRowContext", id("ctx"), id("query"), id("arguments")))),
		),
		ret(id("row")),
	)
}

// databasesqlPreparedPreparedTxBind builds the preparedTx.bind declaration.
//
// A cached statement is bound to the transaction. When a static query has no cached
// statement, the transaction can run it directly while preparation happens in the
// background for later calls.
//
// Returns ast.Decl which declares it.
func databasesqlPreparedPreparedTxBind() ast.Decl {
	return method(
		"bound *preparedTx",
		"bind",
		"func(ctx context.Context, query string) *sql.Stmt",
		define("cached, _, canPrepare", calls("bound.source.lookup", id("query"))),
		when(op(id("cached"), "!=", id("nil")), ret(calls("bound.bindCached", id("ctx"), id("cached")))),
		when(id("canPrepare"), do(calls("bound.source.warm", id("ctx"), id("query")))),
		ret(id("nil")),
	)
}

// databasesqlPreparedPreparedTxBindCached builds the preparedTx.bindCached declaration.
//
// When callers bind the same statement concurrently, they share the first cached binding.
// A call that creates a duplicate closes it outside the cache lock.
//
// Returns ast.Decl which declares it.
func databasesqlPreparedPreparedTxBindCached() ast.Decl {
	return method(
		"bound *preparedTx",
		"bindCached",
		"func(ctx context.Context, cached *sql.Stmt) *sql.Stmt",
		do(calls("bound.mu.Lock")),
		define("transactional, found", index(sel("bound.statements"), id("cached"))),
		do(calls("bound.mu.Unlock")),
		when(id("found"), ret(id("transactional"))),
		blank(),
		define("fresh", calls("bound.transaction.StmtContext", id("ctx"), id("cached"))),
		do(calls("bound.mu.Lock")),
		assign(exprs(id("transactional"), id("found")), "=", index(sel("bound.statements"), id("cached"))),
		when(
			un("!", id("found")),
			when(
				op(sel("bound.statements"), "==", id("nil")),
				set(sel("bound.statements"), calls("make", typ("map[*sql.Stmt]*sql.Stmt"))),
			),
			set(index(sel("bound.statements"), id("cached")), id("fresh")),
		),
		do(calls("bound.mu.Unlock")),
		when(id("found"), set(id("_"), calls("fresh.Close")), ret(id("transactional"))),
		ret(id("fresh")),
	)
}

// databasesqlPreparedPrepare builds the Prepare declaration.
//
// Returns ast.Decl which declares it.
func databasesqlPreparedPrepare() ast.Decl {
	return function(
		"Prepare",
		"func(ctx context.Context, db *sql.DB) (*PreparedDBTX, error)",
		define("staticQueries", calls("sglPreparedQueries")),
		define("stmts", calls("make", typ("map[string]*sql.Stmt"), calls("len", id("staticQueries")))),
		each(
			id("_"),
			id("query"),
			":=",
			id("staticQueries"),
			define("statement, err", calls("db.PrepareContext", id("ctx"), sel("query.sql"))),
			when(
				op(id("err"), "!=", id("nil")),
				ret(
					id("nil"),
					calls(
						"errors.Join",
						calls(
							"fmt.Errorf",
							str("preparing the statement of query %s: %w"),
							sel("query.name"),
							id("err"),
						),
						calls("sglCloseStatements", id("stmts")),
					),
				),
			),
			set(index(id("stmts"), sel("query.sql")), id("statement")),
		),
		ret(databasesqlPreparedNewWrapper(id("stmts"), id("nil")), id("nil")),
	)
}

// databasesqlPreparedPrepareLazy builds the PrepareLazy declaration.
//
// Returns ast.Decl which declares it.
func databasesqlPreparedPrepareLazy() ast.Decl {
	return function(
		"PrepareLazy",
		"func(db *sql.DB, options ...PrepareLazyOption) *PreparedDBTX",
		define("staticQueries", calls("sglPreparedQueries")),
		define("lazy", calls("make", typ("map[string]string"), calls("len", id("staticQueries")))),
		each(
			id("_"),
			id("query"),
			":=",
			id("staticQueries"),
			set(index(id("lazy"), sel("query.sql")), sel("query.name")),
		),
		define("prepared", databasesqlPreparedNewWrapper(calls("make", typ("map[string]*sql.Stmt")), id("lazy"))),
		each(
			id("_"),
			id("option"),
			":=",
			id("options"),
			when(op(id("option"), "!=", id("nil")), do(calls("option", id("prepared")))),
		),
		ret(id("prepared")),
	)
}

// databasesqlPreparedNewWrapper builds the composite literal for a PreparedDBTX.
//
// Takes stmts (ast.Expr) which supplies the wrapper's statement cache.
// Takes lazy (ast.Expr) which names the static queries available for lazy preparation.
//
// Returns ast.Expr which initialises the wrapper with the default warm timeout.
func databasesqlPreparedNewWrapper(stmts, lazy ast.Expr) ast.Expr {
	return un(
		"&",
		composite(
			id("PreparedDBTX"),
			kv(id("db"), id("db")),
			kv(id("stmts"), stmts),
			kv(id("lazy"), lazy),
			kv(id("inflight"), id("nil")),
			kv(id("warming"), composite(typ("sync.WaitGroup"))),
			kv(id("warmTimeout"), id("sglWarmTimeout")),
			kv(id("mu"), composite(typ("sync.RWMutex"))),
			kv(id("closed"), id("false")),
		),
	)
}

// databasesqlPreparedSglPreparedQueries builds the sglPreparedQueries declaration.
//
// Returns ast.Decl which declares it.
func databasesqlPreparedSglPreparedQueries() ast.Decl {
	return function(
		"sglPreparedQueries",
		"func() []sglStaticQuery",
		ret(id("sglStaticQueries")),
	)
}

// databasesqlPreparedSglCloseStatements builds the sglCloseStatements declaration.
//
// Returns ast.Decl which declares it.
func databasesqlPreparedSglCloseStatements() ast.Decl {
	return function(
		"sglCloseStatements",
		"func(stmts map[string]*sql.Stmt) error",
		local(single("var", value("closeErrors", typ("[]error")))),
		each(
			id("_"),
			id("statement"),
			":=",
			id("stmts"),
			branch(
				define("err", calls("statement.Close")),
				op(id("err"), "!=", id("nil")),
				stmts(set(id("closeErrors"), calls("append", id("closeErrors"), id("err")))),
				nil,
			),
		),
		ret(spread(calls("errors.Join", id("closeErrors")))),
	)
}

// databasesqlPreparedSglEndedWith builds the sglEndedWith declaration.
//
// Returns ast.Decl which declares it.
func databasesqlPreparedSglEndedWith() ast.Decl {
	return function(
		"sglEndedWith",
		"func(err error) bool",
		ret(
			op(op(id("err"), "!=", id("nil")), "&&", op(calls("err.Error"), "==", id("sglStatementClosed"))),
		),
	)
}
