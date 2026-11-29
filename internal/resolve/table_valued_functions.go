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

package resolve

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"seagull.sh/seagull/internal/diag"
	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/sqlmodel"
)

// argumentTyper types the arguments of a table-valued function call, giving the unknown
// category to an argument it cannot type.
type argumentTyper func(ctx context.Context, arguments []ast.Expression) []sqlmodel.SQLType

// scalarCallTyper types a call of a function that returns one value, written as a FROM
// item, as the one column it gives, named after the function, as
// dialect.Info.ScalarFunctionsInFrom describes.
//
// Unknown, set-returning and aggregate functions return false. An interrupted resolver
// returns the interruption error, and a recovered panic is returned as an *Error.
type scalarCallTyper func(ctx context.Context, functionName string, arguments []ast.Expression) (ast.ScopedColumn, bool, error)

// tableFunctionCall is one function call a FROM item reads columns from.
type tableFunctionCall struct {
	// functionName is the function's name as the reference writes it, optionally
	// schema-qualified.
	functionName string

	// columnName names the column a call of a function returning one value gives. It is the
	// item's alias for an item of one call, or empty to name it after the function.
	columnName string

	// arguments holds the call's arguments.
	arguments []ast.Expression
}

// callTypers types the calls of a FROM clause.
type callTypers struct {
	// selectOverload chooses the catalogue declaration for the call's arguments.
	selectOverload func(context.Context, tableFunctionCall) *sqlmodel.Function

	// arguments types the arguments of a call, and nil leaves them untyped.
	arguments argumentTyper

	// scalarCall types a call of a function that returns one value, and nil types none.
	scalarCall scalarCallTyper

	// recordTypes supplies the dialect rule for types written in a column definition list.
	recordTypes sqlmodel.RowTypeRelations
}

// overloadSelector defers matching until the dialect finds several catalogue signatures.
//
// Takes call (tableFunctionCall) which gives the written name and arguments.
//
// Returns dialect.FunctionOverloadSelector which chooses a signature, or nil when this
// pass has no argument resolver.
func (typers callTypers) overloadSelector(ctx context.Context, call tableFunctionCall) dialect.FunctionOverloadSelector {
	if typers.selectOverload == nil {
		return nil
	}
	return func() *sqlmodel.Function { return typers.selectOverload(ctx, call) }
}

// argumentTypes types the arguments of a call.
//
// Takes arguments ([]ast.Expression) which are the call's arguments.
//
// Returns []sqlmodel.SQLType which holds their types, or nil when no typer is set.
func (typers callTypers) argumentTypes(ctx context.Context, arguments []ast.Expression) []sqlmodel.SQLType {
	if typers.arguments == nil {
		return nil
	}
	return typers.arguments(ctx, arguments)
}

// resolveScalarCallColumn types a call of a function that returns one value, written as a
// FROM item, as the one column it gives, named after the function, and typed and as
// nullable as the call is in a select list.
//
// Takes functionName (string) which is the function's name as the reference writes it,
// optionally schema-qualified.
// Takes arguments ([]ast.Expression) which are the call's arguments.
// Takes scope (*ScopeChain) which resolves the arguments' names.
//
// Returns ast.ScopedColumn which is the column.
// Returns bool which is false for a function the resolver does not know, a set-returning
// function and an aggregate, and when the function's resolution failed.
// Returns error which is the interruption that stopped the dialect's resolver, the *Error
// a panic the dialect recovered is reported as, or nil.
func (r *TypeResolver) resolveScalarCallColumn(
	ctx context.Context,
	functionName string,
	arguments []ast.Expression,
	scope *ScopeChain,
) (ast.ScopedColumn, bool, error) {
	schema, name := splitFunctionName(functionName)
	callArguments := r.resolveCallArguments(ctx, arguments, scope, new(false))
	match, resolveError, err := r.functionResolver.resolveCall(ctx, name, schema, callArguments)
	switch {
	case err != nil:
		return ast.ScopedColumn{}, false, err
	case resolveError != nil && resolveError.Code == diag.CodeRecoveredPanic:
		return ast.ScopedColumn{}, false, resolveError
	case resolveError != nil || match == nil || match.returnsSet || match.isAggregate:
		return ast.ScopedColumn{}, false, nil
	}
	return ast.ScopedColumn{Origin: sqlmodel.ColumnOrigin{},
		Name:     name,
		SQLType:  match.returnType,
		Nullable: resultNullable(match.nullableBehaviour, match.nullingArgument, argumentNullability(callArguments)),
	}, true, nil
}

// resolveTableValuedFunctionColumns resolves the output columns of one or more FROM
// calls.
//
// Explicit column definitions supply the whole result. Otherwise resolution checks
// built-ins, catalogue functions and, where supported, scalar functions in that order.
// Multiple calls combine their columns. WITH ORDINALITY adds a column before positional
// alias renaming.
//
// A missing function has nil columns. A runtime-shaped result has an empty list and no
// ordinality column. Renaming preserves the engine's original columns.
//
// Takes engine (dialect.DialectPort) which supplies the type normaliser and built-in
// table-valued function schema.
// Takes capabilities (*dialect.Capabilities) which holds the optional ports it
// implements.
// Takes catalogue (*sqlmodel.Catalogue) which holds user-defined functions for the
// optional catalogue fallback.
// Takes reference (ast.RawTableValuedFunctionReference) which holds the function
// reference with optional column definitions.
// Takes typers (callTypers) which type the arguments of each call and, for an engine
// whose Info lists ScalarFunctionsInFrom, a call of a function returning one value.
//
// Returns dialect.TableFunctionResult which describes the fields and any distinct row
// type, with nil columns when the function cannot be resolved.
// Returns *Error which is non-nil when the alias count exceeds the resolved column count,
// when a call of a reference of several calls is unknown, or when the engine panicked
// resolving a call's columns.
// Returns error which is the interruption that stopped the engine, or nil.
func resolveTableValuedFunctionColumns(
	ctx context.Context,
	engine dialect.DialectPort,
	capabilities *dialect.Capabilities,
	catalogue *sqlmodel.Catalogue,
	reference ast.RawTableValuedFunctionReference,
	typers callTypers,
) (dialect.TableFunctionResult, *Error, error) {
	if len(reference.ColumnDefinitions) > 0 && reference.ColumnDefinitions[0].TypeName != "" {
		return definedFunctionResult(typers.recordTypes, engine, catalogue, reference.ColumnDefinitions), redundantDefinitions(ctx, engine, capabilities, catalogue, reference, typers), nil
	}
	if len(reference.Functions) > 0 {
		return resolveFunctionCallsColumns(ctx, engine, capabilities, catalogue, reference, typers)
	}

	result, problem, err := functionColumns(ctx, engine, capabilities, catalogue, tableFunctionCall{
		functionName: reference.FunctionName,
		arguments:    reference.Arguments,
		columnName:   reference.Alias,
	}, typers)
	if err != nil || problem != nil || result.Columns == nil {
		return dialect.TableFunctionResult{}, problem, err
	}
	if len(result.Columns) == 0 {
		return result, nil, nil
	}
	result.Columns = slices.Clone(result.Columns)
	problem = finishTableFunctionResult(reference, &result)
	return result, problem, nil
}

// resolveFunctionCallsColumns combines function-call columns, nullable padding and
// ordinality.
//
// Each call's column definition list takes precedence. Columns are copied before alias
// renaming, preserving the engine's catalogue.
//
// Takes engine (dialect.DialectPort) which supplies the type normaliser and built-in
// table-valued function schema.
// Takes capabilities (*dialect.Capabilities) which holds the optional ports it
// implements.
// Takes catalogue (*sqlmodel.Catalogue) which holds user-defined functions.
// Takes reference (ast.RawTableValuedFunctionReference) which holds the calls.
// Takes typers (callTypers) which type the calls.
//
// Returns dialect.TableFunctionResult which describes the combined fields and any
// distinct row type, with nil columns when a call cannot be resolved.
// Returns *Error which names the first call whose columns are not known or whose columns
// the engine panicked resolving, reports surplus column aliases, or is nil.
// Returns error which is the interruption that stopped the engine, or nil.
func resolveFunctionCallsColumns(
	ctx context.Context,
	engine dialect.DialectPort,
	capabilities *dialect.Capabilities,
	catalogue *sqlmodel.Catalogue,
	reference ast.RawTableValuedFunctionReference,
	typers callTypers,
) (dialect.TableFunctionResult, *Error, error) {
	var result dialect.TableFunctionResult
	for _, call := range reference.Functions {
		callResult, problem, err := functionColumns(ctx, engine, capabilities, catalogue, tableFunctionCall{
			functionName: call.FunctionName,
			arguments:    call.Arguments,
			columnName:   "",
		}, typers)
		if err != nil {
			return dialect.TableFunctionResult{}, nil, err
		}
		if len(call.ColumnDefinitions) > 0 && call.ColumnDefinitions[0].TypeName != "" {
			callResult, problem = definedFunctionResult(typers.recordTypes, engine, catalogue, call.ColumnDefinitions), nil
		}
		if problem != nil {
			return dialect.TableFunctionResult{}, problem, nil
		}
		if missing := missingFunctionColumns(call.FunctionName, callResult.Columns); missing != nil {
			return dialect.TableFunctionResult{}, missing, nil
		}
		if len(reference.Functions) == 1 {
			result.RowType = callResult.RowType
		}
		for index := range callResult.Columns {
			result.Columns = append(result.Columns, callResult.Columns[index])
			result.Columns[len(result.Columns)-1].Nullable = true
		}
	}
	problem := finishTableFunctionResult(reference, &result)
	return result, problem, nil
}

// missingFunctionColumns distinguishes absent functions from runtime-shaped results.
//
// Takes name (string) which names the table-valued function.
// Takes columns ([]ast.ScopedColumn) which holds known columns, an empty slice for a
// dynamic result, or nil for an unknown function.
//
// Returns *Error which identifies an unknown or runtime-shaped result, or is nil for
// known columns.
func missingFunctionColumns(name string, columns []ast.ScopedColumn) *Error {
	if columns == nil {
		return unknownTableFunction(name)
	}
	if len(columns) == 0 {
		return newError(diag.CodeUnknownTable, "the columns returned by table-valued function %q are determined at execution time", name).unresolved(diag.SubjectRelation, name, diag.ReasonOpaque)
	}
	return nil
}

// unknownTableFunction reports a FROM function absent from the schema and dialect.
//
// Takes name (string) which is the function name in the query.
//
// Returns *Error which carries the missing relation.
func unknownTableFunction(name string) *Error {
	return newError(diag.CodeUnknownTable, "unknown table-valued function %q", name).
		unresolved(diag.SubjectRelation, name, diag.ReasonUnknown)
}

// definedFunctionResult resolves the caller's record field types against the catalogue
// and marks each field nullable.
//
// Takes kinds (sqlmodel.RowTypeRelations) which lists the relation kinds that own a type
// of the same name.
// Takes engine (dialect.DialectPort) which normalises the definitions' type names.
// Takes catalogue (*sqlmodel.Catalogue) which holds the named types, or nil.
// Takes definitions ([]ast.TVFColumnDefinition) which name and type the columns.
//
// Returns dialect.TableFunctionResult which holds the anonymous record and its fields.
func definedFunctionResult(kinds sqlmodel.RowTypeRelations, engine dialect.DialectPort, catalogue *sqlmodel.Catalogue, definitions []ast.TVFColumnDefinition) dialect.TableFunctionResult {
	columns := make([]ast.ScopedColumn, len(definitions))
	for index, definition := range definitions {
		columns[index] = ast.ScopedColumn{Origin: sqlmodel.ColumnOrigin{},
			Name:     definition.Name,
			SQLType:  resolveNamedTypes(kinds, catalogue, engine.NormaliseTypeName(definition.TypeName), 0),
			Nullable: true,
		}
	}
	return dialect.TableFunctionResult{Columns: columns, RowType: new(sqlmodel.NewSQLType(sqlmodel.TypeCategoryComposite, ""))}
}

// functionColumns resolves columns of functions in FROM through dialect typing, built-in
// definitions and catalogue functions, in that order. It also supports scalar functions
// in FROM when the dialect allows them.
//
// Takes engine (dialect.DialectPort) which supplies the built-in table-valued functions.
// Takes capabilities (*dialect.Capabilities) which holds the optional ports it
// implements.
// Takes catalogue (*sqlmodel.Catalogue) which holds user-defined functions.
// Takes call (tableFunctionCall) which is the call.
// Takes typers (callTypers) which type the call.
//
// Returns dialect.TableFunctionResult which holds the columns and any declared row type
// for the matched call, with nil columns when the function is not known.
// Returns *Error which is the Q070 error when the engine panicked resolving the
// function's columns from the catalogue, which leaves the function without columns.
// Returns error which is the interruption that stopped the engine, or nil.
func functionColumns(
	ctx context.Context,
	engine dialect.DialectPort,
	capabilities *dialect.Capabilities,
	catalogue *sqlmodel.Catalogue,
	call tableFunctionCall,
	typers callTypers,
) (dialect.TableFunctionResult, *Error, error) {
	argumentTypes := typers.argumentTypes(ctx, call.arguments)
	if typer := capabilities.TableValuedFunctions; typer != nil && argumentTypes != nil {
		if result := typer.TypedTableValuedFunction(catalogue, call.functionName, argumentTypes); result.Columns != nil {
			return result, nil, nil
		}
	}
	columns := engine.TableValuedFunctionColumns(call.functionName)
	if columns == nil {
		resolved, problem, err := catalogueFunctionColumns(ctx, capabilities, catalogue, call.functionName, typers.overloadSelector(ctx, call))
		if problem != nil || err != nil {
			return dialect.TableFunctionResult{}, problem, err
		}
		if resolved.Columns != nil {
			return resolved, nil, nil
		}
	}
	if columns == nil && typers.scalarCall != nil {
		columns, problem, err := scalarCallColumns(ctx, call, typers.scalarCall)
		return dialect.TableFunctionResult{Columns: columns, RowType: nil}, problem, err
	}
	return dialect.TableFunctionResult{Columns: columns, RowType: nil}, nil, nil
}

// scalarCallColumns types a call of a function that returns one value, written as a FROM
// item, as the one column it gives, named after the item's alias for an item of one call,
// and otherwise after the function.
//
// Takes call (tableFunctionCall) which is the call.
// Takes scalarCall (scalarCallTyper) which types it.
//
// Returns []ast.ScopedColumn which holds the column, or nil when the call is not typed.
// Returns *Error which is the Q070 error when the dialect's resolver panicked, or nil.
// Returns error which is the interruption that stopped the dialect's resolver, or nil.
func scalarCallColumns(ctx context.Context, call tableFunctionCall, scalarCall scalarCallTyper) ([]ast.ScopedColumn, *Error, error) {
	column, typed, err := scalarCall(ctx, call.functionName, call.arguments)
	if problem, isProblem := errors.AsType[*Error](err); isProblem {
		return nil, problem, nil
	}
	if err != nil || !typed {
		return nil, nil, err
	}
	column.Name = cmp.Or(call.columnName, column.Name)
	return []ast.ScopedColumn{column}, nil, nil
}

// catalogueFunctionColumns asks an engine that implements
// dialect.CatalogueFunctionResolverPort for the columns of a table-valued function the
// catalogue defines.
//
// A recovered dialect panic produces Q070. An interruption is returned to the caller.
// Other lookup errors leave the function without columns.
//
// Takes capabilities (*dialect.Capabilities) which holds the dialect's optional ports,
// one of which may resolve catalogue functions.
// Takes catalogue (*sqlmodel.Catalogue) which holds user-defined functions.
// Takes functionName (string) which is the function's name as the reference writes it.
// Takes selectOverload (dialect.FunctionOverloadSelector) which selects a matching
// function overload for the dialect.
//
// Returns dialect.TableFunctionResult which describes the function's fields and any
// distinct row type.
// Returns *Error which is the Q070 error when the engine panicked, or nil.
// Returns error which is the interruption that stopped the engine, or nil.
func catalogueFunctionColumns(
	ctx context.Context,
	capabilities *dialect.Capabilities,
	catalogue *sqlmodel.Catalogue,
	functionName string,
	selectOverload dialect.FunctionOverloadSelector,
) (dialect.TableFunctionResult, *Error, error) {
	if capabilities.CatalogueFunctions == nil {
		return dialect.TableFunctionResult{}, nil, nil
	}
	result, err := capabilities.CatalogueFunctions.TableValuedFunctionFromCatalogue(ctx, catalogue, functionName, selectOverload)
	if err != nil {
		problem, interruption := engineFailure(ctx, err, fmt.Sprintf("table-valued function %q", functionName))
		return dialect.TableFunctionResult{}, problem, interruption
	}
	return result, nil, nil
}

// finishTableFunctionResult appends ordinality and applies aliases to the resolved
// fields. Surplus aliases produce a warning after the in-range aliases have been applied.
//
// Takes reference (ast.RawTableValuedFunctionReference) which holds the alias
// definitions.
// Takes result (*dialect.TableFunctionResult) which holds the resolved columns to rename.
//
// Returns *Error which is non-nil only when aliases outnumber columns.
func finishTableFunctionResult(
	reference ast.RawTableValuedFunctionReference,
	result *dialect.TableFunctionResult,
) *Error {
	composite := result.RowType != nil
	if reference.Ordinality != nil {
		result.RowType = nil
		result.Columns = append(result.Columns, *reference.Ordinality)
	}
	if len(reference.ColumnDefinitions) == 0 || (reference.ColumnDefinitions[0].ScalarAlias && composite) {
		return nil
	}
	applied := min(len(reference.ColumnDefinitions), len(result.Columns))
	for index := range applied {
		result.Columns[index].Name = reference.ColumnDefinitions[index].Name
	}
	if len(reference.ColumnDefinitions) <= len(result.Columns) {
		return nil
	}
	return newError(diag.CodeCompoundColumnCount,
		"table-valued function %q exposes %d columns but %d column aliases were supplied; surplus aliases are ignored",
		reference.FunctionName, len(result.Columns), len(reference.ColumnDefinitions))
}

// redundantDefinitions rejects a typed column definition list when the table-valued
// function already defines its result columns.
//
// Takes engine (dialect.DialectPort) which resolves built-in functions.
// Takes capabilities (*dialect.Capabilities) which holds the optional ports it
// implements.
// Takes catalogue (*sqlmodel.Catalogue) which holds user-defined functions.
// Takes reference (ast.RawTableValuedFunctionReference) which is the reference.
// Takes typers (callTypers) which type the call's arguments.
//
// Returns *Error which describes the refused definitions, or nil when the function's
// columns are unknown until it runs, as a record's are, or cannot be resolved.
func redundantDefinitions(
	ctx context.Context,
	engine dialect.DialectPort,
	capabilities *dialect.Capabilities,
	catalogue *sqlmodel.Catalogue,
	reference ast.RawTableValuedFunctionReference,
	typers callTypers,
) *Error {
	if len(reference.Functions) > 1 {
		return newError(diag.CodeExpressionTypeError,
			"a reference of several function calls takes no column definition list of its own; name its columns without types, as AS %s(%s)",
			reference.Alias, definitionNames(reference.ColumnDefinitions)).withSeverity(diag.SeverityError)
	}
	if len(reference.Functions) > 0 || reference.FunctionName == "" {
		return nil
	}
	result, problem, err := functionColumns(ctx, engine, capabilities, catalogue, tableFunctionCall{
		functionName: reference.FunctionName,
		arguments:    reference.Arguments,
		columnName:   reference.Alias,
	}, typers)
	if err != nil || problem != nil || len(result.Columns) == 0 {
		return nil
	}
	for index := range result.Columns {
		if result.Columns[index].SQLType.Category != sqlmodel.TypeCategoryUnknown {
			return newError(diag.CodeExpressionTypeError,
				"%s returns columns of its own, so it takes no column definition list; name its columns without types, as AS %s(%s)",
				reference.FunctionName, reference.Alias, definitionNames(reference.ColumnDefinitions)).withSeverity(diag.SeverityError)
		}
	}
	return nil
}

// definitionNames lists the names of column definitions, separated by commas.
//
// Takes definitions ([]ast.TVFColumnDefinition) which are the definitions.
//
// Returns string which is the list.
func definitionNames(definitions []ast.TVFColumnDefinition) string {
	names := make([]string, len(definitions))
	for index := range definitions {
		names[index] = definitions[index].Name
	}
	return strings.Join(names, ", ")
}
