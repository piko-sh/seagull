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
	"go/token"
	"strings"
)

// directivePrefix starts each directive comment the renderer reads.
const directivePrefix = "//sgl:"

// function returns a function declaration.
//
// Takes name (string) which is the function's name.
// Takes signature (string) which is its type in Go syntax, type parameters included.
// Takes body (...ast.Stmt) which are its statements and any layout markers.
//
// Returns *ast.FuncDecl which declares it.
func function(name, signature string, body ...ast.Stmt) *ast.FuncDecl {
	signatureType := funcType(signature)
	declaration := &ast.FuncDecl{Name: id(name), Type: signatureType, Body: block(body...)}
	return declaration
}

// method returns a method declaration.
//
// Takes receiver (string) which is the receiver in Go syntax, such as "list *sglList".
// Takes name (string) which is the method's name.
// Takes signature (string) which is its type in Go syntax.
// Takes body (...ast.Stmt) which are its statements and any layout markers.
//
// Returns *ast.FuncDecl which declares it.
func method(receiver, name, signature string, body ...ast.Stmt) *ast.FuncDecl {
	declaration := function(name, signature, body...)
	declaration.Recv = funcType("func(" + receiver + ")").Params
	return declaration
}

// group returns a parenthesised var, const or type declaration.
//
// Takes spelling (string) which is "var", "const" or "type".
// Takes specs (...ast.Spec) which are the specs and any layout markers.
//
// Returns *ast.GenDecl which groups them.
func group(spelling string, specs ...ast.Spec) *ast.GenDecl {
	declaration := single(spelling, specs...)
	declaration.Lparen = 1
	return declaration
}

// single returns a var, const or type declaration written without parentheses.
//
// Takes spelling (string) which is "var", "const", "type" or "import".
// Takes specs (...ast.Spec) which are the specs.
//
// Returns *ast.GenDecl which declares them.
func single(spelling string, specs ...ast.Spec) *ast.GenDecl {
	keyword := token.VAR
	switch spelling {
	case token.CONST.String():
		keyword = token.CONST
	case token.TYPE.String():
		keyword = token.TYPE
	case token.IMPORT.String():
		keyword = token.IMPORT
	}
	return &ast.GenDecl{Tok: keyword, Specs: specs}
}

// value returns a var or const spec.
//
// Takes names (string) which lists the declared names, such as "low, high".
// Takes valueType (ast.Expr) which is the declared type, or nil.
// Takes values (...ast.Expr) which are the values, or none.
//
// Returns *ast.ValueSpec which declares them.
func value(names string, valueType ast.Expr, values ...ast.Expr) *ast.ValueSpec {
	return &ast.ValueSpec{Names: ids(names), Type: valueType, Values: values}
}

// named returns a type spec.
//
// Takes name (string) which is the declared type's name.
// Takes params (string) which are its type parameters in Go syntax without brackets, such
// as "T any", or empty.
// Takes underlying (ast.Expr) which is the type it defines.
//
// Returns *ast.TypeSpec which declares it.
func named(name, params string, underlying ast.Expr) *ast.TypeSpec {
	spec := &ast.TypeSpec{Name: id(name), Type: underlying}
	if params != "" {
		spec.TypeParams = funcType("func[" + params + "]()").TypeParams
	}
	return spec
}

// structure returns a struct type.
//
// Takes fields (...*ast.Field) which are the fields and any layout markers.
//
// Returns *ast.StructType which holds them.
func structure(fields ...*ast.Field) *ast.StructType {
	return &ast.StructType{Fields: &ast.FieldList{List: fields}}
}

// iface returns an interface type.
//
// Takes elements (...*ast.Field) which are the methods, embedded types and type sets.
//
// Returns *ast.InterfaceType which holds them.
func iface(elements ...*ast.Field) *ast.InterfaceType {
	return &ast.InterfaceType{Methods: &ast.FieldList{List: elements}}
}

// field returns a struct field, or an embedded field when names is empty.
//
// Takes names (string) which lists the field names, such as "low, high", or is empty.
// Takes fieldType (ast.Expr) which is the field's type.
//
// Returns *ast.Field which declares it.
func field(names string, fieldType ast.Expr) *ast.Field {
	declared := &ast.Field{Type: fieldType}
	if names != "" {
		declared.Names = ids(names)
	}
	return declared
}

// signatureField returns an interface method.
//
// Takes name (string) which is the method's name.
// Takes signature (string) which is its type in Go syntax.
//
// Returns *ast.Field which declares it.
func signatureField(name, signature string) *ast.Field {
	return field(name, funcType(signature))
}

// directed attaches directive comments to a declaration or spec, which must be a
// *ast.FuncDecl, *ast.GenDecl, *ast.ValueSpec or *ast.TypeSpec.
//
// Takes node (T) which is the declaration or spec.
// Takes directives (...string) which are the directives without their "//sgl:" prefix,
// such as "when reads ownTypes".
//
// Returns T which is the same node.
//
// Panics when node is not one of those four types.
func directed[T ast.Node](node T, directives ...string) T {
	comments := make([]*ast.Comment, len(directives))
	for i, directive := range directives {
		comments[i] = &ast.Comment{Text: directivePrefix + strings.TrimSpace(directive)}
	}
	doc := &ast.CommentGroup{List: comments}
	switch declared := any(node).(type) {
	case *ast.FuncDecl:
		declared.Doc = doc
	case *ast.GenDecl:
		declared.Doc = doc
	case *ast.ValueSpec:
		declared.Doc = doc
	case *ast.TypeSpec:
		declared.Doc = doc
	default:
		panic("helpergen: directives attach only to declarations and specs")
	}
	return node
}
