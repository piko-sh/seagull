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

package pgx

import (
	"go/ast"
	"strconv"
	"strings"

	"piko.sh/goastutil"

	"seagull.sh/seagull/internal/gogen"
	"seagull.sh/seagull/internal/gogen/goast"
	"seagull.sh/seagull/internal/gomodel"
	"seagull.sh/seagull/internal/sqlmodel"
)

const (
	// bulkRowsName holds the distinct codec values retained by one queued batch.
	bulkRowsName = "bulkRows"

	// bulkRowName holds the current row's codecs as its fields are bound.
	bulkRowName = "bulkRow"
)

// bulkScalar is a pinned pgtype codec value and the field holding its scalar.
type bulkScalar struct {
	// name is the generated Go field holding the input and its codec slot.
	name string

	// codec is the registered pgtype value.
	codec string

	// field is that value's scalar payload.
	field string
}

// bulkScalars plans scalar codec storage for COPY and queued statements.
//
// Queued rows own their codecs until SendBatch consumes them. CopyFrom may reuse storage
// after consuming a row.
type bulkScalars struct {
	// query describes the generated bulk query.
	query *gogen.Query

	// fields maps eligible parameters to their scalar codecs.
	fields map[*sqlmodel.QueryParameter]bulkScalar

	// site identifies the binding site.
	site gogen.BindSite
}

// planBulkScalars admits only plain bindings to a matching non-null builtin. pgtype
// encodes pointers to its registered values directly in text and binary formats.
//
// An ordinary pointer to a Go scalar goes through reflective boxing.
//
// Takes query (*gogen.Query) which supplies the query being generated.
// Takes site (gogen.BindSite) which selects where the binding applies.
//
// Returns *bulkScalars which records the eligible fields and their codecs.
func planBulkScalars(query *gogen.Query, site gogen.BindSite) *bulkScalars {
	bulk := &bulkScalars{query: query, site: site, fields: make(map[*sqlmodel.QueryParameter]bulkScalar)}
	for i := range query.Analysed.Parameters {
		p := &query.Analysed.Parameters[i]
		if p.IsSlice || p.Nullable || p.SQLType.Nullable || p.SQLType.Schema != "" || p.SQLType.Unsigned ||
			gomodel.ParameterOverride(query.Types, p) != nil || !query.Binding(p, site).Plain() {
			continue
		}
		goType := goast.ResolveGoType(p.SQLType, false, query.Types)
		if goType.Package != "" || goType.Composite != nil {
			continue
		}
		if scalar, ok := pgxScalar(&p.SQLType, goType.Name); ok {
			scalar.name = query.Naming.ParameterFields[i]
			bulk.fields[p] = scalar
		}
	}
	return bulk
}

// pgxScalar matches Go scalar types to pgtype codecs of the same SQL width.
//
// Takes sqlType (*sqlmodel.SQLType) which describes the SQL type.
// Takes name (string) which names the mapped Go scalar type.
//
// Returns bulkScalar which describes the scalar codec.
// Returns bool which reports whether the Go and SQL types match.
func pgxScalar(sqlType *sqlmodel.SQLType, name string) (bulkScalar, bool) {
	const bitsPerByte = 8
	var kind string
	switch name {
	case "int16", "int32", "int64":
		if sqlType.Category != sqlmodel.TypeCategoryInteger {
			return bulkScalar{}, false
		}
		kind = "Int"
	case "float64":
		if sqlType.Category != sqlmodel.TypeCategoryFloat {
			return bulkScalar{}, false
		}
		kind = "Float"
	case "string":
		switch strings.ToLower(sqlType.EngineName) {
		case "text", "varchar", "character varying", "string":
			return bulkScalar{name: "", codec: "Text", field: "String"}, sqlType.Category == sqlmodel.TypeCategoryText
		}
		return bulkScalar{}, false
	default:
		return bulkScalar{}, false
	}
	width := strconv.Itoa(sqlType.Width)
	if name != strings.ToLower(kind)+width {
		return bulkScalar{}, false
	}
	return bulkScalar{name: "", codec: kind + strconv.Itoa(sqlType.Width/bitsPerByte), field: kind + width}, true
}

// codecType names the pgtype codec for a bulk scalar.
//
// Takes scalar (bulkScalar) which identifies the pgtype codec.
//
// Returns ast.Expr which names the pgtype codec.
func (b *bulkScalars) codecType(scalar bulkScalar) ast.Expr {
	return b.query.Imports.AddType(gomodel.GoType{Package: importPgx + "/pgtype", Name: scalar.codec, Composite: nil})
}

// storage declares the owned backing. A streamed COPY uses one struct.
//
// Returns []ast.Stmt which declares storage for eligible fields.
func (b *bulkScalars) storage() []ast.Stmt {
	if len(b.fields) == 0 {
		return nil
	}
	fields := make([]*ast.Field, 0, len(b.fields))
	for i := range b.query.Analysed.Parameters {
		if scalar, ok := b.fields[&b.query.Analysed.Parameters[i]]; ok {
			fields = append(fields, goastutil.Field(scalar.name, b.codecType(scalar)))
		}
	}
	rowType := &ast.StructType{Fields: goastutil.FieldList(fields...)}
	if b.site == gogen.BindCopy {
		return []ast.Stmt{goastutil.VarDecl(bulkRowName, rowType)}
	}
	count := goastutil.CallExpr(goastutil.CachedIdent("len"), goastutil.CachedIdent(b.query.Naming.ParamsArgument))
	return []ast.Stmt{goastutil.DefineStmt(bulkRowsName, goastutil.CallExpr(goastutil.CachedIdent("make"), &ast.ArrayType{Elt: rowType}, count))}
}

// prepare fills pgtype values directly from the input row at the requested index.
//
// Takes row (ast.Expr) which reads the current input row.
// Takes index (ast.Expr) which selects storage for the current row.
//
// Returns []ast.Stmt which populates the current row's codecs.
func (b *bulkScalars) prepare(row, index ast.Expr) []ast.Stmt {
	if len(b.fields) == 0 {
		return nil
	}
	var statements []ast.Stmt
	if b.site != gogen.BindCopy {
		statements = append(statements, goastutil.DefineStmt(bulkRowName, goastutil.AddressExpr(&ast.IndexExpr{X: goastutil.CachedIdent(bulkRowsName), Index: index})))
	}
	for i := range b.query.Analysed.Parameters {
		scalar, ok := b.fields[&b.query.Analysed.Parameters[i]]
		if !ok {
			continue
		}
		data := goastutil.SelectorExprFrom(row, scalar.name)
		value := goastutil.CompositeLit(b.codecType(scalar), goastutil.KeyValueIdent(scalar.field, data), goastutil.KeyValueIdent("Valid", goastutil.CachedIdent("true")))
		statements = append(statements, goastutil.AssignStmt(goastutil.SelectorExpr(bulkRowName, scalar.name), value))
	}
	return statements
}

// bind borrows the prepared scalar. Every other argument uses its planned binding.
//
// Takes parameter (*sqlmodel.QueryParameter) which describes the SQL parameter.
// Takes field (ast.Expr) which reads the parameter field.
//
// Returns ast.Expr which reads the argument passed to pgx.
func (b *bulkScalars) bind(parameter *sqlmodel.QueryParameter, field ast.Expr) ast.Expr {
	if scalar, ok := b.fields[parameter]; ok {
		return goastutil.AddressExpr(goastutil.SelectorExpr(bulkRowName, scalar.name))
	}
	return b.query.Bind(b.query.Binding(parameter, b.site), field, nil)
}
