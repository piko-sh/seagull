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
	"slices"

	"seagull.sh/seagull/internal/gogen"
	"seagull.sh/seagull/internal/gomodel"
	"seagull.sh/seagull/internal/sqlmodel"
)

// mysqlScalarBinds passes signed integers and single-precision floats in the form
// go-sql-driver binds on the wire. Unsigned integers have their own protocol flag.
//
// Takes types (gomodel.GoTypeResolver) which resolves SQL types to Go types.
//
// Returns gogen.BindRules which selects primitive MySQL bindings.
func mysqlScalarBinds(types gomodel.GoTypeResolver) gogen.BindRules {
	if types == nil {
		return nil
	}
	whole := gogen.BindValue | gogen.BindPositional
	return gogen.BindRules{
		mysqlNumberCast(types, whole, "int64", "int", "int8", "int16", "int32"),
		mysqlNumberCast(types, whole, "float64", "float32"),
		mysqlNumberCast(types, gogen.BindElement, "int64", "int", "int8", "int16", "int32"),
		mysqlNumberCast(types, gogen.BindElement, "float64", "float32"),
	}
}

// mysqlNumberCast converts a plain scalar or one expanded list element. An override
// retains its own binding methods and nullable values use their existing envelope.
//
// Takes types (gomodel.GoTypeResolver) which resolves SQL types to Go types.
// Takes site (gogen.BindSite) which selects where the binding applies.
// Takes target (string) which names the numeric type accepted by the driver.
// Takes sources (...string) which lists the Go types that use the conversion.
//
// Returns gogen.BindRule which converts supported numeric arguments.
func mysqlNumberCast(types gomodel.GoTypeResolver, site gogen.BindSite, target string, sources ...string) gogen.BindRule {
	return gogen.BindRule{
		Name: target, Sites: site,
		Applies: func(parameter *sqlmodel.QueryParameter) bool {
			if parameter.IsSlice != (site == gogen.BindElement) || parameter.Nullable || parameter.IsOptional {
				return false
			}
			if gomodel.ParameterOverride(types, parameter) != nil {
				return false
			}
			if parameter.IsPaginationBound() {
				return target == "int64"
			}
			chosen := gogen.ChosenGoType(types, nil, parameter.SQLType, false)
			return chosen.Composite == nil && chosen.Package == "" && slices.Contains(sources, chosen.Name)
		},
		Wrap: nil,
	}
}
