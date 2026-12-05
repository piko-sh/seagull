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

	"seagull.sh/seagull/internal/emit/internal/chvalues"
	"seagull.sh/seagull/internal/gogen"
	"seagull.sh/seagull/internal/gogen/helpers"
	"seagull.sh/seagull/internal/sqlmodel"
)

// rules returns the driver's binding table, in precedence order.
//
// A driver that binds named values and a dialect that binds by name hand every value over
// as clickhouse-go's named value, and a runtime builder's positional values keep a
// float's bits and a nullable pointer's NULL. Otherwise a value the driver would bind
// wrongly is wrapped in the envelope that binds it as database/sql would. Such values are
// a wide unsigned integer as exact text, a decimal held by a pointer through its
// driver.Valuer, a JSON parameter whose Go type an override chose as its document, a
// binary one as the bytes it marshals itself to, a JSON value through its driver.Valuer,
// an overridden text value as text, a list the driver cannot build through list
// inference, and a MAP, STRUCT or defined type through the driver-composite conversion.
// An expanded slice's elements keep a NULL byte slice, overridden text and a wide
// unsigned integer.
//
// Returns gogen.BindRules which holds the table.
func (s *sqlDriver) rules() gogen.BindRules {
	var rules gogen.BindRules
	if s.profile.scalarBinds != nil {
		rules = s.profile.scalarBinds(s.types)
	}
	if s.profile.module == driverDuckDB {
		rules = append(rules, s.duckDBFloat32Rule(gogen.BindValue|gogen.BindPositional), s.duckDBFloat32Rule(gogen.BindElement))
	}
	named := bindsNamedValues(s.profile, s.dialect.Placeholders)
	if named {
		rules = append(rules, chvalues.NamedRule(s.vocabulary, s.types, s.dialect.Placeholders, s.structs))
	}
	rules = append(rules, s.rule(suffixDriverUnsigned, gogen.BindValue|gogen.BindPositional|gogen.BindElement, func(parameter *sqlmodel.QueryParameter) bool {
		return bindsAsUnsigned(s.profile, parameter)
	}))
	if named {
		rules = append(rules, chvalues.PositionalRules(s.vocabulary, s.types)...)
	}
	return append(rules,
		s.rule(suffixDriverDecimal, gogen.BindValue, func(parameter *sqlmodel.QueryParameter) bool {
			return bindsAsDriverDecimal(s.profile, parameter, s.types)
		}),
		s.rule(suffixDriverJSON, gogen.BindValue, func(parameter *sqlmodel.QueryParameter) bool {
			return bindsAsJSONDocument(parameter, s.types)
		}),
		s.rule(suffixDriverBinary, gogen.BindValue|gogen.BindElement, func(parameter *sqlmodel.QueryParameter) bool {
			return bindsAsDriverBinary(s.profile, parameter, s.types)
		}),
		s.rule(suffixDriverValue, gogen.BindValue, func(parameter *sqlmodel.QueryParameter) bool {
			return bindsThroughValuer(s.profile, parameter)
		}),
		s.rule(suffixDriverText, gogen.BindValue, func(parameter *sqlmodel.QueryParameter) bool {
			return bindsAsDriverText(s.profile, parameter, s.types)
		}),
		s.rule(suffixDriverText, gogen.BindElement, func(parameter *sqlmodel.QueryParameter) bool {
			return overrideBindsAsText(s.profile, parameter, s.types)
		}),
		s.call(suffixDriverInferredList, func(parameter *sqlmodel.QueryParameter) bool {
			return bindsAsInferredList(s.profile, parameter)
		}),
		s.call(suffixDriverComposite, func(parameter *sqlmodel.QueryParameter) bool {
			return bindsAsDriverComposite(s.profile, parameter, s.types)
		}),
	)
}

// parameterWrap returns the SQL wrap of the driver's parameters. A driver that binds
// named values sends a float as its bits, which the SQL around its placeholder rebuilds.
//
// Returns *gogen.ParameterWrapRule which is the wrap, or nil when the driver wraps none.
func (s *sqlDriver) parameterWrap() *gogen.ParameterWrapRule {
	if !bindsNamedValues(s.profile, s.dialect.Placeholders) {
		return nil
	}
	return chvalues.FloatWrap(s.floats)
}

// rule returns a rule whose envelope is one of the generated wrapper types, written as
// `sglDriverText{value: access}`.
//
// Takes suffix (string) which is the wrapper's helper-prefix suffix.
// Takes sites (gogen.BindSite) which lists the sites the rule serves.
// Takes applies (func(*sqlmodel.QueryParameter) bool) which reports the parameters it
// binds.
//
// Returns gogen.BindRule which is the rule.
func (s *sqlDriver) rule(suffix string, sites gogen.BindSite, applies func(*sqlmodel.QueryParameter) bool) gogen.BindRule {
	return gogen.BindRule{
		Name:    suffix,
		Sites:   sites,
		Applies: applies,
		Wrap: func(access ast.Expr, _ *sqlmodel.QueryParameter, _ gogen.BindTarget) ast.Expr {
			return wrappedAccess(s.vocabulary, suffix, access)
		},
	}
}

// call returns a value-site rule whose envelope is a call of a generated conversion,
// written as `sglDriverComposite(access)`.
//
// Takes suffix (string) which is the conversion's helper-prefix suffix.
// Takes applies (func(*sqlmodel.QueryParameter) bool) which reports the parameters it
// binds.
//
// Returns gogen.BindRule which is the rule.
func (s *sqlDriver) call(suffix string, applies func(*sqlmodel.QueryParameter) bool) gogen.BindRule {
	return gogen.BindRule{
		Name:    suffix,
		Sites:   gogen.BindValue,
		Applies: applies,
		Wrap: func(access ast.Expr, parameter *sqlmodel.QueryParameter, target gogen.BindTarget) ast.Expr {
			if converted := s.duckDBBound(access, parameter, target, suffix); converted != nil {
				return converted
			}
			return calledAccess(s.vocabulary, suffix, access)
		},
	}
}

// bindingWrappers says which generated wrappers and conversions the package's bindings
// call, from the queries' planned bindings and the helpers a runtime builder's arguments
// pass through.
//
// Takes plan (*gogen.PackagePlan) which holds the selected driver envelopes.
//
// Returns helpers.DriverValues which says which wrappers driver_values.go holds.
// Returns driverComposites which says which conversions driver_composites.go binds with.
func (s *sqlDriver) bindingWrappers(plan *gogen.PackagePlan) (helpers.DriverValues, driverComposites) {
	runtime := false
	for _, query := range plan.Request.Queries {
		runtime = runtime || query.DynamicRuntime
	}
	uses := plan.UsesBinding
	wrappers := helpers.DriverValues{
		Float32:      nil,
		NativeBinary: false,
		Values:       uses(suffixDriverValue),
		Text:         uses(suffixDriverText),
		Documents:    uses(suffixDriverJSON),
		Binary:       uses(suffixDriverBinary) || runtime && s.profile.bindsNilSlicesAsEmpty,
		Decimals:     uses(suffixDriverDecimal),
		Unsigned:     uses(suffixDriverUnsigned) || runtime && s.profile.bindsUnsignedAsText,
	}
	if uses(suffixDuckDBFloat32) {
		wrappers.Float32 = &helpers.Float32Binding{
			Scalar: suffixDuckDBFloat32, Nullable: suffixDuckDBNullFloat32, Bind: "DuckDBBindFloat32",
			Constructor: helpers.Code{Text: "duckdb.Typed", Imports: []string{duckDBModule}},
			SQLType:     helpers.Code{Text: "duckdb.TYPE_FLOAT", Imports: []string{duckDBModule}},
		}
	}
	lists := uses(suffixDriverInferredList)
	composites := driverComposites{
		binds:             lists || uses(suffixDriverComposite),
		lists:             lists,
		scans:             false,
		overrides:         false,
		documentOverrides: false,
		ownTypes:          len(s.profile.readsConverted) > 0,
		documents:         false,
	}
	return wrappers, composites
}
