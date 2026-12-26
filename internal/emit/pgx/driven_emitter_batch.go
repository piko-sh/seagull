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

package pgx

import (
	"errors"
	"fmt"
	"go/ast"
	"go/token"

	"piko.sh/goastutil"

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/emit/emitkit"
	"seagull.sh/seagull/internal/emit/internal/multirow"
	"seagull.sh/seagull/internal/gogen"
	"seagull.sh/seagull/internal/gogen/goast"
	"seagull.sh/seagull/internal/gogen/methods"
	"seagull.sh/seagull/internal/gomodel"
	"seagull.sh/seagull/internal/sqllex"
	"seagull.sh/seagull/internal/sqlmodel"
)

const (
	// identTag is the local holding the command tag of a queued statement.
	identTag = "tag"

	// identItem is the local holding one row's parameters.
	identItem = "item"

	// identCloseErr is the local holding the error closing a failed batch reports.
	identCloseErr = "closeErr"
)

var (
	// errExpandedBatch reports a batch query whose SQL expands a slice per call, which a
	// queued statement cannot.
	errExpandedBatch = errors.New("a batch query cannot expand a slice parameter per row")
)

// buildBatchMethod builds a method that sends rows through a pgx.Batch.
//
// The generated method queues each row's statement, sends the batch and checks its
// results. Enum containers are converted to ordinary strings before binding.
//
// Takes query (*gogen.Query) which is the query being generated.
// Takes vocabulary (gogen.Vocabulary) which names the generated helpers.
//
// Returns *ast.FuncDecl which is the batch method declaration.
// Returns error when the statement expands a slice parameter.
func buildBatchMethod(query *gogen.Query, vocabulary gogen.Vocabulary) (*ast.FuncDecl, error) {
	bulk := planBulkScalars(query, gogen.BindValue)
	queueArguments := []ast.Expr{goastutil.CachedIdent(query.Naming.SQLConstant)}
	for _, argument := range query.Rendered.Arguments {
		if argument.Expand {
			return nil, fmt.Errorf("query %s: %w", query.Analysed.Name, errExpandedBatch)
		}
		field := goastutil.SelectorExprFrom(goastutil.CachedIdent(identItem), query.Naming.ParameterFields[argument.Parameter])
		queueArguments = append(queueArguments, bulk.bind(&query.Analysed.Parameters[argument.Parameter], field))
	}
	parametersArgument := goastutil.CachedIdent(query.Naming.ParamsArgument)
	queueRows := &ast.RangeStmt{
		Key: nil, Value: nil, Tok: token.ILLEGAL,
		X: parametersArgument,
		Body: goastutil.BlockStmt(goastutil.ExprStmt(goastutil.CallExpr(
			goastutil.SelectorExprFrom(goastutil.CachedIdent(goast.IdentBatch), "Queue"), queueArguments...))),
	}
	if len(query.Rendered.Arguments) > 0 {
		queueRows.Key = goastutil.CachedIdent(goast.IdentBlank)
		queueRows.Value = goastutil.CachedIdent(identItem)
		queueRows.Tok = token.DEFINE
		if len(bulk.fields) > 0 {
			queueRows.Key = goastutil.CachedIdent(identRowIndex)
			queueRows.Body.List = append(bulk.prepare(queueRows.Value, queueRows.Key), queueRows.Body.List...)
		}
	}
	capacity := goastutil.CallExpr(goastutil.CachedIdent("len"), parametersArgument)
	return sendBatchMethod(query, vocabulary, bulk.storage(), []ast.Stmt{queueRows}, capacity), nil
}

// canQueueChunks selects plain INSERTs whose complete VALUES row consists of parameters.
// A CTE, expression or trailing clause keeps its per-item execution.
//
// Takes query (*gogen.Query) which supplies the query being generated.
// Takes info (*dialect.Facts) which supplies the dialect's SQL and binding limits.
//
// Returns bool which reports whether a chunk can be queued as one statement.
func canQueueChunks(query *gogen.Query, info *dialect.Facts) bool {
	if info.MaxParameters <= 0 {
		return false
	}
	scanner := sqllex.NewScanner(info.Lexical, query.Analysed.SQL)
	first, ok := scanner.NextSignificant()
	if !ok || !first.IsWord("INSERT") {
		return false
	}
	if emitkit.ClausesAfterValues(query.Analysed, &info.Lexical) {
		return false
	}
	limit := emitkit.BindLimit{Form: query.Renderer.Form, Limit: info.MaxParameters}
	return len(emitkit.CheckBatch(query.Analysed, emitkit.BatchColumns, limit)) == 0
}

// buildChunkedBatch sends the multi-row statements through one pgx batch. Its implicit
// transaction still includes every input row, including the final chunk.
//
// Takes query (*gogen.Query) which supplies the query being generated.
// Takes vocabulary (gogen.Vocabulary) which names the generated helpers.
// Takes info (*dialect.Facts) which supplies the dialect's SQL and binding limits.
//
// Returns *ast.FuncDecl which declares the chunked batch method.
// Returns error when the query cannot be rendered as a multi-row statement.
func buildChunkedBatch(query *gogen.Query, vocabulary gogen.Vocabulary, info *dialect.Facts) (*ast.FuncDecl, error) {
	bulk := planBulkScalars(query, gogen.BindValue)
	spec := multirow.Spec{
		Columns: nil,
		Bind: func(access ast.Expr, parameter *sqlmodel.QueryParameter, _ ast.Expr) ast.Expr {
			return bulk.bind(parameter, access)
		},
		Limit: info.MaxParameters, Connection: pgxConnection, Lead: nil, PerRow: false, Counted: false, Static: false,
		Vocabulary: vocabulary,
	}
	loop, width, err := multirow.Chunks(query, &spec, bulk.prepare, func(text, args ast.Expr) ast.Stmt {
		return goastutil.ExprStmt(&ast.CallExpr{Fun: goastutil.SelectorExpr(goast.IdentBatch, "Queue"), Args: []ast.Expr{text, args}, Ellipsis: 1})
	})
	if err != nil {
		return nil, err
	}
	rows := goastutil.CallExpr(goastutil.CachedIdent("len"), goastutil.CachedIdent(query.Naming.ParamsArgument))
	capacity := &ast.BinaryExpr{X: &ast.BinaryExpr{X: rows, Op: token.ADD, Y: goastutil.IntLit(width - 1)}, Op: token.QUO, Y: goastutil.IntLit(width)}
	return sendBatchMethod(query, vocabulary, bulk.storage(), loop, capacity), nil
}

// sendBatchMethod consumes each queued result and preserves deferred errors from Close.
//
// Takes query (*gogen.Query) which supplies the query being generated.
// Takes vocabulary (gogen.Vocabulary) which names the generated helpers.
// Takes storage ([]ast.Stmt) which declares storage for the bound row values.
// Takes queueRows ([]ast.Stmt) which queues statements for the batch.
// Takes capacity (ast.Expr) which computes the initial queue capacity.
//
// Returns *ast.FuncDecl which declares the method that sends the queued batch.
func sendBatchMethod(query *gogen.Query, vocabulary gogen.Vocabulary, storage []ast.Stmt, queueRows []ast.Stmt, capacity ast.Expr) *ast.FuncDecl {
	body := storage
	body = append(body,
		goastutil.DefineStmt(goast.IdentBatch, goastutil.AddressExpr(goastutil.CompositeLit(pgxSelector(query, "Batch"),
			goastutil.KeyValueIdent("QueuedQueries", goastutil.CallExpr(goastutil.CachedIdent("make"),
				&ast.ArrayType{Elt: goastutil.StarExpr(pgxSelector(query, "QueuedQuery"))},
				goastutil.IntLit(0), capacity))))),
	)
	body = append(body, queueRows...)
	body = append(body,
		goastutil.DefineStmt(goast.IdentResults, goastutil.CallExpr(
			goastutil.SelectorExprFrom(goastutil.SelectorExprFrom(goastutil.CachedIdent(goast.IdentQueriesReceiver), pgxConnection.Writer), "SendBatch"),
			goastutil.CachedIdent(goast.IdentCtx), goastutil.CachedIdent(goast.IdentBatch))),
	)
	body = append(body, consumeResults(query, vocabulary)...)
	return batchDeclaration(query, goastutil.FieldList(goastutil.Field("", goastutil.CachedIdent(identError))), body)
}

// consumeResults builds the statements that read every queued result and close the batch.
// A query that asks for a complete batch counts the rows written and compares them with
// the rows given after the close.
//
// Takes query (*gogen.Query) which supplies the query being generated.
// Takes vocabulary (gogen.Vocabulary) which names the generated helpers.
//
// Returns []ast.Stmt which holds the statements.
func consumeResults(query *gogen.Query, vocabulary gogen.Vocabulary) []ast.Stmt {
	next := goastutil.CallExpr(goastutil.SelectorExprFrom(goastutil.CachedIdent(goast.IdentResults), "Exec"))
	failed := &ast.BinaryExpr{X: goastutil.CachedIdent(goast.IdentErr), Op: token.NEQ, Y: goastutil.CachedIdent(goast.IdentNil)}
	stop := goastutil.BlockStmt(closeAfterFailure(query)...)
	queued := goastutil.SelectorExpr(goast.IdentBatch, "QueuedQueries")
	if !query.Analysed.Complete {
		return []ast.Stmt{
			&ast.RangeStmt{X: queued, Body: goastutil.BlockStmt(
				goastutil.IfStmt(goastutil.DefineStmtMulti([]string{goast.IdentBlank, goast.IdentErr}, next), failed, stop))},
			goastutil.ReturnStmt(closeResults()),
		}
	}
	return []ast.Stmt{
		goastutil.VarDecl(goast.IdentRows, goastutil.CachedIdent("int64")),
		&ast.RangeStmt{X: queued, Body: goastutil.BlockStmt(
			goastutil.DefineStmtMulti([]string{identTag, goast.IdentErr}, next),
			goastutil.IfStmt(nil, failed, stop),
			&ast.AssignStmt{Lhs: []ast.Expr{goastutil.CachedIdent(goast.IdentRows)}, Tok: token.ADD_ASSIGN,
				Rhs: []ast.Expr{goastutil.CallExpr(goastutil.SelectorExpr(identTag, "RowsAffected"))}},
		)},
		goastutil.IfStmt(goastutil.DefineStmt(goast.IdentErr, closeResults()), failed,
			goastutil.BlockStmt(goastutil.ReturnStmt(goastutil.CachedIdent(goast.IdentErr)))),
		goastutil.ReturnStmt(vocabulary.CompleteBatch(query.Naming.ParamsArgument)),
	}
}

// closeAfterFailure builds the statements that end a batch whose statement failed. They
// close the batch's results and return the statement's error, joined with the error the
// close reports when that is another error, so a failure that arrives only as the batch
// is closed is not lost.
//
// Takes query (*gogen.Query) which collects the file's imports.
//
// Returns []ast.Stmt which are the statements.
func closeAfterFailure(query *gogen.Query) []ast.Stmt {
	errorsCall := func(name string, arguments ...ast.Expr) ast.Expr {
		return goastutil.CallExpr(query.Imports.AddType(gomodel.GoType{Composite: nil, Package: "errors", Name: name}), arguments...)
	}
	closed := goastutil.CachedIdent(identCloseErr)
	failure := goastutil.CachedIdent(goast.IdentErr)
	return []ast.Stmt{
		goastutil.IfStmt(
			goastutil.DefineStmt(identCloseErr, closeResults()),
			&ast.BinaryExpr{
				X:  &ast.BinaryExpr{X: closed, Op: token.NEQ, Y: goastutil.CachedIdent(goast.IdentNil)},
				Op: token.LAND,
				Y:  &ast.UnaryExpr{Op: token.NOT, X: errorsCall("Is", closed, failure)},
			},
			goastutil.BlockStmt(goastutil.ReturnStmt(errorsCall("Join", failure, closed))),
		),
		goastutil.ReturnStmt(failure),
	}
}

// closeResults builds the call that closes a batch's results, which reports the first
// error the batch met, one arriving only with its end included.
//
// Returns ast.Expr which is the call.
func closeResults() ast.Expr {
	return goastutil.CallExpr(goastutil.SelectorExprFrom(goastutil.CachedIdent(goast.IdentResults), "Close"))
}

// batchDeclaration wraps a batch or copyfrom method body in its declaration, taking the
// context and the slice of the query's Params struct.
//
// Takes query (*gogen.Query) which names the method, its argument and its struct.
// Takes results (*ast.FieldList) which are the method's results.
// Takes body ([]ast.Stmt) which is the method body.
//
// Returns *ast.FuncDecl which is the method declaration.
func batchDeclaration(query *gogen.Query, results *ast.FieldList, body []ast.Stmt) *ast.FuncDecl {
	return &ast.FuncDecl{
		Recv: methods.Receiver(),
		Name: goastutil.CachedIdent(query.Naming.Method),
		Type: &ast.FuncType{
			Params: goastutil.FieldList(
				goastutil.Field(goast.IdentCtx, query.Imports.AddType(gomodel.GoType{Composite: nil, Package: "context", Name: "Context"})),
				goastutil.Field(query.Naming.ParamsArgument, &ast.ArrayType{Elt: goastutil.CachedIdent(query.Naming.Params)}),
			),
			Results: results,
		},
		Body: goastutil.BlockStmt(body...),
	}
}

// pgxSelector refers to a declaration of the pgx package by the qualifier the file
// imports it under.
//
// Takes query (*gogen.Query) which collects the file's imports.
// Takes name (string) which is the declaration's name.
//
// Returns ast.Expr which is the qualified name.
func pgxSelector(query *gogen.Query, name string) ast.Expr {
	return query.Imports.AddType(gomodel.GoType{Composite: nil, Package: importPgx, Name: name})
}
