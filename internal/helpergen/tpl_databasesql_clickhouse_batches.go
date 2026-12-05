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

// databasesqlClickhouseBatchesTemplate generates
// internal/emit/databasesql/internal/source/clickhouse_batches.go.
var databasesqlClickhouseBatchesTemplate = Template{
	Declarations: databasesqlClickhouseBatchesDeclarations,
	Path:         "internal/emit/databasesql/internal/source/clickhouse_batches.go",
	Package:      "source",
	Imports: []string{
		"context",
		"database/sql",
		"errors",
	},
	Ignored: false,
}

// databasesqlClickhouseBatchesDeclarations builds the declarations of
// clickhouse_batches.go.
//
// Returns []ast.Decl which holds them in source order.
func databasesqlClickhouseBatchesDeclarations() []ast.Decl {
	return []ast.Decl{
		databasesqlClickhouseBatchesSglClickHouseBatches(),
		databasesqlClickhouseBatchesSglClickHouseBatch(),
	}
}

// databasesqlClickhouseBatchesSglClickHouseBatches builds the sglClickHouseBatches
// declaration.
//
// Returns ast.Decl which declares it.
func databasesqlClickhouseBatchesSglClickHouseBatches() ast.Decl {
	return function(
		"sglClickHouseBatches",
		"func(ctx context.Context, db *sql.DB, query string, rows, chunk int, appendRows func(*sql.Stmt, int, int) error) (int, error)",
		loop(
			define("offset", num("0")),
			op(id("offset"), "<", id("rows")),
			assign(exprs(id("offset")), "+=", id("chunk")),
			branch(
				define(
					"err",
					calls(
						"sglClickHouseBatch",
						id("ctx"),
						id("db"),
						id("query"),
						id("offset"),
						calls("min", op(id("offset"), "+", id("chunk")), id("rows")),
						id("appendRows"),
					),
				),
				op(id("err"), "!=", id("nil")),
				stmts(ret(id("offset"), id("err"))),
				nil,
			),
		),
		ret(num("0"), id("nil")),
	)
}

// databasesqlClickhouseBatchesSglClickHouseBatch builds the sglClickHouseBatch
// declaration.
//
// Returns ast.Decl which declares it.
func databasesqlClickhouseBatchesSglClickHouseBatch() ast.Decl {
	return function(
		"sglClickHouseBatch",
		"func(ctx context.Context, db *sql.DB, query string, offset, end int, appendRows func(*sql.Stmt, int, int) error) error",
		define("tx, err", calls("db.BeginTx", id("ctx"), id("nil"))),
		when(op(id("err"), "!=", id("nil")), ret(id("err"))),
		define("statement, err", calls("tx.PrepareContext", id("ctx"), id("query"))),
		when(op(id("err"), "!=", id("nil")), ret(calls("errors.Join", id("err"), calls("tx.Rollback")))),
		branch(
			define("err", calls("appendRows", id("statement"), id("offset"), id("end"))),
			op(id("err"), "!=", id("nil")),
			stmts(ret(calls("errors.Join", id("err"), calls("statement.Close"), calls("tx.Rollback")))),
			nil,
		),
		branch(
			define("err", calls("statement.Close")),
			op(id("err"), "!=", id("nil")),
			stmts(ret(calls("errors.Join", id("err"), calls("tx.Rollback")))),
			nil,
		),
		ret(calls("tx.Commit")),
	)
}
