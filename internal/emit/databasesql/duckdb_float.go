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

	"piko.sh/goastutil"

	"seagull.sh/seagull/internal/gogen"
	"seagull.sh/seagull/internal/gomodel"
	"seagull.sh/seagull/internal/sqlmodel"
)

const (
	// suffixDuckDBFloat32 names the parameter adapter for DuckDB FLOAT.
	suffixDuckDBFloat32 = "DuckDBFloat32"

	// suffixDuckDBNullFloat32 names the adapter for a generated nullable FLOAT.
	suffixDuckDBNullFloat32 = "DuckDBNullFloat32"

	// duckDBFloatWidth is the width that requires an explicit driver type for signalling
	// NaNs.
	duckDBFloatWidth = 32
)

// duckDBFloat32Rule binds one scalar or expanded slice element. The generated nullable
// wrapper supplies its original value before database/sql converts it to binary64.
//
// Takes sites (gogen.BindSite) which selects where the binding applies.
//
// Returns gogen.BindRule which handles binary32 parameters at the selected sites.
func (s *sqlDriver) duckDBFloat32Rule(sites gogen.BindSite) gogen.BindRule {
	return gogen.BindRule{
		Name: suffixDuckDBFloat32, Sites: sites,
		Applies: func(p *sqlmodel.QueryParameter) bool {
			return p.SQLType.Category == sqlmodel.TypeCategoryFloat && p.SQLType.Width == duckDBFloatWidth && p.IsSlice == (sites == gogen.BindElement)
		},
		Wrap: func(access ast.Expr, p *sqlmodel.QueryParameter, _ gogen.BindTarget) ast.Expr {
			name := suffixDuckDBFloat32
			target := gogen.ChosenGoType(s.types, gomodel.ParameterOverride(s.types, p), p.SQLType, p.Nullable)
			if !p.IsOptional && gomodel.IsNullValue(target) {
				name = suffixDuckDBNullFloat32
			}
			return goastutil.CallExpr(goastutil.CachedIdent(s.vocabulary.Helper(name)), access)
		},
	}
}

// appendedFloat32 gives a FLOAT column the original binary32 word or SQL NULL. Appender
// eligibility has already checked the Go type against the physical column.
//
// Takes goType (gomodel.GoType) which describes the mapped Go type.
// Takes access (ast.Expr) which reads the argument.
//
// Returns ast.Expr which supplies the appender argument.
// Returns bool which is always true because the result can be appended directly.
func (s *sqlDriver) appendedFloat32(goType gomodel.GoType, access ast.Expr) (ast.Expr, bool) {
	if gomodel.IsNullValue(goType) {
		access = goastutil.CallExpr(goastutil.SelectorExprFrom(access, "Ptr"))
	} else if goType.Name != "*float32" {
		return access, true
	}
	return goastutil.CallExpr(goastutil.CachedIdent(s.vocabulary.Helper("DuckDBAppendFloat32Pointer")), access), true
}
