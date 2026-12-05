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
	"cmp"
	"context"
	"go/ast"
	"slices"

	"piko.sh/goastutil"

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/emit"
	"seagull.sh/seagull/internal/emit/emitkit"
	"seagull.sh/seagull/internal/sqlmodel"
)

// PackagePlan fixes the package's naming, query renderings, reads and bindings before its
// files are built. Each generated file owns its import tracker and declarations.
type PackagePlan struct {
	// Request holds the public SQL product and the generation-side type mappings.
	Request *emit.Request

	// Driver supplies the rules selected for the generated package.
	Driver *Driver

	// Vocabulary supplies configured identifiers to every file.
	Vocabulary Vocabulary

	// names maps input queries to their persisted method and field names.
	names map[*sqlmodel.AnalysedQuery]*emit.QueryNaming

	// queries holds each query's planned SQL and conversion rules, independent of files.
	queries map[*sqlmodel.AnalysedQuery]*Query

	// usedBindings names the driver envelopes selected for the generated package.
	usedBindings map[string]bool

	// queryBinder supplies driver policy to query bindings.
	queryBinder queryBinder
}

// NewPackagePlan plans each query exactly once in filename and query-name order. The
// request provides the SQL product and Go type overlay, and the driver provides its bind
// and read rules.
//
// Takes request (*emit.Request) which is independently named if it lacks a naming plan.
// Takes driver (*Driver) which selects the execution and type conversions.
//
// Returns *PackagePlan which can be shared by independent file builders.
// Returns error when the request cannot be rendered or the context is done.
func NewPackagePlan(ctx context.Context, request *emit.Request, driver *Driver) (*PackagePlan, error) {
	if err := context.Cause(ctx); err != nil {
		return nil, err
	}
	planned, _ := WithNamingPlan(request)
	snapshot := *planned
	snapshot.Queries = slices.Clone(planned.Queries)
	p := packageSettings(&snapshot, driver)
	p.names = queryNames(&snapshot)
	p.usedBindings = make(map[string]bool)
	p.queries = make(map[*sqlmodel.AnalysedQuery]*Query, len(snapshot.Queries))
	seen := sqlTexts{exact: make(map[string]bool), stems: make(map[string]bool)}
	for _, input := range PlanOrder(snapshot.Queries) {
		if err := context.Cause(ctx); err != nil {
			return nil, err
		}
		q, err := p.planQuery(input)
		if err != nil {
			return nil, err
		}
		if snapshot.Style.QueryNames.Enabled && seen.claim(driver, q) {
			q.prefixSQL(emitkit.CommentLine(p.Dialect(), q.Naming.Label))
		}
		p.queries[input] = q
	}
	return p, nil
}

// packageSettings supplies the request's driver and type rules. A preflight check that
// only tests column rewrites needs neither rendered SQL nor generated names.
//
// Takes request (*emit.Request) which supplies the package settings and analysed queries.
// Takes driver (*Driver) which supplies the driver's generation rules.
//
// Returns *PackagePlan which carries the request and driver settings.
func packageSettings(request *emit.Request, driver *Driver) *PackagePlan {
	vocabulary := NewVocabulary(request)
	return &PackagePlan{
		Request:      request,
		Driver:       driver,
		Vocabulary:   vocabulary,
		names:        nil,
		queries:      nil,
		usedBindings: nil,
		queryBinder:  queryBinder{driver: driver, vocabulary: vocabulary, execution: request.Dialect.Placeholders.Execution},
	}
}

// RewriteChecker supplies the selected driver's preflight check for a result projection.
//
// Takes request (*emit.Request) which provides the analysed columns and Go mappings.
// Takes driver (*Driver) which selects the conversion rules.
//
// Returns func(*sqlmodel.AnalysedQuery) []emit.Problem which checks a single query.
func RewriteChecker(request *emit.Request, driver *Driver) func(*sqlmodel.AnalysedQuery) []emit.Problem {
	return packageSettings(request, driver).RewriteRefusals
}

// Dialect returns the dialect the queries were analysed with.
//
// Returns *dialect.Facts which describes the dialect.
func (e *PackagePlan) Dialect() *dialect.Facts {
	return &e.Request.Dialect
}

// Naming returns the declared identifiers planned for a query.
//
// Takes query (*sqlmodel.AnalysedQuery) which identifies the query.
//
// Returns *emit.QueryNaming which is nil for a query outside the generated package.
func (e *PackagePlan) Naming(query *sqlmodel.AnalysedQuery) *emit.QueryNaming { return e.names[query] }

// UsesBinding reports whether a query can bind through a named driver envelope.
//
// Takes name (string) which identifies the driver's rule.
//
// Returns bool which is true for a selected value, positional or slice-element rule.
func (e *PackagePlan) UsesBinding(name string) bool { return e.usedBindings[name] }

// BindRuntimeArguments adapts caller-supplied builder values for the selected driver.
//
// Takes access (ast.Expr) which reads the argument slice.
//
// Returns ast.Expr which retains the input expression when no conversion is required.
func (e *PackagePlan) BindRuntimeArguments(access ast.Expr) ast.Expr {
	for _, helper := range e.Driver.Capabilities.RuntimeArguments {
		access = goastutil.CallExpr(goastutil.CachedIdent(helper), access)
	}
	return access
}

// Reading returns how the generated code reads an output column of a SQL type.
//
// Takes sqlType (sqlmodel.SQLType) which is the column's SQL type.
//
// Returns ColumnReading which is the driver's reading, or ColumnReadAsIs when it has no
// reader.
func (e *PackagePlan) Reading(sqlType sqlmodel.SQLType) ColumnReading {
	if e.Driver.Capabilities.Reading == nil {
		return ColumnReadAsIs
	}
	return e.Driver.Capabilities.Reading(sqlType)
}

// ConnectionField returns the Queries field a query runs on, the reader for a read-only
// query and the writer for any other.
//
// Takes query (*sqlmodel.AnalysedQuery) which is the query.
//
// Returns string which is the field's name.
func (e *PackagePlan) ConnectionField(query *sqlmodel.AnalysedQuery) string {
	if query.ReadOnly {
		return e.Driver.Connection.Reader
	}
	return e.Driver.Connection.Writer
}

// WithNamingPlan returns a request holding a naming plan and any problems found while
// planning it.
//
// A request that holds a plan is returned unchanged, with no problems. Otherwise, the
// result is a copy holding a plan made with the default reservation. A query whose names
// cannot be planned is left without names, and the problems explain why.
//
// Takes request (*emit.Request) which is the request being emitted. WithNamingPlan does
// not change it.
//
// Returns *emit.Request which holds a naming plan.
// Returns []emit.Problem which holds the problems planning met, or nil.
func WithNamingPlan(request *emit.Request) (*emit.Request, []emit.Problem) {
	if HoldsNamingPlan(request) {
		return request, nil
	}
	planned := *request
	var problems []emit.Problem
	planned.Naming, problems = emitkit.PlanPackage(&planned, emitkit.DefaultReservation(&planned.Dialect, &planned.Style), emitkit.StyleNames(&planned.Style))
	return &planned, problems
}

// HoldsNamingPlan reports whether a request holds a naming plan, one that maps the
// imports, as every plan does, and holds names for as many queries as the request has.
//
// Takes request (*emit.Request) which is the request.
//
// Returns bool which is true when the request holds a plan.
func HoldsNamingPlan(request *emit.Request) bool {
	return request.Naming.Imports != nil && len(request.Naming.Queries) == len(request.Queries)
}

// PlanOrder returns queries in the naming plan's order, by source file, then name, then
// their order in the request. Package-wide lists of queries follow it, such as the
// query-names lookup and the prepared statements, so reordering a file's queries leaves
// the generated code as it was.
//
// Takes queries ([]*sqlmodel.AnalysedQuery) which are the queries. PlanOrder does not
// change the slice.
//
// Returns []*sqlmodel.AnalysedQuery which holds the queries in the plan's order.
func PlanOrder(queries []*sqlmodel.AnalysedQuery) []*sqlmodel.AnalysedQuery {
	ordered := slices.Clone(queries)
	slices.SortStableFunc(ordered, func(left, right *sqlmodel.AnalysedQuery) int {
		return cmp.Or(cmp.Compare(left.Filename, right.Filename), cmp.Compare(left.Name, right.Name))
	})
	return ordered
}

// queryNames maps each of a planned request's queries to its names.
//
// Takes request (*emit.Request) which holds the queries and the plan.
//
// Returns map[*sqlmodel.AnalysedQuery]*emit.QueryNaming which maps each query the plan
// names to its names.
func queryNames(request *emit.Request) map[*sqlmodel.AnalysedQuery]*emit.QueryNaming {
	names := make(map[*sqlmodel.AnalysedQuery]*emit.QueryNaming, len(request.Queries))
	for index, query := range request.Queries {
		if index < len(request.Naming.Queries) && request.Naming.Queries[index].Method != "" {
			names[query] = &request.Naming.Queries[index]
		}
	}
	return names
}
