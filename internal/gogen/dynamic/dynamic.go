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
	"errors"
	"fmt"
	"go/ast"
	"go/token"
	"slices"
	"strings"

	"piko.sh/goastutil"

	"seagull.sh/seagull/internal/gogen"
	"seagull.sh/seagull/internal/gogen/goast"
	"seagull.sh/seagull/internal/gogen/methods"
	"seagull.sh/seagull/internal/gomodel"
	"seagull.sh/seagull/internal/sqlmodel"
)

const (
	// orderByKeyword starts the ORDER BY a sortable query writes.
	orderByKeyword = " ORDER BY "

	// directionAscending and directionDescending are the SQL sort directions.
	directionAscending = "ASC"

	// directionDescending names the descending sort direction.
	directionDescending = "DESC"

	// identBeforeOrder and identAfterOrder name the two constant parts of sortable SQL.
	identBeforeOrder = "beforeOrder"

	// identAfterOrder names the SQL fragment after ordering.
	identAfterOrder = "afterOrder"

	// directionSeparator separates a sortable column from its direction.
	directionSeparator = " "

	// identOrderAscending is the ascending sort direction declared in sortable.go.
	identOrderAscending = "OrderAsc"

	// identOrderDescending is the descending sort direction declared in sortable.go.
	identOrderDescending = "OrderDesc"
)

var (
	// errListAfterOrderBy reports a slice list a sortable query writes after the place of
	// its ORDER BY, whose offset the ORDER BY would move.
	errListAfterOrderBy = errors.New("a slice list after the place of a sortable query's ORDER BY is not supported")
)

// BuildDynamicDeclarations generates the params struct and the ORDER BY enum of each
// sortable parameter of a dynamic query, named by the naming plan. The OrderDirection
// type the enums' direction fields use is declared once per package, in sortable.go.
//
// Takes query (*gogen.Query) which is the dynamic query.
// Takes aligned (bool) which orders the struct's fields to take less memory.
//
// Returns []ast.Decl which holds the params struct and any enum declarations.
func BuildDynamicDeclarations(query *gogen.Query, aligned bool) []ast.Decl {
	declarations := []ast.Decl{buildDynamicParamsStruct(query, aligned)}
	if sortable := findSortableParameter(query.Analysed); sortable != nil {
		declarations = append(declarations, buildOrderByEnum(query, sortable.SortableColumns)...)
	}
	return declarations
}

// UsesSortable reports whether any query has a sortable parameter, so its package needs
// sortable.go.
//
// Takes queries ([]*sqlmodel.AnalysedQuery) which are the package's queries.
//
// Returns bool which is true when some query is sortable.
func UsesSortable(queries []*sqlmodel.AnalysedQuery) bool {
	for _, query := range queries {
		if query.IsDynamic && findSortableParameter(query) != nil {
			return true
		}
	}
	return false
}

// Prelude builds the pagination setup and caller-selected ORDER BY for a dynamic query.
//
// Takes query (*gogen.Query) which is the dynamic query.
//
// Returns *methods.Prelude which holds the setup statements and the SQL expression.
// Returns error when inserting ORDER BY would move a slice list or null test.
func Prelude(query *gogen.Query) (*methods.Prelude, error) {
	statements := buildParamsInitStatements(query)
	index := sortableIndex(query.Analysed)
	if index < 0 {
		return &methods.Prelude{Source: methods.SQLConstant(query), Statements: statements}, nil
	}
	point := len(query.Rendered.SQL)
	if mark := query.Rendered.Marks.OrderBy; mark != nil {
		point = mark.Start
	}
	for _, list := range query.Rendered.Marks.Lists {
		if list.Operator.Start >= point {
			return nil, fmt.Errorf("query %q: %w", query.Analysed.Name, errListAfterOrderBy)
		}
	}
	for _, nullTest := range query.Rendered.Marks.ListNulls {
		if nullTest.Range.Start >= point {
			return nil, fmt.Errorf("query %q: %w", query.Analysed.Name, errListAfterOrderBy)
		}
	}
	statements = append(statements, buildSortableQueryInit(query, index, point)...)
	return &methods.Prelude{Source: goastutil.CachedIdent(goast.IdentQuery), Statements: statements}, nil
}

// buildDynamicParamsStruct constructs the exported Params struct containing all
// parameters, named by the naming plan.
//
// Optional parameters are pointer types, LIMIT/OFFSET parameters are int, and sortable
// parameters produce an enum field plus a direction companion field. Other parameters use
// their mapped or overridden Go types.
//
// Takes query (*gogen.Query) which is the dynamic query.
// Takes aligned (bool) which orders the fields to take less memory.
//
// Returns ast.Decl which holds the params struct type declaration.
func buildDynamicParamsStruct(query *gogen.Query, aligned bool) ast.Decl {
	parameters := query.Analysed.Parameters
	fields := make([]*ast.Field, 0, len(parameters)+1)
	for index := range parameters {
		parameter := &parameters[index]
		field := query.Naming.ParameterFields[index]
		switch {
		case parameter.IsOptional:
			goType := goast.ResolveGoType(parameter.SQLType, false, query.Types)
			if chosen := gomodel.ParameterOverride(query.Types, parameter); chosen != nil {
				goType = *chosen
			}
			fields = append(fields, goastutil.Field(field, goastutil.StarExpr(query.Imports.AddType(goType))))
		case parameter.Kind == sqlmodel.ParameterDirectiveSortable:
			fields = append(fields,
				goastutil.Field(field, goastutil.CachedIdent(query.Naming.OrderBy)),
				goastutil.Field(query.Naming.DirectionField, goastutil.CachedIdent(goast.IdentOrderDirection)),
			)
		default:
			fields = append(fields, goastutil.Field(field, methods.ParameterType(query, parameter)))
		}
	}
	return goast.StructDecl(query.Naming.Params, fields, aligned)
}

// buildParamsInitStatements generates inline default and clamping statements for limit
// parameters operating directly on the params argument.
//
// Takes query (*gogen.Query) which is the query.
//
// Returns []ast.Stmt which holds the default-value and max-clamping if statements.
func buildParamsInitStatements(query *gogen.Query) []ast.Stmt {
	var statements []ast.Stmt
	parameters := query.Analysed.Parameters
	for index := range parameters {
		parameter := &parameters[index]
		if !parameter.IsPaginationBound() || parameter.IsOptional {
			continue
		}
		fieldAccess := methods.ParameterAccess(query, index)
		if parameter.DefaultLimit != nil {
			statements = append(statements, assignIf(fieldAccess, token.EQL, 0, *parameter.DefaultLimit))
		}
		statements = append(statements, assignIf(fieldAccess, token.LSS, 0, 0))
		if parameter.MaxLimit != nil {
			statements = append(statements, assignIf(fieldAccess, token.GTR, *parameter.MaxLimit, *parameter.MaxLimit))
		}
	}
	return statements
}

// assignIf returns the statement if access <operator> bound { access = value }.
//
// Takes access (ast.Expr) which reads and writes the parameter.
// Takes operator (token.Token) which compares it with the bound.
// Takes bound (int) which it is compared with.
// Takes value (int) which it is set to.
//
// Returns ast.Stmt which is the statement.
func assignIf(access ast.Expr, operator token.Token, bound, value int) ast.Stmt {
	return &ast.IfStmt{
		Cond: &ast.BinaryExpr{X: access, Op: operator, Y: goastutil.IntLit(bound)},
		Body: goastutil.BlockStmt(goastutil.AssignStmt(access, goastutil.IntLit(value))),
	}
}

// findSortableParameter returns the first sortable parameter from the query, or nil if
// none exists.
//
// Takes query (*sqlmodel.AnalysedQuery) which holds the analysed query to search.
//
// Returns *sqlmodel.QueryParameter which holds the first sortable parameter, or nil if
// none exists.
func findSortableParameter(query *sqlmodel.AnalysedQuery) *sqlmodel.QueryParameter {
	for index := range query.Parameters {
		if query.Parameters[index].Kind == sqlmodel.ParameterDirectiveSortable {
			return &query.Parameters[index]
		}
	}
	return nil
}

// sortableIndex returns the index of a query's first sortable parameter, or -1.
//
// Takes query (*sqlmodel.AnalysedQuery) which holds the parameters.
//
// Returns int which is the index.
func sortableIndex(query *sqlmodel.AnalysedQuery) int {
	for index := range query.Parameters {
		if query.Parameters[index].Kind == sqlmodel.ParameterDirectiveSortable {
			return index
		}
	}
	return -1
}

// buildOrderByEnum generates the ORDER BY enum type and constants, named by the naming
// plan, each constant holding its column's name.
//
// Takes query (*gogen.Query) which names the type and constants.
// Takes columns ([]string) which holds the sortable column names.
//
// Returns []ast.Decl which holds the type declaration and const block.
func buildOrderByEnum(query *gogen.Query, columns []string) []ast.Decl {
	enumType := query.Naming.OrderBy
	specs := make([]ast.Spec, len(columns))
	for index, column := range columns {
		specs[index] = &ast.ValueSpec{
			Names:  []*ast.Ident{goastutil.CachedIdent(query.Naming.OrderByConstants[index])},
			Type:   goastutil.CachedIdent(enumType),
			Values: []ast.Expr{goastutil.StrLit(column)},
		}
	}
	return []ast.Decl{
		goastutil.GenDeclType(enumType, goastutil.CachedIdent(goast.IdentString)),
		&ast.GenDecl{Tok: token.CONST, Lparen: 1, Specs: specs},
	}
}

// buildSortableQueryInit constructs the query local and the ORDER BY written into it.
//
// Every ORDER BY the caller may choose is a constant, made of the SQL constant with the
// column and the direction appended, or, when the ORDER BY goes before the end of the
// SQL, such as before a LIMIT, a locking clause or the statement's terminator, the text
// before and after the place, held in constants of the method, around them. Go joins
// constants when it compiles, so choosing an order allocates nothing.
//
// Takes query (*gogen.Query) which is the sortable query.
// Takes sortable (int) which is the index of its sortable parameter.
// Takes point (int) which is the offset of the ORDER BY in the SQL constant.
//
// Returns []ast.Stmt which holds the query local's definition and the ORDER BY choice.
func buildSortableQueryInit(query *gogen.Query, sortable, point int) []ast.Stmt {
	constant := methods.SQLConstant(query)
	statements := []ast.Stmt{goastutil.DefineStmt(goast.IdentQuery, constant)}
	sql := query.Rendered.SQL
	parts := sortableParts{before: constant, after: nil}
	if point < len(sql) {
		statements = append(statements, &ast.DeclStmt{Decl: &ast.GenDecl{
			Tok: token.CONST,
			Specs: []ast.Spec{&ast.ValueSpec{
				Names:  []*ast.Ident{goastutil.CachedIdent(identBeforeOrder), goastutil.CachedIdent(identAfterOrder)},
				Values: []ast.Expr{goast.StringLiteral(sql[:point]), goast.StringLiteral(sql[point:])},
			}},
		}})
		parts = sortableParts{before: goastutil.CachedIdent(identBeforeOrder), after: goastutil.CachedIdent(identAfterOrder)}
	}
	return append(statements, buildSortableOrderBy(query, sortable, parts)...)
}

// sortableParts is the SQL a sortable query's ORDER BY is written between.
type sortableParts struct {
	// before is the constant before the ORDER BY.
	before ast.Expr

	// after is the constant after the ORDER BY, or nil when it ends the SQL.
	after ast.Expr
}

// assign returns the statement that sets the query local to the SQL with an ORDER BY
// written between its parts, as one constant expression.
//
// Takes orderBy (string) which is the ORDER BY clause, with its leading space.
//
// Returns ast.Stmt which is the assignment.
func (parts sortableParts) assign(orderBy string) ast.Stmt {
	var joined ast.Expr = &ast.BinaryExpr{X: parts.before, Op: token.ADD, Y: goast.StringLiteral(orderBy)}
	if parts.after != nil {
		joined = &ast.BinaryExpr{X: joined, Op: token.ADD, Y: parts.after}
	}
	return goastutil.AssignStmt(goastutil.CachedIdent(goast.IdentQuery), joined)
}

// buildSortableOrderBy constructs the switch that sets the query local to the SQL with
// the ORDER BY the caller chose. It takes the column only when it is one the directive
// lists, and the direction only when it is ascending or descending.
//
// Takes query (*gogen.Query) which is the sortable query.
// Takes sortable (int) which is the index of its sortable parameter.
// Takes parts (sortableParts) which is the SQL the ORDER BY is written between.
//
// Returns []ast.Stmt which contains the switch.
func buildSortableOrderBy(query *gogen.Query, sortable int, parts sortableParts) []ast.Stmt {
	columns := query.Analysed.Parameters[sortable].SortableColumns
	if len(columns) == 0 {
		return nil
	}
	parametersArgument := goastutil.CachedIdent(query.Naming.ParamsArgument)
	sortField := goastutil.SelectorExprFrom(parametersArgument, query.Naming.ParameterFields[sortable])
	directionField := goastutil.SelectorExprFrom(parametersArgument, query.Naming.DirectionField)

	clauses := make([]ast.Stmt, len(columns))
	for index, column := range columns {
		orderBy := orderByKeyword + sortableColumn(query, column)
		directions := &ast.SwitchStmt{
			Tag: directionField,
			Body: goastutil.BlockStmt(
				&ast.CaseClause{
					List: []ast.Expr{goastutil.CachedIdent(identOrderAscending)},
					Body: []ast.Stmt{parts.assign(orderBy + directionSeparator + directionAscending)},
				},
				&ast.CaseClause{
					List: []ast.Expr{goastutil.CachedIdent(identOrderDescending)},
					Body: []ast.Stmt{parts.assign(orderBy + directionSeparator + directionDescending)},
				},
				&ast.CaseClause{List: nil, Body: []ast.Stmt{parts.assign(orderBy)}},
			),
		}
		clauses[index] = &ast.CaseClause{
			List: []ast.Expr{goastutil.StrLit(column)},
			Body: []ast.Stmt{directions},
		}
	}
	return []ast.Stmt{&ast.SwitchStmt{
		Tag:  goastutil.CallExpr(goastutil.CachedIdent(goast.IdentString), sortField),
		Body: goastutil.BlockStmt(clauses...),
	}}
}

// sortableColumn quotes a sortable output, qualified when it belongs to a derived result.
//
// Takes query (*gogen.Query) which supplies the query being generated.
// Takes column (string) which names the column.
//
// Returns string which names the sortable SQL column.
func sortableColumn(query *gogen.Query, column string) string {
	name := column
	outputs := query.Analysed.OutputColumns
	if index := slices.IndexFunc(outputs, func(output sqlmodel.OutputColumn) bool {
		return strings.EqualFold(output.Name, column)
	}); index >= 0 {
		name = outputs[index].Name
	}
	quoted := name
	if query.Renderer != nil {
		quoted = query.Renderer.Quote.Quote(name)
	}
	if query.GroupedProjection != nil {
		quoted = query.GroupedProjection.Qualifier + "." + quoted
	}
	return quoted
}
