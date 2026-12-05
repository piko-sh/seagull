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
	"strings"

	"piko.sh/goastutil"

	"seagull.sh/seagull/internal/emit/databasesql/internal/source"
	"seagull.sh/seagull/internal/gogen"
	"seagull.sh/seagull/internal/gogen/goast"
	"seagull.sh/seagull/internal/gomodel"
	"seagull.sh/seagull/internal/sqlmodel"
)

// duckDBBound calculates the driver representation for a statically known composite.
// Unknown destinations still use their driver.Valuer and error protocol.
//
// Takes access (ast.Expr) which reads the argument.
// Takes parameter (*sqlmodel.QueryParameter) which describes the SQL parameter.
// Takes target (gogen.BindTarget) which supplies names, imports and lookup tables for
// binding.
// Takes suffix (string) which names the fallback conversion helper.
//
// Returns ast.Expr which produces the driver argument.
func (s *sqlDriver) duckDBBound(access ast.Expr, parameter *sqlmodel.QueryParameter, target gogen.BindTarget, suffix string) ast.Expr {
	if !s.profile.bindsCompositesAsDriverValues || parameter.IsOptional || gomodel.ParameterOverride(s.types, parameter) != nil {
		return nil
	}
	goType := goast.ResolveGoType(parameter.SQLType, parameter.Nullable, s.types)
	writer := s.duckDBWriter(goType, target.Imports, 0, suffix == suffixDriverInferredList)
	if writer == nil {
		return nil
	}
	return goastutil.CallExpr(writer, access)
}

// duckDBWriter describes the nested conversion using the exact planned Go parameter.
//
// Takes target (gomodel.GoType) which describes the Go type to convert.
// Takes imports (*goast.ImportTracker) which records referenced Go packages.
// Takes depth (int) which counts the current nesting level.
// Takes inferred (bool) which selects driver inference for the outer element type.
//
// Returns ast.Expr which converts the argument, or is nil when no typed writer applies.
func (s *sqlDriver) duckDBWriter(target gomodel.GoType, imports *goast.ImportTracker, depth int, inferred bool) ast.Expr {
	if target.Package != "" || depth >= source.CompositeDepth {
		return nil
	}
	if name, pointer := strings.CutPrefix(target.Name, "*"); pointer {
		target.Name = name
		return s.duckDBParts("DuckDBWritePointer", s.duckDBWriter(target, imports, depth+1, inferred))
	}
	if name, list := strings.CutPrefix(target.Name, "[]"); list {
		target.Name = name
		if !inferred && target.Composite == nil && (name == "byte" || gogen.BuiltinKind(target) == reflect.Uint8) {
			return goastutil.CachedIdent(s.vocabulary.Helper("DuckDBWriteBytes"))
		}
		helper := "DuckDBWriteList"
		if inferred {
			helper = "DuckDBWriteInferredList"
		}
		return s.duckDBParts(helper, s.duckDBWriter(target, imports, depth+1, false))
	}
	if target.Composite != nil {
		return s.duckDBWriteComposite(target, imports, depth)
	}
	if fields := s.structs[target.Name]; len(fields) > 0 {
		return s.duckDBWriteStruct(target, fields, imports, depth)
	}
	switch gogen.BuiltinKind(target) {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8,
		reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Float32, reflect.Float64, reflect.Bool, reflect.String:
		return &ast.IndexExpr{X: goastutil.CachedIdent(s.vocabulary.Helper("DuckDBWriteScalar")), Index: imports.AddType(target)}
	default:
		return nil
	}
}

// duckDBWriteComposite selects the conversions needed by a map or a structured value.
//
// Takes target (gomodel.GoType) which describes the Go type to convert.
// Takes imports (*goast.ImportTracker) which records referenced Go packages.
// Takes depth (int) which counts the current nesting level.
//
// Returns ast.Expr which converts the composite, or is nil when no typed writer applies.
func (s *sqlDriver) duckDBWriteComposite(target gomodel.GoType, imports *goast.ImportTracker, depth int) ast.Expr {
	c := target.Composite
	switch {
	case c.Kind == gomodel.GoCompositeMap && c.Key != nil && c.Value != nil:
		if gogen.BuiltinKind(*c.Key) == reflect.Invalid {
			return nil
		}
		writer := s.duckDBWriter(*c.Value, imports, depth+1, false)
		if writer == nil {
			return nil
		}
		name := &ast.IndexExpr{X: goastutil.CachedIdent(s.vocabulary.Helper("DuckDBWriteMap")), Index: imports.AddType(*c.Key)}
		return goastutil.CallExpr(name, writer)
	case c.Kind == gomodel.GoCompositeStruct:
		return s.duckDBWriteStruct(target, c.Fields, imports, depth)
	default:
		return nil
	}
}

// duckDBWriteStruct preserves the existing JSON-tag and last-field rules, including
// collisions, while accessing the generated fields directly.
//
// Takes target (gomodel.GoType) which describes the Go type to convert.
// Takes fields ([]gomodel.GoField) which lists the mapped Go fields.
// Takes imports (*goast.ImportTracker) which records referenced Go packages.
// Takes depth (int) which counts the current nesting level.
//
// Returns ast.Expr which converts the struct, or is nil when no typed writer applies.
func (s *sqlDriver) duckDBWriteStruct(target gomodel.GoType, fields []gomodel.GoField, imports *goast.ImportTracker, depth int) ast.Expr {
	fieldMap := &ast.MapType{Key: goastutil.CachedIdent("string"), Value: goastutil.CachedIdent("any")}
	result := goastutil.CachedIdent("fields")
	body := []ast.Stmt{&ast.AssignStmt{Lhs: []ast.Expr{result}, Tok: token.DEFINE, Rhs: []ast.Expr{goastutil.CallExpr(goastutil.CachedIdent("make"), fieldMap, goastutil.IntLit(len(fields)))}}}
	for _, field := range fields {
		name, _, _ := strings.Cut(reflect.StructTag(field.Tag).Get("json"), ",")
		if name == "-" {
			continue
		}
		if name == "" {
			name = field.Name
		}
		writer := s.duckDBWriter(field.Type, imports, depth+1, false)
		if writer == nil {
			return nil
		}
		value := goastutil.SelectorExprFrom(goastutil.CachedIdent("value"), field.Name)
		body = append(body, &ast.AssignStmt{Lhs: []ast.Expr{&ast.IndexExpr{X: result, Index: goastutil.StrLit(name)}}, Tok: token.ASSIGN, Rhs: []ast.Expr{goastutil.CallExpr(writer, value)}})
	}
	body = append(body, goastutil.ReturnStmt(result))
	signature := &ast.FuncType{
		Params:  goastutil.FieldList(goastutil.Field("value", imports.AddType(target))),
		Results: goastutil.FieldList(goastutil.Field("", goastutil.CachedIdent("any"))),
	}
	return &ast.FuncLit{Type: signature, Body: goastutil.BlockStmt(body...)}
}
