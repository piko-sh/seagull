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

package databasesql

import (
	"go/ast"
	"go/token"
	"reflect"
	"strconv"

	"piko.sh/goastutil"

	"seagull.sh/seagull/internal/gogen"
	"seagull.sh/seagull/internal/gogen/goast"
	"seagull.sh/seagull/internal/gogen/methods"
	"seagull.sh/seagull/internal/gomodel"
	"seagull.sh/seagull/internal/sqlmodel"
)

// preparedPageName names the generated integer page variable.
const preparedPageName = "page"

// bulkColumns builds column bindings only when every argument is a scalar field or the
// driver's own primitive conversion. Other binders retain row-major evaluation.
//
// Takes query (*gogen.Query) which supplies the query being generated.
// Takes fields ([]int) which lists parameter indexes in placeholder order.
// Takes chunk (ast.Expr) which selects the rows in the chunk.
// Takes args (ast.Expr) which refers to the destination argument slice.
//
// Returns []ast.Stmt which binds each column, or is nil when row-wise binding is needed.
func (s *sqlDriver) bulkColumns(query *gogen.Query, fields []int, chunk, args ast.Expr) []ast.Stmt {
	results := make([]ast.Expr, len(fields))
	potentialBox := false
	for slot, index := range fields {
		p := &query.Analysed.Parameters[index]
		kind := bulkScalarKind(query, p)
		if kind == reflect.Invalid {
			return nil
		}
		binding := query.Binding(p, gogen.BindValue)
		if binding.Plain() {
			results[slot] = methods.ParameterType(query, p)
		} else if cast := binding.ScalarCast(); cast != "" {
			results[slot] = goastutil.CachedIdent(cast)
		} else {
			return nil
		}
		if p.Nullable || canBoxScalar(kind) || !binding.Plain() {
			potentialBox = true
		}
	}
	if !potentialBox {
		return nil
	}
	columns := make([]ast.Stmt, 0, len(fields))
	for slot, index := range fields {
		field := goastutil.SelectorExpr("item", query.Naming.ParameterFields[index])
		p := &query.Analysed.Parameters[index]
		bound := query.Bind(query.Binding(p, gogen.BindValue), field, nil)
		read := &ast.FuncLit{
			Type: &ast.FuncType{
				Params:  goastutil.FieldList(goastutil.Field("item", goastutil.CachedIdent(query.Naming.Params))),
				Results: goastutil.FieldList(goastutil.Field("", results[slot])),
			},
			Body: goastutil.BlockStmt(goastutil.ReturnStmt(bound)),
		}
		call := goastutil.CallExpr(goastutil.CachedIdent(s.vocabulary.Helper(gogen.SuffixBulkColumn)), args, chunk,
			goastutil.IntLit(slot), goastutil.IntLit(len(fields)), read)
		columns = append(columns, goastutil.ExprStmt(call))
	}
	return columns
}

// bulkScalarKind identifies a scalar with a driver-planned binding.
//
// Takes query (*gogen.Query) which supplies the query's type choices.
// Takes p (*sqlmodel.QueryParameter) which is the parameter.
//
// Returns reflect.Kind which is the chosen Go type's builtin kind, or reflect.Invalid for
// a slice, optional or overridden parameter.
func bulkScalarKind(query *gogen.Query, p *sqlmodel.QueryParameter) reflect.Kind {
	if p.IsSlice || p.IsOptional || gomodel.ParameterOverride(query.Types, p) != nil {
		return reflect.Invalid
	}
	return gogen.BuiltinKind(gogen.ChosenGoType(query.Types, nil, p.SQLType, false))
}

// canBoxScalar reports whether the values of this scalar kind can require a separate box.
//
// Takes kind (reflect.Kind) which is the scalar's kind.
//
// Returns bool which is false for invalid, bool, int8 and uint8 kinds.
func canBoxScalar(kind reflect.Kind) bool {
	return kind != reflect.Invalid && kind != reflect.Bool && kind != reflect.Int8 && kind != reflect.Uint8
}

// preparedExec builds the setup and execution statements for one prepared row.
//
// Takes query (*gogen.Query) which supplies the query being generated.
// Takes columns ([]int) which lists parameter indexes in placeholder order.
//
// Returns []ast.Stmt which initialises the binding state.
// Returns []ast.Stmt which binds and submits one row.
// Returns ast.Stmt which submits one row without caching, or is nil when unused.
func (s *sqlDriver) preparedExec(query *gogen.Query, columns []int) (setup, statements []ast.Stmt, direct ast.Stmt) {
	values := make([]ast.Expr, len(columns))
	left, cached := -1, 0
	for slot, index := range columns {
		p := &query.Analysed.Parameters[index]
		values[slot] = goastutil.SelectorExpr(identItem, query.Naming.ParameterFields[index])
		kind := bulkScalarKind(query, p)
		if p.Nullable || !canBoxScalar(kind) {
			continue
		}
		if left < 0 {
			left = slot
			continue
		}
		first := bulkScalarKind(query, &query.Analysed.Parameters[columns[left]])
		firstSlot, secondSlot := left, slot
		helper := gogen.SuffixBulkPair
		var operands []ast.Expr
		if isPreparedIntegerText(first, kind) {
			if first == reflect.String {
				firstSlot, secondSlot = slot, left
			}
			helper, operands, direct = preparedIntegerTextBinding(query, columns, values, firstSlot, secondSlot, cached, len(statements) == 0)
			cached++
		} else {
			operands = []ast.Expr{values[firstSlot], values[secondSlot]}
		}
		a, b := "arg"+strconv.Itoa(firstSlot), "arg"+strconv.Itoa(secondSlot)
		call := goastutil.CallExpr(goastutil.CachedIdent(s.vocabulary.Helper(helper)), operands...)
		statements = append(statements, goastutil.DefineStmtMulti([]string{a, b}, call))
		values[firstSlot], values[secondSlot] = goastutil.CachedIdent(a), goastutil.CachedIdent(b)
		left = -1
	}
	if cached > 0 {
		setup = []ast.Stmt{goastutil.VarDecl(goast.IdentArgs, &ast.ArrayType{Len: goastutil.IntLit(cached), Elt: goastutil.CachedIdent(s.vocabulary.Helper("BulkText"))})}
	}
	if direct != nil {
		pageType := goastutil.CachedIdent(s.vocabulary.Helper("BulkInt64Page"))
		total := goastutil.CallExpr(goastutil.CachedIdent("len"), goastutil.CachedIdent(query.Naming.ParamsArgument))
		init := goastutil.CompositeLit(pageType, goastutil.KeyValueIdent("total", total),
			goastutil.KeyValueIdent("deadline", goastutil.CachedIdent(s.vocabulary.Helper("BulkPageObservation"))))
		setup = append(setup, goastutil.DefineStmt(preparedPageName, init))
	}
	return setup, append(statements, preparedExecution(values)), direct
}

// anotherPreparedPair reports whether two further columns could be paired.
//
// Takes query (*gogen.Query) which supplies the query being generated.
// Takes columns ([]int) which lists parameter indexes in placeholder order.
//
// Returns bool which reports whether another pair is available.
func anotherPreparedPair(query *gogen.Query, columns []int) bool {
	seen := false
	for _, index := range columns {
		p := &query.Analysed.Parameters[index]
		if !p.Nullable && canBoxScalar(bulkScalarKind(query, p)) {
			if seen {
				return true
			}
			seen = true
		}
	}
	return false
}

// directPreparedRow binds fields in placeholder order after a page declines.
//
// Takes query (*gogen.Query) which supplies the query being generated.
// Takes columns ([]int) which lists parameter indexes in placeholder order.
//
// Returns ast.Stmt which executes the prepared statement for one row.
func directPreparedRow(query *gogen.Query, columns []int) ast.Stmt {
	values := make([]ast.Expr, len(columns))
	for slot, index := range columns {
		values[slot] = goastutil.SelectorExpr(identItem, query.Naming.ParameterFields[index])
	}
	return preparedExecution(values)
}

// preparedExecution builds the call that submits a prepared row and checks its error.
//
// Takes values ([]ast.Expr) which lists argument expressions in placeholder order.
//
// Returns ast.Stmt which executes the statement and returns any error.
func preparedExecution(values []ast.Expr) ast.Stmt {
	exec := goastutil.CallExpr(goastutil.SelectorExpr(identStatement, "ExecContext"), append([]ast.Expr{goastutil.CachedIdent(goast.IdentCtx)}, values...)...)
	return goastutil.IfStmt(goastutil.DefineStmtMulti([]string{goast.IdentBlank, goast.IdentErr}, exec),
		errNotNil(), goastutil.BlockStmt(goastutil.ReturnStmt(goastutil.CachedIdent(goast.IdentErr))))
}

// preparedIntegerTextBinding uses a page only for a single pair with a canonical int64.
//
// Takes query (*gogen.Query) which supplies the query being generated.
// Takes columns ([]int) which lists parameter indexes in placeholder order.
// Takes values ([]ast.Expr) which lists argument expressions in placeholder order.
// Takes number (int) which indexes the integer argument.
// Takes text (int) which indexes the string argument.
// Takes cached (int) which selects the memo for this pair.
// Takes firstPair (bool) which reports whether this is the first pair.
//
// Returns string which names the binding helper.
// Returns []ast.Expr which supplies its arguments.
// Returns ast.Stmt which submits the row directly when the page declines, or is nil.
func preparedIntegerTextBinding(query *gogen.Query, columns []int, values []ast.Expr, number, text, cached int, firstPair bool) (string, []ast.Expr, ast.Stmt) {
	memo := &ast.UnaryExpr{Op: token.AND, X: goastutil.IndexExpr(goastutil.CachedIdent(goast.IdentArgs), goastutil.IntLit(cached))}
	if !firstPair || bulkScalarKind(query, &query.Analysed.Parameters[columns[number]]) != reflect.Int64 || anotherPreparedPair(query, columns[max(number, text)+1:]) {
		return gogen.SuffixBulkIntegerText, []ast.Expr{memo, values[number], values[text]}, nil
	}
	address := &ast.UnaryExpr{Op: token.AND, X: goastutil.CachedIdent(preparedPageName)}
	return gogen.SuffixBulkBindPage, []ast.Expr{address, memo, goastutil.CachedIdent(identIndex), values[number], values[text]}, directPreparedRow(query, columns)
}

// isPreparedIntegerText identifies either placeholder order of an integer and string.
//
// Takes first (reflect.Kind) which is the first placeholder's kind.
// Takes kind (reflect.Kind) which is the second placeholder's kind.
//
// Returns bool which is true when one kind is a string and the other an integer.
func isPreparedIntegerText(first, kind reflect.Kind) bool {
	firstInteger := reflect.Int <= first && first <= reflect.Uintptr
	secondInteger := reflect.Int <= kind && kind <= reflect.Uintptr
	return first == reflect.String && secondInteger || kind == reflect.String && firstInteger
}
