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
	"context"
	"errors"
	"go/ast"
	"testing"

	"github.com/stretchr/testify/require"
	"piko.sh/goastutil"

	"seagull.sh/seagull/internal/emit"
	"seagull.sh/seagull/internal/gogen/goast"
	"seagull.sh/seagull/internal/sqlmodel"
)

func envelopeRule(name string, sites BindSite, applies func(*sqlmodel.QueryParameter) bool) BindRule {
	return BindRule{
		Name:    name,
		Sites:   sites,
		Applies: applies,
		Wrap: func(access ast.Expr, _ *sqlmodel.QueryParameter, _ BindTarget) ast.Expr {
			return goastutil.CallExpr(goastutil.CachedIdent(name), access)
		},
	}
}

func everyParameter(*sqlmodel.QueryParameter) bool { return true }

func fixedReader(reading ColumnReading) Capabilities {
	return Capabilities{Reading: func(sqlmodel.SQLType) ColumnReading { return reading }}
}

func emissionWith(driver *Driver, queries ...*sqlmodel.AnalysedQuery) *PackagePlan {
	request := testRequest()
	request.Queries = queries
	return mustPlan(request, driver)
}

func mustPlan(request *emit.Request, driver *Driver) *PackagePlan {
	plan, err := NewPackagePlan(context.Background(), request, driver)
	if err != nil {
		panic(err)
	}
	return plan
}

func TestPlanSelectsConversionsBeforeFilesAndKeepsTheirImportTrackersIndependent(t *testing.T) {
	t.Parallel()
	calls := 0
	match := func(*sqlmodel.QueryParameter) bool { calls++; return true }
	query := lookupQuery()
	request := testRequest()
	request.Dialect = renderingInfo(dollarForm, dollarForm)
	request.Queries = []*sqlmodel.AnalysedQuery{query}
	plan, err := NewPackagePlan(t.Context(), request, &Driver{Binds: BindRules{envelopeRule("wrap", BindValue|BindElement|BindPositional, match)}})
	require.NoError(t, err)
	plannedCalls := calls
	require.Positive(t, plannedCalls)
	for range 2 {
		tracker := goast.NewImportTracker()
		file, err := plan.Query(query, tracker)
		require.NoError(t, err)
		require.Same(t, tracker, file.Imports)
		require.Equal(t, "wrap", file.Binding(&query.Parameters[0], BindElement).Envelope.Name)
		require.Equal(t, "wrap", file.ArgumentBinding(&file.Rendered, 0).Envelope.Name)
		_, err = plan.ColumnReads(query)
		require.NoError(t, err)
	}
	require.Equal(t, plannedCalls, calls)
}

func TestCancelledPlanRetainsItsCauseEvenWithoutQueries(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancelCause(t.Context())
	cause := errors.New("cancel package plan")
	cancel(cause)
	_, err := NewPackagePlan(ctx, testRequest(), &Driver{})
	require.ErrorIs(t, err, cause)
}

func TestQueryBindsAParameterThroughTheFirstMatchingRule(t *testing.T) {
	t.Parallel()

	slices := func(parameter *sqlmodel.QueryParameter) bool { return parameter.IsSlice }
	testCases := []struct {
		name       string
		rules      BindRules
		parameter  sqlmodel.QueryParameter
		bound      string
		positional string
		element    string
	}{
		{name: "a driver binding values as they are", rules: nil, parameter: sqlmodel.QueryParameter{Name: "id"},
			bound: "id", positional: "id", element: "id"},
		{name: "a driver with an envelope", rules: BindRules{envelopeRule("envelope", BindValue, everyParameter)},
			parameter: sqlmodel.QueryParameter{Name: "id"}, bound: "envelope(id)", positional: "id", element: "id"},
		{name: "a driver with a positional envelope", rules: BindRules{
			envelopeRule("envelope", BindValue, everyParameter), envelopeRule("positional", BindPositional, everyParameter),
		}, parameter: sqlmodel.QueryParameter{Name: "id"}, bound: "envelope(id)", positional: "positional(id)", element: "id"},
		{name: "an earlier rule winning", rules: BindRules{
			envelopeRule("first", BindValue|BindElement, slices), envelopeRule("second", BindValue|BindElement, everyParameter),
		}, parameter: sqlmodel.QueryParameter{Name: "ids", IsSlice: true}, bound: "first(id)", positional: "id", element: "first(id)"},
		{name: "a later rule taking what the earlier one leaves", rules: BindRules{
			envelopeRule("first", BindValue, slices), envelopeRule("second", BindValue, everyParameter),
		}, parameter: sqlmodel.QueryParameter{Name: "id"}, bound: "second(id)", positional: "id", element: "id"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			emission := emissionWith(&Driver{Binds: testCase.rules})
			query := &Query{
				Analysed: &sqlmodel.AnalysedQuery{Parameters: []sqlmodel.QueryParameter{testCase.parameter}},
				Imports:  goast.NewImportTracker(),
				binder:   &emission.queryBinder,
			}
			query.bindings = query.planBindings(make(map[string]bool))
			parameter := &query.Analysed.Parameters[0]
			for site, want := range map[BindSite]string{BindValue: testCase.bound, BindPositional: testCase.positional, BindElement: testCase.element} {
				bound := query.Bind(query.Binding(parameter, site), goastutil.CachedIdent("id"), nil)
				require.Equal(t, want, renderExpression(t, bound), "site %d", site)
			}
		})
	}
}

func TestBindRulesUsesTheEnvelopeAParameterBindsThrough(t *testing.T) {
	t.Parallel()

	rules := BindRules{
		envelopeRule("lists", BindElement, func(parameter *sqlmodel.QueryParameter) bool { return parameter.IsSlice }),
		envelopeRule("values", BindValue, everyParameter),
	}
	scalar := &sqlmodel.AnalysedQuery{Parameters: []sqlmodel.QueryParameter{{Name: "id"}}}
	slice := &sqlmodel.AnalysedQuery{Parameters: []sqlmodel.QueryParameter{{Name: "ids", IsSlice: true}}}

	for _, q := range []*sqlmodel.AnalysedQuery{scalar, slice} {
		q.Template = sqlmodel.SQLTemplate{Segments: []sqlmodel.SQLSegment{textSegment("SELECT 1")}}
	}
	scalar.Name, slice.Name = "Scalar", "List"
	request := testRequest()
	request.Dialect = renderingInfo(dollarForm, dollarForm)
	request.Queries = []*sqlmodel.AnalysedQuery{scalar}
	plan := mustPlan(request, &Driver{Binds: rules})
	require.True(t, plan.UsesBinding("values"))
	require.False(t, plan.UsesBinding("lists"))
	request.Queries = append(request.Queries, slice)
	plan = mustPlan(request, &Driver{Binds: rules})
	require.True(t, plan.UsesBinding("lists"))
	require.False(t, plan.UsesBinding("absent"))
}

func TestEmissionReadsAColumnAsTheDriversReaderSays(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		reader Capabilities
		name   string
		want   ColumnReading
	}{
		{name: "a driver with no reader", reader: Capabilities{}, want: ColumnReadAsIs},
		{name: "a driver reading JSON", reader: fixedReader(ColumnReadAsJSON), want: ColumnReadAsJSON},
		{name: "a driver converting", reader: fixedReader(ColumnReadConverted), want: ColumnReadConverted},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			emission := emissionWith(&Driver{Capabilities: testCase.reader})

			require.Equal(t, testCase.want, emission.Reading(sqlmodel.SQLType{Category: sqlmodel.TypeCategoryText}))
		})
	}
}

func TestEmissionRunsAReadOnlyQueryOnTheReaderAndAnyOtherOnTheWriter(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name     string
		want     string
		readOnly bool
	}{
		{name: "a read-only query", readOnly: true, want: "reader"},
		{name: "a query that writes", readOnly: false, want: "writer"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			emission := emissionWith(&Driver{Connection: Connection{Reader: "reader", Writer: "writer"}})

			require.Equal(t, testCase.want, emission.ConnectionField(&sqlmodel.AnalysedQuery{ReadOnly: testCase.readOnly}))
		})
	}
}

func TestPackageNamesBelongToTheOriginalQuerySet(t *testing.T) {
	t.Parallel()

	first := &sqlmodel.AnalysedQuery{Name: "GetBoat", Filename: "boats.sql", Command: sqlmodel.QueryCommandExec}
	added := &sqlmodel.AnalysedQuery{Name: "ListBoats", Filename: "boats.sql", Command: sqlmodel.QueryCommandExec}
	foreign := &sqlmodel.AnalysedQuery{Name: "Elsewhere", Filename: "other.sql", Command: sqlmodel.QueryCommandExec}
	first.Template = sqlmodel.SQLTemplate{Segments: []sqlmodel.SQLSegment{textSegment("SELECT 1")}}
	request := testRequest()
	request.Queries = []*sqlmodel.AnalysedQuery{first}
	request.Dialect = renderingInfo(dollarForm, dollarForm)
	emission := mustPlan(request, &Driver{})

	testCases := []struct {
		query *sqlmodel.AnalysedQuery
		name  string
		want  string
	}{
		{name: "a query the plan names", query: first, want: "GetBoat"},
		{name: "a query added to the request since", query: added, want: ""},
		{name: "a query the request does not hold", query: foreign, want: ""},
	}
	request.Queries = append(request.Queries, added)
	require.Len(t, emission.Request.Queries, 1)

	for _, testCase := range testCases {
		naming := emission.Naming(testCase.query)
		if testCase.want == "" {
			require.Nil(t, naming, testCase.name)
			continue
		}
		require.NotNil(t, naming, testCase.name)
		require.Equal(t, testCase.want, naming.Method, testCase.name)
	}
}

func TestScalarCastRequiresAPureConversion(t *testing.T) {
	t.Parallel()
	cast := BindRule{Name: "int64"}
	for _, tc := range []struct {
		b    ParameterBinding
		want string
	}{
		{ParameterBinding{}, ""},
		{ParameterBinding{Envelope: &cast}, "int64"},
		{ParameterBinding{Envelope: &cast, NonNil: true}, ""},
		{ParameterBinding{Envelope: &cast, Enums: true}, ""},
		{ParameterBinding{Envelope: &cast, ArrayText: true}, ""},
		{ParameterBinding{Envelope: &cast, JSONList: true}, ""},
	} {
		require.Equal(t, tc.want, tc.b.ScalarCast())
	}

	callback := envelopeRule("int64", BindValue, everyParameter)
	require.Empty(t, (ParameterBinding{Envelope: &callback}).ScalarCast())
}
