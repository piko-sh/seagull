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

package session

import (
	"bytes"
	"go/ast"
	"go/format"
	"go/token"
	"strings"

	"seagull.sh/seagull/cmd/internal/assemble"
	"seagull.sh/seagull/sdk/analysis"
	"seagull.sh/seagull/sdk/emit"
)

const (
	// contextType is the type of a generated method's first parameter.
	contextType = "context.Context"
)

// goIndex reads the declarations the generated files hold for each query, parsed once per
// run by the index sgl describe uses and shared by every query view.
type goIndex struct {
	// declarations holds the generated files' methods, types and string constants.
	declarations *assemble.GoIndex
}

// newGoIndex parses the generated Go files. A file that does not parse is skipped.
//
// Takes files ([]emit.GeneratedFile) which are the generated files.
//
// Returns *goIndex which indexes their declarations.
func newGoIndex(files []emit.GeneratedFile) *goIndex {
	return &goIndex{declarations: assemble.NewGoIndex(files)}
}

// describe reads what the generated code says about a query. Its method and the SQL it
// sends are found as sgl describe finds them, where a method on the querier type wins
// over a runtime builder's method of the same name.
//
// Takes query (*analysis.Query) which supplies the SQL query.
// Takes naming (*emit.QueryNaming) which supplies the emitted Go names for the query.
//
// Returns generatedQuery which is empty when the method was not generated.
func (index *goIndex) describe(query *analysis.Query, naming *emit.QueryNaming) generatedQuery {
	method := index.declarations.Method(naming.Method)
	if method == nil {
		return generatedQuery{file: "", signature: "", types: "", sql: "", constant: "", countSQL: "", parameterTypes: nil, columnTypes: nil, rowType: "", line: 0}
	}
	position := index.declarations.FileSet().Position(method.Pos())
	constant, sql, found := index.declarations.SQLConst(naming.Method)
	if !found {
		constant = ""
	}
	rowType := naming.Row
	return generatedQuery{
		file:           position.Filename,
		signature:      index.render(&ast.FuncDecl{Doc: nil, Recv: method.Recv, Name: method.Name, Type: method.Type, Body: nil}),
		types:          index.typeDeclarations(naming.Params, method, rowType),
		sql:            sql,
		constant:       constant,
		countSQL:       index.constant(index.declarations.BuilderConstant(method, assemble.BuilderCountMethod)),
		parameterTypes: index.parameterTypes(method, naming.Params),
		columnTypes:    index.columnTypes(query, naming),
		rowType:        rowType,
		line:           position.Line,
	}
}

// constant returns the value of one of the generated code's string constants.
//
// Takes name (string) which is the constant's name, or empty.
//
// Returns string which is its value, or empty when no string constant has the name.
func (index *goIndex) constant(name string) string {
	value, found := index.declarations.Constant(name)
	if !found {
		return ""
	}
	return value
}

// parameterTypes reads parameter types from the generated method or its parameter struct.
//
// Takes method (*ast.FuncDecl) which declares the generated method.
// Takes params (string) which names the generated parameter struct, if any.
//
// Returns []string which lists the rendered query parameter types in order.
func (index *goIndex) parameterTypes(method *ast.FuncDecl, params string) []string {
	fields := expandFields(method.Type.Params)
	if len(fields) > 0 && index.render(fields[0].expression) == contextType {
		fields = fields[1:]
	}
	if len(fields) == 1 {
		name := typeName(fields[0].expression)
		if structure := index.structType(name); structure != nil && name == params {
			fields = expandFields(structure.Fields)
		}
	}
	types := make([]string, 0, len(fields))
	for _, field := range fields {
		types = append(types, index.render(field.expression))
	}
	return types
}

// columnTypes looks up the generated field type of each projected column.
//
// Takes query (*analysis.Query) which lists the result columns in SQL order.
// Takes naming (*emit.QueryNaming) which supplies the emitted Go names for the query.
//
// Returns []string which holds the rendered types, or is nil if the field count differs.
// An empty entry marks a missing field.
func (index *goIndex) columnTypes(query *analysis.Query, naming *emit.QueryNaming) []string {
	if len(naming.ColumnFields) != len(query.OutputColumns) {
		return nil
	}
	flat := index.structFields(naming.Row)
	groups := make(map[string]map[string]ast.Expr, len(naming.Embeds))
	for _, group := range naming.Embeds {
		groups[group.Group] = index.structFields(group.Type)
	}
	types := make([]string, len(query.OutputColumns))
	for pos := range query.OutputColumns {
		fields := flat
		if column := &query.OutputColumns[pos]; column.IsEmbedded {
			fields = groups[embedName(column)]
		}
		if expression := fields[naming.ColumnFields[pos]]; expression != nil {
			types[pos] = index.render(expression)
		}
	}
	return types
}

// structFields indexes the named fields declared by one generated struct.
//
// Takes name (string) which identifies the generated struct.
//
// Returns map[string]ast.Expr which maps field names to their type expressions, or is nil
// for an unknown struct.
func (index *goIndex) structFields(name string) map[string]ast.Expr {
	structure := index.structType(name)
	if structure == nil {
		return nil
	}
	fields := make(map[string]ast.Expr, len(structure.Fields.List))
	for _, field := range structure.Fields.List {
		for _, ident := range field.Names {
			fields[ident.Name] = field.Type
		}
	}
	return fields
}

// typeDeclarations renders the declarations of the local types a method takes and
// returns, with the struct its rows are read into, the query's parameter type and the
// types their exported fields use. Structs with no exported or embedded field, such as a
// runtime builder, are left out.
//
// Takes params (string) which names the generated parameter struct.
// Takes method (*ast.FuncDecl) which is the query's method.
// Takes rowType (string) which names the struct the rows are read into, or is empty.
//
// Returns string which holds the declarations, separated by blank lines.
func (index *goIndex) typeDeclarations(params string, method *ast.FuncDecl, rowType string) string {
	pending := append(assemble.LocalTypeNames(method.Type), rowType, params)
	seen := map[string]bool{}
	var rendered []string
	for len(pending) > 0 {
		current := pending[0]
		pending = pending[1:]
		spec := index.declarations.TypeSpec(current)
		if seen[current] || spec == nil {
			continue
		}
		seen[current] = true
		structure, isStruct := spec.Type.(*ast.StructType)
		if isStruct && !hasExportedField(structure) {
			continue
		}
		if isStruct {
			pending = append(pending, exportedFieldTypes(structure)...)
		}
		rendered = append(rendered, index.render(&ast.GenDecl{Doc: nil, TokPos: 0, Tok: token.TYPE, Lparen: 0, Specs: []ast.Spec{spec}, Rparen: 0}))
	}
	return strings.Join(rendered, "\n\n")
}

// structType finds a struct type by name.
//
// Takes name (string) which is the type's name.
//
// Returns *ast.StructType which is the struct, or nil when there is no such struct.
func (index *goIndex) structType(name string) *ast.StructType {
	spec := index.declarations.TypeSpec(name)
	if spec == nil {
		return nil
	}
	structure, isStruct := spec.Type.(*ast.StructType)
	if !isStruct {
		return nil
	}
	return structure
}

// render prints a syntax node as gofmt would.
//
// Takes node (any) which is an ast.Node.
//
// Returns string which is the printed node, or empty when it cannot be printed.
func (index *goIndex) render(node any) string {
	var buffer bytes.Buffer
	if err := format.Node(&buffer, index.declarations.FileSet(), node); err != nil {
		return ""
	}
	return buffer.String()
}

// generatedQuery is what the generated code says about one query.
type generatedQuery struct {
	// file is the generated file holding the method, or empty.
	file string

	// signature is the method's signature, or empty.
	signature string

	// types holds the declarations of the types the generated method accepts and returns.
	types string

	// sql is the SQL the method sends, or empty when it cannot be found.
	sql string

	// constant names the constant holding sql, or is empty.
	constant string

	// countSQL is the SQL a runtime-built query's Count sends before its filters are added,
	// or empty for any other query.
	countSQL string

	// rowType names the struct each row is read into, whether the query's own row type, a
	// table's model or a row type queries share. It is empty when the query returns no rows.
	rowType string

	// parameterTypes holds the Go type of each parameter by position.
	parameterTypes []string

	// columnTypes holds the Go type of each result column by position.
	columnTypes []string

	// line is the method's one-based line, or zero.
	line int
}

// goField is one field or parameter of a declaration, with a name and its type.
type goField struct {
	// expression is the field's type.
	expression ast.Expr

	// name is the field's name, or empty for an embedded or unnamed field.
	name string
}

// expandFields lists the fields of a field list, one per name.
//
// Takes list (*ast.FieldList) which is a parameter list or struct body, or nil.
//
// Returns []goField which holds one entry per name, or one per unnamed field.
func expandFields(list *ast.FieldList) []goField {
	if list == nil {
		return nil
	}
	var fields []goField
	for _, field := range list.List {
		if len(field.Names) == 0 {
			fields = append(fields, goField{expression: field.Type, name: ""})
			continue
		}
		for _, name := range field.Names {
			fields = append(fields, goField{expression: field.Type, name: name.Name})
		}
	}
	return fields
}

// exportedFieldTypes lists the local type names a struct's exported fields use.
//
// Takes structure (*ast.StructType) which is inspected.
//
// Returns []string which holds the names in order.
func exportedFieldTypes(structure *ast.StructType) []string {
	var names []string
	for _, field := range expandFields(structure.Fields) {
		if field.name == "" || token.IsExported(field.name) {
			names = append(names, assemble.LocalTypeNames(field.expression)...)
		}
	}
	return names
}

// hasExportedField reports whether a struct has an exported or embedded field.
//
// Takes structure (*ast.StructType) which is inspected.
//
// Returns bool which is true when a caller can see any of its fields.
func hasExportedField(structure *ast.StructType) bool {
	for _, field := range expandFields(structure.Fields) {
		if field.name == "" || token.IsExported(field.name) {
			return true
		}
	}
	return false
}

// typeName returns the local type name a type expression names, looking through pointers
// and slices.
//
// Takes expression (ast.Expr) which is a type.
//
// Returns string which is the name, or empty for any other type.
func typeName(expression ast.Expr) string {
	for {
		switch typed := expression.(type) {
		case *ast.Ident:
			return typed.Name
		case *ast.StarExpr:
			expression = typed.X
		case *ast.ArrayType:
			expression = typed.Elt
		default:
			return ""
		}
	}
}
