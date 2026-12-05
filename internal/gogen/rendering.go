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
	"errors"
	"fmt"
	"go/ast"
	"slices"
	"strings"

	"piko.sh/goastutil"

	"seagull.sh/seagull/internal/bindorder"
	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/emit"
	"seagull.sh/seagull/internal/emit/emitkit"
	"seagull.sh/seagull/internal/gogen/goast"
	"seagull.sh/seagull/internal/gomodel"
	"seagull.sh/seagull/internal/sqlmodel"
)

const (
	// queryErrorFormat adds the query name while preserving its cause.
	queryErrorFormat = "query %q: %w"

	// textCastOpen opens the cast that reads a column as the dialect's text type.
	textCastOpen = "CAST("

	// textCastMiddle separates the cast column from the text type.
	textCastMiddle = " AS "

	// textCastClose closes the cast.
	textCastClose = ")"

	// jsonCallClose closes the call of the dialect's to-JSON function.
	jsonCallClose = ")"

	// sliceTypePrefix starts the name of a Go slice type.
	sliceTypePrefix = "[]"

	// pointerTypePrefix starts the name of a Go pointer type.
	pointerTypePrefix = "*"

	// placeholderQualifier stands for a column's table in a suggestion when the column has
	// no single source table.
	placeholderQualifier = "its_table"
)

var (
	// errUnnamedQuery reports a query the package's naming plan holds no names for.
	errUnnamedQuery = errors.New("the naming plan holds no names for the query")

	// errNoTemplate reports a query without an SQL template to generate from.
	errNoTemplate = errors.New("the query has no SQL template")

	// arrayTextElements lists the Go types of the slices the array scanner reads an array's
	// text form into.
	arrayTextElements = map[sqlmodel.SQLTypeCategory][]string{
		sqlmodel.TypeCategoryText:    {"string"},
		sqlmodel.TypeCategoryUUID:    {"string"},
		sqlmodel.TypeCategoryInteger: {"int64", "int32", "int16", "int"},
		sqlmodel.TypeCategoryFloat:   {"float64", "float32"},
		sqlmodel.TypeCategoryBoolean: {"bool"},
	}

	// arrayLiteralElements lists the Go types of the elements of a slice the generated
	// sglArrayLiteral writes as an array's text form, by the SQL type category of the
	// elements.
	arrayLiteralElements = map[sqlmodel.SQLTypeCategory][]string{
		sqlmodel.TypeCategoryText:    {"string"},
		sqlmodel.TypeCategoryUUID:    {"string"},
		sqlmodel.TypeCategoryInteger: {"int64", "int32", "int16", "int"},
		sqlmodel.TypeCategoryBoolean: {"bool"},
	}
)

// RewriteConflict describes a result column whose use by the query would change if the
// select list converted it to text or JSON.
type RewriteConflict struct {
	// Reason says how the query uses the column.
	Reason string

	// Suggestion says how to write the query so the column keeps its meaning.
	Suggestion string
}

// Query prepares a query's names, renderer and SQL for the driver's builders, including
// count SQL when supported. When query-name lookup needs to distinguish identical SQL, a
// comment identifies the query.
//
// Takes analysed (*sqlmodel.AnalysedQuery) which is one of the request's queries.
// Takes imports (*goast.ImportTracker) which collects the imports of the file the query
// is written to.
//
// Returns *Query which holds the query, its names and its rendered SQL.
// Returns error when the plan holds no names for the query, the query has no template, or
// a template does not render.
func (e *PackagePlan) Query(analysed *sqlmodel.AnalysedQuery, imports *goast.ImportTracker) (*Query, error) {
	planned, ok := e.queries[analysed]
	if !ok {
		return nil, fmt.Errorf(queryErrorFormat, analysed.Name, errUnnamedQuery)
	}
	query := *planned
	renderer := *planned.Renderer
	query.Renderer = &renderer
	query.Imports = imports
	query.Tables = &TableReferences{}
	return &query, nil
}

// Renderer returns how a query's SQL is written for the driver.
//
// The placeholder form is the one the query executes in, bindorder.ExecutionForm. Slice
// lists are written in the driver's list mode, with two exceptions the data decides. A
// driver binding slices as arrays expands them when the dialect has no array form, and a
// list in a form that binds by name, which cannot be spliced per element, is bound as
// written. A sortable query leaves out its base ORDER BY, which the generated code
// replaces, and the columns the driver's Capabilities.Reading reads through a wrap are
// wrapped. They are wrapped in the dialect's to-JSON function for a column read as JSON
// whose Go type is the default slice, map or struct, and in a cast to the dialect's text
// type for one read as text, unless the column has a Go type of its own or the query's
// own clauses use it in a way the wrap would change, as Rewrite decides. A column of an
// embed is wrapped like any other. A star is expanded into its columns unless the
// request's style keeps stars.
//
// Takes query (*sqlmodel.AnalysedQuery) which is the query.
//
// Returns *emitkit.Renderer which writes the query's templates.
func (e *PackagePlan) Renderer(query *sqlmodel.AnalysedQuery) *emitkit.Renderer {
	info := e.Dialect()
	form := bindorder.ExecutionForm(info, query)
	renderer := &emitkit.Renderer{
		WrapColumn:   nil,
		NativeJSON:   e.Driver.Capabilities.NativeJSONSettings,
		Query:        query,
		Quote:        info.IdentifierQuote,
		Lists:        info.Lists,
		Form:         form,
		Placeholders: info.Placeholders,
		Omit:         0,
		ListMode:     e.listMode(query, form),
		Prefix:       "",
		KeepStars:    e.Request.Style.KeepStars,
	}
	if query.IsDynamic && sortableParameter(query) != nil {
		renderer.Omit = emitkit.NewSegmentSet(sqlmodel.SegmentOrderBy)
	}

	if e.Driver.Capabilities.Reading != nil {
		grouped := e.usesGroupedProjection(query)
		rewrites := make([]ColumnRewrite, len(query.OutputColumns))
		for i := range rewrites {
			rewrites[i] = e.rewrite(query, i, grouped)
		}
		renderer.WrapColumn = func(column int) (emitkit.ColumnWrap, bool) {
			rewrite := rewrites[column]
			return rewrite.Wrap, rewrite.Wraps
		}
	}
	return renderer
}

// BindForm returns the numbered or anonymous form the generated code writes the
// placeholders it adds at run time in, for a slice's elements and a runtime builder's
// predicates and pagination. It is the dialect's Execution form, or its positional form
// when Execution binds by name.
//
// Returns dialect.PlaceholderSigil which is the form.
func (e *PackagePlan) BindForm() dialect.PlaceholderSigil {
	placeholders := &e.Dialect().Placeholders
	if placeholders.BindsByName() {
		return placeholders.PositionalForm()
	}
	return placeholders.Execution
}

// needsJSONWrap reports whether a column requires the dialect's JSON conversion.
//
// It reports whether the driver reads an output column through the dialect's to-JSON
// function, as for a column the driver reads as JSON whose Go type is the default slice,
// map or struct, or an array whose Go override is a slice. Generation fails for such a
// column the query's template cannot wrap.
//
// Takes column (*sqlmodel.OutputColumn) which is the output column.
//
// Returns bool which is true when the column must be wrapped to be read.
func (e *PackagePlan) needsJSONWrap(column *sqlmodel.OutputColumn) bool {
	wrap, wraps := e.columnWrap(column)
	return wraps && wrap.Kind == emitkit.ColumnWrapJSON
}

// readsConverted reports whether an output column uses the driver's converting scan
// adapter.
//
// Column-specific Go overrides are excluded. Adapted reading accepts any other Go type,
// but ordinary converted reading needs a supported slice, map or struct.
//
// Takes column (*sqlmodel.OutputColumn) which is the output column.
//
// Returns bool which is true when the column is read through the adapter.
func (e *PackagePlan) readsConverted(column *sqlmodel.OutputColumn) bool {
	if !e.converts(column) {
		return false
	}
	switch e.Reading(column.SQLType) {
	case ColumnReadConverted:
		return usesDefaultComposite(e.Request, column)
	case ColumnReadAdapted:
		return true
	default:
		return false
	}
}

// convertsColumn reports columns read through conversion instead of a SQL text cast.
//
// Takes column (*sqlmodel.OutputColumn) which is the output column.
// Takes wrapped (bool) which reports that the query's SQL wraps the column.
//
// Returns bool which is true when the column is read through the adapter.
func (e *PackagePlan) convertsColumn(column *sqlmodel.OutputColumn, wrapped bool) bool {
	if e.readsConverted(column) {
		return true
	}
	return !wrapped && e.converts(column) && e.Reading(column.SQLType) == ColumnReadAsText
}

// ConvertsAnyColumn reports whether the generated code reads any output column of the
// package's queries through the driver's converting scan adapter or into a raw local it
// converts after the scan, so the package needs the helper that converts.
//
// Returns bool which is true when some column is read so.
// Returns error when a query cannot be rendered.
func (e *PackagePlan) ConvertsAnyColumn() (bool, error) {
	capabilities := &e.Driver.Capabilities
	if capabilities.ConvertingScan == nil && capabilities.Raw == nil {
		return false, nil
	}
	return e.ReadsAny(ReadRaw, ReadConverting)
}

// ReadsAny reports whether the generated code reads any output column of the package's
// queries in one of some kinds.
//
// Takes kinds (...ReadKind) which are the kinds.
//
// Returns bool which is true when some column is read so.
// Returns error when a query cannot be rendered.
func (e *PackagePlan) ReadsAny(kinds ...ReadKind) (bool, error) {
	for _, analysed := range e.Request.Queries {
		reads, err := e.ColumnReads(analysed)
		if err != nil {
			return false, err
		}
		for index := range reads {
			if slices.Contains(kinds, reads[index].Kind) {
				return true, nil
			}
		}
	}
	return false, nil
}

// readsRaw reports columns scanned into driver-native locals and converted afterwards.
//
// It requires Capabilities.Raw and excludes overridden columns.
//
// Takes column (*sqlmodel.OutputColumn) which is the output column.
//
// Returns bool which is true when the column is read through a raw local.
func (e *PackagePlan) readsRaw(column *sqlmodel.OutputColumn) bool {
	if column.Declaration != nil {
		return false
	}
	if e.Driver.Capabilities.Raw == nil {
		return false
	}
	return e.Reading(column.SQLType) == ColumnReadRaw && usesDefaultComposite(e.Request, column)
}

// RawType returns the Go type of the raw local a column read as ReadRaw is scanned into.
//
// Takes sqlType (sqlmodel.SQLType) which is the column's SQL type.
//
// Returns gomodel.GoType which is the raw local's Go type, or any when the driver has no
// raw converter.
func (e *PackagePlan) RawType(sqlType sqlmodel.SQLType) gomodel.GoType {
	raw := e.Driver.Capabilities.Raw
	if raw == nil {
		return gomodel.GoType{Composite: nil, Package: "", Name: goast.IdentAny}
	}
	return raw.Type(sqlType)
}

// ConvertRaw returns the call that converts a raw local into a destination after the
// scan, returning an error when it cannot.
//
// Takes destination (ast.Expr) which is the address the column is read into.
// Takes raw (ast.Expr) which reads the raw local.
//
// Returns ast.Expr which is the call, or nil when the driver has no raw converter.
func (e *PackagePlan) ConvertRaw(destination ast.Expr, raw ast.Expr) ast.Expr {
	reading := e.Driver.Capabilities.Raw
	if reading == nil {
		return nil
	}
	return goastutil.CallExpr(goastutil.CachedIdent(reading.Converter), destination, raw)
}

// ScanAdapter renders a scan destination for the concrete output type in one query file.
type ScanAdapter func(ast.Expr, gomodel.GoType, *goast.ImportTracker) ast.Expr

// NamedScan uses a single generic adapter for all converted destinations.
//
// Takes name (string) which names the generated scan helper.
//
// Returns ScanAdapter which calls the named scan helper.
func NamedScan(name string) ScanAdapter {
	return func(destination ast.Expr, _ gomodel.GoType, _ *goast.ImportTracker) ast.Expr {
		return goastutil.CallExpr(goastutil.CachedIdent(name), destination)
	}
}

// ConvertingScan constructs the scan argument from its concrete Go destination.
//
// Takes destination (ast.Expr) which addresses the scan destination.
// Takes target (gomodel.GoType) which describes the Go type to convert.
// Takes imports (*goast.ImportTracker) which records referenced Go packages.
//
// Returns ast.Expr which builds the converting scan destination.
func (e *PackagePlan) ConvertingScan(destination ast.Expr, target gomodel.GoType, imports *goast.ImportTracker) ast.Expr {
	if adapter := e.Driver.Capabilities.ConvertingScan; adapter != nil {
		return adapter(destination, target, imports)
	}
	return destination
}

// planQuery builds a query's driver-specific SQL and read operations from the package's
// named analysis and Go mappings.
//
// Takes analysed (*sqlmodel.AnalysedQuery) which holds the source SQL and operand types.
//
// Returns *Query which owns the execution metadata shared by its files.
// Returns error when a query is unnamed or its SQL cannot be rendered.
func (e *PackagePlan) planQuery(analysed *sqlmodel.AnalysedQuery) (*Query, error) {
	naming := e.Naming(analysed)
	if naming == nil {
		return nil, fmt.Errorf(queryErrorFormat, analysed.Name, errUnnamedQuery)
	}
	if len(analysed.Template.Segments) == 0 {
		return nil, fmt.Errorf(queryErrorFormat, analysed.Name, errNoTemplate)
	}
	renderer := e.Renderer(analysed)
	wraps := e.ParameterWraps(analysed)
	template := &analysed.Template
	var projection *sqlmodel.GroupedProjection
	if e.usesGroupedProjection(analysed) {
		projection = analysed.GroupedProjection
		template = &projection.Rows
	}
	rendered, err := emitkit.RenderWrapped(*template, renderer, wraps)
	if err != nil {
		return nil, fmt.Errorf(queryErrorFormat, analysed.Name, err)
	}
	query := &Query{
		Tables:            nil,
		bindings:          nil,
		GroupedProjection: projection,
		Analysed:          analysed,
		Naming:            naming,
		Types:             e.Request.Types,
		Imports:           nil,
		Renderer:          renderer,
		Rendered:          rendered,
		Count:             nil,
		Filtered:          nil,
		FilteredCount:     nil,
		binder:            &e.queryBinder,
		Reads:             e.planReads(analysed, &rendered.Marks),
		ParameterWraps:    wraps,
	}
	query.bindings = query.planBindings(e.usedBindings)
	if err := renderRuntimeForms(query); err != nil {
		return nil, err
	}
	return query, nil
}

// ParameterWraps returns how a query's SQL wraps the placeholders of the parameters the
// driver binds in a form the server converts back, as its ParameterWrap rule says.
//
// Takes query (*sqlmodel.AnalysedQuery) which is the query.
//
// Returns emitkit.ParameterWraps which wraps the parameters, or nil when the driver wraps
// none.
func (e *PackagePlan) ParameterWraps(query *sqlmodel.AnalysedQuery) emitkit.ParameterWraps {
	rule := e.Driver.ParameterWrap
	if rule == nil {
		return nil
	}
	eligible := make([]bool, len(query.Parameters))
	for i := range query.Parameters {
		eligible[i] = rule.Applies(query, &query.Parameters[i])
	}
	return func(parameter int) func(typeText string) emitkit.ParameterWrap {
		wrapped := &query.Parameters[parameter]
		if !eligible[parameter] {
			return nil
		}
		return func(typeText string) emitkit.ParameterWrap { return rule.Wrap(wrapped, typeText) }
	}
}

// columnWrap returns how an output column is wrapped for the reading the driver needs, or
// false to leave it as it is.
//
// Takes column (*sqlmodel.OutputColumn) which is the output column.
//
// Returns emitkit.ColumnWrap which is the wrap.
// Returns bool which is false when the column is not wrapped.
func (e *PackagePlan) columnWrap(column *sqlmodel.OutputColumn) (emitkit.ColumnWrap, bool) {
	info := e.Dialect()
	switch e.Reading(column.SQLType) {
	case ColumnReadAsJSON:
		if info.ToJSON == "" || !e.decodesDocument(column) || e.readsArrayText(column) {
			return emitkit.ColumnWrap{}, false
		}
		return emitkit.ColumnWrap{
			Affix: dialect.Affix{Before: info.ToJSON + "(", After: jsonCallClose},
			Kind:  emitkit.ColumnWrapJSON,
		}, true
	case ColumnReadAsText:
		if column.Declaration != nil || info.TextType == "" {
			return emitkit.ColumnWrap{}, false
		}
		return emitkit.ColumnWrap{
			Affix: dialect.Affix{Before: textCastOpen, After: textCastMiddle + info.TextType + textCastClose},
			Kind:  emitkit.ColumnWrapText,
		}, true
	default:
		return emitkit.ColumnWrap{}, false
	}
}

// readsArrayText reports whether generated code scans an array from text.
//
// The driver's Capabilities.ReadsArrayText must accept the column, which must have no
// override. Its Go type must be a slice of mapped string, integer, float, or bool values
// or pointers to them.
//
// Takes column (*sqlmodel.OutputColumn) which is the output column.
//
// Returns bool which is true when the column is read through the array scanner.
func (e *PackagePlan) readsArrayText(column *sqlmodel.OutputColumn) bool {
	reads := e.Driver.Capabilities.ReadsArrayText
	if reads == nil || column.Declaration != nil || column.SQLType.ElementType == nil || !reads(column.SQLType) {
		return false
	}
	resolved := goast.ResolveGoType(column.SQLType, column.Nullable, e.Request.Types)
	if resolved.Composite != nil || resolved.Package != "" {
		return false
	}
	element, sliced := strings.CutPrefix(resolved.Name, sliceTypePrefix)
	return sliced && slices.Contains(arrayTextElements[column.SQLType.ElementType.Category], strings.TrimPrefix(element, pointerTypePrefix))
}

// ListsAsArrayText reports whether a query binds slices as text arrays.
//
// The driver and dialect must support array membership. The query must be plain, prepare
// nothing at call time, and have at least one slice parameter. Every slice parameter must
// pass sliceBindsAsArrayText.
//
// Takes query (*sqlmodel.AnalysedQuery) which is the query.
//
// Returns bool which is true when the query's slices are bound as arrays' text form.
func (e *PackagePlan) ListsAsArrayText(query *sqlmodel.AnalysedQuery) bool {
	binds := e.Driver.Capabilities.ListsAsArrayText
	membership := e.Dialect().Lists.ArrayMembership
	if binds == nil || membership.Before == "" || query.IsDynamic || query.DynamicRuntime {
		return false
	}
	if !preparesNothing(query.Command) {
		return false
	}
	listed := false
	for index := range query.Parameters {
		parameter := &query.Parameters[index]
		if !parameter.IsSlice {
			continue
		}
		if !e.sliceBindsAsArrayText(binds, parameter) {
			return false
		}
		listed = true
	}
	return listed
}

// listsAsJSON reports whether every list in this plain statement has signed integer or
// boolean elements that the bundled JSON table function reads back without conversion.
//
// Takes query (*sqlmodel.AnalysedQuery) which supplies the query being generated.
//
// Returns bool which reports whether the query binds lists as JSON.
func (e *PackagePlan) listsAsJSON(query *sqlmodel.AnalysedQuery) bool {
	if !e.Driver.Capabilities.ListsAsJSON || e.Dialect().Lists.JSONMembership == (dialect.Affix{}) ||
		query.IsDynamic || query.DynamicRuntime || !preparesNothing(query.Command) {
		return false
	}
	listed := false
	for index := range query.Parameters {
		parameter := &query.Parameters[index]
		if !parameter.IsSlice {
			continue
		}
		if !e.jsonListElement(parameter) {
			return false
		}
		listed = true
	}
	return listed
}

// jsonListElement reports whether JSON represents this parameter's exact mapped Go type.
//
// Takes parameter (*sqlmodel.QueryParameter) which describes the SQL parameter.
//
// Returns bool which reports whether the element type supports JSON list binding.
func (e *PackagePlan) jsonListElement(parameter *sqlmodel.QueryParameter) bool {
	if parameter.Declaration != nil || gomodel.ParameterOverride(e.Request.Types, parameter) != nil {
		return false
	}
	element := goast.ResolveGoType(parameter.SQLType, parameter.Nullable, e.Request.Types)
	if element.Package != "" || element.Composite != nil {
		return false
	}
	switch parameter.SQLType.Category {
	case sqlmodel.TypeCategoryInteger:
		return slices.Contains([]string{"int", "int8", "int16", "int32", "int64"}, element.Name)
	case sqlmodel.TypeCategoryBoolean:
		return element.Name == "bool"
	default:
		return false
	}
}

// sliceBindsAsArrayText reports whether a slice parameter can be bound as an array's text
// form. It must have no override, the binder must bind its elements' SQL type so, and its
// elements must be of a string, integer or bool Go type, or pointers to one.
//
// Takes binds (func(sqlmodel.SQLType) bool) which reports the element types the driver
// binds so.
// Takes parameter (*sqlmodel.QueryParameter) which is the slice parameter.
//
// Returns bool which is true when the parameter can be bound as an array's text form.
func (e *PackagePlan) sliceBindsAsArrayText(binds func(sqlmodel.SQLType) bool, parameter *sqlmodel.QueryParameter) bool {
	if parameter.Declaration != nil || !binds(parameter.SQLType) {
		return false
	}
	element := goast.ResolveGoType(parameter.SQLType, parameter.Nullable, e.Request.Types)
	if element.Composite != nil || element.Package != "" {
		return false
	}
	return slices.Contains(arrayLiteralElements[parameter.SQLType.Category], strings.TrimPrefix(element.Name, pointerTypePrefix))
}

// listMode returns how a query's slice lists are written. They are written as arrays'
// text form when ListsAsArrayText says so, and as the driver's list mode says otherwise.
//
// Takes query (*sqlmodel.AnalysedQuery) which is the query.
// Takes form (dialect.PlaceholderSigil) which is the form the query executes in.
//
// Returns emitkit.ListMode which is the list mode.
func (e *PackagePlan) listMode(query *sqlmodel.AnalysedQuery, form dialect.PlaceholderSigil) emitkit.ListMode {
	if e.Driver.Lists == emitkit.ListExpand && form.Kind != dialect.PlaceholderNamed {
		switch {
		case e.ListsAsArrayText(query):
			return emitkit.ListArray
		case e.listsAsJSON(query):
			return emitkit.ListJSON
		}
	}
	return listMode(e.Driver.Lists, e.Dialect(), form)
}

// decodesDocument reports whether the generated code reads a column the driver reads as
// JSON by decoding the document into its Go type. That type is the default slice, map or
// struct, or, for an array, the slice an override chose.
//
// Takes column (*sqlmodel.OutputColumn) which is the output column.
//
// Returns bool which is true when the column's document is decoded.
func (e *PackagePlan) decodesDocument(column *sqlmodel.OutputColumn) bool {
	chosen := gomodel.OutputOverride(e.Request.Types, column)
	if chosen == nil {
		return usesDefaultComposite(e.Request, column)
	}
	name := strings.TrimPrefix(chosen.Name, "*")
	return column.SQLType.Category == sqlmodel.TypeCategoryArray && strings.HasPrefix(name, "[]")
}

// converts reports whether a column may be read through the driver's converting scan
// adapter at all, which holds when the driver names the adapter and the column has no Go
// type override, which scans itself.
//
// Takes column (*sqlmodel.OutputColumn) which is the output column.
//
// Returns bool which is true when the adapter may read the column.
func (e *PackagePlan) converts(column *sqlmodel.OutputColumn) bool {
	return column.Declaration == nil && e.Driver.Capabilities.ConvertingScan != nil
}

// qualifiedSource writes the table-qualified column a result column reads, for a
// suggestion, or a stand-in when the column has no single source.
//
// Takes column (*sqlmodel.OutputColumn) which is the result column.
//
// Returns string which is the qualified reference.
func qualifiedSource(column *sqlmodel.OutputColumn) string {
	qualifier := column.SourceQualifier
	if qualifier == "" {
		qualifier = column.SourceTable
	}
	if qualifier == "" || column.SourceColumn == "" {
		return placeholderQualifier + "." + column.Name
	}
	return qualifier + "." + column.SourceColumn
}

// renderRuntimeForms renders the remaining forms of a runtime builder query.
//
// These include count and, when conditions filter result rows, filtered and filtered
// count forms. A count wraps no column.
//
// Takes query (*Query) which is the query, its Rendered set, and receives the forms.
//
// Returns error when a form does not render.
func renderRuntimeForms(query *Query) error {
	analysed := query.Analysed
	if !analysed.DynamicRuntime {
		return nil
	}
	counting := *query.Renderer
	counting.WrapColumn = nil
	counting.NativeJSON = false
	var err error
	if projection := query.GroupedProjection; projection != nil {
		query.Count, err = renderOptional(projection.Count, &counting, query.ParameterWraps)
		return err
	}
	if query.Count, err = renderOptional(analysed.CountTemplate, &counting, query.ParameterWraps); err != nil {
		return fmt.Errorf("query %q, count: %w", analysed.Name, err)
	}
	if query.Filtered, err = renderOptional(analysed.FilteredTemplate, query.Renderer, query.ParameterWraps); err != nil {
		return fmt.Errorf("query %q, filtered: %w", analysed.Name, err)
	}
	if query.Count == nil || query.Filtered == nil {
		return nil
	}
	if query.FilteredCount, err = renderOptional(analysed.FilteredCountTemplate, &counting, query.ParameterWraps); err != nil {
		return fmt.Errorf("query %q, filtered count: %w", analysed.Name, err)
	}
	return nil
}

// renderOptional renders a template a query may leave out.
//
// Takes template (*sqlmodel.SQLTemplate) which is the template, or nil.
// Takes renderer (*emitkit.Renderer) which writes it.
// Takes wraps (emitkit.ParameterWraps) which wraps some parameters, or is nil.
//
// Returns *emitkit.Rendered which is the rendering, or nil for no template.
// Returns error when the template does not render.
func renderOptional(template *sqlmodel.SQLTemplate, renderer *emitkit.Renderer, wraps emitkit.ParameterWraps) (*emitkit.Rendered, error) {
	if template == nil {
		return nil, nil
	}
	rendered, err := emitkit.RenderWrapped(*template, renderer, wraps)
	if err != nil {
		return nil, err
	}
	return &rendered, nil
}

// SlicesExpand reports whether a query binds slice elements separately.
//
// Driver checks use individual elements when expansion is enabled and the whole slice
// otherwise.
//
// Takes lists (emitkit.ListMode) which is the driver's list mode, as Driver.Lists holds
// it.
// Takes info (*dialect.Facts) which describes the dialect. SlicesExpand does not change
// it.
// Takes query (*sqlmodel.AnalysedQuery) which is the query.
//
// Returns bool which is true when the query's slices are expanded.
func SlicesExpand(lists emitkit.ListMode, info *dialect.Facts, query *sqlmodel.AnalysedQuery) bool {
	return listMode(lists, info, bindorder.ExecutionForm(info, query)) == emitkit.ListExpand
}

// listMode returns how a query's slice lists are written in a placeholder form.
//
// Takes lists (emitkit.ListMode) which is the driver's list mode.
// Takes info (*dialect.Facts) which describes the dialect.
// Takes form (dialect.PlaceholderSigil) which is the form the query executes in.
//
// Returns emitkit.ListMode which is the list mode.
func listMode(lists emitkit.ListMode, info *dialect.Facts, form dialect.PlaceholderSigil) emitkit.ListMode {
	membership := info.Lists.ArrayMembership
	switch {
	case lists == emitkit.ListArray && membership.Before == "" && membership.After == "":
		return emitkit.ListExpand
	case lists == emitkit.ListExpand && form.Kind == dialect.PlaceholderNamed:
		return emitkit.ListAsWritten
	default:
		return lists
	}
}

// usesDefaultComposite reports whether a column uses a generated composite Go type that
// needs decoding or scan conversion.
//
// Takes request (*emit.Request) which holds the Go types and the naming plan.
// Takes column (*sqlmodel.OutputColumn) which is the output column.
//
// Returns bool which is true for a generated composite Go type.
func usesDefaultComposite(request *emit.Request, column *sqlmodel.OutputColumn) bool {
	resolved := goast.ResolveGoType(column.SQLType, column.Nullable, request.Types)
	if resolved.Composite != nil || strings.HasPrefix(resolved.Name, "[]") {
		return true
	}
	if resolved.Package != "" {
		return false
	}
	name := strings.TrimPrefix(resolved.Name, "*")
	for index := range request.Naming.Types {
		declared := &request.Naming.Types[index]
		if declared.Name == name && declared.SQLType.Category == sqlmodel.TypeCategoryStruct {
			return true
		}
	}
	return false
}

// sortableParameter returns a query's first sortable parameter.
//
// Takes query (*sqlmodel.AnalysedQuery) which is the query.
//
// Returns *sqlmodel.QueryParameter which is the parameter, or nil when there is none.
func sortableParameter(query *sqlmodel.AnalysedQuery) *sqlmodel.QueryParameter {
	for index := range query.Parameters {
		if query.Parameters[index].Kind == sqlmodel.ParameterDirectiveSortable {
			return &query.Parameters[index]
		}
	}
	return nil
}

// preparesNothing reports whether a query command runs as a plain query, statement or
// stream that prepares nothing at call time.
//
// Takes command (sqlmodel.QueryCommand) which is the query's command.
//
// Returns bool which is true for such a command.
func preparesNothing(command sqlmodel.QueryCommand) bool {
	switch command {
	case sqlmodel.QueryCommandOne, sqlmodel.QueryCommandMany, sqlmodel.QueryCommandExec, sqlmodel.QueryCommandExecResult,
		sqlmodel.QueryCommandExecRows, sqlmodel.QueryCommandStream:
		return true
	default:
		return false
	}
}
