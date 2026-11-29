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

package resolve

import (
	"strings"

	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/sqlmodel"
)

// DeclaredType resolves a SQL type named by a configuration declaration. The dialect's
// built-in types take precedence over user-defined types in the schema.
//
// Takes builtins (*ast.TypeCatalogue) which lists the dialect's built-in types, or nil.
// Takes schema (*sqlmodel.Catalogue) which holds named enums and composites, or nil.
// Takes name (string) which is the SQL type name, possibly with array suffixes.
//
// Returns sqlmodel.SQLType which holds the resolved type or the unknown category.
func DeclaredType(builtins *ast.TypeCatalogue, schema *sqlmodel.Catalogue, name string) sqlmodel.SQLType {
	return declaredType(builtins, schema, name, 0)
}

// declaredType resolves one dimension of an array, stopping at the schema's depth limit.
//
// Takes builtins (*ast.TypeCatalogue) which lists the dialect's built-in types, or nil.
// Takes schema (*sqlmodel.Catalogue) which holds user-defined types, or nil.
// Takes name (string) which is the remaining type name.
// Takes depth (int) which counts enclosing array dimensions.
//
// Returns sqlmodel.SQLType which is the type at this dimension.
func declaredType(builtins *ast.TypeCatalogue, schema *sqlmodel.Catalogue, name string, depth int) sqlmodel.SQLType {
	lower := strings.ToLower(name)
	if builtins != nil {
		if known, ok := builtins.Types[lower]; ok {
			return known
		}
	}
	unknown := sqlmodel.NewSQLType(sqlmodel.TypeCategoryUnknown, name)
	if named := schema.ResolveNamedType(unknown); named.Category != sqlmodel.TypeCategoryUnknown {
		return named
	}
	element, array := strings.CutSuffix(lower, "[]")
	if !array || depth >= sqlmodel.MaxArrayDimensions {
		return unknown
	}
	result := sqlmodel.NewSQLType(sqlmodel.TypeCategoryArray, lower)
	result.ElementType = new(declaredType(builtins, schema, element, depth+1))
	return result
}
