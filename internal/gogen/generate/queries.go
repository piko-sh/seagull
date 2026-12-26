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
	"errors"
	"fmt"
	"go/ast"
	"maps"
	"slices"
	"strings"

	"seagull.sh/seagull/internal/emit"
	"seagull.sh/seagull/internal/emit/emitkit"
	"seagull.sh/seagull/internal/gogen"
	"seagull.sh/seagull/internal/gogen/dynamic"
	"seagull.sh/seagull/internal/gogen/goast"
	"seagull.sh/seagull/internal/gogen/methods"
	"seagull.sh/seagull/internal/gomodel"
	"seagull.sh/seagull/internal/observe"
	"seagull.sh/seagull/internal/parallel"
	"seagull.sh/seagull/internal/sqlmodel"
)

const (
	// paragraphMarker is the bare line comment that parts two paragraphs of a doc comment.
	paragraphMarker = "//"
)

var (
	// errNoDeclaration reports a driver's builder that returned no declaration and no error.
	errNoDeclaration = errors.New("no declaration")
)

// queryFile holds the declarations, imports and table entries of one Go source file.
type queryFile struct {
	// tracker tracks this file's imports.
	tracker *goast.ImportTracker

	// qualifiers maps import paths to local qualifiers.
	qualifiers map[string]string

	// name names the generated query file.
	name string

	// tables records lookup table references in this file.
	tables gogen.TableReferences

	// declarations lists declarations for this file.
	declarations []ast.Decl
}

// packageDeclarations collects the files' declarations and names in stable file order.
type packageDeclarations struct {
	// tables holds package-wide lookup tables.
	tables gogen.LookupTables

	// qualifiers maps imported packages to their qualifiers.
	qualifiers map[string]string

	// referenced records names referenced by generated code.
	referenced map[string]struct{}

	// queries lists generated query declarations.
	queries []ast.Decl
}

// collect records a finished file's declarations and the identifiers it refers to.
//
// Takes file (queryFile) which is independent of every other generated file.
func (d *packageDeclarations) collect(file queryFile) {
	d.queries = append(d.queries, file.declarations...)
	if d.referenced == nil {
		d.referenced = make(map[string]struct{})
	}
	maps.Copy(d.referenced, goast.UnqualifiedIdentifiers(file.declarations))
	if d.qualifiers == nil {
		d.qualifiers = make(map[string]string)
	}
	maps.Copy(d.qualifiers, file.qualifiers)
}

// emitQueries generates the query files of a package, one per query source file, and the
// helper files every package with such queries shares.
//
// Takes emission (*gogen.PackagePlan) which is the package's generation.
// Takes declarations (*packageDeclarations) which collects declarations for the package.
//
// Returns []gomodel.GeneratedFile which holds the query files, then the helper files.
// Returns error when a query cannot be generated or the context is done before a file is.
func emitQueries(ctx context.Context, emission *gogen.PackagePlan, declarations *packageDeclarations) ([]gomodel.GeneratedFile, error) {
	queries := emission.Request.Queries
	if len(queries) == 0 {
		return nil, nil
	}

	grouped := methods.GroupQueriesByFilename(queries)
	filenames := slices.Sorted(maps.Keys(grouped))

	parallelFiles := !observe.Attached(ctx)
	mapper, ok := emission.Request.Types.(gomodel.ConcurrentTypeResolver)
	plans, err := parallel.Map(len(filenames), parallel.Workers(parallelFiles && emission.Driver.ConcurrentFiles && ok && mapper.ConcurrentTypeResolution()), func(i int) (queryFile, error) {
		filename := filenames[i]
		if err := stopped(ctx, filename); err != nil {
			return queryFile{}, err
		}
		return planQueryFile(emission, filename, grouped[filename])
	})
	if err != nil {
		return nil, err
	}
	for i := range plans {
		declarations.tables.Collect(&plans[i].tables)
		declarations.collect(plans[i])
	}
	if emission.Driver.Connection.DirectRowStore {
		qualifyRowSize(emission, declarations, plans)
	}
	return parallel.Map(len(plans), parallel.Workers(parallelFiles), func(i int) (gomodel.GeneratedFile, error) {
		if err := stopped(ctx, plans[i].name); err != nil {
			return gomodel.GeneratedFile{}, err
		}
		return plans[i].render(ctx, emission)
	})
}

// qualifyRowSize chooses a collision-free import qualifier for the generated row size
// check.
//
// Takes emission (*gogen.PackagePlan) which supplies the package generation plan.
// Takes declarations (*packageDeclarations) which collects declarations for the package.
// Takes plans ([]queryFile) which contains one plan per query file.
func qualifyRowSize(emission *gogen.PackagePlan, declarations *packageDeclarations, plans []queryFile) {
	if _, pending := declarations.referenced[""]; !pending {
		return
	}
	request := emission.Request
	reserved := emitkit.DefaultReservation(emission.Dialect(), &request.Style).Declarations
	reserved = append(reserved, request.Naming.Interface, emit.InlineNullTypeName,
		emit.InlineNullOfName, emit.InlineNullFromName, emit.InlineJSONTypeName)
	if request.Style.QueryNames.Enabled {
		reserved = append(reserved, request.Style.QueryNames.Function)
	}
	reserved = slices.AppendSeq(reserved, maps.Values(request.Naming.Imports))
	name := cmp.Or(request.Style.PackageNames["unsafe"], "unsafe")
	qualifier := goast.ClaimUnique(name, make(map[string]int), func(candidate string) bool {
		_, used := declarations.referenced[candidate]
		return !used && !slices.Contains(reserved, candidate)
	})
	for i := range plans {
		plans[i].tracker.QualifyUnsafe(qualifier)
	}
}

// planQueryFile builds the declarations of the queries from one source SQL file, ordered
// by name, under the name the naming plan gives it, referring to every import by the
// package-wide qualifier the plan gives it.
//
// Takes emission (*gogen.PackagePlan) which is the package's generation.
// Takes filename (string) which is the source SQL filename.
// Takes fileQueries ([]*sqlmodel.AnalysedQuery) which are the queries from this file.
//
// Returns queryFile which owns the declarations and lookup entries.
// Returns error when a query cannot be generated.
func planQueryFile(emission *gogen.PackagePlan, filename string, fileQueries []*sqlmodel.AnalysedQuery) (queryFile, error) {
	fileQueries = slices.Clone(fileQueries)
	slices.SortFunc(fileQueries, func(left, right *sqlmodel.AnalysedQuery) int {
		return cmp.Compare(left.Name, right.Name)
	})

	tracker := goast.NewPlannedImportTracker(emission.Request.Naming.Imports)
	tracker.AddImport("context")

	var tables gogen.TableReferences
	declarations := make([]ast.Decl, 0, len(fileQueries))
	for _, query := range fileQueries {
		queryDeclarations, err := queryDeclarations(emission, query, tracker, &tables)
		if err != nil {
			return queryFile{}, fmt.Errorf("query %s in %s: %w", query.Name, filename, err)
		}
		declarations = append(declarations, queryDeclarations...)
	}

	return queryFile{name: queryFileName(emission, filename), tracker: tracker, declarations: declarations, qualifiers: tracker.Qualifiers(), tables: tables}, nil
}

// render formats a fully planned file. The declarations, indexes and import tracker
// belong to this file, so another file may render independently.
//
// Takes emission (*gogen.PackagePlan) which supplies the package generation plan.
//
// Returns gomodel.GeneratedFile which contains the generated query file.
// Returns error when formatting fails.
func (f *queryFile) render(ctx context.Context, emission *gogen.PackagePlan) (gomodel.GeneratedFile, error) {
	_, finish := observe.From(ctx).Start(ctx, observe.StageFormat)
	content, err := goast.FormatFileWithAST(emission.Request.Package, f.tracker, slices.Clone(f.declarations), emission.Request.Style.ModernIdioms)
	finish(err)
	if err != nil {
		return gomodel.GeneratedFile{}, fmt.Errorf("formatting query file %s: %w", f.name, err)
	}
	return gomodel.GeneratedFile{Name: f.name, Content: content}, nil
}

// queryFileName returns the name of the generated file holding a source file's queries,
// which is the name the naming plan gives it, or the source file's stem with .sql.go when
// the plan names none.
//
// Takes emission (*gogen.PackagePlan) which holds the plan.
// Takes filename (string) which is the source SQL filename.
//
// Returns string which is the generated file's name.
func queryFileName(emission *gogen.PackagePlan, filename string) string {
	if name, ok := emission.Request.Naming.Files[filename]; ok {
		return name
	}
	return strings.TrimSuffix(filename, ".sql") + ".sql.go"
}

// queryDeclarations returns every declaration of one query (its SQL constant, its
// parameter and row structs, and its method or runtime builder). A query whose rows are
// read into a struct another declaration declares, a table's model or a shared row type,
// declares no row struct.
//
// Takes emission (*gogen.PackagePlan) which is the package's generation.
// Takes analysed (*sqlmodel.AnalysedQuery) which defines the query to emit.
// Takes tracker (*goast.ImportTracker) which records the imports for the generated file.
// Takes tables (*gogen.TableReferences) which records the query's lookup table
// references.
//
// Returns []ast.Decl which contains the declarations for this query.
// Returns error when the query cannot be rendered or its method cannot be generated.
func queryDeclarations(emission *gogen.PackagePlan, analysed *sqlmodel.AnalysedQuery, tracker *goast.ImportTracker, tables *gogen.TableReferences) ([]ast.Decl, error) {
	query, err := emission.Query(analysed, tracker)
	if err != nil {
		return nil, err
	}
	query.Tables = tables
	if err := methods.CheckColumnsReadable(emission, query); err != nil {
		return nil, err
	}
	declarations := []ast.Decl{methods.BuildConstant(query.Naming.SQLConstant, query.Rendered.SQL)}

	switch {
	case analysed.IsDynamic && !analysed.DynamicRuntime:
		declarations = append(declarations, dynamic.BuildDynamicDeclarations(query, emission.Request.Style.AlignFields)...)
	case query.Naming.Params != "":
		declarations = append(declarations, methods.BuildParamsStruct(query, paramsStructParameters(analysed), emission.Request.Style.AlignFields))
	}

	switch {
	case query.Naming.SharedRow:
	case methods.HasOutputColumns(analysed):
		declarations = append(declarations, methods.BuildOutputStructs(emission, query)...)
	case query.Naming.Row != "" && methods.RequiresRowType(analysed):
		declarations = append(declarations, methods.EmptyRowStruct(query.Naming.Row))
	}

	if analysed.DynamicRuntime {
		declarations = append(declarations, dynamic.BuildRuntimeBuilderDeclarations(emission, query)...)
		documentMethod(emission, query, declarations)
		labelErrors(emission, query, declarations)
		return declarations, nil
	}
	method, err := queryMethod(emission, query)
	if err != nil {
		return nil, err
	}
	if method == nil {
		return nil, fmt.Errorf("%w: the driver generated no method for command %s", errNoDeclaration, analysed.Command)
	}
	declarations = append(declarations, method)
	documentMethod(emission, query, declarations)
	labelErrors(emission, query, declarations)
	return declarations, nil
}

// labelErrors makes every exported method among a query's declarations return the errors
// it meets labelled with its name, when the style asks. The Queries method is labelled
// under the query's method name, and a runtime builder's terminal under that name and its
// own, such as SearchBoats.All.
//
// Takes emission (*gogen.PackagePlan) which holds the vocabulary and style.
// Takes query (*gogen.Query) which names the query's method.
// Takes declarations ([]ast.Decl) which are the query's declarations, and methods among
// them are changed in place.
func labelErrors(emission *gogen.PackagePlan, query *gogen.Query, declarations []ast.Decl) {
	if !emission.Vocabulary.WrapsErrors() {
		return
	}
	for _, declaration := range declarations {
		function, isFunction := declaration.(*ast.FuncDecl)
		if !isFunction || function.Recv == nil || !function.Name.IsExported() {
			continue
		}
		name := query.Naming.Method
		if function.Name.Name != name {
			name += "." + function.Name.Name
		}
		methods.LabelErrors(emission.Vocabulary, name, function)
	}
}

// documentMethod gives the Queries method of a query its description as a doc comment,
// when the style asks for doc comments and the query has a description, ahead of any doc
// comment the method already carries.
//
// Takes emission (*gogen.PackagePlan) which holds the style.
// Takes query (*gogen.Query) which is the query and names its method.
// Takes declarations ([]ast.Decl) which hold the query's declarations, the method among
// them, and the method is changed in place.
func documentMethod(emission *gogen.PackagePlan, query *gogen.Query, declarations []ast.Decl) {
	if !emission.Request.Style.DocComments {
		return
	}
	lines := emitkit.CommentLines(query.Analysed.Description)
	if len(lines) == 0 {
		return
	}
	for _, declaration := range declarations {
		function, isFunction := declaration.(*ast.FuncDecl)
		if !isFunction || function.Recv == nil || function.Name.Name != query.Naming.Method {
			continue
		}
		if function.Doc != nil {
			lines = append(lines, paragraphMarker)
			for _, comment := range function.Doc.List {
				lines = append(lines, comment.Text)
			}
		}
		function.Doc = goast.DocComment(lines)
		return
	}
}

// queryMethod returns the method of a query that is not a runtime builder, after the
// prelude of a dynamic query or none.
//
// Takes emission (*gogen.PackagePlan) which is the package's generation.
// Takes query (*gogen.Query) which is the query.
//
// Returns ast.Decl which is the method's declaration.
// Returns error when the method cannot be generated.
func queryMethod(emission *gogen.PackagePlan, query *gogen.Query) (ast.Decl, error) {
	prelude := methods.StaticPrelude(query)
	if query.Analysed.IsDynamic {
		dynamicPrelude, err := dynamic.Prelude(query)
		if err != nil {
			return nil, err
		}
		prelude = dynamicPrelude
	}
	return methods.Method(emission, query, prelude)
}

// paramsStructParameters returns a query's params-struct parameters.
//
// For a batch command, it copies the parameters and promotes each Nullable flag from
// SQLType.Nullable, so a {name:Nullable(T)} placeholder generates a pointer field. Every
// other command keeps its parameters unchanged.
//
// Takes query (*sqlmodel.AnalysedQuery) which provides the parameters and command.
//
// Returns []sqlmodel.QueryParameter which are the params, maybe nullability-promoted.
func paramsStructParameters(query *sqlmodel.AnalysedQuery) []sqlmodel.QueryParameter {
	if query.Command != sqlmodel.QueryCommandBatch {
		return query.Parameters
	}
	promoted := make([]sqlmodel.QueryParameter, len(query.Parameters))
	copy(promoted, query.Parameters)
	for index := range promoted {
		if promoted[index].SQLType.Nullable {
			promoted[index].Nullable = true
		}
	}
	return promoted
}
