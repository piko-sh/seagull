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

package gogen

import (
	"go/ast"
	"reflect"
	"strings"

	"piko.sh/goastutil"

	"seagull.sh/seagull/internal/gogen/goast"
	"seagull.sh/seagull/internal/gomodel"
	"seagull.sh/seagull/internal/sqlmodel"
)

// overrideCoverage is what a request's Go type table offers when it can tell the Go types
// a configured override chose from those the generator built, as the pipeline's table
// does.
type overrideCoverage interface {
	// OverridesWithin reports whether a configured override chooses the Go type of a SQL
	// type or of a part within it.
	//
	// Takes sqlType (sqlmodel.SQLType) which is the SQL type.
	//
	// Returns bool which is true when an override chooses the type or a part of it.
	OverridesWithin(sqlType sqlmodel.SQLType) bool
}

// readsOverride reports whether an output column uses the driver's override scan adapter.
//
// Other driver reading strategies take precedence, including conversion for type-level
// overrides.
//
// Takes column (*sqlmodel.OutputColumn) which is the output column.
//
// Returns bool which is true when the column is read through the adapter.
func (e *PackagePlan) readsOverride(column *sqlmodel.OutputColumn) bool {
	reader := e.Driver.Capabilities.Override
	if reader == nil || !OverrideChosen(e.Request.Types, gomodel.OutputOverride(e.Request.Types, column), column.SQLType) {
		return false
	}
	if column.Declaration == nil && e.Reading(column.SQLType) != ColumnReadAsIs {
		return false
	}
	return reader.Reads(ChosenGoType(e.Request.Types, gomodel.OutputOverride(e.Request.Types, column), column.SQLType, column.Nullable), column.SQLType)
}

// OverrideScan returns the scan argument that reads a column into a destination through
// the driver's override scan adapter, or the destination itself when the driver has none.
//
// Takes destination (ast.Expr) which is the address the column is read into.
// Takes column (*sqlmodel.OutputColumn) which is the column.
//
// Returns ast.Expr which is the scan argument.
func (e *PackagePlan) OverrideScan(destination ast.Expr, column *sqlmodel.OutputColumn) ast.Expr {
	reader := e.Driver.Capabilities.Override
	if reader == nil {
		return destination
	}
	return goastutil.CallExpr(goastutil.CachedIdent(reader.Adapter(column.SQLType)), destination)
}

// OverrideChosen reports Go types selected by column, parameter or SQL type overrides.
//
// Takes resolver (gomodel.GoTypeResolver) which maps the request's SQL types, and says
// which mappings an override chose when it can.
// Takes goTypeOverride (*gomodel.GoType) which is the column's or parameter's own Go type
// override, or nil.
// Takes sqlType (sqlmodel.SQLType) which is its SQL type.
//
// Returns bool which is true when an override chose its Go type.
func OverrideChosen(resolver gomodel.GoTypeResolver, goTypeOverride *gomodel.GoType, sqlType sqlmodel.SQLType) bool {
	if goTypeOverride != nil {
		return true
	}
	coverage, covers := resolver.(overrideCoverage)
	return covers && coverage.OverridesWithin(sqlType)
}

// ChosenGoType returns the Go type a column or a parameter is written as. That is its own
// Go type override, a pointer to it when nullable, or the type the request's table maps
// its SQL type to.
//
// Takes resolver (gomodel.GoTypeResolver) which maps the request's SQL types.
// Takes goTypeOverride (*gomodel.GoType) which is its own Go type override, or nil.
// Takes sqlType (sqlmodel.SQLType) which is its SQL type.
// Takes nullable (bool) which reports that it can be NULL.
//
// Returns gomodel.GoType which is the Go type.
func ChosenGoType(resolver gomodel.GoTypeResolver, goTypeOverride *gomodel.GoType, sqlType sqlmodel.SQLType, nullable bool) gomodel.GoType {
	if override := goast.NullableOverride(goTypeOverride, sqlType, nullable); override != nil {
		return *override
	}
	return goast.ResolveGoType(sqlType, nullable, resolver)
}

// primitiveKinds maps Go scalar type spellings, including byte and rune, to their runtime
// kinds. Kind.String supplies the canonical numeric names.
var primitiveKinds = func() map[string]reflect.Kind {
	kinds := map[string]reflect.Kind{"byte": reflect.Uint8, "rune": reflect.Int32, reflect.String.String(): reflect.String}
	for kind := reflect.Bool; kind <= reflect.Complex128; kind++ {
		kinds[kind.String()] = kind
	}
	return kinds
}()

// BuiltinKind returns the kind of a canonical, unwrapped builtin destination. Aliases,
// named types, pointers, slices and composites have distinct binding rules.
//
// Takes goType (gomodel.GoType) which is the destination type to classify.
//
// Returns reflect.Kind which is reflect.Invalid unless goType names a builtin.
func BuiltinKind(goType gomodel.GoType) reflect.Kind {
	if goType.Package != "" || goType.Composite != nil {
		return reflect.Invalid
	}
	kind := primitiveKinds[goType.Name]
	if kind.String() == goType.Name {
		return kind
	}
	return reflect.Invalid
}

// PredeclaredGoType reports whether a Go type is one of Go's predeclared types, such as
// string, int32 or bool, or a pointer to or a slice of one, such as []byte. That is a
// type database/sql converts every driver value of a basic kind into itself.
//
// Takes goType (gomodel.GoType) which is the Go type.
//
// Returns bool which is true for a predeclared type.
func PredeclaredGoType(goType gomodel.GoType) bool {
	if goType.Package != "" || goType.Composite != nil {
		return false
	}
	name := strings.TrimLeft(goType.Name, "*")
	for strings.HasPrefix(name, "[]") {
		name = strings.TrimLeft(strings.TrimPrefix(name, "[]"), "*")
	}
	return primitiveKinds[name] != reflect.Invalid || name == "any" || name == "error" || name == "comparable"
}

// EncodesJSONDocument reports whether a JSON parameter with an overridden Go type must be
// encoded as document text for binding. Go string and []byte values, pointers to them and
// slice parameters are excluded.
//
// Takes resolver (gomodel.GoTypeResolver) which maps the request's SQL types, and says
// which mappings an override chose when it can.
// Takes parameter (*sqlmodel.QueryParameter) which is the parameter.
//
// Returns bool which is true when the parameter is bound as its document.
func EncodesJSONDocument(resolver gomodel.GoTypeResolver, parameter *sqlmodel.QueryParameter) bool {
	if parameter.IsSlice || parameter.SQLType.Category != sqlmodel.TypeCategoryJSON ||
		!OverrideChosen(resolver, gomodel.ParameterOverride(resolver, parameter), parameter.SQLType) {
		return false
	}
	return !HoldsTextOrBytes(ChosenGoType(resolver, gomodel.ParameterOverride(resolver, parameter), parameter.SQLType, parameter.Nullable))
}

// HoldsTextOrBytes reports whether a Go type is Go's own string or bytes, or a pointer to
// either, which hold a JSON document's text as it is.
//
// Takes goType (gomodel.GoType) which is the Go type.
//
// Returns bool which is true for string, []byte and pointers to them.
func HoldsTextOrBytes(goType gomodel.GoType) bool {
	return HoldsBytes(goType) ||
		goType.Package == "" && goType.Composite == nil && (goType.Name == "string" || goType.Name == "*string")
}

// StandardNull reads the type that database/sql's own sql.Null[T] holds.
//
// Takes goType (gomodel.GoType) which is the Go type.
//
// Returns gomodel.GoType which is T.
// Returns bool which is false for any other type.
func StandardNull(goType gomodel.GoType) (gomodel.GoType, bool) {
	instance := goType.Composite
	if goType.Name != "" || instance == nil || instance.Kind != gomodel.GoCompositeInstance || instance.Value == nil ||
		len(instance.Arguments) != 1 || instance.Value.Package != "database/sql" || instance.Value.Name != gomodel.NullTypeName {
		return gomodel.GoType{}, false
	}
	return instance.Arguments[0], true
}

// HoldsBytes reports whether a Go type is Go's own byte slice or a pointer to one.
//
// Takes goType (gomodel.GoType) which is the Go type.
//
// Returns bool which is true for []byte, []uint8 and pointers to them.
func HoldsBytes(goType gomodel.GoType) bool {
	if goType.Package != "" || goType.Composite != nil {
		return false
	}
	name := strings.TrimPrefix(goType.Name, "*")
	return name == "[]byte" || name == "[]uint8"
}
