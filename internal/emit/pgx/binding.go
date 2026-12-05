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

	"piko.sh/goastutil"

	"seagull.sh/seagull/internal/emit/emitkit"
	"seagull.sh/seagull/internal/gogen"
	"seagull.sh/seagull/internal/gogen/helpers"
	"seagull.sh/seagull/internal/gomodel"
	"seagull.sh/seagull/internal/sqlmodel"
)

const (
	// suffixDriverBinary is the helper-prefix suffix of the binary-parameter wrapper type.
	suffixDriverBinary = "DriverBinary"

	// identWrappedValue is the wrapper's field holding the parameter.
	identWrappedValue = "value"

	// nullMethodsSource is the source of the pgx scanner methods of the Null type.
	nullMethodsSource = "null_pgx.go"
)

// pgxBinder adapts parameters that pgx would otherwise bind incorrectly. Binary
// parameters with overridden Go types use sglDriverBinary to send their marshalled bytes
// instead of their driver.Valuer text.
type pgxBinder struct {
	// types maps the request's SQL types.
	types gomodel.GoTypeResolver

	// vocabulary names the generated helpers of the request.
	vocabulary gogen.Vocabulary
}

var _ gogen.HelperProvider = pgxBinder{}

// Helpers returns driver_values.go when a query of the request binds a parameter through
// the generated sglDriverBinary, and nothing otherwise.
//
// Takes emission (*gogen.PackagePlan) which holds the planned query reads and binds.
//
// Returns []gomodel.GeneratedFile which holds the helper file, or none.
// Returns error when the helper cannot be rendered.
func (pgxBinder) Helpers(emission *gogen.PackagePlan, _ *gogen.LookupTables, _ map[string]struct{}) ([]gomodel.GeneratedFile, error) {
	request := emission.Request
	if !emission.UsesBinding(suffixDriverBinary) {
		return nil, nil
	}
	wrappers := helpers.DriverValues{
		Float32: nil, NativeBinary: true, Binary: true, Unsigned: false, Values: false, Text: false,
		Documents: false, Decimals: false,
	}
	file, err := wrappers.File(emission.Vocabulary, request.Package)
	if err != nil {
		return nil, err
	}
	return []gomodel.GeneratedFile{file}, nil
}

// rules returns pgx's binding table. It wraps a binary parameter whose Go type an
// override chose in the generated sglDriverBinary, and binds every other value as it is.
//
// Returns gogen.BindRules which holds the table.
func (binder pgxBinder) rules() gogen.BindRules {
	return gogen.BindRules{{
		Name:  suffixDriverBinary,
		Sites: gogen.BindValue,
		Applies: func(parameter *sqlmodel.QueryParameter) bool {
			return bindsAsDriverBinary(parameter, binder.types)
		},
		Wrap: func(access ast.Expr, _ *sqlmodel.QueryParameter, _ gogen.BindTarget) ast.Expr {
			return &ast.CompositeLit{
				Type: goastutil.CachedIdent(binder.vocabulary.Helper(suffixDriverBinary)),
				Elts: []ast.Expr{&ast.KeyValueExpr{Key: goastutil.CachedIdent(identWrappedValue), Value: access}},
			}
		},
	}}
}

// renderNullMethods renders the file of the pgx scanner methods of the generated Null
// type, so pgx reads a nullable text, integer, float, boolean, time, UUID or numeric
// value without database/sql's conversion or an allocation.
//
// Takes packageName (string) which is the generated package's name.
// Takes vocabulary (helpers.Vocabulary) which names the package's helpers.
//
// Returns gomodel.GeneratedFile which is the file.
// Returns error when the file cannot be rendered.
func renderNullMethods(packageName string, vocabulary helpers.Vocabulary) (gomodel.GeneratedFile, error) {
	return emitkit.PGXSources.File(vocabulary.Helper(emitkit.NullPgxFileSuffix), nullMethodsSource, vocabulary, &helpers.Data{
		Flags:   nil,
		Values:  nil,
		Renames: nil,
		Package: packageName,
	})
}

// bindsAsDriverBinary reports a binary parameter whose Go type an override chose, other
// than one of Go's own types and a slice parameter, which the generated sglDriverBinary
// binds as the bytes the value marshals itself to.
//
// Takes parameter (*sqlmodel.QueryParameter) which is the parameter.
// Takes types (gomodel.GoTypeResolver) which maps the request's SQL types.
//
// Returns bool which is true when the parameter is wrapped.
func bindsAsDriverBinary(parameter *sqlmodel.QueryParameter, types gomodel.GoTypeResolver) bool {
	if parameter.IsSlice || parameter.SQLType.Category != sqlmodel.TypeCategoryBinary {
		return false
	}
	return gogen.OverrideChosen(types, gomodel.ParameterOverride(types, parameter), parameter.SQLType) &&
		!gogen.PredeclaredGoType(gogen.ChosenGoType(types, gomodel.ParameterOverride(types, parameter), parameter.SQLType, parameter.Nullable))
}
