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
	"slices"
	"strings"

	"piko.sh/goastutil"

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/emit/emitkit"
	"seagull.sh/seagull/internal/gogen/goast"
	"seagull.sh/seagull/internal/gomodel"
	"seagull.sh/seagull/internal/sqlmodel"
)

const (
	// BindValue binds a value in the query's execution form, such as a method's argument or
	// a value a batch row writes.
	BindValue BindSite = 1 << iota

	// BindPositional binds a runtime builder's value in the positional form a dialect
	// binding by name takes.
	BindPositional

	// BindElement binds one element of a slice parameter expanded into placeholders.
	BindElement

	// BindCopy binds a value a copy protocol streams. Its envelope is chosen as for
	// BindValue, and an enum it holds is handed over as it is, as copyfrom methods always
	// have.
	BindCopy
)

// SuffixBulkColumn names the helper that boxes a column of concrete arguments.
const SuffixBulkColumn = "BulkColumn"

// SuffixBulkPair names the helper that boxes two prepared statement arguments together.
const SuffixBulkPair = "BulkPair"

// SuffixBulkIntegerText names the prepared binder for an integer and a string.
const SuffixBulkIntegerText = "BulkIntegerText"

// SuffixBulkBindPage names the prepared binder for a contiguous int64 page.
const SuffixBulkBindPage = "BulkBindPage"

// BindSite says where the generated code binds a value.
type BindSite uint8

// BindTarget is what a rule's wrap needs besides the value.
type BindTarget struct {
	// Tables owns the lookup table positions used by this file.
	Tables *TableReferences

	// Imports collects the imports the binding needs.
	Imports *goast.ImportTracker

	// Name is the name a named form binds the value under, such as a batch row's numbered
	// name, or nil for the parameter's own bound name.
	Name ast.Expr
}

// BindRule is one row of a driver's binding table, which names the sites it serves, the
// parameters it applies to and the envelope it wraps their value in.
type BindRule struct {
	// Applies reports whether the rule binds a parameter.
	Applies func(parameter *sqlmodel.QueryParameter) bool

	// Wrap writes the envelope around the expression that reads the value. A nil function
	// denotes a builtin type conversion to Name.
	Wrap func(access ast.Expr, parameter *sqlmodel.QueryParameter, target BindTarget) ast.Expr

	// Name names the envelope, so a package can tell which helpers its bindings call.
	Name string

	// Sites lists the sites the rule serves.
	Sites BindSite
}

// ParameterWrapRule is the SQL a driver writes around the placeholders of some
// parameters, such as the cast that rebuilds a float it binds as its bits. The renderer
// applies it when it writes the query, as it applies a column's wrap.
type ParameterWrapRule struct {
	// Applies reports whether the rule wraps a parameter of a query.
	Applies func(query *sqlmodel.AnalysedQuery, parameter *sqlmodel.QueryParameter) bool

	// Wrap returns what is written around a placeholder of the parameter, given the type the
	// template writes in it.
	Wrap func(parameter *sqlmodel.QueryParameter, typeText string) emitkit.ParameterWrap
}

// BindRules is a driver's binding table. The first rule that serves a site and applies to
// a parameter wins, so the order of the rules is their precedence.
type BindRules []BindRule

// ParameterBinding is how the generated code binds one parameter at one site, planned
// once from the driver's rules and written by Query.Bind.
type ParameterBinding struct {
	// Parameter is the parameter.
	Parameter *sqlmodel.QueryParameter

	// Envelope is the rule whose envelope wraps the value, or nil when the driver binds it
	// as it is.
	Envelope *BindRule

	// Site is where the value is bound.
	Site BindSite

	// ArrayText binds a slice as one parameter holding an array's text form, through
	// sglArrayLiteral, in place of anything else.
	ArrayText bool

	// JSONList binds a slice as one JSON array for the dialect's list subquery.
	JSONList bool

	// NonNil binds a nil slice written to a column refusing NULL as an empty one, through
	// sglNonNil, for a driver that sends a nil slice as NULL.
	NonNil bool

	// Enums converts an enum the value holds to Go's own strings first, as the driver's
	// EnumStrings says.
	Enums bool
}

// Choose returns the rule that binds a parameter at a site.
//
// Takes site (BindSite) which is where the value is bound.
// Takes parameter (*sqlmodel.QueryParameter) which is the parameter.
//
// Returns *BindRule which is the first rule serving the site that applies, or nil when
// the parameter binds as it is.
func (rules BindRules) Choose(site BindSite, parameter *sqlmodel.QueryParameter) *BindRule {
	if site == BindCopy {
		site = BindValue
	}
	for index := range rules {
		if rules[index].Sites&site != 0 && rules[index].Applies(parameter) {
			return &rules[index]
		}
	}
	return nil
}

// Plain reports whether a binding hands the value over as it is.
//
// Returns bool which is true when nothing wraps or converts the value.
func (b ParameterBinding) Plain() bool {
	return b.Envelope == nil && !b.ArrayText && !b.JSONList && !b.NonNil && !b.Enums
}

// ScalarCast returns the builtin type conversion that alone binds this value. A callback
// represents a driver envelope and keeps its original evaluation order.
//
// Returns string which names the scalar conversion, or is empty for other bindings.
func (b ParameterBinding) ScalarCast() string {
	if b.Envelope == nil || b.Envelope.Wrap != nil {
		return ""
	}
	value := b
	value.Envelope = nil
	if !value.Plain() {
		return ""
	}
	return b.Envelope.Name
}

// bindKey identifies one occurrence's binding rules independent of its file.
type bindKey struct {
	// parameter identifies the parameter being bound.
	parameter *sqlmodel.QueryParameter

	// site identifies the binding site.
	site BindSite
}

// planBindings selects the conversion for each parameter and binding site once, before
// any query file asks for an expression. Copy uses the value envelope and keeps enums.
//
// Takes used (map[string]bool) which records the argument envelopes used by the query.
//
// Returns map[bindKey]ParameterBinding which maps parameters and binding sites to their
// bindings.
func (q *Query) planBindings(used map[string]bool) map[bindKey]ParameterBinding {
	sites := [...]BindSite{BindValue, BindPositional, BindElement, BindCopy}
	bindings := make(map[bindKey]ParameterBinding, len(q.Analysed.Parameters)*len(sites))
	for i := range q.Analysed.Parameters {
		parameter := &q.Analysed.Parameters[i]
		for _, site := range sites {
			binding := q.classifyBinding(parameter, site)
			bindings[bindKey{parameter: parameter, site: site}] = binding
			if binding.Envelope != nil && site != BindCopy && (site != BindElement || parameter.IsSlice) {
				used[binding.Envelope.Name] = true
			}
		}
	}
	return bindings
}

// Binding plans how the query binds one of its parameters at a site.
//
// Takes parameter (*sqlmodel.QueryParameter) which is one of the query's parameters.
// Takes site (BindSite) which is where the value is bound.
//
// Returns ParameterBinding which says how the value is bound.
func (q *Query) Binding(parameter *sqlmodel.QueryParameter, site BindSite) ParameterBinding {
	return q.bindings[bindKey{parameter: parameter, site: site}]
}

// classifyBinding applies the selected driver's rules to one binding position.
//
// Takes parameter (*sqlmodel.QueryParameter) which is the analysed value.
// Takes site (BindSite) which selects the value, positional, element or copy form.
//
// Returns ParameterBinding which describes its conversions.
func (q *Query) classifyBinding(parameter *sqlmodel.QueryParameter, site BindSite) ParameterBinding {
	driver := q.binder.driver
	binding := ParameterBinding{
		Parameter: parameter,
		Envelope:  driver.Binds.Choose(site, parameter),
		Site:      site,
		ArrayText: false,
		JSONList:  false,
		NonNil:    false,
		Enums:     false,
	}
	switch site {
	case BindElement:
		binding.Enums = driver.Enums.converts(parameter, false, q.Types)
	case BindValue, BindPositional:
		binding.NonNil = sendsNonNil(&driver.Connection, parameter, q.Types)
		binding.Enums = driver.Enums.converts(parameter, parameter.IsSlice, q.Types)
	default:
		binding.NonNil = sendsNonNil(&driver.Connection, parameter, q.Types)
	}
	return binding
}

// ArgumentBinding selects the binding for one rendered query argument.
//
// Array placeholders use array text when the driver otherwise expands lists. Positional
// SQL uses the positional binding.
//
// Takes rendered (*emitkit.Rendered) which is the rendering, either the query's own, or
// one of its runtime forms.
// Takes argument (int) which is the index into rendered.Arguments.
//
// Returns ParameterBinding which says how the argument is bound.
func (q *Query) ArgumentBinding(rendered *emitkit.Rendered, argument int) ParameterBinding {
	index := rendered.Arguments[argument].Parameter
	site := BindValue
	if !q.binder.inExecutionForm(q) {
		site = BindPositional
	}
	binding := q.Binding(&q.Analysed.Parameters[index], site)
	if q.Renderer != nil && q.binder.driver.Lists == emitkit.ListExpand && q.Renderer.ListMode != emitkit.ListExpand &&
		slices.ContainsFunc(rendered.Marks.Lists, func(mark emitkit.ListMark) bool { return mark.Parameter == index }) {
		binding.ArrayText = q.Renderer.ListMode == emitkit.ListArray
		binding.JSONList = q.Renderer.ListMode == emitkit.ListJSON
	}
	return binding
}

// Bind writes the expression that binds a value as a binding says.
//
// Takes binding (ParameterBinding) which says how the value is bound.
// Takes access (ast.Expr) which reads the value.
// Takes name (ast.Expr) which is the name a named form binds the value under, or nil for
// the parameter's own.
//
// Returns ast.Expr which binds the value.
func (q *Query) Bind(binding ParameterBinding, access ast.Expr, name ast.Expr) ast.Expr {
	vocabulary := q.binder.vocabulary
	if binding.JSONList {
		return goastutil.CallExpr(goastutil.CachedIdent(vocabulary.Helper(SuffixJSONList)), access)
	}
	if binding.ArrayText {
		return goastutil.CallExpr(goastutil.CachedIdent(vocabulary.Helper(SuffixArrayLiteral)), access)
	}
	if binding.NonNil {
		access = goastutil.CallExpr(goastutil.CachedIdent(vocabulary.Helper(SuffixNonNil)), access)
	}
	if binding.Enums {
		enums := q.binder.driver.Enums
		if binding.Site == BindElement {
			access = enums.BoundElement(access, binding.Parameter, q.Types, vocabulary)
		} else {
			access = enums.Bound(access, q.Analysed, binding.Parameter, q.Types, vocabulary)
		}
	}
	if binding.Envelope == nil {
		return access
	}
	if binding.Envelope.Wrap == nil {
		return goastutil.CallExpr(goastutil.CachedIdent(binding.Envelope.Name), access)
	}
	return binding.Envelope.Wrap(access, binding.Parameter, BindTarget{Imports: q.Imports, Name: name, Tables: q.Tables})
}

// queryBinder is what a query needs of its emission to plan and write its bindings.
type queryBinder struct {
	// driver is the driver the package is generated for.
	driver *Driver

	// execution is the placeholder form the dialect executes in.
	execution dialect.PlaceholderSigil

	// vocabulary names the package's generated helpers.
	vocabulary Vocabulary
}

// inExecutionForm reports whether a query is rendered in the dialect's execution form.
//
// Takes query (*Query) which is the query.
//
// Returns bool which is true when its renderer writes the execution form, or it has no
// renderer.
func (b *queryBinder) inExecutionForm(query *Query) bool {
	return query.Renderer == nil || query.Renderer.Form == b.execution
}

// sendsNonNil reports whether a parameter's nil slice is bound as an empty one, which
// holds for a slice, []byte included, written to a column refusing NULL, for a driver
// that sends a nil slice as NULL.
//
// Takes connection (*Connection) which says whether the driver sends a nil slice as NULL.
// Takes parameter (*sqlmodel.QueryParameter) which is the parameter.
// Takes resolver (gomodel.GoTypeResolver) which maps the request's SQL types.
//
// Returns bool which is true when the value passes through sglNonNil.
func sendsNonNil(connection *Connection, parameter *sqlmodel.QueryParameter, resolver gomodel.GoTypeResolver) bool {
	if !connection.NilSlicesAsNull || !assignsRequiredValue(parameter) || parameter.IsPaginationBound() {
		return false
	}
	return strings.HasPrefix(goast.ResolveGoType(parameter.SQLType, false, resolver).Name, sliceTypePrefix)
}

// assignsRequiredValue reports whether a parameter is a single value the query writes
// into a column, as given, with no NULL it may stand for. A list, an optional value, a
// nullable one and a type a go_type override names are not.
//
// Takes parameter (*sqlmodel.QueryParameter) which is the parameter.
//
// Returns bool which is true for such a parameter.
func assignsRequiredValue(parameter *sqlmodel.QueryParameter) bool {
	if parameter.Nullable || parameter.IsSlice || parameter.IsOptional || parameter.Declaration != nil {
		return false
	}
	return parameter.Context == sqlmodel.ParameterContextAssignment
}
