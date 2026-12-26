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

package dialect

import "sync"

// AnalysisDialect holds the dialect ports and metadata shared by one analyser or
// independent catalogue builder. Dialect remains the original adapter.
type AnalysisDialect struct {
	Capabilities

	// info obtains the original metadata when it is first needed.
	info func() Info
}

// ForAnalysis discovers an engine's ports without calling the adapter. The caller that
// first needs Info controls its panic and cancellation boundary.
//
// Takes engine (DialectPort) which owns the ports and metadata.
//
// Returns *AnalysisDialect which shares them across this analysis.
func ForAnalysis(engine DialectPort) *AnalysisDialect {
	return &AnalysisDialect{Capabilities: CapabilitiesOf(engine), info: sync.OnceValue(func() Info { return engine.Info() })}
}

// Info returns the shared analysis metadata. Its slices and maps are read-only.
//
// Returns Info which describes the bound engine.
func (d *AnalysisDialect) Info() Info { return d.info() }

// Capabilities holds the optional ports a dialect implements, each nil when it does not.
//
// CapabilitiesOf resolves them once, when an analyser is built, so no caller asks the
// dialect which ports it implements while it types a query.
type Capabilities struct {
	// ConcurrentQueries permits independent query blocks to share the dialect.
	ConcurrentQueries ConcurrentQueryPort

	// Dialect is the whole dialect when the value implements DialectPort.
	Dialect DialectPort

	// CatalogueFunctions resolves the columns of a table-valued function the catalogue
	// defines.
	CatalogueFunctions CatalogueFunctionResolverPort

	// TableValuedFunctions types the columns of a table-valued function from its arguments.
	TableValuedFunctions TableValuedFunctionTyperPort

	// ElementNullability says whether the elements of an array value may be NULL.
	ElementNullability ElementNullabilityPort

	// Functions types a call the catalogue's overloads leave untyped.
	Functions FunctionResolverPort

	// Predicates types the dialect's predicates.
	Predicates PredicateTyperPort

	// RowValues types a row value.
	RowValues RowValueTyperPort

	// Arrays types an array a query builds.
	Arrays ArrayTyperPort

	// SpreadingCalls names the calls that spread their arguments.
	SpreadingCalls SpreadingCallPort

	// KeywordValues types a keyword that stands for a value.
	KeywordValues KeywordValuePort

	// ArrayJoins types the columns an ARRAY JOIN gives.
	ArrayJoins ArrayJoinTyperPort

	// Results checks that a result column can be read.
	Results ResultCheckerPort

	// UntypedArguments chooses an overload for an argument of unknown type.
	UntypedArguments UntypedArgumentPort

	// ArgumentCoercion converts a function argument to its parameter's type.
	ArgumentCoercion ArgumentCoercerPort

	// ArgumentRefusal refuses a function argument the type rules would accept.
	ArgumentRefusal ArgumentRefuserPort

	// ObjectNames refuses an object under a name an object of another kind holds.
	ObjectNames ObjectNamesPort

	// QueryTableTypes types the columns of a table a query creates.
	QueryTableTypes QueryTableTypesPort

	// ExtensionLoader gives the functions an extension adds.
	ExtensionLoader ExtensionLoaderPort

	// PreparedOperands types open placeholders in operators and casts.
	PreparedOperands PreparedOperandsPort

	// OpenBinaryResults types results that depend on binding or a literal NULL.
	OpenBinaryResults OpenBinaryResultPort

	// OperatorRequirements names the operators the engine has only with an extension.
	OperatorRequirements OperatorRequirementPort

	// ArgumentReadings shows how a function's body reads the arguments it declares without a
	// type.
	ArgumentReadings ArgumentReadingPort
}

// CapabilitiesOf resolves the optional ports a value implements.
//
// Takes port (any) which is the dialect, or a part of one.
//
// Returns Capabilities which holds each port the value implements, and nil for the rest.
func CapabilitiesOf(port any) Capabilities {
	return Capabilities{
		ConcurrentQueries:    optionalPort[ConcurrentQueryPort](port),
		Dialect:              optionalPort[DialectPort](port),
		CatalogueFunctions:   optionalPort[CatalogueFunctionResolverPort](port),
		TableValuedFunctions: optionalPort[TableValuedFunctionTyperPort](port),
		ElementNullability:   optionalPort[ElementNullabilityPort](port),
		Functions:            optionalPort[FunctionResolverPort](port),
		Predicates:           optionalPort[PredicateTyperPort](port),
		RowValues:            optionalPort[RowValueTyperPort](port),
		Arrays:               optionalPort[ArrayTyperPort](port),
		SpreadingCalls:       optionalPort[SpreadingCallPort](port),
		KeywordValues:        optionalPort[KeywordValuePort](port),
		ArrayJoins:           optionalPort[ArrayJoinTyperPort](port),
		Results:              optionalPort[ResultCheckerPort](port),
		UntypedArguments:     optionalPort[UntypedArgumentPort](port),
		ArgumentCoercion:     optionalPort[ArgumentCoercerPort](port),
		ArgumentRefusal:      optionalPort[ArgumentRefuserPort](port),
		ObjectNames:          optionalPort[ObjectNamesPort](port),
		QueryTableTypes:      optionalPort[QueryTableTypesPort](port),
		ExtensionLoader:      optionalPort[ExtensionLoaderPort](port),
		PreparedOperands:     optionalPort[PreparedOperandsPort](port),
		OpenBinaryResults:    optionalPort[OpenBinaryResultPort](port),
		OperatorRequirements: optionalPort[OperatorRequirementPort](port),
		ArgumentReadings:     optionalPort[ArgumentReadingPort](port),
	}
}

// optionalPort returns the value as a port when it implements it.
//
// Takes port (any) which is the value.
//
// Returns P which is the port, or nil when the value does not implement it.
func optionalPort[P any](port any) P {
	implemented, implements := port.(P)
	if !implements {
		var none P
		return none
	}
	return implemented
}
