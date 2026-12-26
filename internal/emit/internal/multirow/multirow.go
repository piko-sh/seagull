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

// Package multirow builds batch methods that repeat VALUES rows within a statement's bind
// limit.
package multirow

import (
	"fmt"
	"go/ast"
	"go/token"
	"slices"
	"strconv"
	"strings"

	"piko.sh/goastutil"

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/emit/emitkit"
	"seagull.sh/seagull/internal/gogen"
	"seagull.sh/seagull/internal/gogen/goast"
	"seagull.sh/seagull/internal/gogen/methods"
	"seagull.sh/seagull/internal/gomodel"
	"seagull.sh/seagull/internal/sqlmodel"
)

const (
	// decimalBase is the radix of SQL placeholder numbers.
	decimalBase = 10

	// importContext is the import path of context.
	importContext = "context"

	// importStrings is the import path of strings.
	importStrings = "strings"

	// importStrconv is the import path of strconv.
	importStrconv = "strconv"

	// identOffset is the local holding the index of a chunk's first row.
	identOffset = "offset"

	// identEnd is the local holding the index past a chunk's last row.
	identEnd = "end"

	// identChunk is the local holding a chunk's rows.
	identChunk = "chunk"

	// identValues is the local the chunk's rows are written to.
	identValues = "values"

	// identIndex is the local holding a row's index within its chunk.
	identIndex = "i"

	// identItem is the local holding one row's parameters.
	identItem = "item"

	// identRowNumber is the local holding a row's index as text, which ends the names of the
	// row's named arguments.
	identRowNumber = "row"

	// identResult is the local holding a statement's result.
	identResult = "result"

	// identAffected is the local holding the rows a statement wrote.
	identAffected = "affected"

	// rowSeparatorText separates the rows of a multi-row VALUES.
	rowSeparatorText = ", "

	// chunkLabel follows a batch method's name in the label of a failed statement's error,
	// before the index of the row the statement starts at.
	chunkLabel = ": the statement starting at row "
)

var (
	// Locals lists the locals the method declares besides the shared ones, which an emitter
	// using it reserves.
	Locals = []string{identChunk, identEnd, identOffset, identValues}
)

// Binder binds one argument of a row, the item's field, through the driver's envelope,
// under the name the row binds it by for a named form.
type Binder func(access ast.Expr, parameter *sqlmodel.QueryParameter, name ast.Expr) ast.Expr

// Spec says how one driver runs the multi-row statements of a batch.
type Spec struct {
	// Bind binds one argument of a row.
	Bind Binder

	// Columns selects column-wise argument writes for a repeatable positional row. Returning
	// no statements keeps the driver's ordinary row-wise binding.
	Columns func(*gogen.Query, []int, ast.Expr, ast.Expr) []ast.Stmt

	// Lead builds a statement the method runs before its multi-row statements, such as one
	// that sends every row another way when the method's connection allows it, or is nil. It
	// is built after the statements, so the bindings are written in the same order.
	Lead func() ast.Stmt

	// Connection says how the generated code calls the connection. It names the writer field
	// and the Exec method, and says whether Exec returns a result besides the error.
	Connection gogen.Connection

	// Vocabulary names the helper labelling a failed statement's error with the row it
	// starts at, when the style asks for labelled errors.
	Vocabulary gogen.Vocabulary

	// Limit is the most arguments one statement binds.
	Limit int

	// Counted writes the placeholders without numbers when every row takes its arguments in
	// order and none twice, as bindorder.CountsPlaceholders allows.
	Counted bool

	// Static runs a single row with the query's own SQL when that binds the row alike, so
	// the method builds no text for it.
	Static bool

	// PerRow sends each row in a statement of its own rather than many rows in one, for a
	// statement whose clause after its VALUES row acts on the rows of the statement, such as
	// an upsert that may meet one key twice in a batch.
	PerRow bool
}

// batchStatement is what the multi-row method of one batch or copyfrom query writes.
type batchStatement struct {
	// spec says how the driver runs the statements.
	spec *Spec

	// query is the query being generated.
	query *gogen.Query

	// row is the query's VALUES row template.
	row emitkit.Row

	// rowsPerStatement is how many rows one statement carries.
	rowsPerStatement int

	// static reports that the query's own SQL binds a single row.
	static bool
}

// Method builds a batch or copyfrom method using multi-row INSERT statements, or one
// statement per row when the spec asks for it.
//
// Placeholders are distinct across rows and arguments retain their order. A row binding
// more arguments than one statement binds could never be sent, so it is refused here, as
// emitkit.CheckBatch refuses it given the same limit.
//
// Takes query (*gogen.Query) which is the query being generated.
// Takes spec (*Spec) which says how the driver runs the statements.
//
// Returns *ast.FuncDecl which is the method declaration.
// Returns error when the query's VALUES row cannot be repeated, or binds more arguments
// than the limit.
func Method(query *gogen.Query, spec *Spec) (*ast.FuncDecl, error) {
	statement, err := planStatement(query, spec)
	if err != nil {
		return nil, err
	}
	chunks := chunkLoop(statement, nil, execute)
	body := []ast.Stmt{
		goastutil.IfStmt(nil,
			&ast.BinaryExpr{X: lengthOf(query.Naming.ParamsArgument), Op: token.EQL, Y: goastutil.IntLit(0)},
			goastutil.BlockStmt(goastutil.ReturnStmt(goastutil.CachedIdent(goast.IdentNil)))),
	}
	if spec.Lead != nil {
		body = append(body, spec.Lead())
	}
	if query.Analysed.Complete {
		body = append(body, goastutil.VarDecl(goast.IdentRows, goastutil.CachedIdent("int64")))
	}
	body = append(body, chunks...)
	body = append(body, goastutil.ReturnStmt(batchOutcome(query, spec)))
	return &ast.FuncDecl{
		Recv: methods.Receiver(),
		Name: goastutil.CachedIdent(query.Naming.Method),
		Type: &ast.FuncType{
			Params: goastutil.FieldList(
				goastutil.Field(goast.IdentCtx, query.Imports.AddType(gomodel.GoType{Composite: nil, Package: importContext, Name: "Context"})),
				goastutil.Field(query.Naming.ParamsArgument, &ast.ArrayType{Elt: goastutil.CachedIdent(query.Naming.Params)}),
			),
			Results: goastutil.FieldList(goastutil.Field("", goastutil.CachedIdent(goast.IdentError))),
		},
		Body: goastutil.BlockStmt(body...),
	}, nil
}

// batchOutcome returns what a batch method returns once every statement has run. That is
// nil, or the check that the statements wrote every row when the query asks for it.
//
// Takes query (*gogen.Query) which is the query being generated.
// Takes spec (*Spec) which holds the vocabulary.
//
// Returns ast.Expr which is the result.
func batchOutcome(query *gogen.Query, spec *Spec) ast.Expr {
	if !query.Analysed.Complete {
		return goastutil.CachedIdent(goast.IdentNil)
	}
	return spec.Vocabulary.CompleteBatch(query.Naming.ParamsArgument)
}

// Chunks builds the loop for a driver that queues each statement and consumes its results
// after all the chunks are ready.
//
// Takes query (*gogen.Query) which supplies the query being generated.
// Takes spec (*Spec) which supplies the driver's batch settings.
// Takes prepare (func(ast.Expr, ast.Expr) []ast.Stmt) which builds the statements that
// prepare row arguments.
// Takes queue (func(ast.Expr, ast.Expr) ast.Stmt) which receives the statement text and
// its arguments slice.
//
// Returns []ast.Stmt which declares the statement text and runs the chunk loop.
// Returns int which counts the rows that fit in one statement.
// Returns error when the VALUES row cannot be repeated.
func Chunks(query *gogen.Query, spec *Spec, prepare func(ast.Expr, ast.Expr) []ast.Stmt, queue func(ast.Expr, ast.Expr) ast.Stmt) ([]ast.Stmt, int, error) {
	statement, err := planStatement(query, spec)
	if err != nil {
		return nil, 0, err
	}
	loop := chunkLoop(statement, prepare, func(_ *batchStatement) []ast.Stmt {
		return []ast.Stmt{queue(goastutil.CachedIdent(goast.IdentQuery), goastutil.CachedIdent(goast.IdentArgs))}
	})
	return loop, statement.rowsPerStatement, nil
}

// planStatement plans the SQL and bindings for a repeatable VALUES row.
//
// Takes query (*gogen.Query) which supplies the query being generated.
// Takes spec (*Spec) which supplies the driver's batch settings.
//
// Returns *batchStatement which holds the planned SQL and bindings.
// Returns error when the VALUES row cannot be repeated.
func planStatement(query *gogen.Query, spec *Spec) (*batchStatement, error) {
	row, err := emitkit.RowTemplateWrapped(query.Analysed, query.Renderer, query.ParameterWraps)
	if err != nil {
		return nil, err
	}
	if len(row.Arguments) > spec.Limit {
		return nil, fmt.Errorf("%w: query %s binds %d arguments in each row, more than the %d one statement binds",
			errRowTooWide, query.Analysed.Name, len(row.Arguments), spec.Limit)
	}
	rowsPerStatement := max(spec.Limit/max(len(row.Arguments), 1), 1)
	if spec.PerRow {
		rowsPerStatement = 1
	}
	statement := &batchStatement{spec: spec, query: query, row: row, rowsPerStatement: rowsPerStatement, static: false}
	if spec.Static {
		statement.static = firstRow(statement) == query.Rendered.SQL
	}
	if spec.Counted && inOrder(row.Slots, len(row.Arguments)) {
		statement.row.Parts, statement.row.Slots = []string{strings.Join(row.Parts, "")}, nil
	}
	return statement, nil
}

// firstRow writes the statement of one row, with the numbers its placeholders take.
//
// Takes statement (*batchStatement) which holds the VALUES row.
//
// Returns string which is the SQL, or is empty for a named form.
func firstRow(statement *batchStatement) string {
	row, sql := statement.row, statement.query.Rendered.SQL
	if row.Kind == dialect.PlaceholderNamed {
		return ""
	}
	var text strings.Builder
	text.WriteString(sql[:row.Values.Start])
	for index, part := range row.Parts {
		text.WriteString(part)
		if index < len(row.Slots) {
			text.WriteString(strconv.Itoa(row.Slots[index] + 1))
		}
	}
	text.WriteString(sql[row.Values.End:])
	return text.String()
}

// inOrder reports whether the places of a row take each argument once, in order.
//
// Takes slots ([]int) which holds the argument of each place.
// Takes arguments (int) which is how many arguments the row binds.
//
// Returns bool which is true when they do.
func inOrder(slots []int, arguments int) bool {
	if len(slots) != arguments || arguments == 0 {
		return false
	}
	for place, argument := range slots {
		if place != argument {
			return false
		}
	}
	return true
}

// lengthOf builds a call to len on the named slice.
//
// Takes name (string) which identifies the variable passed to len.
//
// Returns ast.Expr which calls len on the named variable.
func lengthOf(name string) ast.Expr {
	return goastutil.CallExpr(goastutil.CachedIdent("len"), goastutil.CachedIdent(name))
}

// chunkLoop builds a loop that writes and executes rows in bounded chunks.
//
// Each chunk becomes one statement with its own bind arguments.
//
// Takes statement (*batchStatement) which describes the statement.
// Takes prepare (func(ast.Expr, ast.Expr) []ast.Stmt) which builds the statements that
// prepare row arguments.
// Takes send (func(*batchStatement) []ast.Stmt) which submits the current chunk.
//
// Returns []ast.Stmt which declares the statement text and runs the chunk loop.
func chunkLoop(statement *batchStatement, prepare func(ast.Expr, ast.Expr) []ast.Stmt, send func(*batchStatement) []ast.Stmt) []ast.Stmt {
	query := statement.query
	parametersArgument := goastutil.CachedIdent(query.Naming.ParamsArgument)
	step := goastutil.IntLit(statement.rowsPerStatement)
	chunk, args := goastutil.CachedIdent(identChunk), goastutil.CachedIdent(goast.IdentArgs)
	var columns []ast.Stmt
	if prepare == nil && statement.spec.Columns != nil && statement.rowsPerStatement > 1 && statement.row.Kind != dialect.PlaceholderNamed {
		columns = statement.spec.Columns(query, statement.row.Arguments, chunk, args)
	}
	size := &ast.BinaryExpr{X: lengthOf(identChunk),
		Op: token.MUL, Y: goastutil.IntLit(len(statement.row.Arguments))}
	makeArgs := []ast.Expr{&ast.ArrayType{Elt: goastutil.CachedIdent(goast.IdentAny)}}
	if len(columns) == 0 {
		makeArgs = append(makeArgs, goastutil.IntLit(0))
	}
	makeArgs = append(makeArgs, size)
	body := []ast.Stmt{
		goastutil.DefineStmt(identEnd, goastutil.CallExpr(goastutil.CachedIdent("min"),
			&ast.BinaryExpr{X: goastutil.CachedIdent(identOffset), Op: token.ADD, Y: step}, lengthOf(query.Naming.ParamsArgument))),
		goastutil.DefineStmt(identChunk, &ast.SliceExpr{X: parametersArgument, Low: goastutil.CachedIdent(identOffset), High: goastutil.CachedIdent(identEnd)}),
		goastutil.DefineStmt(goast.IdentArgs, goastutil.CallExpr(goastutil.CachedIdent("make"), makeArgs...)),
	}
	if len(columns) > 0 {
		body = append(body, columns...)
	} else if len(statement.row.Arguments) > 0 {
		body = append(body, bindRows(statement, prepare))
	}
	body = append(body, renderChunk(statement))
	body = append(body, send(statement)...)
	loop := &ast.ForStmt{
		Init: goastutil.DefineStmt(identOffset, goastutil.IntLit(0)),
		Cond: &ast.BinaryExpr{X: goastutil.CachedIdent(identOffset), Op: token.LSS, Y: lengthOf(query.Naming.ParamsArgument)},
		Post: &ast.AssignStmt{Lhs: []ast.Expr{goastutil.CachedIdent(identOffset)}, Tok: token.ADD_ASSIGN, Rhs: []ast.Expr{step}},
		Body: goastutil.BlockStmt(body...),
	}
	return []ast.Stmt{goastutil.VarDecl(goast.IdentQuery, goastutil.CachedIdent("string")), loop}
}

// execute builds the call that runs one chunk's statement and returns its error.
//
//	if _, err := queries.writer.ExecContext(ctx, sql, args...); err != nil {
//		return err
//	}
//
// without the blank result for a connection whose Exec returns only an error, and with
// the error labelled with the method's name and the row the chunk starts at, the rows
// before it already written, when the style asks for labelled errors. A query that asks
// for a complete batch adds the rows each statement wrote to a count.
//
// Takes statement (*batchStatement) which describes the statement.
//
// Returns []ast.Stmt which holds the statements.
func execute(statement *batchStatement) []ast.Stmt {
	connection := &statement.spec.Connection
	names := []string{goast.IdentErr}
	if connection.ExecResult != nil {
		names = []string{goast.IdentBlank, goast.IdentErr}
	}
	call := &ast.CallExpr{
		Fun: goastutil.SelectorExprFrom(
			goastutil.SelectorExprFrom(goastutil.CachedIdent(goast.IdentQueriesReceiver), connection.Writer),
			connection.Exec,
		),
		Args:     []ast.Expr{goastutil.CachedIdent(goast.IdentCtx), goastutil.CachedIdent(goast.IdentQuery), goastutil.CachedIdent(goast.IdentArgs)},
		Ellipsis: 1,
	}
	var failure ast.Expr = goastutil.CachedIdent(goast.IdentErr)
	if vocabulary := statement.spec.Vocabulary; vocabulary.WrapsErrors() {
		label := &ast.BinaryExpr{
			X:  goastutil.StrLit(vocabulary.Message(statement.query.Naming.Method + chunkLabel)),
			Op: token.ADD,
			Y: goastutil.CallExpr(statement.query.Imports.AddType(gomodel.GoType{Composite: nil, Package: importStrconv, Name: "Itoa"}),
				goastutil.CachedIdent(identOffset)),
		}
		failure = vocabulary.WrapError(label, failure)
	}
	failed := &ast.BinaryExpr{X: goastutil.CachedIdent(goast.IdentErr), Op: token.NEQ, Y: goastutil.CachedIdent(goast.IdentNil)}
	stop := goastutil.BlockStmt(goastutil.ReturnStmt(failure))
	if !statement.query.Analysed.Complete {
		return []ast.Stmt{goastutil.IfStmt(goastutil.DefineStmtMulti(names, call), failed, stop)}
	}
	return []ast.Stmt{
		goastutil.DefineStmtMulti([]string{identResult, goast.IdentErr}, call),
		goastutil.IfStmt(nil, failed, stop),
		goastutil.DefineStmtMulti([]string{identAffected, goast.IdentErr}, goastutil.CallExpr(goastutil.SelectorExpr(identResult, "RowsAffected"))),
		goastutil.IfStmt(nil, failed, stop),
		&ast.AssignStmt{Lhs: []ast.Expr{goastutil.CachedIdent(goast.IdentRows)}, Tok: token.ADD_ASSIGN, Rhs: []ast.Expr{goastutil.CachedIdent(identAffected)}},
	}
}

// prepareValues reserves one SQL buffer for the whole statement, including its fixed
// prefix and suffix. Placeholder widths are bounded by the driver's chunk limit.
//
// Takes statement (*batchStatement) which describes the batch query and its parameter
// bindings.
//
// Returns []ast.Stmt which initialises the output builder and argument buffer.
func prepareValues(statement *batchStatement) []ast.Stmt {
	row := statement.row
	width := len(strconv.Itoa(statement.rowsPerStatement * max(len(row.Arguments), 1)))
	perRow := len(rowSeparatorText) + len(row.Slots)*width
	for _, part := range row.Parts {
		perRow += len(part)
	}
	fixed := len(statement.query.Rendered.SQL) - (row.Values.End - row.Values.Start)
	size := &ast.BinaryExpr{X: goastutil.IntLit(fixed), Op: token.ADD, Y: &ast.BinaryExpr{
		X: lengthOf(identChunk), Op: token.MUL, Y: goastutil.IntLit(perRow)}}
	return []ast.Stmt{
		goastutil.ExprStmt(goastutil.CallExpr(goastutil.SelectorExpr(identValues, "Grow"), size)),
		writeValues(&ast.SliceExpr{X: goastutil.CachedIdent(statement.query.Naming.SQLConstant), High: goastutil.IntLit(row.Values.Start)}),
	}
}

// renderChunk renders the first chunk and the shorter tail. Every intervening chunk has
// the same placeholder numbers and reuses the first statement's text.
//
// Takes statement (*batchStatement) which describes the repeatable VALUES row.
//
// Returns ast.Stmt which constructs SQL for one chunk.
func renderChunk(statement *batchStatement) ast.Stmt {
	query := statement.query
	chunk := goastutil.CachedIdent(identChunk)
	var needsText ast.Expr = &ast.BinaryExpr{X: goastutil.CachedIdent(identOffset), Op: token.EQL, Y: goastutil.IntLit(0)}
	if statement.rowsPerStatement > 1 {
		shorter := &ast.BinaryExpr{X: lengthOf(identChunk), Op: token.LSS, Y: goastutil.IntLit(statement.rowsPerStatement)}
		needsText = &ast.BinaryExpr{X: needsText, Op: token.LOR, Y: shorter}
	}
	build := []ast.Stmt{goastutil.VarDecl(identValues, query.Imports.AddType(gomodel.GoType{Composite: nil, Package: importStrings, Name: "Builder"}))}
	build = append(build, prepareValues(statement)...)
	separator := goastutil.IfStmt(nil,
		&ast.BinaryExpr{X: goastutil.CachedIdent(identIndex), Op: token.GTR, Y: goastutil.IntLit(0)},
		goastutil.BlockStmt(writeValues(goastutil.StrLit(rowSeparatorText))))
	row := slices.Concat([]ast.Stmt{separator}, rowText(statement))
	build = append(build, &ast.RangeStmt{Key: goastutil.CachedIdent(identIndex), Tok: token.DEFINE, X: chunk, Body: goastutil.BlockStmt(row...)})
	if statement.row.Values.End < len(query.Rendered.SQL) {
		build = append(build, writeValues(&ast.SliceExpr{X: goastutil.CachedIdent(query.Naming.SQLConstant), Low: goastutil.IntLit(statement.row.Values.End)}))
	}
	build = append(build, goastutil.AssignStmt(goastutil.CachedIdent(goast.IdentQuery), goastutil.CallExpr(goastutil.SelectorExpr(identValues, "String"))))
	rendered := goastutil.IfStmt(nil, needsText, goastutil.BlockStmt(build...))
	if !statement.static {
		return rendered
	}
	single := goastutil.IfStmt(nil,
		&ast.BinaryExpr{X: lengthOf(identChunk), Op: token.EQL, Y: goastutil.IntLit(1)},
		goastutil.BlockStmt(goastutil.AssignStmt(goastutil.CachedIdent(goast.IdentQuery), goastutil.CachedIdent(query.Naming.SQLConstant))))
	single.Else = rendered
	return single
}

// bindRows binds each row in input order, including any driver preparations.
//
// Takes statement (*batchStatement) which describes the repeatable VALUES row.
// Takes prepare (func(ast.Expr, ast.Expr) []ast.Stmt) which builds the statements that
// prepare row arguments.
//
// Returns ast.Stmt which binds each row in the chunk.
func bindRows(statement *batchStatement, prepare func(ast.Expr, ast.Expr) []ast.Stmt) ast.Stmt {
	query := statement.query
	key := goastutil.CachedIdent(goast.IdentBlank)
	index := goastutil.CachedIdent(identIndex)
	item := goastutil.CachedIdent(identItem)
	var body []ast.Stmt
	if prepare != nil {
		body = prepare(item, &ast.BinaryExpr{X: goastutil.CachedIdent(identOffset), Op: token.ADD, Y: index})
		if len(body) > 0 {
			key = index
		}
	}
	if statement.row.Kind == dialect.PlaceholderNamed {
		key = index
		body = append(body, goastutil.DefineStmt(identRowNumber,
			goastutil.CallExpr(query.Imports.AddType(gomodel.GoType{Composite: nil, Package: importStrconv, Name: "Itoa"}), index)))
	}
	args := goastutil.CachedIdent(goast.IdentArgs)
	arguments := make([]ast.Expr, 0, len(statement.row.Arguments)+1)
	arguments = append(arguments, args)
	for slot, parameter := range statement.row.Arguments {
		arguments = append(arguments, rowArgument(statement, slot, &query.Analysed.Parameters[parameter], query.Naming.ParameterFields[parameter]))
	}
	body = append(body, goastutil.AssignStmt(args, goastutil.CallExpr(goastutil.CachedIdent("append"), arguments...)))
	return &ast.RangeStmt{Key: key, Value: item, Tok: token.DEFINE, X: goastutil.CachedIdent(identChunk), Body: goastutil.BlockStmt(body...)}
}

// rowText writes a row directly into the statement buffer, avoiding temporary strings for
// numbered placeholders and concatenated rows.
//
// Takes statement (*batchStatement) which describes the batch row and its parameter
// bindings.
//
// Returns []ast.Stmt which appends one row's SQL and parameter placeholders.
func rowText(statement *batchStatement) []ast.Stmt {
	const maximumDecimalDigits = 20
	row := statement.row
	var statements []ast.Stmt
	if len(row.Slots) > 0 {
		statements = append(statements, goastutil.VarDecl("digits", &ast.ArrayType{Len: goastutil.IntLit(maximumDecimalDigits), Elt: goastutil.CachedIdent("byte")}))
	}
	if row.Kind == dialect.PlaceholderNamed && len(row.Slots) > 0 {
		statements = append(statements, goastutil.DefineStmt(identRowNumber,
			decimalDigits(statement, goastutil.CachedIdent(identIndex))))
	}
	for index, part := range row.Parts {
		if part != "" {
			statements = append(statements, writeValues(goastutil.StrLit(part)))
		}
		if index == len(row.Slots) {
			break
		}
		if row.Kind == dialect.PlaceholderNamed {
			statements = append(statements, goastutil.ExprStmt(goastutil.CallExpr(goastutil.SelectorExpr(identValues, "Write"), goastutil.CachedIdent(identRowNumber))))
			continue
		}
		digits := decimalDigits(statement, placeNumber(len(row.Arguments), row.Slots[index]))
		statements = append(statements, goastutil.ExprStmt(goastutil.CallExpr(goastutil.SelectorExpr(identValues, "Write"), digits)))
	}
	return statements
}

// decimalDigits formats one row or placeholder number into the row's scratch buffer.
//
// Takes statement (*batchStatement) which describes the repeatable VALUES row.
// Takes number (ast.Expr) which reads the placeholder number.
//
// Returns ast.Expr which appends the base-ten digits to the scratch buffer.
func decimalDigits(statement *batchStatement, number ast.Expr) ast.Expr {
	return goastutil.CallExpr(
		statement.query.Imports.AddType(gomodel.GoType{Package: importStrconv, Name: "AppendInt", Composite: nil}),
		&ast.SliceExpr{X: goastutil.CachedIdent("digits"), High: goastutil.IntLit(0)},
		goastutil.CallExpr(goastutil.CachedIdent("int64"), number), goastutil.IntLit(decimalBase))
}

// placeNumber builds the number of a numbered place, `i*arguments + slot + 1`.
//
// Takes arguments (int) which is the number of arguments a row binds.
// Takes slot (int) which is the index of the place's argument among them.
//
// Returns ast.Expr which is the expression.
func placeNumber(arguments, slot int) ast.Expr {
	var rowBase ast.Expr = goastutil.CachedIdent(identIndex)
	if arguments != 1 {
		rowBase = &ast.BinaryExpr{X: rowBase, Op: token.MUL, Y: goastutil.IntLit(arguments)}
	}
	return &ast.BinaryExpr{X: rowBase, Op: token.ADD, Y: goastutil.IntLit(slot + 1)}
}

// rowArgument builds one argument a row binds. The argument is the item's field, bound by
// the driver, under the name ending with the row's index for a named form.
//
// Takes statement (*batchStatement) which describes the statement.
// Takes index (int) which is the argument's index among the row's.
// Takes parameter (*sqlmodel.QueryParameter) which is the parameter it carries.
// Takes field (string) which is the Params field holding it.
//
// Returns ast.Expr which binds the argument.
func rowArgument(statement *batchStatement, index int, parameter *sqlmodel.QueryParameter, field string) ast.Expr {
	access := goastutil.SelectorExprFrom(goastutil.CachedIdent(identItem), field)
	if statement.row.Kind != dialect.PlaceholderNamed {
		return statement.spec.Bind(access, parameter, nil)
	}
	name := &ast.BinaryExpr{X: goastutil.StrLit(statement.row.Names[index]), Op: token.ADD, Y: goastutil.CachedIdent(identRowNumber)}
	return statement.spec.Bind(access, parameter, name)
}

// writeValues builds `values.WriteString(text)`.
//
// Takes text (ast.Expr) which is the text written.
//
// Returns ast.Stmt which is the call.
func writeValues(text ast.Expr) ast.Stmt {
	return goastutil.ExprStmt(goastutil.CallExpr(goastutil.SelectorExprFrom(goastutil.CachedIdent(identValues), "WriteString"), text))
}
