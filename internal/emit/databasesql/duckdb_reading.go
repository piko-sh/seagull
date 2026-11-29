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

	"seagull.sh/seagull/internal/gogen"
	"seagull.sh/seagull/internal/gogen/goast"
	"seagull.sh/seagull/internal/gomodel"
	"seagull.sh/seagull/internal/sqlmodel"
)

// duckDBScan selects a reader from the concrete destination planned for this query.
//
// Takes destination (ast.Expr) which addresses the scan destination.
// Takes target (gomodel.GoType) which describes the Go type to convert.
// Takes imports (*goast.ImportTracker) which records referenced Go packages.
//
// Returns ast.Expr which supplies the scan destination.
func (s *sqlDriver) duckDBScan(destination ast.Expr, target gomodel.GoType, imports *goast.ImportTracker) ast.Expr {
	if reader := s.duckDBReader(target, imports, 0); reader != nil {
		return goastutil.CallExpr(goastutil.CachedIdent(s.vocabulary.Helper("ScanDuckDBValue")), destination, reader)
	}
	return goastutil.CallExpr(goastutil.CachedIdent(s.vocabulary.Helper(suffixScanDriverComposite)), destination)
}

// duckDBReader builds a decoder for a statically known type. A driver variation or an
// unrecognised nested field is handed to the shared conversion path.
//
// Takes target (gomodel.GoType) which describes the Go type to convert.
// Takes imports (*goast.ImportTracker) which records referenced Go packages.
// Takes depth (int) which counts the current nesting level.
//
// Returns ast.Expr which builds the typed decoder, or is nil when generic conversion is
// needed.
func (s *sqlDriver) duckDBReader(target gomodel.GoType, imports *goast.ImportTracker, depth int) ast.Expr {
	if depth >= sqlmodel.MaxTypeDepth {
		return nil
	}
	if name, pointer := strings.CutPrefix(target.Name, "*"); pointer {
		target.Name = name
		return s.duckDBParts("DuckDBOptional", s.duckDBReader(target, imports, depth+1))
	}
	if name, list := strings.CutPrefix(target.Name, "[]"); list {
		target.Name = name
		if inner, pointers := strings.CutPrefix(name, "*"); pointers {
			target.Name = inner
			return s.duckDBParts("DuckDBPointerList", s.duckDBReader(target, imports, depth+1))
		}
		return s.duckDBParts("DuckDBList", s.duckDBReader(target, imports, depth+1))
	}
	if c := target.Composite; c != nil {
		switch {
		case c.Kind == gomodel.GoCompositeMap && c.Key != nil && c.Value != nil:
			return s.duckDBParts("DuckDBMap", s.duckDBReader(*c.Key, imports, depth+1), s.duckDBReader(*c.Value, imports, depth+1))
		case c.Kind == gomodel.GoCompositeStruct && len(c.Fields) > 0:
			return s.duckDBStruct(target, c.Fields, imports, depth+1)
		default:
			return nil
		}
	}
	if target.Package == "" {
		if fields := s.structs[target.Name]; len(fields) > 0 {
			return s.duckDBStruct(target, fields, imports, depth+1)
		}
		switch gogen.BuiltinKind(target) {
		case reflect.String, reflect.Bool, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8,
			reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Float32, reflect.Float64:
			return &ast.IndexExpr{X: goastutil.CachedIdent(s.vocabulary.Helper("DuckDBScalar")), Index: imports.AddType(target)}
		default:
			return nil
		}
	}
	return nil
}

// duckDBParts applies a generated decoder factory when every part has a typed decoder.
//
// Takes name (string) which names the composite decoder factory.
// Takes parts (...ast.Expr) which supplies decoders for the component types.
//
// Returns ast.Expr which calls the decoder factory, or is nil when any part lacks a
// decoder.
func (s *sqlDriver) duckDBParts(name string, parts ...ast.Expr) ast.Expr {
	for _, part := range parts {
		if part == nil {
			return nil
		}
	}
	return goastutil.CallExpr(goastutil.CachedIdent(s.vocabulary.Helper(name)), parts...)
}

// duckDBStruct names fields from the actual Go destination and honours its JSON tags.
//
// Takes target (gomodel.GoType) which describes the Go type to convert.
// Takes fields ([]gomodel.GoField) which lists the mapped Go fields.
// Takes imports (*goast.ImportTracker) which records referenced Go packages.
// Takes depth (int) which counts the current nesting level.
//
// Returns ast.Expr which builds the field decoder, or is nil when the fields cannot be
// decoded.
func (s *sqlDriver) duckDBStruct(target gomodel.GoType, fields []gomodel.GoField, imports *goast.ImportTracker, depth int) ast.Expr {
	var accepted ast.Expr
	for _, field := range fields {
		name, _, _ := strings.Cut(reflect.StructTag(field.Tag).Get("json"), ",")
		if name == "-" {
			continue
		}
		if name == "" {
			name = field.Name
		}
		reader := s.duckDBReader(field.Type, imports, depth)
		if reader == nil {
			return nil
		}
		check := goastutil.CallExpr(goastutil.CachedIdent(s.vocabulary.Helper("DuckDBField")),
			goastutil.CachedIdent("fields"), goastutil.StrLit(name), goastutil.AddressExpr(goastutil.SelectorExprFrom(goastutil.CachedIdent("out"), field.Name)), reader)
		if accepted == nil {
			accepted = check
		} else {
			accepted = &ast.BinaryExpr{X: accepted, Op: token.LAND, Y: check}
		}
	}
	if accepted == nil {
		return nil
	}
	decode := &ast.FuncLit{
		Type: &ast.FuncType{
			Params: goastutil.FieldList(
				goastutil.Field("out", goastutil.StarExpr(imports.AddType(target))),
				goastutil.Field("fields", &ast.MapType{Key: goastutil.CachedIdent("string"), Value: goastutil.CachedIdent("any")}),
			),
			Results: goastutil.FieldList(goastutil.Field("", goastutil.CachedIdent("bool"))),
		},
		Body: goastutil.BlockStmt(goastutil.ReturnStmt(accepted)),
	}
	return s.duckDBParts("DuckDBStruct", decode)
}
