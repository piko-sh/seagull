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

// databasesqlDuckdbAppendingTemplate generates
// internal/emit/databasesql/internal/source/duckdb_appending.go.
var databasesqlDuckdbAppendingTemplate = Template{
	Declarations: databasesqlDuckdbAppendingDeclarations,
	Path:         "internal/emit/databasesql/internal/source/duckdb_appending.go",
	Package:      "source",
	Imports: []string{
		"context",
		"database/sql",
		"database/sql/driver",
		"errors",
	},
	Ignored: false,
}

// databasesqlDuckdbAppendingDeclarations builds the declarations of duckdb_appending.go.
//
// Returns []ast.Decl which holds them in source order.
func databasesqlDuckdbAppendingDeclarations() []ast.Decl {
	return []ast.Decl{
		databasesqlDuckdbAppendingSglDuckDBAppendsFloat32(),
		databasesqlDuckdbAppendingSglDuckDBContextRows(),
		databasesqlDuckdbAppendingSglDuckDBAppender(),
		databasesqlDuckdbAppendingSglDuckDBAppend(),
		databasesqlDuckdbAppendingSglDuckDBAppendChunk(),
		databasesqlDuckdbAppendingSglDuckDBAppendRow(),
		databasesqlDuckdbAppendingSglDuckDBAppendFloat32Pointer(),
	}
}

// databasesqlDuckdbAppendingSglDuckDBAppendsFloat32 builds the sglDuckDBAppendsFloat32
// declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDuckdbAppendingSglDuckDBAppendsFloat32() ast.Decl {
	return directed(
		single("const", value("sglDuckDBAppendsFloat32", nil, id("true"))),
		"inline appendsFloat32",
	)
}

// databasesqlDuckdbAppendingSglDuckDBContextRows builds the sglDuckDBContextRows
// declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDuckdbAppendingSglDuckDBContextRows() ast.Decl {
	return single("const", value("sglDuckDBContextRows", nil, num("1024")))
}

// databasesqlDuckdbAppendingSglDuckDBAppender builds the sglDuckDBAppender declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDuckdbAppendingSglDuckDBAppender() ast.Decl {
	return single(
		"type",
		named(
			"sglDuckDBAppender",
			"",
			iface(
				signatureField("AppendRow", "func(values ...driver.Value) error"),
				signatureField("Clear", "func() error"),
				signatureField("Close", "func() error"),
			),
		),
	)
}

// databasesqlDuckdbAppendingSglDuckDBAppend builds the sglDuckDBAppend declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDuckdbAppendingSglDuckDBAppend() ast.Decl {
	return function(
		"sglDuckDBAppend",
		"func(ctx context.Context, db *sql.DB, rows, chunk, columns int, open func(driver.Conn) (sglDuckDBAppender, error),\nappendRow func(sglDuckDBAppender, driver.NamedValueChecker, int, []driver.Value) error) (appended bool, failed int, err error)",
		define("conn, err", calls("db.Conn", id("ctx"))),
		when(op(id("err"), "!=", id("nil")), ret(id("true"), num("0"), id("err"))),
		later(call(inline(closure("func()", set(id("_"), calls("conn.Close")))))),
		define("values", calls("make", typ("[]driver.Value"), id("columns"))),
		loop(
			define("offset", num("0")),
			op(id("offset"), "<", id("rows")),
			assign(exprs(id("offset")), "+=", id("chunk")),
			define("end", calls("min", op(id("offset"), "+", id("chunk")), id("rows"))),
			define("opened", id("false")),
			branch(
				define(
					"err",
					calls(
						"conn.Raw",
						closure(
							"func(driverConn any) error",
							local(single("var", value("chunkErr", id("error")))),
							assign(
								exprs(id("opened"), id("chunkErr")),
								"=",
								calls(
									"sglDuckDBAppendChunk",
									id("ctx"),
									id("driverConn"),
									id("offset"),
									id("end"),
									id("values"),
									id("open"),
									id("appendRow"),
								),
							),
							ret(id("chunkErr")),
						),
					),
				),
				op(op(id("err"), "!=", id("nil")), "||", un("!", id("opened"))),
				stmts(
					when(
						op(un("!", id("opened")), "&&", op(id("offset"), "==", num("0"))),
						ret(id("false"), num("0"), id("nil")),
					),
					ret(id("true"), id("offset"), id("err")),
				),
				nil,
			),
		),
		ret(id("true"), num("0"), id("nil")),
	)
}

// databasesqlDuckdbAppendingSglDuckDBAppendChunk builds the sglDuckDBAppendChunk
// declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDuckdbAppendingSglDuckDBAppendChunk() ast.Decl {
	return function(
		"sglDuckDBAppendChunk",
		"func(ctx context.Context, driverConn any, offset, end int, values []driver.Value, open func(driver.Conn) (sglDuckDBAppender, error),\nappendRow func(sglDuckDBAppender, driver.NamedValueChecker, int, []driver.Value) error) (opened bool, err error)",
		define("raw, isConn", assert(id("driverConn"), typ("driver.Conn"))),
		define("checker, checks", assert(id("driverConn"), typ("driver.NamedValueChecker"))),
		when(op(un("!", id("isConn")), "||", un("!", id("checks"))), ret(id("false"), id("nil"))),
		define("appender, err", calls("open", id("raw"))),
		when(op(id("err"), "!=", id("nil")), ret(id("false"), id("err"))),
		loop(
			define("index", id("offset")),
			op(id("index"), "<", id("end")),
			step(id("index"), "++"),
			when(
				op(
					op(paren(op(id("index"), "-", id("offset"))), "%", id("sglDuckDBContextRows")),
					"==",
					num("0"),
				),
				set(id("err"), calls("ctx.Err")),
			),
			when(
				op(id("err"), "==", id("nil")),
				set(id("err"), calls("appendRow", id("appender"), id("checker"), id("index"), id("values"))),
			),
			when(
				op(id("err"), "!=", id("nil")),
				ret(
					id("true"),
					calls("errors.Join", id("err"), calls("appender.Clear"), calls("appender.Close")),
				),
			),
		),
		ret(id("true"), calls("appender.Close")),
	)
}

// databasesqlDuckdbAppendingSglDuckDBAppendRow builds the sglDuckDBAppendRow declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDuckdbAppendingSglDuckDBAppendRow() ast.Decl {
	return function(
		"sglDuckDBAppendRow",
		"func(appender sglDuckDBAppender, checker driver.NamedValueChecker, values []driver.Value) error",
		local(single("var", value("named", typ("driver.NamedValue")))),
		each(
			id("index"),
			id("value"),
			":=",
			id("values"),
			when(
				id("sglDuckDBAppendsFloat32"),
				branch(
					define("_, binary32", assert(id("value"), id("float32"))),
					id("binary32"),
					stmts(jump("continue", "")),
					nil,
				),
			),
			set(
				id("named"),
				composite(
					typ("driver.NamedValue"),
					kv(id("Name"), str("")),
					kv(id("Ordinal"), op(id("index"), "+", num("1"))),
					kv(id("Value"), id("value")),
				),
			),
			define("err", calls("checker.CheckNamedValue", un("&", id("named")))),
			when(
				calls("errors.Is", id("err"), sel("driver.ErrSkip")),
				assign(
					exprs(sel("named.Value"), id("err")),
					"=",
					calls("driver.DefaultParameterConverter.ConvertValue", id("value")),
				),
			),
			when(op(id("err"), "!=", id("nil")), ret(id("err"))),
			set(index(id("values"), id("index")), sel("named.Value")),
		),
		ret(spread(calls("appender.AppendRow", id("values")))),
	)
}

// databasesqlDuckdbAppendingSglDuckDBAppendFloat32Pointer builds the
// sglDuckDBAppendFloat32Pointer declaration.
//
// Returns ast.Decl which declares it.
func databasesqlDuckdbAppendingSglDuckDBAppendFloat32Pointer() ast.Decl {
	return directed(
		function(
			"sglDuckDBAppendFloat32Pointer",
			"func(value *float32) driver.Value",
			when(op(id("value"), "==", id("nil")), ret(id("nil"))),
			ret(star(id("value"))),
		),
		"when float32",
	)
}
