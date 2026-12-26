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
	"seagull.sh/seagull/internal/sqlmodel"
)

const (
	// identEntry holds the identifier name for the current group entry variable.
	identEntry = "entry"

	// identExists holds the identifier name for the map lookup existence flag.
	identExists = "exists"

	// identGroupIndex holds the identifier name for the map that indexes groups by key.
	identGroupIndex = "groupIndex"

	// identGroupKey holds the identifier name for the value a pointer key holds.
	identGroupKey = "groupKey"

	// fieldKeyValue is the field of a pointer key's struct holding the value.
	fieldKeyValue = "value"

	// fieldKeyPresent is the field of a pointer key's struct telling a value from NULL.
	fieldKeyPresent = "present"

	// fieldValues is the field of a grouped loop's scratch struct holding the values a row
	// is scanned into.
	fieldValues = "values"

	// fieldOpen is the field of a grouped loop's scratch struct holding the index of the
	// group the last row belonged to, whose details are pending.
	fieldOpen = "open"

	// groupedRowStatements counts the statements a shared grouped loop runs for each row
	// besides its scan's own and its grouping. They are the reset of the scratch values and
	// the scan.
	groupedRowStatements = 2

	// identLen is the predeclared len.
	identLen = "len"

	// identAppend is the predeclared append.
	identAppend = "append"
)

// bigNumbers lists the types of numbers of any size, which hold their digits behind a
// pointer and write them with String.
var bigNumbers = []string{"math/big.Int", "github.com/shopspring/decimal.Decimal", "github.com/cockroachdb/apd/v3.Decimal"}

// groupedContext holds precomputed values for grouped method body generation.
type groupedContext struct {
	// KeyTypeExpression holds the AST type expression for the group-by key column.
	KeyTypeExpression ast.Expr

	// PackagePlan holds the generation the method belongs to.
	PackagePlan *gogen.PackagePlan

	// Query holds the query being emitted and its names.
	Query *gogen.Query

	// Local reads the value a column was scanned into, either its local or its field of the
	// scratch struct the loop shares between rows.
	Local func(index int) ast.Expr

	// KeyTable holds the table name from the group_by directive.
	KeyTable string

	// EmbedGroups holds the embed groups derived from the output columns.
	EmbedGroups []embedGroup

	// KeyColumnIndex holds the index of the group-by key column in the output columns.
	KeyColumnIndex int
}

// key reads the value a row is grouped by. For a pointer that is the local keyStatements
// declares, since two pointers to equal values are different map keys.
//
// Returns ast.Expr which is the value.
func (c *groupedContext) key() ast.Expr {
	goType := ColumnGoType(c.Query, c.KeyColumnIndex)
	if isPointer(goType) {
		return goastutil.CachedIdent(identGroupKey)
	}
	return keyValue(goType, c.Local(c.KeyColumnIndex))
}

// keyStatements declares the local that holds the value of a pointer a row is grouped by,
// and whether there is one, so every NULL is one group.
//
// Returns []ast.Stmt which holds the statements, or nil when the key is no pointer.
func (c *groupedContext) keyStatements() []ast.Stmt {
	goType := ColumnGoType(c.Query, c.KeyColumnIndex)
	if !isPointer(goType) {
		return nil
	}
	pointer := c.Local(c.KeyColumnIndex)
	return []ast.Stmt{
		goastutil.VarDecl(identGroupKey, c.KeyTypeExpression),
		goastutil.IfStmt(nil,
			&ast.BinaryExpr{X: pointer, Op: token.NEQ, Y: goastutil.NilIdent()},
			goastutil.BlockStmt(
				goastutil.AssignStmt(goastutil.SelectorExpr(identGroupKey, fieldKeyValue), keyValue(goType, pointer)),
				goastutil.AssignStmt(goastutil.SelectorExpr(identGroupKey, fieldKeyPresent), goastutil.CachedIdent("true")),
			),
		),
	}
}

// presence writes the test of whether a row holds a detail of an embed joined by an outer
// join.
//
// Takes group (*embedGroup) which is the embed.
//
// Returns ast.Expr which is the test, or nil when every row holds one.
func (c *groupedContext) presence(group *embedGroup) ast.Expr {
	if !group.IsOuter {
		return nil
	}
	return embedPresence(c.PackagePlan.Request.Catalogue, c.Query, group.Columns, c.Local)
}

// keyTypeExpression returns the type of the map key that groups rows by a column.
//
// Takes goType (gomodel.GoType) which is the column's type.
// Takes imports (*goast.ImportTracker) which collects the imports the key needs.
//
// Returns ast.Expr which is string for a value read as text, and else the column's Go
// type. For a pointer it is a struct of what the pointer holds and whether it holds one.
func keyTypeExpression(goType gomodel.GoType, imports *goast.ImportTracker) ast.Expr {
	pointer := isPointer(goType)
	goType.Name = strings.TrimPrefix(goType.Name, "*")
	var value ast.Expr = goastutil.CachedIdent(goast.IdentString)
	if !gogen.HoldsBytes(goType) && !isBigNumber(goType) {
		value = imports.AddType(goType)
	}
	if !pointer {
		return value
	}
	return goastutil.StructType(
		goastutil.Field(fieldKeyValue, value),
		goastutil.Field(fieldKeyPresent, goastutil.CachedIdent("bool")),
	)
}

// keyValue reads a value as a map key. A binary value cannot index a map, and a number of
// any size holds a pointer to its digits, so both are read as text.
//
// Takes goType (gomodel.GoType) which is the type of the value or of a pointer to it.
// Takes value (ast.Expr) which is the value or the pointer.
//
// Returns ast.Expr which is the key.
func keyValue(goType gomodel.GoType, value ast.Expr) ast.Expr {
	if isBigNumber(goType) {
		return goastutil.CallExpr(goastutil.SelectorExprFrom(value, "String"))
	}
	if isPointer(goType) {
		value = goastutil.StarExpr(value)
	}
	if gogen.HoldsBytes(goType) {
		return goastutil.CallExpr(goastutil.CachedIdent(goast.IdentString), value)
	}
	return value
}

// isPointer reports whether a Go type is a pointer.
//
// Takes goType (gomodel.GoType) which is the type.
//
// Returns bool which is true for a pointer.
func isPointer(goType gomodel.GoType) bool {
	return goType.Composite == nil && strings.HasPrefix(goType.Name, "*")
}

// isBigNumber reports whether a Go type is a number of any size, or a pointer to one.
//
// Takes goType (gomodel.GoType) which is the type.
//
// Returns bool which is true for such a number.
func isBigNumber(goType gomodel.GoType) bool {
	return goType.Composite == nil && slices.Contains(bigNumbers, goType.Package+"."+strings.TrimPrefix(goType.Name, "*"))
}

// HasGroupByKey reports whether the query declares group_by keys in its header.
//
// Takes query (*sqlmodel.AnalysedQuery) which holds the analysed query to inspect.
//
// Returns bool which is true when the query has a non-empty GroupByKey and embedded
// columns.
func HasGroupByKey(query *sqlmodel.AnalysedQuery) bool {
	return len(query.GroupByKey) > 0 && hasEmbeddedColumns(query)
}

// GroupedManyMethod constructs a many method that groups rows by a key column, producing
// a result where detail-embed fields are slices. A query whose key column is not among
// its output columns gets the plain many method.
//
// Takes emission (*gogen.PackagePlan) which is the package's generation.
// Takes query (*gogen.Query) which is the query.
// Takes prelude (*Prelude) which the method starts with.
//
// Returns *ast.FuncDecl which holds the complete grouped method AST node.
func GroupedManyMethod(emission *gogen.PackagePlan, query *gogen.Query, prelude *Prelude) *ast.FuncDecl {
	keyColumnIndex := findKeyColumnIndex(query.Analysed)
	if keyColumnIndex == -1 || len(query.Naming.ColumnLocals) == 0 {
		return buildManyMethod(emission, query, prelude)
	}

	keyTable, _ := gogen.GroupKey(query.Analysed)
	groupContext := &groupedContext{
		Query:             query,
		KeyColumnIndex:    keyColumnIndex,
		KeyTypeExpression: keyTypeExpression(ColumnGoType(query, keyColumnIndex), query.Imports),
		KeyTable:          keyTable,
		EmbedGroups:       embedGroups(query),
		PackagePlan:       emission,
		Local: func(index int) ast.Expr {
			return goastutil.CachedIdent(query.Naming.ColumnLocals[index])
		},
	}

	call := PrepareCall(emission, query, prelude.Source, ReturnGuard(goastutil.CachedIdent(goast.IdentNil)))
	statements := concat(prelude.Statements, call.Statements)
	statements = append(statements, buildGroupedMethodBody(groupContext, &call)...)

	return methodDecl(query, goastutil.FieldList(
		goastutil.Field("", &ast.ArrayType{Elt: goastutil.CachedIdent(query.Naming.Row)}),
		goastutil.Field("", goastutil.CachedIdent(goast.IdentError)),
	), statements)
}

// findKeyColumnIndex returns the index of the group_by key column in the output columns.
//
// Takes query (*sqlmodel.AnalysedQuery) which holds the analysed query to search.
//
// Returns int which holds the column index, or -1 if not found.
func findKeyColumnIndex(query *sqlmodel.AnalysedQuery) int {
	keyTable, keyColumn := gogen.GroupKey(query)

	for index := range query.OutputColumns {
		column := &query.OutputColumns[index]
		if !strings.EqualFold(column.Name, keyColumn) {
			continue
		}
		if keyTable == "" ||
			column.IsEmbedded && strings.EqualFold(column.EmbedTable, keyTable) ||
			column.SourceTable != "" && strings.EqualFold(column.SourceTable, keyTable) {
			return index
		}
	}
	for index := range query.OutputColumns {
		if strings.EqualFold(query.OutputColumns[index].Name, keyColumn) {
			return index
		}
	}
	return -1
}

// buildGroupedMethodBody constructs the body of a grouped many method after its prelude.
// The body holds the query, the scan loop and the result assembly.
//
// Takes groupContext (*groupedContext) which holds precomputed values for the grouped
// method.
// Takes call (*Call) which runs the query.
//
// Returns []ast.Stmt which holds the method body statements.
func buildGroupedMethodBody(groupContext *groupedContext, call *Call) []ast.Stmt {
	statements := buildGroupedQueryExecution(groupContext, call)
	if loop, shared := buildSharedGroupedLoop(groupContext); shared {
		statements = append(statements, loop)
	} else {
		statements = append(statements, &ast.ForStmt{
			Cond: nextRow(),
			Body: goastutil.BlockStmt(buildGroupedScanLoop(groupContext)...),
		})
	}
	statements = append(statements, BuildRowsErrCheck())
	return append(statements, goastutil.ReturnStmt(goastutil.CachedIdent(goast.IdentResults), goastutil.CachedIdent(goast.IdentNil)))
}

// buildSharedGroupedLoop constructs the row loop of a grouped query whose columns can all
// be read into storage shared between rows.
//
// The storage is a scratch struct with a field per column and the scan's destinations,
// made once the first row is found and set back to its zero value before each row, so a
// row allocates nothing to be scanned. On a driver whose rows.Scan is an interface
// method, which every destination escapes through, the scratch struct and the
// destinations are allocated together as one block.
//
// The scratch struct also holds the detail rows of the group the last row belonged to, in
// a buffer for each detail embed that is reused from group to group. They are copied into
// their group's slice when a row of another group comes and after the last row, so a
// group's details cost one allocation however many rows it has.
//
// Takes groupContext (*groupedContext) which holds precomputed values for the grouped
// method. Its Local is set to read the scratch struct's fields when the loop is built.
//
// Returns ast.Stmt which is the loop inside `if rows.Next() { ... }`.
// Returns bool which is false when some column cannot share its storage, and the loop is
// not built.
func buildSharedGroupedLoop(groupContext *groupedContext) (ast.Stmt, bool) {
	query := groupContext.Query
	scratch, parentText := sharedGroupedFields(query)
	if scratch == nil {
		return nil, false
	}
	const zeroValues = "zeroValues"
	values := goastutil.SelectorExpr(identScanned, fieldValues)
	local := func(index int) ast.Expr {
		storage := values
		if query.Reads[index].Kind == gogen.ReadParentText {
			storage = goastutil.SelectorExpr(identScanned, "parentText")
		}
		return goastutil.SelectorExprFrom(storage, query.Naming.ColumnLocals[index])
	}
	scan := buildScan(groupContext.PackagePlan, query, local)
	rawSetup, cleared := scan.rawStorage()
	groupContext.Local = local
	block := groupContext.PackagePlan.Driver.Connection.RowIsInterface
	failure := goastutil.ReturnStmt(goastutil.CachedIdent(goast.IdentNil), goastutil.CachedIdent(goast.IdentErr))
	destinations := ast.Expr(goastutil.CachedIdent(identScanArgs))
	targets := destinations
	if block {
		targets = goastutil.SelectorExpr(identScanned, fieldTargets)
		destinations = &ast.SliceExpr{X: targets}
	}
	var parentFlag *ast.Ident
	if len(parentText) != 0 {
		parentFlag = ast.NewIdent("")
	}
	grouping, flushes, held := buildPendingGroupStatements(groupContext, targets, &scan, parentFlag)
	if len(parentText) != 0 {
		held = append(held, goastutil.Field("parentText", goastutil.StructType(parentText...)))
	}
	statements := make([]ast.Stmt, 0, len(cleared)+len(scan.Conversions)+len(scan.Checked)+len(grouping)+groupedRowStatements)
	statements = append(statements, goastutil.AssignStmt(values, goastutil.CachedIdent(zeroValues)))
	statements = append(statements, cleared...)
	statements = append(statements, goastutil.IfStmt(
		goastutil.DefineStmt(goast.IdentErr, &ast.CallExpr{
			Fun:      goastutil.SelectorExpr(goast.IdentRows, "Scan"),
			Args:     []ast.Expr{destinations},
			Ellipsis: 1,
		}),
		errorIsNotNil(),
		goastutil.BlockStmt(failure),
	))
	statements = append(statements, scan.Conversions...)
	statements = append(statements, scan.CheckedConversions(failure)...)
	statements = append(statements, grouping...)
	prepared := sharedGroupedSetup(scratch, held, &scan, rawSetup, block)
	flagPosition := len(prepared) - 1
	prepared = append(prepared, goastutil.DefineStmt(zeroValues, values), remainingRows(statements))
	prepared = append(prepared, flushes...)
	if parentFlag != nil && len(flushes) != 0 {
		parentFlag.Name = groupedParentFlagName(prepared[flagPosition:])
		prepared = slices.Insert(prepared, flagPosition, ast.Stmt(goastutil.VarDecl(parentFlag.Name, goastutil.CachedIdent(goast.IdentBool))))
	}
	return &ast.IfStmt{Cond: nextRow(), Body: goastutil.BlockStmt(prepared...)}, true
}

// sharedGroupedFields builds the fields used to scan a grouped query across rows.
//
// Takes query (*gogen.Query) which holds the column names, types and scan plan.
//
// Returns *ast.StructType which holds the fields cleared before each scan, or nil when a
// column retains its destination and needs fresh storage for each row.
// Returns []*ast.Field which holds the parent strings preserved between rows.
func sharedGroupedFields(query *gogen.Query) (scratch *ast.StructType, parentText []*ast.Field) {
	columns := query.Analysed.OutputColumns
	fields := make([]*ast.Field, 0, len(columns))
	for index := range columns {
		value := ColumnGoType(query, index)
		if query.Reads[index].Retains {
			return nil, nil
		}
		field := goastutil.Field(query.Naming.ColumnLocals[index], query.Imports.AddType(value))
		if query.Reads[index].Kind == gogen.ReadParentText {
			parentText = append(parentText, field)
		} else {
			fields = append(fields, field)
		}
	}
	return &ast.StructType{Fields: goastutil.FieldList(fields...)}, parentText
}

// sharedGroupedSetup constructs the statements a shared grouped loop runs once Next finds
// the first row.
//
// They declare the scratch struct, holding the values a row is scanned into and the open
// group's pending details, the scan's own declarations, and its destinations, held in the
// scratch struct on a driver whose rows.Scan is an interface method.
//
// Takes scratch (ast.Expr) which is the type of the values a row is scanned into.
// Takes held ([]*ast.Field) which are the fields holding the open group and its details.
// Takes scan (*Scan) which holds the scan's destinations and declarations.
// Takes rawSetup ([]ast.Stmt) which declares reusable raw scan storage.
// Takes block (bool) which is true to allocate the destinations with the scratch struct.
//
// Returns []ast.Stmt which holds the statements.
func sharedGroupedSetup(scratch ast.Expr, held []*ast.Field, scan *Scan, rawSetup []ast.Stmt, block bool) []ast.Stmt {
	blockFields := []*ast.Field{goastutil.Field(fieldValues, scratch)}
	targetsType := &ast.ArrayType{Len: goastutil.IntLit(len(scan.Arguments)), Elt: goastutil.CachedIdent(goast.IdentAny)}
	if block {
		blockFields = append(blockFields, goastutil.Field(fieldTargets, targetsType))
	}
	blockFields = append(blockFields, held...)
	holder := &ast.StructType{Fields: goastutil.FieldList(blockFields...)}
	if block {
		prepared := []ast.Stmt{goastutil.DefineStmt(identScanned, goastutil.AddressExpr(goastutil.CompositeLit(holder)))}
		prepared = append(prepared, rawSetup...)
		return append(prepared, goastutil.AssignStmt(goastutil.SelectorExpr(identScanned, fieldTargets), goastutil.CompositeLit(targetsType, scan.Arguments...)))
	}
	prepared := []ast.Stmt{goastutil.VarDecl(identScanned, holder)}
	prepared = append(prepared, rawSetup...)
	return append(prepared, goastutil.DefineStmt(identScanArgs, goastutil.CompositeLit(&ast.ArrayType{Elt: goastutil.CachedIdent(goast.IdentAny)}, scan.Arguments...)))
}

// buildPendingGroupStatements constructs what a shared grouped loop does with a row once
// it is scanned.
//
// It finds the row's group, adding the group when it is new, copies the pending details
// of the previous group into that group's slice when the row's group is another, and adds
// the row's details, when it has them, to the pending ones.
//
// Takes groupContext (*groupedContext) which holds precomputed values for the grouped
// method, its Local reading the scratch struct.
// Takes targets (ast.Expr) which holds the destinations passed to rows.Scan.
// Takes scan (*Scan) which holds the initial destination expressions.
// Takes parentFlag (*ast.Ident) which names the adaptive scan flag, or nil for other
// reads.
//
// Returns []ast.Stmt which are the statements for each row.
// Returns []ast.Stmt which copy the last group's pending details after the loop.
// Returns []*ast.Field which are the fields of the scratch struct holding the open group
// and its pending details.
func buildPendingGroupStatements(groupContext *groupedContext, targets ast.Expr, scan *Scan, parentFlag *ast.Ident) (grouping, flushes []ast.Stmt, held []*ast.Field) {
	query := groupContext.Query
	key := groupContext.key()
	entryFields := buildKeyEmbedEntryFields(groupContext)
	entryFields = append(entryFields, columnValues(groupContext, flatColumns(query.Analysed))...)
	newGroup := appendTo(goast.IdentResults, goastutil.CompositeLit(goastutil.CachedIdent(query.Naming.Row), entryFields...))
	open := goastutil.SelectorExpr(identScanned, fieldOpen)
	entry := goastutil.CachedIdent(identEntry)
	var details, additions []ast.Stmt
	for index := range groupContext.EmbedGroups {
		group := &groupContext.EmbedGroups[index]
		if !isGroupByDetailEmbed(group, groupContext.KeyTable) || len(group.Columns) == 0 {
			continue
		}
		held = append(held, goastutil.Field(group.naming.Field, &ast.ArrayType{Elt: goastutil.CachedIdent(group.naming.Type)}))
		pending := goastutil.SelectorExpr(identScanned, group.naming.Field)
		details = append(details, flushPending(pending, group.naming.Field, true))
		flushes = append(flushes, flushPending(pending, group.naming.Field, false))
		var addition ast.Stmt = goastutil.AssignStmt(pending, goastutil.CallExpr(goastutil.CachedIdent(identAppend), pending,
			goastutil.CompositeLit(goastutil.CachedIdent(group.naming.Type), columnValues(groupContext, group.Columns)...)))
		if present := groupContext.presence(group); present != nil {
			addition = &ast.IfStmt{Cond: present, Body: goastutil.BlockStmt(addition)}
		}
		additions = append(additions, addition)
	}
	grouping = groupContext.keyStatements()
	if len(held) == 0 {
		return append(grouping, &ast.IfStmt{
			Init: &ast.AssignStmt{Lhs: []ast.Expr{goastutil.CachedIdent(goast.IdentBlank), goastutil.CachedIdent(identExists)},
				Tok: token.DEFINE, Rhs: []ast.Expr{&ast.IndexExpr{X: goastutil.CachedIdent(identGroupIndex), Index: key}}},
			Cond: &ast.UnaryExpr{Op: token.NOT, X: goastutil.CachedIdent(identExists)},
			Body: goastutil.BlockStmt(
				goastutil.AssignStmt(&ast.IndexExpr{X: goastutil.CachedIdent(identGroupIndex), Index: key},
					goastutil.CallExpr(goastutil.CachedIdent(identLen), goastutil.CachedIdent(goast.IdentResults))),
				newGroup,
			),
		}), nil, nil
	}
	held = append([]*ast.Field{goastutil.Field(fieldOpen, goastutil.CachedIdent(goast.IdentInt))}, held...)
	insert := &ast.IfStmt{
		Cond: &ast.UnaryExpr{Op: token.NOT, X: goastutil.CachedIdent(identExists)},
		Body: goastutil.BlockStmt(
			goastutil.AssignStmt(entry, goastutil.CallExpr(goastutil.CachedIdent(identLen), goastutil.CachedIdent(goast.IdentResults))),
			goastutil.AssignStmt(&ast.IndexExpr{X: goastutil.CachedIdent(identGroupIndex), Index: key}, entry),
			newGroup,
		),
	}
	if parentFlag != nil {
		adaptParentText(groupContext, targets, scan, insert, parentFlag)
	}
	grouping = append(grouping,
		goastutil.DefineStmtMulti([]string{identEntry, identExists}, &ast.IndexExpr{X: goastutil.CachedIdent(identGroupIndex), Index: key}),
		insert,
		&ast.IfStmt{
			Cond: &ast.BinaryExpr{X: entry, Op: token.NEQ, Y: open},
			Body: goastutil.BlockStmt(append(details, goastutil.AssignStmt(open, entry))...),
		},
	)
	return append(grouping, additions...), flushes, held
}

// adaptParentText selects the parent string scan destination for grouped rows.
//
// An adjacent repeat keeps the cache active. A new group before any repeat switches to
// ordinary scanning. Both destinations point to the same owned string.
//
// Takes group (*groupedContext) which describes the grouped result.
// Takes targets (ast.Expr) which refers to the scan destinations.
// Takes scan (*Scan) which describes how to read each row.
// Takes insert (*ast.IfStmt) which is the branch that inserts a new group.
// Takes repeated (*ast.Ident) which names the flag tracking adjacent groups.
func adaptParentText(group *groupedContext, targets ast.Expr, scan *Scan, insert *ast.IfStmt, repeated *ast.Ident) {
	var ordinary, cached []ast.Stmt
	for index := range group.Query.Reads {
		if group.Query.Reads[index].Kind == gogen.ReadParentText {
			slot := &ast.IndexExpr{X: targets, Index: goastutil.IntLit(index)}
			ordinary = append(ordinary, goastutil.AssignStmt(slot, goastutil.AddressExpr(group.Local(index))))
			cached = append(cached, goastutil.AssignStmt(slot, scan.Arguments[index]))
		}
	}
	unseen := &ast.UnaryExpr{Op: token.NOT, X: repeated}
	entry := goastutil.CachedIdent(identEntry)
	second := &ast.BinaryExpr{X: entry, Op: token.EQL, Y: goastutil.IntLit(1)}
	adjacent := &ast.BinaryExpr{X: entry, Op: token.EQL, Y: goastutil.SelectorExpr(identScanned, fieldOpen)}
	insert.Body.List = append(insert.Body.List, &ast.IfStmt{
		Cond: &ast.BinaryExpr{X: second, Op: token.LAND, Y: unseen},
		Body: goastutil.BlockStmt(ordinary...),
	})
	insert.Else = &ast.IfStmt{
		Cond: &ast.BinaryExpr{X: unseen, Op: token.LAND, Y: adjacent},
		Body: goastutil.BlockStmt(append(cached, goastutil.AssignStmt(repeated, goastutil.CachedIdent("true")))...),
	}
}

// groupedParentFlagName picks a local clear of every identifier used in its scope,
// including an emitter caller's explicit row types, conversions and import qualifiers.
//
// Takes scope ([]ast.Stmt) which follows the flag declaration.
//
// Returns string which names the flag.
func groupedParentFlagName(scope []ast.Stmt) string {
	const base = "repeatedParent"
	var used map[string]struct{}
	for node := range ast.Preorder(goastutil.BlockStmt(scope...)) {
		if identifier, ok := node.(*ast.Ident); ok && strings.HasPrefix(identifier.Name, base) {
			if used == nil {
				used = make(map[string]struct{})
			}
			used[identifier.Name] = struct{}{}
		}
	}
	return goastutil.DisambiguateIdentifier(base, used)
}

// flushPending constructs the statement that copies the open group's pending details of
// one detail embed into the group's slice, and empties the buffer for the next group when
// one follows, as `if len(scanned.Items) > 0 { results[scanned.open].Items =
// append(results[scanned.open].Items, scanned.Items...) }`. A group without details keeps
// its nil slice.
//
// Takes pending (ast.Expr) which reads the buffer of pending details.
// Takes field (string) which names the detail embed's field of the row and the buffer.
// Takes reuse (bool) which empties the buffer after copying it.
//
// Returns ast.Stmt which is the statement.
func flushPending(pending ast.Expr, field string, reuse bool) ast.Stmt {
	destination := goastutil.SelectorExprFrom(&ast.IndexExpr{X: goastutil.CachedIdent(goast.IdentResults),
		Index: goastutil.SelectorExpr(identScanned, fieldOpen)}, field)
	body := []ast.Stmt{goastutil.AssignStmt(destination, &ast.CallExpr{
		Fun: goastutil.CachedIdent(identAppend), Args: []ast.Expr{destination, pending}, Ellipsis: 1,
	})}
	if reuse {
		body = append(body, goastutil.AssignStmt(pending, &ast.SliceExpr{X: pending, High: goastutil.IntLit(0)}))
	}
	return &ast.IfStmt{
		Cond: &ast.BinaryExpr{X: goastutil.CallExpr(goastutil.CachedIdent(identLen), pending), Op: token.GTR, Y: goastutil.IntLit(0)},
		Body: goastutil.BlockStmt(body...),
	}
}

// buildGroupedQueryExecution constructs the query execution, error check, defer close,
// and group index/order variable declarations.
//
// Takes groupContext (*groupedContext) which holds precomputed values for the grouped
// method.
// Takes call (*Call) which runs the query.
//
// Returns []ast.Stmt which holds the execution and initialisation statements.
func buildGroupedQueryExecution(groupContext *groupedContext, call *Call) []ast.Stmt {
	emission := groupContext.PackagePlan
	return []ast.Stmt{
		goastutil.DefineStmtMulti(
			[]string{goast.IdentRows, goast.IdentErr},
			ConnectionCall(emission, groupContext.Query, emission.Driver.Connection.Query, call),
		),
		BuildErrCheck(goastutil.CachedIdent(goast.IdentNil)),
		closeRows(),
		goastutil.DefineStmt(identGroupIndex,
			goastutil.CallExpr(
				goastutil.CachedIdent("make"),
				&ast.MapType{
					Key:   groupContext.KeyTypeExpression,
					Value: goastutil.CachedIdent("int"),
				},
			),
		),
		goastutil.DefineStmt(goast.IdentResults,
			goastutil.CompositeLit(&ast.ArrayType{Elt: goastutil.CachedIdent(groupContext.Query.Naming.Row)})),
	}
}

// buildGroupedScanLoop constructs the for-loop body for a grouped query, with a local per
// column, the scan into them, and the group check.
//
// Takes groupContext (*groupedContext) which holds precomputed values for the grouped
// method.
//
// Returns []ast.Stmt which holds the loop body statements.
func buildGroupedScanLoop(groupContext *groupedContext) []ast.Stmt {
	query := groupContext.Query
	columns := query.Analysed.OutputColumns
	scan := buildScan(groupContext.PackagePlan, query, groupContext.Local)
	statements := make([]ast.Stmt, 0, len(columns)+len(scan.Declarations)+len(scan.Conversions)+len(scan.Checked)+2)
	for index := range columns {
		statements = append(statements, goastutil.VarDecl(query.Naming.ColumnLocals[index], query.Imports.AddType(ColumnGoType(query, index))))
	}
	statements = append(statements, scan.Declarations...)
	statements = append(statements,
		goastutil.IfStmt(
			goastutil.DefineStmt(goast.IdentErr,
				goastutil.CallExpr(goastutil.SelectorExprFrom(goastutil.CachedIdent(goast.IdentRows), "Scan"), scan.Arguments...),
			),
			errorIsNotNil(),
			goastutil.BlockStmt(goastutil.ReturnStmt(goastutil.CachedIdent(goast.IdentNil), goastutil.CachedIdent(goast.IdentErr))),
		),
	)
	statements = append(statements, scan.Conversions...)
	statements = append(statements, scan.CheckedConversions(goastutil.ReturnStmt(goastutil.CachedIdent(goast.IdentNil), goastutil.CachedIdent(goast.IdentErr)))...)
	statements = append(statements, groupContext.keyStatements()...)
	return append(statements, buildGroupExistsCheck(groupContext))
}

// buildGroupExistsCheck constructs the if-exists check that either appends detail rows to
// an existing group or creates a new group entry.
//
// Takes groupContext (*groupedContext) which holds precomputed values for the grouped
// method.
//
// Returns *ast.IfStmt which holds the if-exists branching statement.
func buildGroupExistsCheck(groupContext *groupedContext) *ast.IfStmt {
	const groupEntryStatements = 3
	query := groupContext.Query
	key := groupContext.key()
	detailAppends := buildDetailAppendStatements(groupContext)

	entryFields := buildKeyEmbedEntryFields(groupContext)
	entryFields = append(entryFields, columnValues(groupContext, flatColumns(query.Analysed))...)

	elseStatements := make([]ast.Stmt, 0, groupEntryStatements+len(detailAppends))
	elseStatements = append(elseStatements,
		goastutil.DefineStmt(identEntry,
			goastutil.CallExpr(goastutil.CachedIdent(identLen), goastutil.CachedIdent(goast.IdentResults)),
		),
		goastutil.AssignStmt(
			&ast.IndexExpr{X: goastutil.CachedIdent(identGroupIndex), Index: key},
			goastutil.CachedIdent(identEntry),
		),
		appendTo(goast.IdentResults, goastutil.CompositeLit(goastutil.CachedIdent(query.Naming.Row), entryFields...)),
	)
	elseStatements = append(elseStatements, detailAppends...)

	return &ast.IfStmt{
		Init: goastutil.DefineStmtMulti(
			[]string{identEntry, identExists},
			&ast.IndexExpr{X: goastutil.CachedIdent(identGroupIndex), Index: key},
		),
		Cond: goastutil.CachedIdent(identExists),
		Body: goastutil.BlockStmt(detailAppends...),
		Else: goastutil.BlockStmt(elseStatements...),
	}
}

// columnValues returns the `Field: local` pairs that fill a struct holding some columns
// from the values they were scanned into.
//
// Takes groupContext (*groupedContext) which holds the columns' names and reads their
// scanned values.
// Takes columns ([]int) which are the indices of the columns.
//
// Returns []ast.Expr which holds the key-value expressions.
func columnValues(groupContext *groupedContext, columns []int) []ast.Expr {
	values := make([]ast.Expr, 0, len(columns))
	for _, column := range columns {
		values = append(values, &ast.KeyValueExpr{
			Key:   goastutil.CachedIdent(groupContext.Query.Naming.ColumnFields[column]),
			Value: groupContext.Local(column),
		})
	}
	return values
}

// buildKeyEmbedEntryFields builds the composite literal fields for key (non-detail) embed
// groups.
//
// Takes groupContext (*groupedContext) which holds precomputed values for the grouped
// method.
//
// Returns []ast.Expr which holds the key-value expressions for the composite literal.
func buildKeyEmbedEntryFields(groupContext *groupedContext) []ast.Expr {
	var entryFields []ast.Expr
	for index := range groupContext.EmbedGroups {
		group := &groupContext.EmbedGroups[index]
		if isGroupByDetailEmbed(group, groupContext.KeyTable) {
			continue
		}
		entryFields = append(entryFields, &ast.KeyValueExpr{
			Key:   goastutil.CachedIdent(group.naming.Field),
			Value: goastutil.CompositeLit(goastutil.CachedIdent(group.naming.Type), columnValues(groupContext, group.Columns)...),
		})
	}
	return entryFields
}

// buildDetailAppendStatements constructs the append statements for non-key (detail) embed
// groups in the grouped loop body.
//
// Takes groupContext (*groupedContext) which holds precomputed values for the grouped
// method.
//
// Returns []ast.Stmt which holds the append statements for detail embed groups.
func buildDetailAppendStatements(groupContext *groupedContext) []ast.Stmt {
	var statements []ast.Stmt
	for index := range groupContext.EmbedGroups {
		group := &groupContext.EmbedGroups[index]
		if !isGroupByDetailEmbed(group, groupContext.KeyTable) || len(group.Columns) == 0 {
			continue
		}
		field := goastutil.SelectorExprFrom(&ast.IndexExpr{X: goastutil.CachedIdent(goast.IdentResults), Index: goastutil.CachedIdent(identEntry)}, group.naming.Field)
		appendStatement := goastutil.AssignStmt(field,
			goastutil.CallExpr(goastutil.CachedIdent(identAppend), field,
				goastutil.CompositeLit(goastutil.CachedIdent(group.naming.Type), columnValues(groupContext, group.Columns)...),
			),
		)
		present := groupContext.presence(group)
		if present == nil {
			statements = append(statements, appendStatement)
			continue
		}
		statements = append(statements, &ast.IfStmt{
			Cond: present,
			Body: goastutil.BlockStmt(appendStatement),
		})
	}
	return statements
}
