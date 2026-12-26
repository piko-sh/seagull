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

package catalogue

import (
	"cmp"
	"context"
	"reflect"
	"slices"

	"seagull.sh/seagull/internal/diag"
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/resolve"
	"seagull.sh/seagull/internal/sqlmodel"
)

// maxArgumentReadingRounds bounds how often the readings are taken again. One round more
// than the longest chain of functions that read their arguments through each other
// settles them, and a longer chain leaves the arguments at its far end untyped.
const maxArgumentReadingRounds = 16

// recordArgumentReadings records how the functions of a finished catalogue read the
// arguments they declare no type for.
//
// The dialect shows a body with placeholders in place of its arguments. The readings wait
// for the last migration because a body follows later changes of the tables it reads, and
// they repeat while one changes because a body can pass an argument on to another such
// function.
//
// Returns []diag.SourceError which holds an error for each body whose analysis panicked.
func (b *catalogueBuilder) recordArgumentReadings(ctx context.Context) []diag.SourceError {
	if b.bound.ArgumentReadings == nil {
		return nil
	}
	pending := b.functionsWithUntypedArguments()
	b.statementDiagnostics = nil
	for range maxArgumentReadingRounds {
		changed := false
		for _, function := range pending {
			if ctx.Err() != nil {
				return b.statementDiagnostics
			}
			readings := b.argumentReadings(ctx, function)
			if !reflect.DeepEqual(function.ArgumentReadings, readings) {
				function.ArgumentReadings, changed = readings, true
			}
		}
		if !changed || len(b.statementDiagnostics) > 0 {
			break
		}
	}
	return b.statementDiagnostics
}

// functionsWithUntypedArguments lists the functions that declare an argument without a
// type, in the order the migrations declare them.
//
// Returns []*sqlmodel.Function which holds the functions.
func (b *catalogueBuilder) functionsWithUntypedArguments() []*sqlmodel.Function {
	var functions []*sqlmodel.Function
	for _, schema := range b.catalogue.Schemas {
		for _, overloads := range schema.Functions {
			for _, function := range overloads {
				if function != nil && slices.ContainsFunc(function.Arguments, func(argument sqlmodel.FunctionArgument) bool {
					return argument.DeclaresNoType()
				}) {
					functions = append(functions, function)
				}
			}
		}
	}
	slices.SortFunc(functions, func(left, right *sqlmodel.Function) int {
		return cmp.Or(
			cmp.Compare(left.Origin.Index, right.Origin.Index),
			cmp.Compare(left.Origin.Statement, right.Origin.Statement),
			cmp.Compare(left.Schema, right.Schema),
			cmp.Compare(left.Name, right.Name),
		)
	})
	return functions
}

// argumentReadings types the arguments of one function from its body. A body that does
// not parse or analyse leaves them untyped.
//
// Takes function (*sqlmodel.Function) which is the function.
//
// Returns []sqlmodel.ArgumentReading which holds a reading for each argument, or nil when
// the body types none.
func (b *catalogueBuilder) argumentReadings(ctx context.Context, function *sqlmodel.Function) []sqlmodel.ArgumentReading {
	var parameters []sqlmodel.QueryParameter
	b.statement = statementSite{filename: function.Origin.Filename, line: 0}
	readError := b.guardBody(ctx, function, "typing the arguments of", func() error {
		query, reads := b.bound.ArgumentReadings.ArgumentReadingQuery(ctx, function)
		if !reads {
			return nil
		}
		var err error
		parameters, err = b.queryParameters(ctx, query)
		return err
	})
	if readError != nil {
		b.logBodyFallback(ctx, "function arguments stay untyped; the body does not analyse with placeholders", function, readError)
		return nil
	}
	var readings []sqlmodel.ArgumentReading
	for index := range parameters {
		position := parameters[index].Number - 1
		if position < 0 || position >= len(function.Arguments) {
			continue
		}
		if readings == nil {
			readings = make([]sqlmodel.ArgumentReading, len(function.Arguments))
			for slot := range readings {
				readings[slot].Type = sqlmodel.NewSQLType(sqlmodel.TypeCategoryUnknown, "")
			}
		}
		readings[position] = sqlmodel.ArgumentReading{Type: parameters[index].SQLType, Nullable: parameters[index].Nullable}
	}
	return readings
}

// queryParameters types the placeholders of one query against the catalogue as it stands.
// A placeholder with a problem of its own keeps the type found for it.
//
// Takes query (string) which is the query.
//
// Returns []sqlmodel.QueryParameter which holds the parameters, or nil when the text is
// not exactly one query.
// Returns error when the dialect cannot parse or analyse the query.
func (b *catalogueBuilder) queryParameters(ctx context.Context, query string) ([]sqlmodel.QueryParameter, error) {
	statements, err := b.engine.ParseStatements(ctx, query)
	if err != nil || len(statements) != 1 {
		return nil, err
	}
	var analysis *ast.RawQueryAnalysis
	if analysis, err = b.engine.AnalyseQuery(ctx, b.catalogue, statements[0]); err != nil || analysis == nil {
		return nil, err
	}
	if problem := resolve.ValidateAnalysis(analysis); problem != nil {
		return nil, problem
	}
	typing := resolve.NewCatalogueResolver(b.bound, b.catalogue).ForQuery()
	scope := typing.NewRootScope(resolve.ScopeKindQuery)
	if problems := typing.ScopeBuilder().BuildQueryScope(ctx, analysis, scope); len(problems) > 0 {
		return nil, problems[0]
	}
	parameters, _ := typing.ResolveParameters(ctx, analysis, scope, nil)
	return parameters, nil
}
