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
	},
	Ignored: false,
}

// databasesqlPreparedDeclarations builds the declarations of prepared.go.
//
// Returns []ast.Decl which holds them in source order.
func databasesqlPreparedDeclarations() []ast.Decl {
	return []ast.Decl{
		databasesqlPreparedSglStatementClosed(),
		databasesqlPreparedSglStaticQuery(),
		databasesqlPreparedSglStaticQueries(),
		databasesqlPreparedPreparedDBTX(),
		databasesqlPreparedPreparedDBTXExecContext(),
		databasesqlPreparedPreparedDBTXQueryContext(),
		databasesqlPreparedPreparedDBTXQueryRowContext(),
		databasesqlPreparedPreparedDBTXBeginTx(),
		databasesqlPreparedPreparedDBTXPingContext(),
		databasesqlPreparedPreparedDBTXUnderlyingDB(),
		databasesqlPreparedPreparedDBTXClose(),
		databasesqlPreparedPreparedDBTXWrapDBTX(),
		databasesqlPreparedPreparedDBTXCachedStatement(),
		databasesqlPreparedPreparedTx(),
		databasesqlPreparedPreparedTxExecContext(),
		databasesqlPreparedPreparedTxQueryContext(),
		databasesqlPreparedPreparedTxQueryRowContext(),
		databasesqlPreparedPreparedTxBind(),
		databasesqlPreparedPrepare(),
		databasesqlPreparedSglCloseStatements(),
		databasesqlPreparedSglEndedWith(),
	}
}

// databasesqlPreparedSglStatementClosed builds the sglStatementClosed declaration.
//
// Returns ast.Decl which declares it.
func databasesqlPreparedSglStatementClosed() ast.Decl {
	return single("const", value("sglStatementClosed", nil, str("sql: statement is closed")))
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
				field("mu", typ("sync.RWMutex")),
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
		define("statement", calls("prepared.cachedStatement", id("query"))),
		when(
			op(id("statement"), "==", id("nil")),
			ret(spread(calls("prepared.db.ExecContext", id("ctx"), id("query"), id("arguments")))),
		),
		ret(spread(calls("statement.ExecContext", id("ctx"), id("arguments")))),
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
		define("statement", calls("prepared.cachedStatement", id("query"))),
		when(
			op(id("statement"), "==", id("nil")),
			ret(spread(calls("prepared.db.QueryContext", id("ctx"), id("query"), id("arguments")))),
		),
		ret(spread(calls("statement.QueryContext", id("ctx"), id("arguments")))),
	)
}

// databasesqlPreparedPreparedDBTXQueryRowContext builds the PreparedDBTX.QueryRowContext
// declaration.
//
// Returns ast.Decl which declares it.
func databasesqlPreparedPreparedDBTXQueryRowContext() ast.Decl {
	return method(
		"prepared *PreparedDBTX",
		"QueryRowContext",
		"func(ctx context.Context, query string, arguments ...any) *sql.Row",
		define("statement", calls("prepared.cachedStatement", id("query"))),
		when(
			op(id("statement"), "==", id("nil")),
			ret(spread(calls("prepared.db.QueryRowContext", id("ctx"), id("query"), id("arguments")))),
		),
		ret(spread(calls("statement.QueryRowContext", id("ctx"), id("arguments")))),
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
// Returns ast.Decl which declares it.
func databasesqlPreparedPreparedDBTXClose() ast.Decl {
	return method(
		"prepared *PreparedDBTX",
		"Close",
		"func() error",
		do(calls("prepared.mu.Lock")),
		later(calls("prepared.mu.Unlock")),
		define("err", calls("sglCloseStatements", sel("prepared.stmts"))),
		set(sel("prepared.stmts"), calls("make", typ("map[string]*sql.Stmt"))),
		ret(id("err")),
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

// databasesqlPreparedPreparedDBTXCachedStatement builds the PreparedDBTX.cachedStatement
// declaration.
//
// Returns ast.Decl which declares it.
func databasesqlPreparedPreparedDBTXCachedStatement() ast.Decl {
	return method(
		"prepared *PreparedDBTX",
		"cachedStatement",
		"func(query string) *sql.Stmt",
		do(calls("prepared.mu.RLock")),
		later(calls("prepared.mu.RUnlock")),
		ret(index(sel("prepared.stmts"), id("query"))),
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
		define("statement, cached", calls("bound.bind", id("ctx"), id("query"))),
		when(
			op(id("statement"), "==", id("nil")),
			ret(spread(calls("bound.transaction.ExecContext", id("ctx"), id("query"), id("arguments")))),
		),
		define("result, err", spread(calls("statement.ExecContext", id("ctx"), id("arguments")))),
		when(
			calls("sglEndedWith", id("err")),
			ret(
				spread(call(
					dot(calls("bound.transaction.StmtContext", id("ctx"), id("cached")), "ExecContext"),
					id("ctx"),
					id("arguments"),
				)),
			),
		),
		ret(id("result"), id("err")),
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
		define("statement, cached", calls("bound.bind", id("ctx"), id("query"))),
		when(
			op(id("statement"), "==", id("nil")),
			ret(spread(calls("bound.transaction.QueryContext", id("ctx"), id("query"), id("arguments")))),
		),
		define("rows, err", spread(calls("statement.QueryContext", id("ctx"), id("arguments")))),
		when(
			calls("sglEndedWith", id("err")),
			ret(
				spread(call(
					dot(calls("bound.transaction.StmtContext", id("ctx"), id("cached")), "QueryContext"),
					id("ctx"),
					id("arguments"),
				)),
			),
		),
		ret(id("rows"), id("err")),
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
		define("statement, cached", calls("bound.bind", id("ctx"), id("query"))),
		when(
			op(id("statement"), "==", id("nil")),
			ret(spread(calls("bound.transaction.QueryRowContext", id("ctx"), id("query"), id("arguments")))),
		),
		define("row", spread(calls("statement.QueryRowContext", id("ctx"), id("arguments")))),
		when(
			calls("sglEndedWith", calls("row.Err")),
			ret(
				spread(call(
					dot(calls("bound.transaction.StmtContext", id("ctx"), id("cached")), "QueryRowContext"),
					id("ctx"),
					id("arguments"),
				)),
			),
		),
		ret(id("row")),
	)
}

// databasesqlPreparedPreparedTxBind builds the preparedTx.bind declaration.
//
// Returns ast.Decl which declares it.
func databasesqlPreparedPreparedTxBind() ast.Decl {
	return method(
		"bound *preparedTx",
		"bind",
		"func(ctx context.Context, query string) (transactional, cached *sql.Stmt)",
		set(id("cached"), calls("bound.source.cachedStatement", id("query"))),
		when(op(id("cached"), "==", id("nil")), ret(id("nil"), id("nil"))),
		do(calls("bound.mu.Lock")),
		define("transactional, found", index(sel("bound.statements"), id("cached"))),
		do(calls("bound.mu.Unlock")),
		when(id("found"), ret(id("transactional"), id("cached"))),
		blank(),
		define("fresh", calls("bound.transaction.StmtContext", id("ctx"), id("cached"))),
		do(calls("bound.mu.Lock")),
		later(calls("bound.mu.Unlock")),
		branch(
			define("transactional, found", index(sel("bound.statements"), id("cached"))),
			id("found"),
			stmts(ret(id("transactional"), id("cached"))),
			nil,
		),
		when(
			op(sel("bound.statements"), "==", id("nil")),
			set(sel("bound.statements"), calls("make", typ("map[*sql.Stmt]*sql.Stmt"))),
		),
		set(index(sel("bound.statements"), id("cached")), id("fresh")),
		ret(id("fresh"), id("cached")),
	)
}

// databasesqlPreparedPrepare builds the Prepare declaration.
//
// Returns ast.Decl which declares it.
func databasesqlPreparedPrepare() ast.Decl {
	return function(
		"Prepare",
		"func(ctx context.Context, db *sql.DB) (*PreparedDBTX, error)",
		define("staticQueries", id("sglStaticQueries")),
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
		ret(
			un(
				"&",
				composite(
					id("PreparedDBTX"),
					kv(id("db"), id("db")),
					kv(id("stmts"), id("stmts")),
					kv(id("mu"), composite(typ("sync.RWMutex"))),
				),
			),
			id("nil"),
		),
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
