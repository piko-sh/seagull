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

package dynamic

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"

	"piko.sh/goastutil"

	"seagull.sh/seagull/internal/emit/emitkit"
	"seagull.sh/seagull/internal/gogen"
	"seagull.sh/seagull/internal/gogen/goast"
	"seagull.sh/seagull/internal/gogen/methods"
	"seagull.sh/seagull/internal/sqlmodel"
)

const (
	// fieldParams is the builder field holding the query's parameters.
	fieldParams = "params"

	// fieldPredicates is the builder field holding the conditions Where added.
	fieldPredicates = "predicates"

	// fieldOrders is the builder field holding the orderings OrderBy added.
	fieldOrders = "orders"

	// fieldFilteredOrders is the builder field holding the orderings OrderBy added, written
	// for the filtered form of a query whose conditions filter its result rows.
	fieldFilteredOrders = "filteredOrders"

	// fieldLimit is the builder field holding the row limit.
	fieldLimit = "limit"

	// fieldOffset is the builder field holding the rows skipped.
	fieldOffset = "offset"

	// fieldPendingError is the builder field holding the first error a chainable method met,
	// which the terminals return.
	fieldPendingError = "pendingError"

	// identColumn is the argument naming the column a chainable method filters or sorts.
	identColumn = "column"

	// identOperator is Where's operator argument.
	identOperator = "operator"

	// identValue is Where's value argument.
	identValue = "value"

	// identDirection is OrderBy's direction argument.
	identDirection = "direction"

	// identLimitArgument is the argument of Limit and Offset.
	identLimitArgument = "n"

	// identPredicate is the local holding the condition Where built.
	identPredicate = "predicate"

	// identOrder is the local holding the ordering OrderBy built.
	identOrder = "order"

	// identFilteredOrder is the local holding the ordering OrderBy built for the filtered
	// form.
	identFilteredOrder = "filteredOrder"

	// identInt64 is the int64 type the Count terminal returns.
	identInt64 = "int64"

	// suffixPredicate names the helper type of one condition.
	suffixPredicate = "Predicate"

	// suffixNewPredicate names the helper that checks and builds a condition.
	suffixNewPredicate = "NewPredicate"

	// suffixNewOrder names the helper that checks and builds an ordering.
	suffixNewOrder = "NewOrder"
)

// builder holds what one runtime builder's declarations read. That is the generation, the
// query, the parts of its SQL a caller edits, and where the builder holds what.
type builder struct {
	// emission is the package's generation.
	emission *gogen.PackagePlan

	// query is the query.
	query *gogen.Query

	// filter is the query's filter mark, in its filtered form when it has one, or nil when
	// it has no place for a condition.
	filter *emitkit.FilterMark

	// order is the query's ORDER BY mark, or nil when it has no place for an ordering.
	order *emitkit.Range

	// pagination is the place for a limit and an offset, or nil when the query has none or
	// writes its own.
	pagination *emitkit.Range
}

// chainStep is one part a chainable method builds and appends to a builder field.
type chainStep struct {
	// call builds the part, returning it and an error.
	call ast.Expr

	// local names the part the call returns.
	local string

	// field is the builder field the part is appended to.
	field string
}

// newBuilder reads what a runtime builder's declarations need from its query.
//
// Takes emission (*gogen.PackagePlan) which is the package's generation.
// Takes query (*gogen.Query) which is the runtime builder query.
//
// Returns *builder which holds them.
func newBuilder(emission *gogen.PackagePlan, query *gogen.Query) *builder {
	marks := &query.Rendered.Marks
	built := &builder{emission: emission, query: query, filter: marks.Filter, order: marks.OrderBy, pagination: nil}
	if query.Filtered != nil {
		built.filter = query.Filtered.Marks.Filter
	}
	if marks.Pagination != nil && marks.Pagination.Start == marks.Pagination.End {
		built.pagination = marks.Pagination
	}
	return built
}

// filtersResult reports whether the builder's conditions filter the query's result rows
// through its filtered form.
//
// Returns bool which is true when the query has a filtered form.
func (b *builder) filtersResult() bool {
	return b.query.Filtered != nil
}

// allowedColumns constructs the package-level map from each column the query selects to
// the quoted, qualified source the builder writes for it.
//
// The column entries are sorted before emission so two runs of the generator over the
// same analysed query produce byte-identical output even when the analyser walks tables
// in a different order.
//
// Returns ast.Decl which is the variable declaration.
func (b *builder) allowedColumns() ast.Decl {
	return b.columnsDecl(b.query.Naming.AllowedColumns, func(column *sqlmodel.AllowedColumn) string {
		if b.query.GroupedProjection != nil {
			return b.query.GroupedProjection.Qualifier + "." + methods.QuoteIdentifier(b.emission, column.Name)
		}
		return quoteAllowedSource(column, b.emission)
	})
}

// filteredColumns constructs the package-level map from each column the query selects to
// its quoted output name, which the filtered form reads it by from the derived table.
//
// Returns ast.Decl which is the variable declaration.
func (b *builder) filteredColumns() ast.Decl {
	return b.columnsDecl(b.query.Naming.FilteredColumns, func(column *sqlmodel.AllowedColumn) string {
		return methods.QuoteIdentifier(b.emission, column.Name)
	})
}

// columnsDecl constructs a package-level map from each column the query selects to the
// SQL the builder writes for it, its entries sorted by name.
//
// Takes name (string) which names the variable.
// Takes written (func(*sqlmodel.AllowedColumn) string) which gives the SQL for a column.
//
// Returns ast.Decl which is the variable declaration.
func (b *builder) columnsDecl(name string, written func(column *sqlmodel.AllowedColumn) string) ast.Decl {
	query := b.query.Analysed
	sqlByName := make(map[string]string, len(query.AllowedColumns))
	sortedNames := make([]string, 0, len(query.AllowedColumns))
	for index := range query.AllowedColumns {
		column := query.AllowedColumns[index].Name
		sqlByName[column] = written(&query.AllowedColumns[index])
		sortedNames = append(sortedNames, column)
	}
	slices.Sort(sortedNames)
	elements := make([]ast.Expr, 0, len(sortedNames))
	for _, column := range sortedNames {
		elements = append(elements, &ast.KeyValueExpr{Key: goastutil.StrLit(column), Value: goastutil.StrLit(sqlByName[column])})
	}
	return &ast.GenDecl{
		Tok: token.VAR,
		Specs: []ast.Spec{
			&ast.ValueSpec{
				Names: []*ast.Ident{goastutil.CachedIdent(name)},
				Values: []ast.Expr{&ast.CompositeLit{
					Type: &ast.MapType{Key: goastutil.CachedIdent(goast.IdentString), Value: goastutil.CachedIdent(goast.IdentString)},
					Elts: elements,
				}},
			},
		},
	}
}

// structDecl constructs the builder struct, which holds the querier, the query's
// parameters, what the chainable methods add, and the first error one met.
//
// Returns ast.Decl which is the struct type declaration.
func (b *builder) structDecl() ast.Decl {
	fields := []*ast.Field{goastutil.Field(goast.IdentQueriesReceiver, goastutil.StarExpr(goastutil.CachedIdent(goast.IdentQueries)))}
	if parameters := b.parametersType(); parameters != nil {
		fields = append(fields, goastutil.Field(fieldParams, parameters))
	}
	if b.filter != nil {
		fields = append(fields, goastutil.Field(fieldPredicates, &ast.IndexExpr{X: goastutil.CachedIdent(b.helper("Parts")), Index: goastutil.CachedIdent(b.helper(suffixPredicate))}))
	}
	if b.order != nil {
		fields = append(fields, goastutil.Field(fieldOrders, &ast.IndexExpr{X: goastutil.CachedIdent(b.helper("Parts")), Index: goastutil.CachedIdent(b.helper("Ordering"))}))
	}
	if b.order != nil && b.filtersResult() {
		fields = append(fields, goastutil.Field(fieldFilteredOrders, &ast.IndexExpr{X: goastutil.CachedIdent(b.helper("Parts")), Index: goastutil.CachedIdent(b.helper("Ordering"))}))
	}
	if b.pagination != nil {
		fields = append(fields,
			goastutil.Field(fieldLimit, goastutil.CachedIdent(goast.IdentInt)),
			goastutil.Field(fieldOffset, goastutil.CachedIdent(goast.IdentInt)),
		)
	}
	fields = append(fields, goastutil.Field(fieldPendingError, goastutil.CachedIdent(goast.IdentError)))
	return goastutil.GenDeclType(b.query.Naming.Builder, goastutil.StructType(fields...))
}

// parametersType returns the type of the builder field holding the query's parameters,
// which is its Params struct, the type of its one parameter, or nil when it has none.
//
// Returns ast.Expr which is the type, or nil.
func (b *builder) parametersType() ast.Expr {
	switch {
	case len(b.query.Analysed.Parameters) == 0:
		return nil
	case b.query.Naming.Params == "":
		return methods.ParameterType(b.query, &b.query.Analysed.Parameters[0])
	default:
		return goastutil.CachedIdent(b.query.Naming.Params)
	}
}

// entryPoint constructs the Queries method that creates the builder over the caller's
// parameters. It takes no context, because each terminal takes the context its query runs
// with.
//
// Returns *ast.FuncDecl which is the entry point method declaration.
func (b *builder) entryPoint() *ast.FuncDecl {
	elements := []ast.Expr{goastutil.KeyValueIdent(goast.IdentQueriesReceiver, goastutil.CachedIdent(goast.IdentQueriesReceiver))}
	switch {
	case len(b.query.Analysed.Parameters) == 0:
	case b.query.Naming.Params == "":
		elements = append(elements, goastutil.KeyValueIdent(fieldParams, goastutil.CachedIdent(b.query.Naming.ParameterFields[0])))
	default:
		elements = append(elements, goastutil.KeyValueIdent(fieldParams, goastutil.CachedIdent(b.query.Naming.ParamsArgument)))
	}
	return &ast.FuncDecl{
		Recv: methods.Receiver(),
		Name: goastutil.CachedIdent(b.query.Naming.Method),
		Type: &ast.FuncType{
			Params:  methods.BuildArgumentParams(b.query),
			Results: goastutil.FieldList(goastutil.Field("", b.pointer())),
		},
		Body: goastutil.BlockStmt(goastutil.ReturnStmt(goastutil.AddressExpr(&ast.CompositeLit{
			Type: goastutil.CachedIdent(b.query.Naming.Builder),
			Elts: elements,
		}))),
	}
}

// whereMethod builds the builder's Where method.
//
// Where validates the column and operator, retaining the first error for a terminal
// method to return without panicking. Queries filtered on result rows use output column
// names.
//
// Returns *ast.FuncDecl which is the Where method declaration.
func (b *builder) whereMethod() *ast.FuncDecl {
	columns := b.query.Naming.AllowedColumns
	if b.filtersResult() {
		columns = b.query.Naming.FilteredColumns
	}
	args := []ast.Expr{goastutil.CachedIdent(identColumn), goastutil.CachedIdent(identOperator), goastutil.CachedIdent(identValue), goastutil.CachedIdent(columns)}
	binders := b.arrayBinders()
	const local = "bindList"
	if binders != nil {
		args = append(args, goastutil.CachedIdent(local))
	}
	method := b.chainable("Where",
		goastutil.FieldList(
			goastutil.Field(identColumn, goastutil.CachedIdent(goast.IdentString)),
			goastutil.Field(identOperator, goastutil.CachedIdent(goast.IdentString)),
			goastutil.Field(identValue, goastutil.CachedIdent(goast.IdentAny)),
		),
		chainStep{local: identPredicate, field: fieldPredicates, call: goastutil.CallExpr(goastutil.CachedIdent(b.helper(suffixNewPredicate)), args...)},
	)
	if binders != nil {
		method.Body.List = append([]ast.Stmt{goastutil.VarDecl(local, goastutil.CachedIdent(b.helper("ListBinder"))), binders}, method.Body.List...)
	}
	return method
}

// arrayBinders chooses a driver encoder only for an exact selected column name. Casts,
// JSON paths, other value types and dialects without array operators keep expansion.
//
// Returns *ast.SwitchStmt which selects an array binder for each supported column.
func (b *builder) arrayBinders() *ast.SwitchStmt {
	if b.emission.Dialect().Lists.ArrayMembership.Before == "" {
		return nil
	}
	mode := "Native"
	driver := b.emission.Driver
	if driver.Lists != emitkit.ListArray {
		mode = "Text"
	}
	byKind := map[string][]string{}
	for index := range b.query.Analysed.AllowedColumns {
		col := &b.query.Analysed.AllowedColumns[index]
		if mode == "Text" && (driver.Capabilities.ListsAsArrayText == nil || !driver.Capabilities.ListsAsArrayText(col.SQLType)) {
			continue
		}
		switch col.SQLType.Category {
		case sqlmodel.TypeCategoryInteger:
			byKind["Ints"] = append(byKind["Ints"], col.Name)
		case sqlmodel.TypeCategoryBoolean:
			byKind["Flags"] = append(byKind["Flags"], col.Name)
		default:
			continue
		}
	}
	var cases []ast.Stmt
	for _, kind := range []string{"Ints", "Flags"} {
		names := byKind[kind]
		if len(names) == 0 {
			continue
		}
		slices.Sort(names)
		var labels []ast.Expr
		for _, name := range slices.Compact(names) {
			labels = append(labels, goastutil.StrLit(name))
		}
		set := goastutil.AssignStmt(goastutil.CachedIdent("bindList"), goastutil.CachedIdent(b.helper(mode+kind)))
		cases = append(cases, &ast.CaseClause{List: labels, Body: []ast.Stmt{set}})
	}
	if len(cases) == 0 {
		return nil
	}
	return &ast.SwitchStmt{Tag: goastutil.CachedIdent(identColumn), Body: goastutil.BlockStmt(cases...)}
}

// orderByMethod builds the builder's OrderBy method.
//
// Repeated calls add sort keys after column and direction checks. A filtered form uses
// output names. A query read from a derived table sorts outside DISTINCT.
//
// Returns *ast.FuncDecl which is the OrderBy method declaration.
func (b *builder) orderByMethod() *ast.FuncDecl {
	distinct := b.query.Analysed.ResultShape.Distinct && !b.query.Analysed.ReadsResultRows && b.query.GroupedProjection == nil
	steps := []chainStep{{local: identOrder, field: fieldOrders, call: b.newOrder(b.query.Naming.AllowedColumns, distinct)}}
	if b.filtersResult() {
		steps = append(steps, chainStep{local: identFilteredOrder, field: fieldFilteredOrders, call: b.newOrder(b.query.Naming.FilteredColumns, false)})
	}
	return b.chainable("OrderBy",
		goastutil.FieldList(
			goastutil.Field(identColumn, goastutil.CachedIdent(goast.IdentString)),
			goastutil.Field(identDirection, goastutil.CachedIdent(goast.IdentString)),
		),
		steps...,
	)
}

// newOrder returns the helper call that checks and writes an ordering.
//
// Takes columns (string) which names the map of the columns it may name.
// Takes distinct (bool) which is true when the SQL it is written into is a SELECT
// DISTINCT.
//
// Returns ast.Expr which is the call.
func (b *builder) newOrder(columns string, distinct bool) ast.Expr {
	return goastutil.CallExpr(goastutil.CachedIdent(b.helper(suffixNewOrder)),
		goastutil.CachedIdent(identColumn), goastutil.CachedIdent(identDirection), goastutil.CachedIdent(columns), boolIdent(distinct))
}

// chainable constructs a chainable method that builds its parts with helper calls and
// appends each to its builder field, or records the first helper error as the pending
// error when there is none yet, and returns the builder.
//
// Takes name (string) which names the method.
// Takes parameters (*ast.FieldList) which are its arguments.
// Takes steps (...chainStep) which are the parts it builds, in order.
//
// Returns *ast.FuncDecl which is the method declaration.
func (b *builder) chainable(name string, parameters *ast.FieldList, steps ...chainStep) *ast.FuncDecl {
	const statementsPerStep = 3
	body := make([]ast.Stmt, 0, statementsPerStep*len(steps)+1)
	for _, step := range steps {
		body = append(body,
			goastutil.DefineStmtMulti([]string{step.local, goast.IdentErr}, step.call),
			&ast.IfStmt{
				Cond: &ast.BinaryExpr{X: goastutil.CachedIdent(goast.IdentErr), Op: token.NEQ, Y: goastutil.CachedIdent(goast.IdentNil)},
				Body: goastutil.BlockStmt(
					&ast.IfStmt{
						Cond: &ast.BinaryExpr{X: builderField(fieldPendingError), Op: token.EQL, Y: goastutil.CachedIdent(goast.IdentNil)},
						Body: goastutil.BlockStmt(goastutil.AssignStmt(builderField(fieldPendingError), goastutil.CachedIdent(goast.IdentErr))),
					},
					goastutil.ReturnStmt(goastutil.CachedIdent(goast.IdentBuilder)),
				),
			},
		)
	}
	for _, step := range steps {
		body = append(body, &ast.ExprStmt{X: goastutil.CallExpr(goastutil.SelectorExprFrom(builderField(step.field), "add"), goastutil.CachedIdent(step.local))})
	}
	return &ast.FuncDecl{
		Recv: b.receiver(),
		Name: goastutil.CachedIdent(name),
		Type: &ast.FuncType{Params: parameters, Results: goastutil.FieldList(goastutil.Field("", b.pointer()))},
		Body: goastutil.BlockStmt(append(body, goastutil.ReturnStmt(goastutil.CachedIdent(goast.IdentBuilder)))...),
	}
}

// setterMethod constructs a chainable method that sets an integer field on the builder.
//
// Takes name (string) which names the method.
// Takes field (string) which is the builder field to set.
//
// Returns *ast.FuncDecl which is the setter method declaration.
func (b *builder) setterMethod(name, field string) *ast.FuncDecl {
	return &ast.FuncDecl{
		Recv: b.receiver(),
		Name: goastutil.CachedIdent(name),
		Type: &ast.FuncType{
			Params:  goastutil.FieldList(goastutil.Field(identLimitArgument, goastutil.CachedIdent(goast.IdentInt))),
			Results: goastutil.FieldList(goastutil.Field("", b.pointer())),
		},
		Body: goastutil.BlockStmt(
			goastutil.AssignStmt(builderField(field), goastutil.CachedIdent(identLimitArgument)),
			goastutil.ReturnStmt(goastutil.CachedIdent(goast.IdentBuilder)),
		),
	}
}

// helper returns the name of a generated helper.
//
// Takes suffix (string) which is the helper's name without its prefix.
//
// Returns string which is the helper's name.
func (b *builder) helper(suffix string) string {
	return b.emission.Vocabulary.Helper(suffix)
}

// pointer returns the type *Builder.
//
// Returns ast.Expr which is the type.
func (b *builder) pointer() ast.Expr {
	return goastutil.StarExpr(goastutil.CachedIdent(b.query.Naming.Builder))
}

// receiver returns the receiver of the builder's methods.
//
// Returns *ast.FieldList which is the receiver declaration.
func (b *builder) receiver() *ast.FieldList {
	return goastutil.FieldList(goastutil.Field(goast.IdentBuilder, b.pointer()))
}

// parameterAccess returns the expression that reads one of the query's parameters from
// the builder.
//
// Takes index (int) which is the index into AnalysedQuery.Parameters.
//
// Returns ast.Expr which reads it.
func (b *builder) parameterAccess(index int) ast.Expr {
	return methods.ParameterFrom(b.query, builderField(fieldParams), index)
}

// dataDeclarations constructs the package-level maps of the columns the builder may name
// and the constants of the SQL it runs.
//
// Returns []ast.Decl which holds the declarations.
func (b *builder) dataDeclarations() []ast.Decl {
	query := b.query
	declarations := []ast.Decl{b.allowedColumns()}
	if b.filtersResult() {
		declarations = append(declarations, b.filteredColumns())
	}
	if query.Count != nil {
		declarations = append(declarations, methods.BuildConstant(query.Naming.CountConstant, query.Count.SQL))
	}
	if b.filtersResult() {
		declarations = append(declarations, methods.BuildConstant(query.Naming.FilteredConstant, query.Filtered.SQL))
	}
	if query.FilteredCount != nil {
		declarations = append(declarations, methods.BuildConstant(query.Naming.FilteredCountConstant, query.FilteredCount.SQL))
	}
	return declarations
}

// chainableMethods constructs Where, OrderBy, Limit and Offset for the places the query
// has for them.
//
// Returns []ast.Decl which holds the methods.
func (b *builder) chainableMethods() []ast.Decl {
	var declarations []ast.Decl
	if b.filter != nil {
		declarations = append(declarations, b.whereMethod())
	}
	if b.order != nil {
		declarations = append(declarations, b.orderByMethod())
	}
	if b.pagination != nil {
		declarations = append(declarations, b.setterMethod("Limit", fieldLimit), b.setterMethod("Offset", fieldOffset))
	}
	return declarations
}

// terminalMethods constructs the methods that assemble the query's SQL and the terminals
// that run it.
//
// Returns []ast.Decl which holds the methods.
func (b *builder) terminalMethods() []ast.Decl {
	declarations := []ast.Decl{b.buildQueryMethod()}
	if b.filtersResult() {
		declarations = append(declarations, b.buildFilteredQueryMethod())
	}
	declarations = append(declarations, b.allMethod(), b.oneMethod())
	if b.query.Count == nil {
		return declarations
	}
	declarations = append(declarations, b.buildCountQueryMethod())
	if b.query.FilteredCount != nil {
		declarations = append(declarations, b.buildFilteredCountQueryMethod())
	}
	return append(declarations, b.countMethod())
}

// BuildRuntimeBuilderDeclarations builds the types and methods for a runtime query
// builder.
//
// A builder gets Where when its query has a place for a condition, OrderBy when it has a
// place for an ordering, and Limit and Offset when it has a place for pagination and
// writes none of its own. Its terminals write what the caller added at the places the
// query's rendering marked, so a condition joins the query's own inside parentheses, an
// ordering follows the query's ORDER BY keys, and pagination comes before any locking or
// trailing clause. A query whose select list aggregates, holds a window function or
// returns a set runs its filtered form once Where added a condition, so the conditions,
// orderings and pagination apply to the rows the query returns.
//
// Takes emission (*gogen.PackagePlan) which is the package's generation.
// Takes query (*gogen.Query) which is the runtime builder query.
//
// Returns []ast.Decl which contains the builder declarations.
func BuildRuntimeBuilderDeclarations(emission *gogen.PackagePlan, query *gogen.Query) []ast.Decl {
	built := newBuilder(emission, query)
	declarations := built.dataDeclarations()
	declarations = append(declarations, built.structDecl(), built.entryPoint())
	declarations = append(declarations, built.chainableMethods()...)
	return append(declarations, built.terminalMethods()...)
}

// UsesRuntimeBuilder reports whether any query is a runtime builder, so its package needs
// the runtime helpers.
//
// Takes queries ([]*sqlmodel.AnalysedQuery) which are the package's queries.
//
// Returns bool which is true when some query is a runtime builder.
func UsesRuntimeBuilder(queries []*sqlmodel.AnalysedQuery) bool {
	for _, query := range queries {
		if query.DynamicRuntime {
			return true
		}
	}
	return false
}

// quoteAllowedSource quotes a runtime-builder source reference, so a reserved-word or
// special-character identifier stays valid in the SQL the builder writes. Each identifier
// is wrapped with the engine's quote characters, and a qualifier and column recorded
// separately keep an identifier holding a dot whole.
//
// Takes column (*sqlmodel.AllowedColumn) which names the source column.
// Takes emission (*gogen.PackagePlan) which supplies the engine's identifier quoting.
//
// Returns string which is the quoted reference.
func quoteAllowedSource(column *sqlmodel.AllowedColumn, emission *gogen.PackagePlan) string {
	if column.SourceColumn == "" {
		return quoteSourceExpression(column.SourceExpression, emission)
	}
	if column.SourceQualifier == "" {
		return methods.QuoteIdentifier(emission, column.SourceColumn)
	}
	return methods.QuoteIdentifier(emission, column.SourceQualifier) + "." + methods.QuoteIdentifier(emission, column.SourceColumn)
}

// quoteSourceExpression quotes a dotted runtime-builder source reference recorded without
// its parts. The reference is a bare "column" or a "qualifier.column".
//
// Takes sourceExpression (string) which is the unquoted source reference.
// Takes emission (*gogen.PackagePlan) which supplies the engine's identifier quoting.
//
// Returns string which is the quoted reference.
func quoteSourceExpression(sourceExpression string, emission *gogen.PackagePlan) string {
	qualifier, column, qualified := strings.Cut(sourceExpression, ".")
	if !qualified {
		return methods.QuoteIdentifier(emission, sourceExpression)
	}
	return methods.QuoteIdentifier(emission, qualifier) + "." + methods.QuoteIdentifier(emission, column)
}

// builderField constructs a builder.{fieldName} selector expression.
//
// Takes fieldName (string) which is the field to select.
//
// Returns ast.Expr which is the selector expression.
func builderField(fieldName string) ast.Expr {
	return goastutil.SelectorExprFrom(goastutil.CachedIdent(goast.IdentBuilder), fieldName)
}
