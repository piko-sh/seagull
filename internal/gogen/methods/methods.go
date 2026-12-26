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
	"errors"
	"fmt"
	"go/ast"
	"go/token"
	"reflect"

	"piko.sh/goastutil"

	"seagull.sh/seagull/internal/gogen"
	"seagull.sh/seagull/internal/gogen/goast"
	"seagull.sh/seagull/internal/sqlmodel"
)

const (
	// appendStackBytes is Go 1.27's default stack buffer size for an ordinary append. The
	// compiler's ssagen.getBackingStoreInfo reads base.Debug.VariableMakeThreshold.
	appendStackBytes = 32

	// identYield is the function a stream iterator yields its rows to.
	identYield = "yield"

	// identFalse is the predeclared false.
	identFalse = "false"

	// identTrue is the predeclared true.
	identTrue = "true"

	// identInt64 is the type an execrows method returns its count as.
	identInt64 = "int64"

	// identScanned is the local holding a one-row method's row and scan destinations.
	identScanned = "scanned"

	// fieldTargets is the field of the scanned block holding the scan's destinations.
	fieldTargets = "targets"
)

var (
	// errUnsupportedCommand is wrapped by the error returned for a query whose command the
	// driver cannot run.
	errUnsupportedCommand = errors.New("unsupported command")
)

// Prelude is what the method of a query does before it runs the query. It holds the
// statements that settle its parameters and SQL, and the expression its SQL is then read
// from.
type Prelude struct {
	// Source reads the SQL the query runs, either its SQL constant, or the local the
	// statements wrote a sortable ORDER BY into.
	Source ast.Expr

	// Statements run first.
	Statements []ast.Stmt
}

// StaticPrelude returns the prelude of a query whose method runs its SQL constant as it
// is.
//
// Takes query (*gogen.Query) which is the query.
//
// Returns *Prelude which reads the SQL constant.
func StaticPrelude(query *gogen.Query) *Prelude {
	return &Prelude{Source: SQLConstant(query), Statements: nil}
}

// Method returns the method on *Queries of a query that is not a runtime builder, chosen
// by its command, after the prelude. A batch or copyfrom query goes to the bulk path of
// the driver that takes it, or runs as a plain statement when none does.
//
// Takes emission (*gogen.PackagePlan) which is the package's generation.
// Takes query (*gogen.Query) which is the query.
// Takes prelude (*Prelude) which the method starts with.
//
// Returns ast.Decl which is the method declaration.
// Returns error when the driver cannot generate the query's method.
func Method(emission *gogen.PackagePlan, query *gogen.Query, prelude *Prelude) (ast.Decl, error) {
	switch query.Analysed.Command {
	case sqlmodel.QueryCommandOne:
		if query.Analysed.Optional {
			query.Imports.AddImport("errors")
			return buildOptionalOneMethod(emission, query, prelude), nil
		}
		return buildOneMethod(emission, query, prelude), nil
	case sqlmodel.QueryCommandMany:
		if HasGroupByKey(query.Analysed) {
			return GroupedManyMethod(emission, query, prelude), nil
		}
		return buildManyMethod(emission, query, prelude), nil
	case sqlmodel.QueryCommandStream:
		return buildStreamMethod(emission, query, prelude), nil
	case sqlmodel.QueryCommandExecResult:
		if err := RequireExecResult(emission, query.Analysed); err != nil {
			return nil, err
		}
		return buildExecResultMethod(emission, query, prelude), nil
	case sqlmodel.QueryCommandExecRows:
		if err := RequireExecResult(emission, query.Analysed); err != nil {
			return nil, err
		}
		return buildExecRowsMethod(emission, query, prelude), nil
	case sqlmodel.QueryCommandBatch, sqlmodel.QueryCommandCopyFrom:
		return batchMethod(emission, query, prelude)
	case sqlmodel.QueryCommandAsyncExec:
		return buildAsyncExecMethod(emission, query, prelude), nil
	default:
		return buildExecMethod(emission, query, prelude), nil
	}
}

// RowsIterationBody constructs the body of a many method from the query's call. The body
// holds the call, its error check, the deferred Close, the results, the scan loop, the
// rows' error check, and the return.
//
// Takes emission (*gogen.PackagePlan) which names the scan adapter.
// Takes query (*gogen.Query) which is the query.
// Takes dbCall (*ast.CallExpr) which runs the query.
//
// Returns []ast.Stmt which contains the method body statements.
func RowsIterationBody(emission *gogen.PackagePlan, query *gogen.Query, dbCall *ast.CallExpr) []ast.Stmt {
	return []ast.Stmt{
		goastutil.DefineStmtMulti([]string{goast.IdentRows, goast.IdentErr}, dbCall),
		BuildErrCheck(goastutil.CachedIdent(goast.IdentNil)),
		closeRows(),
		ResultsDeclaration(emission, goast.IdentResults, query.Naming.Row),
		CollectRows(emission, query, goast.IdentResults, LimitParameter(query, func(index int) ast.Expr { return ParameterAccess(query, index) })),
		BuildRowsErrCheck(),
		goastutil.ReturnStmt(goastutil.CachedIdent(goast.IdentResults), goastutil.CachedIdent(goast.IdentNil)),
	}
}

// ResultsDeclaration returns the declaration of the slice a many method gathers its rows
// in. It is `var results []Row`, which stays nil when no row matches, or `results :=
// []Row{}` when the style asks for empty slices.
//
// Takes emission (*gogen.PackagePlan) which holds the style.
// Takes name (string) which names the slice.
// Takes row (string) which names the row struct.
//
// Returns ast.Stmt which is the declaration.
func ResultsDeclaration(emission *gogen.PackagePlan, name, row string) ast.Stmt {
	sliceType := &ast.ArrayType{Elt: goastutil.CachedIdent(row)}
	if emission.Request.Style.EmptySlices {
		return goastutil.DefineStmt(name, goastutil.CompositeLit(sliceType))
	}
	return &ast.DeclStmt{
		Decl: &ast.GenDecl{
			Tok:   token.VAR,
			Specs: []ast.Spec{&ast.ValueSpec{Names: []*ast.Ident{goastutil.CachedIdent(name)}, Type: sliceType}},
		},
	}
}

// CollectRows builds the scan loop collecting row values into the named result slice.
//
// Takes emission (*gogen.PackagePlan) which holds the package plan, driver and imports.
// Takes query (*gogen.Query) which is the planned query being emitted.
// Takes results (string) which names the result slice.
// Takes limit (ast.Expr) which reads the runtime count, or nil when none is known.
//
// Returns ast.Stmt which iterates rows and appends each decoded result.
func CollectRows(emission *gogen.PackagePlan, query *gogen.Query, results string, limit ast.Expr) ast.Stmt {
	return ScanRows(emission, query, resultCapacity(query, results, limit), func(scan Scan, call *ast.CallExpr) []ast.Stmt {
		return rowsScanLoop(emission, query, scan, call, scan.appendRow(query, results, emission.Driver.Connection.DirectRowStore))
	})
}

// LimitParameter reads the bound count when its generated argument is an integer.
//
// Takes query (*gogen.Query) which holds the analysed parameter index and binding types.
// Takes access (func(int) ast.Expr) which reads a method argument or a builder field.
//
// Returns ast.Expr which reads the count or nil for an unsupported binding.
func LimitParameter(query *gogen.Query, access func(int) ast.Expr) ast.Expr {
	index := query.Analysed.RowShape.LimitParameter - 1
	if index < 0 || index >= len(query.Analysed.Parameters) {
		return nil
	}
	parameter := &query.Analysed.Parameters[index]
	if !parameter.IsPaginationBound() || parameter.IsOptional || parameter.IsSlice {
		return nil
	}
	return access(index)
}

// resultCapacity reserves space once the first row arrives, even for a parameter or
// builder limit. Empty results retain the requested empty-slice style.
//
// Takes query (*gogen.Query) which supplies the query being generated.
// Takes results (string) which names the generated result slice.
// Takes limit (ast.Expr) which supplies the row limit.
//
// Returns []ast.Stmt which reserves space in the result slice.
func resultCapacity(query *gogen.Query, results string, limit ast.Expr) []ast.Stmt {
	const maxPreallocatedRows = 256
	reserve := func(capacity ast.Expr) ast.Stmt {
		return goastutil.AssignStmt(goastutil.CachedIdent(results), goastutil.CallExpr(goastutil.CachedIdent("make"),
			&ast.ArrayType{Elt: goastutil.CachedIdent(query.Naming.Row)}, goastutil.IntLit(0), capacity))
	}
	if count := query.Analysed.RowShape.LiteralLimit; count != nil {
		if *count == 0 {
			return nil
		}
		return []ast.Stmt{reserve(goastutil.IntLit(int(min(*count, maxPreallocatedRows))))}
	}
	if limit == nil {
		return nil
	}
	capacity := goastutil.CallExpr(goastutil.CachedIdent("min"), limit, goastutil.IntLit(maxPreallocatedRows))
	return []ast.Stmt{&ast.IfStmt{
		Cond: &ast.BinaryExpr{X: limit, Op: token.GTR, Y: goastutil.IntLit(0)},
		Body: goastutil.BlockStmt(reserve(capacity)),
	}}
}

// BuildRowsErrCheck constructs the rows.Err() check after the iteration loop.
//
// Returns *ast.IfStmt which is the error check statement.
func BuildRowsErrCheck() *ast.IfStmt {
	return goastutil.IfStmt(
		goastutil.DefineStmt(goast.IdentErr,
			goastutil.CallExpr(goastutil.SelectorExprFrom(goastutil.CachedIdent(goast.IdentRows), "Err")),
		),
		errorIsNotNil(),
		goastutil.BlockStmt(goastutil.ReturnStmt(goastutil.CachedIdent(goast.IdentNil), goastutil.CachedIdent(goast.IdentErr))),
	)
}

// RequireExecResult reports an error for a query whose command reads what Exec returns
// besides an error, such as the rows affected, on a driver whose Exec returns only an
// error.
//
// Takes emission (*gogen.PackagePlan) which is the package's generation.
// Takes query (*sqlmodel.AnalysedQuery) which is the execresult or execrows query.
//
// Returns error when the driver's Exec returns no result, or nil.
func RequireExecResult(emission *gogen.PackagePlan, query *sqlmodel.AnalysedQuery) error {
	if emission.Driver.Connection.ExecResult != nil {
		return nil
	}
	return fmt.Errorf("%w: query %q uses command %s, which needs the result the driver's Exec does not return",
		errUnsupportedCommand, query.Name, query.Command)
}

// ExecRowsBody returns the body of an execrows method after its prelude. The body holds
// the Exec call, its error check and the rows affected, with the error RowsAffected
// returns on a driver whose result reports one.
//
// Takes emission (*gogen.PackagePlan) which is the package's generation.
// Takes execCall (*ast.CallExpr) which is the Exec call.
//
// Returns []ast.Stmt which holds the body's statements.
func ExecRowsBody(emission *gogen.PackagePlan, execCall *ast.CallExpr) []ast.Stmt {
	rowsAffected := goastutil.CallExpr(goastutil.SelectorExprFrom(goastutil.CachedIdent(goast.IdentResults), "RowsAffected"))
	result := goastutil.ReturnStmt(rowsAffected, goastutil.CachedIdent(goast.IdentNil))
	if emission.Driver.Connection.RowsAffectedErrors {
		result = goastutil.ReturnStmt(rowsAffected)
	}
	return []ast.Stmt{
		goastutil.DefineStmtMulti([]string{goast.IdentResults, goast.IdentErr}, execCall),
		BuildErrCheck(goastutil.IntLit(0)),
		result,
	}
}

// DBCall returns the call queries.<field>.<method>(arguments...) of a connection method.
//
// Takes field (string) which is the Queries field holding the connection.
// Takes method (string) which is the connection method.
// Takes arguments ([]ast.Expr) which are the call's arguments.
//
// Returns *ast.CallExpr which is the call.
func DBCall(field string, method string, arguments []ast.Expr) *ast.CallExpr {
	return goastutil.CallExpr(
		goastutil.SelectorExprFrom(
			goastutil.SelectorExprFrom(goastutil.CachedIdent(goast.IdentQueriesReceiver), field),
			method,
		),
		arguments...,
	)
}

// Receiver returns the receiver of every method on *Queries.
//
// Returns *ast.FieldList which is the receiver (queries *Queries).
func Receiver() *ast.FieldList {
	return goastutil.FieldList(
		goastutil.Field(goast.IdentQueriesReceiver, goastutil.StarExpr(goastutil.CachedIdent(goast.IdentQueries))),
	)
}

// ExecReturn returns the statements that run an exec call and return its error, through
// the blank identifier when the driver's Exec returns a result as well, and directly when
// it returns only the error.
//
// Takes emission (*gogen.PackagePlan) which is the package's generation.
// Takes execCall (*ast.CallExpr) which is the Exec call.
//
// Returns []ast.Stmt which holds the statements.
func ExecReturn(emission *gogen.PackagePlan, execCall *ast.CallExpr) []ast.Stmt {
	if emission.Driver.Connection.ExecResult == nil {
		return []ast.Stmt{goastutil.ReturnStmt(execCall)}
	}
	return []ast.Stmt{
		goastutil.DefineStmtMulti([]string{goast.IdentBlank, goast.IdentErr}, execCall),
		goastutil.ReturnStmt(goastutil.CachedIdent(goast.IdentErr)),
	}
}

// batchMethod returns the method of a batch or copyfrom query from the driver's bulk
// path, or the plain statement method when no path takes the query.
//
// Takes emission (*gogen.PackagePlan) which is the package's generation.
// Takes query (*gogen.Query) which is the batch or copyfrom query.
// Takes prelude (*Prelude) which a plain statement method starts with.
//
// Returns ast.Decl which is the method declaration.
// Returns error when the driver cannot generate the method.
func batchMethod(emission *gogen.PackagePlan, query *gogen.Query, prelude *Prelude) (ast.Decl, error) {
	path := emission.Driver.Bulk.Path(query)
	if path == nil {
		return buildExecMethod(emission, query, prelude), nil
	}
	return path.Method(query)
}

// methodDecl wraps a method body in its declaration on *Queries.
//
// Takes query (*gogen.Query) which names the method and its parameters.
// Takes results (*ast.FieldList) which are the method's results.
// Takes body ([]ast.Stmt) which is the method body.
//
// Returns *ast.FuncDecl which is the method declaration.
func methodDecl(query *gogen.Query, results *ast.FieldList, body []ast.Stmt) *ast.FuncDecl {
	return &ast.FuncDecl{
		Recv: Receiver(),
		Name: goastutil.CachedIdent(query.Naming.Method),
		Type: &ast.FuncType{Params: BuildMethodParams(query), Results: results},
		Body: goastutil.BlockStmt(body...),
	}
}

// buildOneMethod constructs a one query method using QueryRow + Scan.
//
// Takes emission (*gogen.PackagePlan) which is the package's generation.
// Takes query (*gogen.Query) which is the query.
// Takes prelude (*Prelude) which the method starts with.
//
// Returns *ast.FuncDecl which is the method declaration.
func buildOneMethod(emission *gogen.PackagePlan, query *gogen.Query, prelude *Prelude) *ast.FuncDecl {
	row := query.Naming.Row
	call := PrepareCall(emission, query, prelude.Source, ReturnGuard(zeroRow(row)))
	queryRowCall := ConnectionCall(emission, query, emission.Driver.Connection.QueryRow, &call)

	statements := concat(prelude.Statements, call.Statements)
	statements = append(statements, OneRowBody(emission, query, queryRowCall)...)

	return methodDecl(query, goastutil.FieldList(
		goastutil.Field("", goastutil.CachedIdent(row)),
		goastutil.Field("", goastutil.CachedIdent(goast.IdentError)),
	), statements)
}

// OneRowBody scans a single row and returns it with its embeds resolved. Interface
// drivers share one allocation for the row and its variadic scan destinations.
//
// Takes emission (*gogen.PackagePlan) which supplies the package generation plan.
// Takes query (*gogen.Query) which supplies the query being generated.
// Takes queryRowCall (ast.Expr) which executes the single-row query.
//
// Returns []ast.Stmt which reads one row and returns the result or error.
func OneRowBody(emission *gogen.PackagePlan, query *gogen.Query, queryRowCall ast.Expr) []ast.Stmt {
	zero := zeroRow(query.Naming.Row)
	failure := goastutil.ReturnStmt(zero, goastutil.CachedIdent(goast.IdentErr))
	statements := scanOneStatements(emission, query, queryRowCall, failure, BuildErrCheck(zero))
	statements = append(statements, BuildEmbedNilCheckStatements(emission.Request.Catalogue, query)...)
	return append(statements, goastutil.ReturnStmt(scannedRow(emission), goastutil.CachedIdent(goast.IdentNil)))
}

// scanOneStatements returns the statements that declare the row, allocate its outer
// embeds, scan the one row into it, and check the error.
//
// For a driver whose QueryRow returns an interface, the row and the scan's destinations
// are allocated together as one block, so a call allocates once rather than twice.
//
// Takes emission (*gogen.PackagePlan) which names the scan adapter.
// Takes query (*gogen.Query) which is the query.
// Takes queryRowCall (ast.Expr) which is the QueryRow call.
// Takes failure (ast.Stmt) which returns a conversion's error after the scan.
// Takes errorChecks (...ast.Stmt) which check the scan's error.
//
// Returns []ast.Stmt which holds the statements.
func scanOneStatements(emission *gogen.PackagePlan, query *gogen.Query, queryRowCall ast.Expr, failure ast.Stmt, errorChecks ...ast.Stmt) []ast.Stmt {
	embedStatements := BuildEmbedPreAllocStatements(query)
	scan := BuildScan(emission, query)
	statements := make([]ast.Stmt, 0, 2+len(embedStatements)+len(scan.Declarations)+len(errorChecks)+len(scan.Conversions)+len(scan.Checked))
	if emission.Driver.Connection.RowIsInterface {
		statements = appendBlockScan(statements, query, queryRowCall, &scan, embedStatements)
	} else {
		statements = append(statements, goastutil.VarDecl(goast.IdentRow, goastutil.CachedIdent(query.Naming.Row)))
		statements = append(statements, embedStatements...)
		statements = append(statements, scan.Declarations...)
		statements = append(statements,
			goastutil.DefineStmt(goast.IdentErr,
				goastutil.CallExpr(goastutil.SelectorExprFrom(queryRowCall, "Scan"), scan.Arguments...),
			),
		)
	}
	statements = append(statements, errorChecks...)
	statements = append(statements, scan.Conversions...)
	return append(statements, scan.CheckedConversions(failure)...)
}

// appendBlockScan appends the statements that allocate a one-row method's row and scan
// destinations as one block, point row into it and scan the row through the block's
// destinations.
//
// Takes statements ([]ast.Stmt) which holds the statements so far.
// Takes query (*gogen.Query) which is the query.
// Takes queryRowCall (ast.Expr) which is the QueryRow call.
// Takes scan (*Scan) which holds the scan's destinations and declarations.
// Takes embedStatements ([]ast.Stmt) which allocate the row's outer embeds.
//
// Returns []ast.Stmt which holds the statements with the scan appended.
func appendBlockScan(statements []ast.Stmt, query *gogen.Query, queryRowCall ast.Expr, scan *Scan, embedStatements []ast.Stmt) []ast.Stmt {
	targetsType := &ast.ArrayType{Len: goastutil.IntLit(len(scan.Arguments)), Elt: goastutil.CachedIdent(goast.IdentAny)}
	block := &ast.StructType{Fields: goastutil.FieldList(
		goastutil.Field(goast.IdentRow, goastutil.CachedIdent(query.Naming.Row)),
		goastutil.Field(fieldTargets, targetsType),
	)}
	statements = append(statements,
		goastutil.DefineStmt(identScanned, &ast.UnaryExpr{Op: token.AND, X: &ast.CompositeLit{Type: block}}),
		goastutil.DefineStmt(goast.IdentRow, &ast.UnaryExpr{Op: token.AND, X: goastutil.SelectorExpr(identScanned, goast.IdentRow)}),
	)
	statements = append(statements, embedStatements...)
	statements = append(statements, scan.Declarations...)
	return append(statements,
		goastutil.AssignStmt(goastutil.SelectorExpr(identScanned, fieldTargets), &ast.CompositeLit{Type: targetsType, Elts: scan.Arguments}),
		goastutil.DefineStmt(goast.IdentErr, &ast.CallExpr{
			Fun:      goastutil.SelectorExprFrom(queryRowCall, "Scan"),
			Args:     []ast.Expr{&ast.SliceExpr{X: goastutil.SelectorExpr(identScanned, fieldTargets)}},
			Ellipsis: 1,
		}),
	)
}

// scannedRow returns the row a one-row method returns. That is row itself, or the row it
// points to when scanOneStatements allocated it in a block.
//
// Takes emission (*gogen.PackagePlan) which says how the driver returns a row.
//
// Returns ast.Expr which reads the row.
func scannedRow(emission *gogen.PackagePlan) ast.Expr {
	if emission.Driver.Connection.RowIsInterface {
		return &ast.StarExpr{X: goastutil.CachedIdent(goast.IdentRow)}
	}
	return goastutil.CachedIdent(goast.IdentRow)
}

// buildOptionalOneMethod constructs an optional one query method using QueryRow + Scan
// that returns (row, bool, error).
//
// A zero-row result yields (zeroRow, false, nil) rather than the driver no-rows sentinel,
// so a legitimately empty match is an ordinary outcome the caller distinguishes by the
// bool instead of an error it must special-case. It is emitted for a command:one query
// whose header sets `optional: true`.
//
// Takes emission (*gogen.PackagePlan) which is the package's generation.
// Takes query (*gogen.Query) which is the query.
// Takes prelude (*Prelude) which the method starts with.
//
// Returns *ast.FuncDecl which is the method declaration.
func buildOptionalOneMethod(emission *gogen.PackagePlan, query *gogen.Query, prelude *Prelude) *ast.FuncDecl {
	row := query.Naming.Row
	sentinel := query.Imports.AddType(emission.Driver.Connection.NoRows)
	call := PrepareCall(emission, query, prelude.Source, ReturnGuard(zeroRow(row), goastutil.CachedIdent(identFalse)))
	queryRowCall := ConnectionCall(emission, query, emission.Driver.Connection.QueryRow, &call)

	noRows := goastutil.IfStmt(nil,
		goastutil.CallExpr(goastutil.SelectorExpr("errors", "Is"), goastutil.CachedIdent(goast.IdentErr), sentinel),
		goastutil.BlockStmt(goastutil.ReturnStmt(zeroRow(row), goastutil.CachedIdent(identFalse), goastutil.CachedIdent(goast.IdentNil))),
	)
	statements := concat(prelude.Statements, call.Statements)
	failure := goastutil.ReturnStmt(zeroRow(row), goastutil.CachedIdent(identFalse), goastutil.CachedIdent(goast.IdentErr))
	statements = append(statements, scanOneStatements(emission, query, queryRowCall, failure, noRows,
		BuildErrCheck(zeroRow(row), goastutil.CachedIdent(identFalse)))...)
	statements = append(statements, BuildEmbedNilCheckStatements(emission.Request.Catalogue, query)...)
	statements = append(statements,
		goastutil.ReturnStmt(scannedRow(emission), goastutil.CachedIdent(identTrue), goastutil.CachedIdent(goast.IdentNil)),
	)

	return methodDecl(query, goastutil.FieldList(
		goastutil.Field("", goastutil.CachedIdent(row)),
		goastutil.Field("", goastutil.CachedIdent(goast.IdentBool)),
		goastutil.Field("", goastutil.CachedIdent(goast.IdentError)),
	), statements)
}

// buildManyMethod constructs a many query method using Query + loop.
//
// Takes emission (*gogen.PackagePlan) which is the package's generation.
// Takes query (*gogen.Query) which is the query.
// Takes prelude (*Prelude) which the method starts with.
//
// Returns *ast.FuncDecl which is the method declaration.
func buildManyMethod(emission *gogen.PackagePlan, query *gogen.Query, prelude *Prelude) *ast.FuncDecl {
	row := query.Naming.Row
	call := PrepareCall(emission, query, prelude.Source, ReturnGuard(goastutil.CachedIdent(goast.IdentNil)))
	dbCall := ConnectionCall(emission, query, emission.Driver.Connection.Query, &call)
	statements := concat(prelude.Statements, call.Statements)
	statements = append(statements, RowsIterationBody(emission, query, dbCall)...)

	return methodDecl(query, goastutil.FieldList(
		goastutil.Field("", &ast.ArrayType{Elt: goastutil.CachedIdent(row)}),
		goastutil.Field("", goastutil.CachedIdent(goast.IdentError)),
	), statements)
}

// closeRows returns the statement defer rows.Close().
//
// Returns ast.Stmt which is the statement.
func closeRows() ast.Stmt {
	return &ast.DeferStmt{
		Call: goastutil.CallExpr(goastutil.SelectorExprFrom(goastutil.CachedIdent(goast.IdentRows), "Close")),
	}
}

// rowsScanLoop constructs the inner loop body that declares a row variable, scans into
// it, and appends to results.
//
// Takes emission (*gogen.PackagePlan) which supplies the declared columns.
// Takes query (*gogen.Query) which is the query.
// Takes scan (Scan) which describes scan destinations and conversions.
// Takes call (*ast.CallExpr) which is the rows.Scan call to emit.
// Takes collect (ast.Stmt) which stores the completed row in the result slice.
//
// Returns []ast.Stmt which contains the loop body statements.
func rowsScanLoop(emission *gogen.PackagePlan, query *gogen.Query, scan Scan, call *ast.CallExpr, collect ast.Stmt) []ast.Stmt {
	statements := make([]ast.Stmt, 0, 2+len(scan.Conversions)+len(scan.Checked))
	statements = append(statements, goastutil.IfStmt(
		rowAssignment(goastutil.CachedIdent(goast.IdentErr), token.DEFINE, call),
		errorIsNotNil(),
		goastutil.BlockStmt(goastutil.ReturnStmt(goastutil.CachedIdent(goast.IdentNil), goastutil.CachedIdent(goast.IdentErr))),
	))
	statements = append(statements, scan.Conversions...)
	if len(scan.Checked) > 0 {
		failure := goastutil.ReturnStmt(goastutil.CachedIdent(goast.IdentNil), goastutil.CachedIdent(goast.IdentErr))
		statements = append(statements, scan.CheckedConversions(failure)...)
	}
	if !scan.embedsFinal {
		statements = append(statements, BuildEmbedNilCheckStatements(emission.Request.Catalogue, query)...)
	}
	return append(statements, collect)
}

// appendRow appends the scanned row, assigning wide rows directly when capacity permits.
//
// Takes query (*gogen.Query) which owns the imports of the generated file.
// Takes results (string) which names the slice collecting the rows.
// Takes direct (bool) which uses available capacity for wide pointer-backed rows.
//
// Returns ast.Stmt which adds the scanned value to the result.
func (scan Scan) appendRow(query *gogen.Query, results string, direct bool) ast.Stmt {
	value := scan.Row()
	grow := appendTo(results, value)
	if !direct || scan.row == nil || smallScanRow(query) {
		return grow
	}
	result := goastutil.CachedIdent(results)
	length := sliceLength(result)
	capacity := goastutil.CallExpr(goastutil.CachedIdent("cap"), result)
	next := &ast.BinaryExpr{X: length, Op: token.ADD, Y: goastutil.IntLit(1)}
	last := &ast.BinaryExpr{X: length, Op: token.SUB, Y: goastutil.IntLit(1)}

	size := goastutil.CallExpr(goastutil.SelectorExprFrom(query.Imports.UnsafeQualifier(), "Sizeof"), value)
	small := &ast.BinaryExpr{X: size, Op: token.LEQ, Y: goastutil.IntLit(appendStackBytes)}
	full := &ast.BinaryExpr{X: length, Op: token.EQL, Y: capacity}
	return &ast.IfStmt{
		Cond: &ast.BinaryExpr{X: small, Op: token.LOR, Y: full},
		Body: goastutil.BlockStmt(grow),
		Else: goastutil.BlockStmt(
			goastutil.AssignStmt(result, &ast.SliceExpr{X: result, High: next}),
			goastutil.AssignStmt(goastutil.IndexExpr(result, last), value),
		),
	}
}

// smallScanRow reports whether the flat row fits the append stack buffer on every target.
//
// Takes query (*gogen.Query) which supplies the mapped row fields.
//
// Returns bool which is true when ordinary append suffices.
func smallScanRow(query *gogen.Query) bool {
	const maxSlots = appendStackBytes / 8
	columns := query.Analysed.OutputColumns
	slots := len(columns)
	if slots > maxSlots {
		return false
	}
	for i := range columns {
		if columns[i].IsEmbedded || columns[i].Nullable {
			return false
		}
		field := ColumnGoType(query, i)
		if field.Package != "" || field.Composite != nil {
			return false
		}
		switch field.Name {
		case goast.IdentString:
			slots++
		case "byte", "rune":
		default:
			kind := gogen.BuiltinKind(field)
			if kind < reflect.Bool || kind > reflect.Float64 {
				return false
			}
		}
	}
	return slots <= maxSlots
}

// errorIsNotNil returns the condition err != nil.
//
// Returns ast.Expr which is the condition.
func errorIsNotNil() ast.Expr {
	return &ast.BinaryExpr{X: goastutil.CachedIdent(goast.IdentErr), Op: token.NEQ, Y: goastutil.CachedIdent(goast.IdentNil)}
}

// buildExecMethod constructs an exec query method using Exec.
//
// Takes emission (*gogen.PackagePlan) which is the package's generation.
// Takes query (*gogen.Query) which is the query.
// Takes prelude (*Prelude) which the method starts with.
//
// Returns *ast.FuncDecl which is the method declaration.
func buildExecMethod(emission *gogen.PackagePlan, query *gogen.Query, prelude *Prelude) *ast.FuncDecl {
	call := PrepareCall(emission, query, prelude.Source, ReturnGuard())
	execCall := ConnectionCall(emission, query, emission.Driver.Connection.Exec, &call)
	statements := concat(prelude.Statements, call.Statements)
	statements = append(statements, ExecReturn(emission, execCall)...)
	return methodDecl(query, goastutil.FieldList(goastutil.Field("", goastutil.CachedIdent(goast.IdentError))), statements)
}

// buildAsyncExecMethod constructs an asyncexec query method.
//
// The driver call matches exec, so it returns the acceptance error while the server may
// still be applying the mutation.
//
// Takes emission (*gogen.PackagePlan) which is the package's generation.
// Takes query (*gogen.Query) which is the query.
// Takes prelude (*Prelude) which the method starts with.
//
// Returns *ast.FuncDecl which is the method declaration.
func buildAsyncExecMethod(emission *gogen.PackagePlan, query *gogen.Query, prelude *Prelude) *ast.FuncDecl {
	return buildExecMethod(emission, query, prelude)
}

// buildExecResultMethod constructs an execresult method returning the database-specific
// result type.
//
// Takes emission (*gogen.PackagePlan) which is the package's generation.
// Takes query (*gogen.Query) which is the query.
// Takes prelude (*Prelude) which the method starts with.
//
// Returns *ast.FuncDecl which is the method declaration.
func buildExecResultMethod(emission *gogen.PackagePlan, query *gogen.Query, prelude *Prelude) *ast.FuncDecl {
	call := PrepareCall(emission, query, prelude.Source, ReturnGuard(goastutil.CachedIdent(goast.IdentNil)))
	execCall := ConnectionCall(emission, query, emission.Driver.Connection.Exec, &call)
	statements := concat(prelude.Statements, call.Statements)
	statements = append(statements, goastutil.ReturnStmt(execCall))
	return methodDecl(query, goastutil.FieldList(
		goastutil.Field("", query.Imports.AddType(*emission.Driver.Connection.ExecResult)),
		goastutil.Field("", goastutil.CachedIdent(goast.IdentError)),
	), statements)
}

// buildExecRowsMethod constructs an execrows method returning int64.
//
// Takes emission (*gogen.PackagePlan) which is the package's generation.
// Takes query (*gogen.Query) which is the query.
// Takes prelude (*Prelude) which the method starts with.
//
// Returns *ast.FuncDecl which is the method declaration.
func buildExecRowsMethod(emission *gogen.PackagePlan, query *gogen.Query, prelude *Prelude) *ast.FuncDecl {
	call := PrepareCall(emission, query, prelude.Source, ReturnGuard(goastutil.IntLit(0)))
	execCall := ConnectionCall(emission, query, emission.Driver.Connection.Exec, &call)
	statements := concat(prelude.Statements, call.Statements)
	statements = append(statements, ExecRowsBody(emission, execCall)...)
	return methodDecl(query, goastutil.FieldList(
		goastutil.Field("", goastutil.CachedIdent(identInt64)),
		goastutil.Field("", goastutil.CachedIdent(goast.IdentError)),
	), statements)
}

// zeroRow returns the composite literal Row{} of a row struct.
//
// Takes row (string) which names the row struct.
//
// Returns ast.Expr which is the literal.
func zeroRow(row string) ast.Expr {
	return goastutil.CompositeLit(goastutil.CachedIdent(row))
}

// concat returns the statements of two lists in order, in a new slice.
//
// Takes first ([]ast.Stmt) which come first.
// Takes second ([]ast.Stmt) which follow.
//
// Returns []ast.Stmt which holds both.
func concat(first, second []ast.Stmt) []ast.Stmt {
	statements := make([]ast.Stmt, 0, len(first)+len(second))
	statements = append(statements, first...)
	return append(statements, second...)
}
