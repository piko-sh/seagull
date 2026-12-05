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

package methods

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"

	"piko.sh/goastutil"

	"seagull.sh/seagull/internal/gogen"
	"seagull.sh/seagull/internal/gogen/goast"
	"seagull.sh/seagull/internal/gomodel"
)

const (
	// embeddedRowsVariable names the generated embedding scratch value.
	embeddedRowsVariable = "embedRows"

	// identScanArgs names the scan destinations a row loop shares between rows.
	identScanArgs = "scanArgs"

	// identMore names the flag a row loop keeps going on while Next finds another row.
	identMore = "more"
)

// ScanRows builds a row loop, sharing scan storage for known value types.
//
// Its body reads the scan result and may continue to the next row, return, or yield a
// value. Scratch storage is created only after Next finds the first row, and so are the
// statements first holds, such as the allocation of the results with their capacity.
//
// Takes emission (*gogen.PackagePlan) which holds the package plan, driver and imports.
// Takes query (*gogen.Query) which is the planned query being emitted.
// Takes first ([]ast.Stmt) which run once Next finds the first row, or is empty.
// Takes body (func(Scan, *ast.CallExpr) []ast.Stmt) which builds the loop body from the
// scan plan and rows.Scan call.
//
// Returns ast.Stmt which scans rows with reusable storage when the mapped types allow it.
func ScanRows(emission *gogen.PackagePlan, query *gogen.Query, first []ast.Stmt, body func(Scan, *ast.CallExpr) []ast.Stmt) ast.Stmt {
	scan := BuildScan(emission, query)
	var setup, reset []ast.Stmt
	reusable := false
	if reusableScan(query) {
		setup, reset = scan.rawStorage()
		reusable = true
	}
	if hasEmbeddedColumns(query.Analysed) {
		if planned, declarations, clearing, ok := reusableEmbedScan(emission, query); ok {
			scan, setup, reset, reusable = planned, declarations, clearing, true
		}
	}
	if reusable && emission.Driver.Connection.RowIsInterface && len(setup) == 0 {
		return blockRows(query, scan, first, body)
	}
	call := goastutil.CallExpr(goastutil.SelectorExpr(goast.IdentRows, "Scan"), scan.Arguments...)
	row := goastutil.VarDecl(goast.IdentRow, goastutil.CachedIdent(query.Naming.Row))
	if !reusable {
		allocations, written := BuildEmbedPreAllocStatements(query), body(scan, call)
		statements := make([]ast.Stmt, 0, 1+len(allocations)+len(scan.Declarations)+len(written))
		statements = append(statements, row)
		statements = append(statements, allocations...)
		statements = append(statements, scan.Declarations...)
		statements = append(statements, written...)
		if len(first) == 0 {
			return &ast.ForStmt{Cond: nextRow(), Body: goastutil.BlockStmt(statements...)}
		}
		return &ast.IfStmt{Cond: nextRow(), Body: goastutil.BlockStmt(append(slices.Clip(first), remainingRows(statements))...)}
	}
	destinations := goastutil.DefineStmt(identScanArgs, goastutil.CompositeLit(
		&ast.ArrayType{Elt: goastutil.CachedIdent(goast.IdentAny)}, scan.Arguments...))
	call.Args = []ast.Expr{goastutil.CachedIdent(identScanArgs)}
	call.Ellipsis = token.Pos(1)
	written := body(scan, call)
	statements := make([]ast.Stmt, 0, 1+len(reset)+len(written))
	statements = append(statements, goastutil.AssignStmt(goastutil.CachedIdent(goast.IdentRow),
		goastutil.CompositeLit(goastutil.CachedIdent(query.Naming.Row))))
	statements = append(statements, reset...)
	statements = append(statements, written...)
	prepared := slices.Concat(first, []ast.Stmt{row})
	prepared = append(prepared, setup...)
	prepared = append(prepared, destinations, remainingRows(statements))
	return &ast.IfStmt{Cond: nextRow(), Body: goastutil.BlockStmt(prepared...)}
}

// blockRows builds the row loop of a driver whose rows.Scan is an interface method.
//
// Every destination escapes through such a method, so the row and its destinations are
// allocated together as one block once Next finds the first row, rather than as a row and
// a slice of destinations. The row is reached through a pointer into the block, set back
// to its zero value before each row.
//
// Takes query (*gogen.Query) which is the planned query being emitted.
// Takes scan (Scan) which reads the row into fields of row and needs no other storage.
// Takes first ([]ast.Stmt) which run once Next finds the first row, or is empty.
// Takes body (func(Scan, *ast.CallExpr) []ast.Stmt) which builds the loop body from the
// scan plan and rows.Scan call.
//
// Returns ast.Stmt which is the loop inside `if rows.Next() { ... }`.
func blockRows(query *gogen.Query, scan Scan, first []ast.Stmt, body func(Scan, *ast.CallExpr) []ast.Stmt) ast.Stmt {
	targetsType := &ast.ArrayType{Len: goastutil.IntLit(len(scan.Arguments)), Elt: goastutil.CachedIdent(goast.IdentAny)}
	block := &ast.StructType{Fields: goastutil.FieldList(
		goastutil.Field(goast.IdentRow, goastutil.CachedIdent(query.Naming.Row)),
		goastutil.Field(fieldTargets, targetsType),
	)}
	targets := goastutil.SelectorExpr(identScanned, fieldTargets)
	call := &ast.CallExpr{Fun: goastutil.SelectorExpr(goast.IdentRows, "Scan"), Args: []ast.Expr{&ast.SliceExpr{X: targets}}, Ellipsis: 1}
	scan.row = &ast.StarExpr{X: goastutil.CachedIdent(goast.IdentRow)}
	written := body(scan, call)
	statements := make([]ast.Stmt, 0, 1+len(written))
	statements = append(statements, rowAssignment(&ast.StarExpr{X: goastutil.CachedIdent(goast.IdentRow)}, token.ASSIGN,
		goastutil.CompositeLit(goastutil.CachedIdent(query.Naming.Row))))
	statements = append(statements, written...)
	prepared := slices.Concat(first, []ast.Stmt{
		rowAssignment(goastutil.CachedIdent(identScanned), token.DEFINE, goastutil.AddressExpr(goastutil.CompositeLit(block))),
		rowAssignment(goastutil.CachedIdent(goast.IdentRow), token.DEFINE, goastutil.AddressExpr(goastutil.SelectorExpr(identScanned, goast.IdentRow))),
		rowAssignment(goastutil.SelectorExpr(identScanned, fieldTargets), token.ASSIGN, goastutil.CompositeLit(targetsType, scan.Arguments...)),
		remainingRows(statements),
	})
	return &ast.IfStmt{Cond: nextRow(), Body: goastutil.BlockStmt(prepared...)}
}

// rowAssignment builds an assignment whose operands can grow independently.
//
// Takes left (ast.Expr) which selects the assignment target.
// Takes operator (token.Token) which selects the assignment operator.
// Takes right (ast.Expr) which supplies the assigned value.
//
// Returns *ast.AssignStmt which assigns the right operand to the left operand.
func rowAssignment(left ast.Expr, operator token.Token, right ast.Expr) *ast.AssignStmt {
	storage := new(struct {
		operands  [2]ast.Expr
		statement ast.AssignStmt
	})
	storage.operands = [2]ast.Expr{left, right}
	storage.statement = ast.AssignStmt{
		Lhs: storage.operands[:1:1],
		Tok: operator,
		Rhs: storage.operands[1:],
	}
	return &storage.statement
}

// nextRow returns the call rows.Next().
//
// Returns *ast.CallExpr which is the call.
func nextRow() *ast.CallExpr {
	return goastutil.CallExpr(goastutil.SelectorExpr(goast.IdentRows, "Next"))
}

// remainingRows returns the loop that runs its body for the row Next has found and then
// for each further row, as `for more := true; more; more = rows.Next() { ... }`.
//
// Takes statements ([]ast.Stmt) which are the loop's body.
//
// Returns *ast.ForStmt which is the loop.
func remainingRows(statements []ast.Stmt) *ast.ForStmt {
	return &ast.ForStmt{
		Init: rowAssignment(goastutil.CachedIdent(identMore), token.DEFINE, goastutil.CachedIdent(identTrue)),
		Cond: goastutil.CachedIdent(identMore),
		Post: rowAssignment(goastutil.CachedIdent(identMore), token.ASSIGN, nextRow()),
		Body: goastutil.BlockStmt(statements...),
	}
}

// reusableEmbedScan keeps supported nullable embed fields in independent scratch storage.
// Returned embeds are allocated only for present rows, copying the fields rather than
// retaining an address into the storage used by the next scan.
//
// Takes emission (*gogen.PackagePlan) which holds the package plan, driver and imports.
// Takes query (*gogen.Query) which is the planned query being emitted.
//
// Returns Scan which describes reusable destinations and embed completion.
// Returns []ast.Stmt which declares scratch storage before the scan loop.
// Returns []ast.Stmt which clears scratch fields before each row.
// Returns bool which reports whether every embed can safely reuse storage.
func reusableEmbedScan(emission *gogen.PackagePlan, query *gogen.Query) (scan Scan, setup, reset []ast.Stmt, reusable bool) {
	groups := embedGroups(query)
	byColumn := embedColumns(groups)
	if !reusableReads(query) {
		return Scan{}, nil, nil, false
	}
	var fields []*ast.Field
	var finish []ast.Stmt
	for _, group := range groups {
		if !group.IsOuter {
			continue
		}
		sentinel, found := nilableSentinel(query, group.Columns)
		sentinelType := ColumnGoType(query, sentinel)
		if !found || (!strings.HasPrefix(sentinelType.Name, "*") && !gomodel.IsNullValue(sentinelType)) {
			return Scan{}, nil, nil, false
		}
		fields = append(fields, goastutil.Field(group.naming.Field, goastutil.CachedIdent(group.naming.Type)))
		holder := goastutil.SelectorExpr(embeddedRowsVariable, group.naming.Field)
		values := embedCopies(query, group, holder)
		finish = append(finish, &ast.IfStmt{
			Cond: presenceTest(goastutil.SelectorExprFrom(holder, query.Naming.ColumnFields[sentinel]), sentinelType),
			Body: goastutil.BlockStmt(goastutil.AssignStmt(goastutil.SelectorExpr(goast.IdentRow, group.naming.Field),
				goastutil.AddressExpr(goastutil.CompositeLit(goastutil.CachedIdent(group.naming.Type), values...)))),
		})
	}
	scan = buildScan(emission, query, func(index int) ast.Expr {
		holder := ast.Expr(goastutil.CachedIdent(goast.IdentRow))
		if group := byColumn[index]; group != nil {
			if group.IsOuter {
				holder = goastutil.CachedIdent(embeddedRowsVariable)
			}
			holder = goastutil.SelectorExprFrom(holder, group.naming.Field)
		}
		return goastutil.SelectorExprFrom(holder, query.Naming.ColumnFields[index])
	})
	if len(scan.Declarations)+len(scan.Conversions)+len(scan.Checked) != 0 {
		return Scan{}, nil, nil, false
	}
	scan.Conversions, scan.embedsFinal = finish, true
	if len(fields) == 0 {
		return scan, nil, nil, true
	}
	scratch := &ast.StructType{Fields: goastutil.FieldList(fields...)}
	return scan, []ast.Stmt{goastutil.VarDecl(embeddedRowsVariable, scratch)},
		[]ast.Stmt{goastutil.AssignStmt(goastutil.CachedIdent(embeddedRowsVariable), goastutil.CompositeLit(scratch))}, true
}

// reusableScan reports whether every flat column's prepared read can reuse its
// destination.
//
// Takes query (*gogen.Query) which supplies the query being generated.
//
// Returns bool which reports whether the scan destinations can be reused across rows.
func reusableScan(query *gogen.Query) bool {
	return !hasEmbeddedColumns(query.Analysed) && reusableReads(query)
}

// reusableReads checks the ownership decision of every column in one row.
//
// Takes query (*gogen.Query) which supplies the query being generated.
//
// Returns bool which reports whether the scan destinations can be reused across rows.
func reusableReads(query *gogen.Query) bool {
	for _, read := range query.Reads {
		if read.Retains {
			return false
		}
	}
	return true
}

// embedCopies builds field values that retain no address into the reusable outer struct.
//
// Takes query (*gogen.Query) which is the planned query being emitted.
// Takes group (embedGroup) which is the embed whose fields are copied.
// Takes holder (ast.Expr) which reads the scratch struct holding the scanned fields.
//
// Returns []ast.Expr which initialises independent embed fields from the scratch storage.
func embedCopies(query *gogen.Query, group embedGroup, holder ast.Expr) []ast.Expr {
	values := make([]ast.Expr, 0, len(group.Columns))
	for _, column := range group.Columns {
		name := query.Naming.ColumnFields[column]
		values = append(values, goastutil.KeyValueIdent(name, goastutil.SelectorExprFrom(holder, name)))
	}
	return values
}

// embedColumns indexes the planned embed group of each output column.
//
// Takes groups ([]embedGroup) which holds the query's embed groups.
//
// Returns map[int]*embedGroup which maps each embedded column index to its group.
func embedColumns(groups []embedGroup) map[int]*embedGroup {
	byColumn := make(map[int]*embedGroup)
	for index := range groups {
		for _, column := range groups[index].Columns {
			byColumn[column] = &groups[index]
		}
	}

	return byColumn
}
