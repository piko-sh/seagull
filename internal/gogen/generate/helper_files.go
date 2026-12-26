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

package generate

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	"seagull.sh/seagull/internal/bindorder"
	"seagull.sh/seagull/internal/emit"
	"seagull.sh/seagull/internal/emit/emitkit"
	"seagull.sh/seagull/internal/gogen"
	"seagull.sh/seagull/internal/gogen/dynamic"
	"seagull.sh/seagull/internal/gogen/goast"
	"seagull.sh/seagull/internal/gogen/helpers"
	"seagull.sh/seagull/internal/gogen/methods"
	"seagull.sh/seagull/internal/gomodel"
)

// queryNames gathers the entries of the query-names lookup.
type queryNames struct {
	// seenExact holds the SQL texts an exact entry already names.
	seenExact map[string]bool

	// seenPrefixes holds the prefixes an entry already names.
	seenPrefixes map[string]bool

	// exact holds the entries naming a constant's whole SQL.
	exact []helpers.QueryName

	// prefixes holds the entries naming SQL by the prefix it starts with.
	prefixes []helpers.QueryNamePrefix
}

// add names a constant's SQL, and the SQL edited from it at run time when the generated
// code edits it.
//
// Takes constant (string) which is the constant.
// Takes label (string) which names the query.
// Takes rendered (*emitkit.Rendered) which holds the constant's SQL.
// Takes edit (int) which is the offset of its first run-time edit, or -1 for none.
func (names *queryNames) add(constant, label string, rendered *emitkit.Rendered, edit int) {
	if !names.seenExact[rendered.SQL] {
		names.seenExact[rendered.SQL] = true
		names.exact = append(names.exact, helpers.QueryName{Constant: constant, Name: label})
	}
	if edit <= 0 {
		return
	}
	if prefix := rendered.SQL[:edit]; !names.seenPrefixes[prefix] {
		names.seenPrefixes[prefix] = true
		names.prefixes = append(names.prefixes, helpers.QueryNamePrefix{Constant: constant, Length: edit, Name: label})
	}
}

// addQuery names the SQL constants a query runs, its own and, when it has them, a runtime
// builder's count and filtered constants.
//
// Takes query (*gogen.Query) which is the rendered query.
// Takes repeatsRow (bool) which is true when the driver repeats a batch's VALUES row.
func (names *queryNames) addQuery(query *gogen.Query, repeatsRow bool) {
	forms := []struct {
		rendered *emitkit.Rendered
		constant string
	}{
		{rendered: &query.Rendered, constant: query.Naming.SQLConstant},
		{rendered: query.Count, constant: query.Naming.CountConstant},
		{rendered: query.Filtered, constant: query.Naming.FilteredConstant},
		{rendered: query.FilteredCount, constant: query.Naming.FilteredCountConstant},
	}
	for _, form := range forms {
		if form.rendered != nil {
			names.add(form.constant, query.Naming.Label, form.rendered, gogen.FirstEdit(query, form.rendered, repeatsRow))
		}
	}
}

// sharedHelperFiles renders the helpers required by the package's style and queries.
//
// Queries with expanded slice lists, slice null tests or runtime builders get the
// bind-limit helper.
//
// Takes emission (*gogen.PackagePlan) which supplies the style and queries.
//
// Returns []gomodel.GeneratedFile which holds the helper files.
// Returns error when rendering fails or the context ends during the query scan.
func sharedHelperFiles(ctx context.Context, emission *gogen.PackagePlan) ([]gomodel.GeneratedFile, error) {
	expandsLists, hasListNulls, err := sliceHelperUsage(ctx, emission)
	if err != nil {
		return nil, err
	}
	usesRuntimeBuilder := dynamic.UsesRuntimeBuilder(emission.Request.Queries)
	packageName, vocabulary := emission.Request.Package, emission.Vocabulary
	files, err := styleHelperFiles(emission)
	if err != nil {
		return nil, err
	}
	if !expandsLists && !usesRuntimeBuilder {
		return files, nil
	}

	bindLimits, err := helpers.BindLimits(packageName, vocabulary, methods.MaxBindVariables(emission))
	if err != nil {
		return nil, err
	}
	files = append(files, bindLimits)

	if expandsLists {
		sliceHelpers, sliceErr := helpers.SliceHelpers(packageName, vocabulary, emission.BindForm(),
			bindorder.CountsPlaceholders(emission.Dialect(), emission.BindForm()), hasListNulls)
		if sliceErr != nil {
			return nil, sliceErr
		}
		files = append(files, sliceHelpers)
	}

	if usesRuntimeBuilder {
		runtimeHelpers, runtimeErr := helpers.RuntimeHelpers(packageName, vocabulary, dynamic.RuntimeSyntax(emission))
		if runtimeErr != nil {
			return nil, runtimeErr
		}
		files = append(files, runtimeHelpers)
	}
	return files, nil
}

// styleHelperFiles renders the helpers a package needs whatever its queries bind. These
// are the labelling of errors, when the style asks for it, and the sort direction type,
// when a query is sortable.
//
// Takes emission (*gogen.PackagePlan) which is the package's generation.
//
// Returns []gomodel.GeneratedFile which holds the helper files, or none.
// Returns error when a helper cannot be rendered.
func styleHelperFiles(emission *gogen.PackagePlan) ([]gomodel.GeneratedFile, error) {
	packageName, vocabulary := emission.Request.Package, emission.Vocabulary
	var files []gomodel.GeneratedFile
	if vocabulary.WrapsErrors() {
		wrapping, err := helpers.ErrorWrapping(packageName, vocabulary)
		if err != nil {
			return nil, err
		}
		files = append(files, wrapping)
	}
	if dynamic.UsesSortable(emission.Request.Queries) {
		sortable, err := helpers.Sortable(packageName, vocabulary)
		if err != nil {
			return nil, err
		}
		files = append(files, sortable)
	}
	return files, nil
}

// sliceHelperUsage finds which slice helpers a generated package needs.
//
// Takes emission (*gogen.PackagePlan) which supplies the queries and their renderers.
//
// Returns bool which is true when a query expands a slice list or tests a slice for nil.
// Returns bool which is true when a query uses a slice IS [NOT] NULL test.
// Returns error when rendering a query fails or the context ends during the scan.
func sliceHelperUsage(ctx context.Context, emission *gogen.PackagePlan) (splices, hasListNulls bool, err error) {
	for _, analysed := range emission.Request.Queries {
		if stopErr := stopped(ctx, "shared helpers for "+emission.Request.Package); stopErr != nil {
			return false, false, stopErr
		}
		query, queryErr := emission.Query(analysed, goast.NewImportTracker())
		if queryErr != nil {
			return false, false, queryErr
		}
		arguments := methods.MethodArguments(query)
		if arguments.Splices() {
			splices = true
		}
		if len(arguments.Rendered.Marks.ListNulls) > 0 {
			hasListNulls = true
		}
	}
	return splices, hasListNulls, nil
}

// queryNamesFile generates the lookup from executed SQL to query labels.
//
// The first query with identical SQL wins. For SQL edited at runtime, the longest
// matching prefix wins. Methods that execute no SQL text are omitted.
//
// Takes emission (*gogen.PackagePlan) which is the package's generation.
//
// Returns gomodel.GeneratedFile which contains the query-names file.
// Returns error when a query cannot be rendered, the file cannot be, or the context is
// done.
func queryNamesFile(ctx context.Context, emission *gogen.PackagePlan) (gomodel.GeneratedFile, error) {
	names := &queryNames{exact: nil, prefixes: nil, seenExact: make(map[string]bool), seenPrefixes: make(map[string]bool)}
	for _, analysed := range gogen.PlanOrder(emission.Request.Queries) {
		if err := stopped(ctx, "query names for "+emission.Request.Package); err != nil {
			return gomodel.GeneratedFile{Name: "", Content: nil}, err
		}
		query, err := emission.Query(analysed, goast.NewImportTracker())
		if err != nil {
			return gomodel.GeneratedFile{Name: "", Content: nil}, err
		}
		runsSQL, repeatsRow := gogen.StatementRun(emission.Driver, query)
		if !runsSQL {
			continue
		}
		names.addQuery(query, repeatsRow)
	}
	slices.SortStableFunc(names.prefixes, func(left, right helpers.QueryNamePrefix) int {
		return cmp.Compare(right.Length, left.Length)
	})
	style := emission.Request.Style.QueryNames
	return helpers.QueryNames(emission.Request.Package, emission.Vocabulary, style.File, style.Function, names.exact, names.prefixes)
}

// inlineJSONFile renders the inline JSON helper file when the generated code refers to
// the inline JSON type or the inline scan adapter, and returns a file with empty content
// when it refers to neither.
//
// A reference is an unqualified identifier with the type's or adapter's name, so a
// qualified name such as pkg.JSON does not count, and neither does a model or named type
// the naming plan called JSON, since the plan gives the name to the inline type only when
// the package uses it. A struct field that happens to be called JSON does count, which at
// worst emits an unused type.
//
// Takes emission (*gogen.PackagePlan) which is the package's generation.
// Takes referenced (map[string]struct{}) which holds the unqualified identifiers of the
// files generated so far.
//
// Returns gomodel.GeneratedFile which is the helper file, or one with empty content.
// Returns error when the helper cannot be rendered or the context is done.
func inlineJSONFile(ctx context.Context, emission *gogen.PackagePlan, referenced map[string]struct{}) (gomodel.GeneratedFile, error) {
	if err := stopped(ctx, "inline JSON helpers for "+emission.Request.Package); err != nil {
		return gomodel.GeneratedFile{Name: "", Content: nil}, err
	}
	_, needsType := referenced[emit.InlineJSONTypeName]
	needsType = needsType && !declaredByPlan(&emission.Request.Naming, emit.InlineJSONTypeName)
	_, needsScanInto := referenced[emission.Vocabulary.InlineScanInto()]
	if !needsType && !needsScanInto {
		return gomodel.GeneratedFile{Name: "", Content: nil}, nil
	}
	return helpers.InlineJSON(emission.Request.Package, emission.Vocabulary, needsScanInto, needsType)
}

// inlineNullFiles renders the file declaring the generated Null type when the generated
// code refers to the type.
//
// It adds the file of the driver's own methods on the type when the driver has some. It
// renders none when the code does not refer to the type, or when a model or named type of
// the package has the name.
//
// Takes emission (*gogen.PackagePlan) which is the package's generation.
// Takes referenced (map[string]struct{}) which holds the unqualified identifiers of the
// files generated so far.
//
// Returns []gomodel.GeneratedFile which holds the helper files, or none.
// Returns error when a helper cannot be rendered or the context is done.
func inlineNullFiles(ctx context.Context, emission *gogen.PackagePlan, referenced map[string]struct{}) ([]gomodel.GeneratedFile, error) {
	if err := stopped(ctx, "the Null type for "+emission.Request.Package); err != nil {
		return nil, err
	}
	_, needed := referenced[emit.InlineNullTypeName]
	if !needed || declaredByPlan(&emission.Request.Naming, emit.InlineNullTypeName) {
		return nil, nil
	}
	connection := &emission.Driver.Connection
	file, err := helpers.InlineNull(emission.Request.Package, emission.Vocabulary, connection.NativeValues, emission.Driver.Capabilities.ReadsTextProtocolBytes)
	if err != nil {
		return nil, err
	}
	if connection.NullMethods == nil {
		return []gomodel.GeneratedFile{file}, nil
	}
	driverMethods, err := connection.NullMethods(emission.Request.Package, emission.Vocabulary)
	if err != nil {
		return nil, fmt.Errorf("emitting the driver's Null methods: %w", err)
	}
	return []gomodel.GeneratedFile{file, driverMethods}, nil
}

// convertStringsFile renders the string conversion helpers used by a package.
//
// The returned file has empty content when no conversions are used.
//
// Takes emission (*gogen.PackagePlan) which is the package's generation.
// Takes referenced (map[string]struct{}) which holds the unqualified identifiers of the
// files generated so far.
//
// Returns gomodel.GeneratedFile which is the helper file, or one with empty content.
// Returns error when the helpers cannot be rendered or the context is done.
func convertStringsFile(ctx context.Context, emission *gogen.PackagePlan, referenced map[string]struct{}) (gomodel.GeneratedFile, error) {
	if err := stopped(ctx, "string conversions for "+emission.Request.Package); err != nil {
		return gomodel.GeneratedFile{Name: "", Content: nil}, err
	}
	_, convertsSlices := referenced[emission.Vocabulary.Helper(gogen.SuffixConvertStrings)]
	_, convertsPointers := referenced[emission.Vocabulary.Helper(gogen.SuffixConvertStringPointers)]
	_, convertsMaps := referenced[emission.Vocabulary.Helper(gogen.SuffixConvertStringMap)]
	_, dereferences := referenced[emission.Vocabulary.Helper(gogen.SuffixDereference)]
	if !convertsSlices && !convertsPointers && !convertsMaps {
		return gomodel.GeneratedFile{Name: "", Content: nil}, nil
	}
	conversions := helpers.StringConversions{
		Slices: convertsSlices, Pointers: convertsPointers, Maps: convertsMaps, Dereferences: dereferences,
	}
	return helpers.ConvertStrings(emission.Request.Package, emission.Vocabulary, conversions)
}

// declaredByPlan reports whether the naming plan gives a name to a model or a named type
// the package declares, in which case a reference to the name is to that type, and the
// inline JSON type, which the plan then left unused, is not needed.
//
// Takes naming (*emit.Naming) which is the plan.
// Takes name (string) which is the name.
//
// Returns bool which is true when a model or named type has the name.
func declaredByPlan(naming *emit.Naming, name string) bool {
	for index := range naming.Models {
		if naming.Models[index].Type == name {
			return true
		}
	}
	for index := range naming.Types {
		if naming.Types[index].Name == name {
			return true
		}
	}
	return false
}
