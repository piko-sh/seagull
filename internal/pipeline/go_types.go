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

package pipeline

import (
	"maps"
	"slices"
	"strings"

	"seagull.sh/seagull/internal/emit"
	"seagull.sh/seagull/internal/fault"
	"seagull.sh/seagull/internal/gomodel"
	"seagull.sh/seagull/internal/gotypes"
	"seagull.sh/seagull/internal/sqlmodel"
)

const (
	// goPointerMarker starts the name of a pointer Go type.
	goPointerMarker = "*"

	// goSliceMarker starts the name of a slice Go type.
	goSliceMarker = "[]"
)

// generatedPackage names the package a generation writes.
type generatedPackage struct {
	// details collects the successful naming plan when the caller requests it.
	details *DetailedGeneration

	// overrides gives the destination types of the query's declared columns.
	overrides *gotypes.Overlay

	// name is the Go package name of the generated files.
	name string

	// path is the import path of the generated package, or empty when it is not known.
	path string
}

// analyseDestinations validates the declarations requested by a generation consumer. Each
// refusal belongs to the block which declared the destination, including blocks whose SQL
// did not produce a query.
//
// Takes analysed (*analysis) which owns the collected SQL diagnostics and declarations.
//
// Returns *gotypes.Overlay which holds the resolved destinations and field tags.
func (p *Pipeline) analyseDestinations(analysed *analysis) *gotypes.Overlay {
	overrides := &gotypes.Overlay{Fields: gotypes.FieldTags{}, Declarations: make(map[sqlmodel.TypeDeclaration]*gomodel.GoType), Queries: make(gotypes.QueryOverrides)}
	problems := p.applyConfiguredDestinations(analysed)
	problems = append(problems, p.unmatchedTypeOverrides(analysed.catalogue)...)
	problems = append(problems, overrides.ReadSchema(analysed.catalogue, p.typeOverrides)...)
	if len(problems) > 0 {
		analysed.collector.add(namedDiagnostics(problems, p.catalogueOrigin())...)
		analysed.packageErrors = analysed.packageErrors || fault.HasErrors(problems)
	}
	for _, block := range analysed.declarations {
		problems := overrides.ReadQuery(block.query, block.values)
		problems = append(problems, overrides.ReadQueryFields(block.query, block.fields)...)
		if len(problems) == 0 {
			continue
		}
		analysed.collector.add(problems...)
		if block.query != nil && !slices.Contains(analysed.refused, block.query) {
			analysed.refuse(block.query)
		}
	}
	analysed.collector.add(depthLimitDiagnostics(analysed.catalogue, analysed.queries, p.typeOverrides, overrides, p.catalogueOrigin())...)
	analysed.diagnostics = analysed.collector.collected()
	return overrides
}

// bindFieldTags gives the checked request private tag maps keyed by the columns and
// outputs of its cloned catalogue and queries.
//
// Takes request (*emit.Request) which contains the emission request and its naming plan.
// Takes fields (*gotypes.FieldTags) which contains the settings for model and output
// field tags.
// Takes queries ([]*sqlmodel.AnalysedQuery) which lists the original queries in request
// order.
func bindFieldTags(request *emit.Request, fields *gotypes.FieldTags, queries []*sqlmodel.AnalysedQuery) {
	if len(fields.Columns) == 0 && len(fields.Outputs) == 0 {
		return
	}
	request.ColumnFieldTags = make(map[*sqlmodel.Column]map[string]string, len(fields.Columns))
	for origin, tags := range fields.Columns {
		if column := request.Catalogue.OriginColumn(origin); column != nil {
			request.ColumnFieldTags[column] = maps.Clone(tags)
		}
	}
	request.OutputFieldTags = make(map[*sqlmodel.OutputColumn]map[string]string)
	for index, query := range queries {
		for ordinal := range query.OutputColumns {
			source := request.Catalogue.OriginColumn(query.OutputColumns[ordinal].Origin)
			tags := fields.OutputFieldTags(query, ordinal, request.ColumnFieldTags[source])
			if len(tags) > 0 {
				request.OutputFieldTags[&request.Queries[index].OutputColumns[ordinal]] = maps.Clone(tags)
			}
		}
	}
}

// finishGoTypes completes the Go types a request names before it is emitted, so every
// emitter reads the same ones.
//
// A Go type an override, a type mapping or a type slot names in the generated package
// itself loses its import path, so the package never imports itself. A non-slice override
// on an array names its element type. The result has one slice level per dimension and
// pointers for nullable elements.
//
// Takes request (*emit.Request) which is the request about to be emitted. The model
// catalogue and queries are updated. An override shared with another value is copied
// before modification. A nil schema, table or view entry is passed over.
// Takes mappings (*gotypes.MappingTable) which is the request's type mapping, updated in
// place.
// Takes packagePath (string) which is the import path of the generated package, or empty
// when it is not known.
// Takes overrides (*gotypes.Overlay) which supplies resolved destination overrides when
// present.
func finishGoTypes(request *emit.Request, mappings *gotypes.MappingTable, packagePath string, overrides *gotypes.Overlay) {
	if overrides != nil && mappings != nil {
		destinations := preparedDestinations{destinations: make(gomodel.Destinations), declarations: overrides, packagePath: packagePath}
		mappings.Destinations = destinations.destinations
		if request.Catalogue != nil {
			for _, schema := range request.Catalogue.Schemas {
				destinations.schema(schema)
			}
		}
		for _, query := range request.Queries {
			destinations.query(query)
		}
	}
	if mappings != nil && packagePath != "" {
		for index := range mappings.Mappings {
			mapping := &mappings.Mappings[index]
			mapping.NotNull = localGoType(mapping.NotNull, packagePath)
			mapping.Nullable = localGoType(mapping.Nullable, packagePath)
		}
		localiseSlots(&mappings.Slots, packagePath)
	}
}

// preparedDestinations maps declared SQL values to Go types in the generated package.
type preparedDestinations struct {
	// destinations stores the finished Go type for each declaration and SQL type.
	destinations gomodel.Destinations

	// declarations supplies the configured Go type for a declaration.
	declarations *gotypes.Overlay

	// packagePath identifies the generated Go package.
	packagePath string
}

// schema records destinations for the schema's table and view columns.
//
// Takes schema (*sqlmodel.Schema) which supplies the schema, or is nil when absent.
func (d preparedDestinations) schema(schema *sqlmodel.Schema) {
	if schema == nil {
		return
	}
	for _, table := range schema.Tables {
		if table != nil {
			d.columns(table.Columns)
		}
	}
	for _, view := range schema.Views {
		if view != nil {
			d.columns(view.Columns)
		}
	}
}

// columns records destinations for columns with type declarations.
//
// Takes columns ([]sqlmodel.Column) which holds the columns to update.
func (d preparedDestinations) columns(columns []sqlmodel.Column) {
	for i := range columns {
		column := &columns[i]
		if column.Declaration != nil {
			d.record(column.Declaration, column.ValueType())
		}
	}
}

// query records destinations for declared parameters and output columns.
//
// Takes query (*sqlmodel.AnalysedQuery) which contains the resolved SQL query.
func (d preparedDestinations) query(query *sqlmodel.AnalysedQuery) {
	for index := range query.Parameters {
		parameter := &query.Parameters[index]
		value := parameter.SQLType
		if parameter.IsSlice {
			value = sqlmodel.SQLType{}
		}
		d.record(parameter.Declaration, value)
	}
	for index := range query.OutputColumns {
		column := &query.OutputColumns[index]
		d.record(column.Declaration, column.SQLType)
	}
}

// record stores the finished Go type of a declared SQL value.
//
// Takes declaration (*sqlmodel.TypeDeclaration) which identifies the configured Go
// destination.
// Takes value (sqlmodel.SQLType) which gives the SQL type to map.
func (d preparedDestinations) record(declaration *sqlmodel.TypeDeclaration, value sqlmodel.SQLType) {
	if destination := d.declarations.Destination(declaration); destination != nil {
		d.destinations.Set(declaration, &value, finishedOverride(destination, value, d.packagePath))
	}
}

// finishedOverride resolves the local Go type for an override and wraps element overrides
// in slices for SQL arrays.
//
// Takes override (*gomodel.GoType) which is the override, or nil.
// Takes sqlType (sqlmodel.SQLType) which is the value's SQL type.
// Takes packagePath (string) which is the generated package's import path, or empty.
//
// Returns *gomodel.GoType which is the finished override, a new value when it differs, or
// nil when there is no override.
func finishedOverride(override *gomodel.GoType, sqlType sqlmodel.SQLType, packagePath string) *gomodel.GoType {
	if override == nil {
		return nil
	}
	finished := localGoType(*override, packagePath)
	if sqlType.Category == sqlmodel.TypeCategoryArray && !strings.HasPrefix(strings.TrimPrefix(finished.Name, goPointerMarker), goSliceMarker) {
		finished.Name = arrayOfOverride(finished.Name, sqlType)
	}
	if finished == *override {
		return override
	}
	return &finished
}

// arrayOfOverride returns the name of a slice holding an array's elements as an override
// names their type, with one slice level for each dimension, around a pointer when the
// innermost elements may be NULL.
//
// Takes name (string) which is the override's name for the element type.
// Takes sqlType (sqlmodel.SQLType) which is the array type.
//
// Returns string which is the name of the slice type.
func arrayOfOverride(name string, sqlType sqlmodel.SQLType) string {
	var prefix strings.Builder
	element := &sqlType
	for depth := 0; depth < sqlmodel.MaxArrayDimensions && element.Category == sqlmodel.TypeCategoryArray && element.ElementType != nil; depth++ {
		prefix.WriteString(goSliceMarker)
		element = element.ElementType
	}
	if element.Nullable && !strings.HasPrefix(name, goPointerMarker) {
		prefix.WriteString(goPointerMarker)
	}
	return prefix.String() + name
}

// localGoType returns a Go type with every part named in the generated package written
// without its import path.
//
// Parts nested sqlmodel.MaxTypeDepth or more levels deep keep their import path, as
// goTypeTooDeep reports and the depth diagnostics warn about.
//
// Takes goType (gomodel.GoType) which is the Go type.
// Takes packagePath (string) which is the generated package's import path, or empty.
//
// Returns gomodel.GoType which is the Go type, sharing no composite with the original
// when one of its parts changed.
func localGoType(goType gomodel.GoType, packagePath string) gomodel.GoType {
	return localGoTypeAt(goType, packagePath, 0)
}

// localGoTypeAt localises a Go type nested at a depth, as localGoType describes.
//
// Takes goType (gomodel.GoType) which is the Go type.
// Takes packagePath (string) which is the generated package's import path, or empty.
// Takes depth (int) which gives the nesting depth, starting at zero for the root.
//
// Returns gomodel.GoType which is the Go type, unchanged at or past the depth limit.
func localGoTypeAt(goType gomodel.GoType, packagePath string, depth int) gomodel.GoType {
	if packagePath == "" || depth >= sqlmodel.MaxTypeDepth {
		return goType
	}
	if goType.Package == packagePath {
		goType.Package = ""
	}
	if goType.Composite != nil {
		goType.Composite = localComposite(*goType.Composite, packagePath, depth+1)
	}
	return goType
}

// localComposite localises the parts of a composite Go type, as localGoType describes.
//
// Takes composite (gomodel.GoComposite) which is a copy of the composite.
// Takes packagePath (string) which is the generated package's import path.
// Takes depth (int) which is how deeply the composite's parts are nested.
//
// Returns *gomodel.GoComposite which is a new composite, sharing no part with the
// original.
func localComposite(composite gomodel.GoComposite, packagePath string, depth int) *gomodel.GoComposite {
	if composite.Key != nil {
		composite.Key = new(localGoTypeAt(*composite.Key, packagePath, depth))
	}
	if composite.Value != nil {
		composite.Value = new(localGoTypeAt(*composite.Value, packagePath, depth))
	}
	if composite.Fields != nil {
		fields := make([]gomodel.GoField, len(composite.Fields))
		for index, field := range composite.Fields {
			field.Type = localGoTypeAt(field.Type, packagePath, depth)
			fields[index] = field
		}
		composite.Fields = fields
	}
	if composite.Arguments != nil {
		arguments := make([]gomodel.GoType, len(composite.Arguments))
		for index, argument := range composite.Arguments {
			arguments[index] = localGoTypeAt(argument, packagePath, depth)
		}
		composite.Arguments = arguments
	}
	return &composite
}

// goTypeTooDeep reports whether a Go type nests key, value, field or argument types to
// sqlmodel.MaxTypeDepth or beyond, so localGoType stops before reaching the innermost
// part.
//
// Takes goType (*gomodel.GoType) which identifies the type to check, or is nil for no
// type.
//
// Returns bool which is true when a nested part sits at depth sqlmodel.MaxTypeDepth or
// deeper.
func goTypeTooDeep(goType *gomodel.GoType) bool {
	return goTypeDepthReaches(goType, 0)
}

// goTypeDepthReaches reports whether a Go type, or a part nested in it, sits at
// sqlmodel.MaxTypeDepth or deeper.
//
// Takes goType (*gomodel.GoType) which identifies the type to check, or is nil for no
// type.
// Takes depth (int) which is the type's own depth.
//
// Returns bool which is true when the type or a nested part sits at or past the limit.
func goTypeDepthReaches(goType *gomodel.GoType, depth int) bool {
	if goType == nil {
		return false
	}
	if depth >= sqlmodel.MaxTypeDepth {
		return true
	}
	composite := goType.Composite
	if composite == nil {
		return false
	}
	if goTypeDepthReaches(composite.Key, depth+1) || goTypeDepthReaches(composite.Value, depth+1) {
		return true
	}
	for index := range composite.Fields {
		if goTypeDepthReaches(&composite.Fields[index].Type, depth+1) {
			return true
		}
	}
	for index := range composite.Arguments {
		if goTypeDepthReaches(&composite.Arguments[index], depth+1) {
			return true
		}
	}
	return false
}

// localiseSlots writes every type slot's Go types without the generated package's import
// path.
//
// Takes slots (*gomodel.TypeSlots) which are updated in place.
// Takes packagePath (string) which is the generated package's import path.
func localiseSlots(slots *gomodel.TypeSlots, packagePath string) {
	for _, slot := range []*gomodel.TypeSlot{
		&slots.Decimal, &slots.Money, &slots.BigInt, &slots.JSON, &slots.Interval, &slots.TimeOfDay,
		&slots.IPAddress, &slots.Enum, &slots.Map, &slots.Struct, &slots.JSONScanInto,
	} {
		slot.NotNull = localGoType(slot.NotNull, packagePath)
		slot.Nullable = localGoType(slot.Nullable, packagePath)
	}
}
