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

package ast

import "seagull.sh/seagull/internal/sqlmodel"

// FunctionCatalogue holds a dialect's built-in functions, which the analyser consults
// beside the functions the catalogue records.
type FunctionCatalogue struct {
	// Functions maps function names to their overloaded signatures.
	Functions map[string][]*sqlmodel.Function
}

// KnownResultType returns the type of a built-in call when all its overloads agree.
//
// Takes name (string) which is the lower-case name in the function catalogue.
//
// Returns *sqlmodel.SQLType which is the common result, or nil when it is unknown.
func (c *FunctionCatalogue) KnownResultType(name string) *sqlmodel.SQLType {
	if c == nil {
		return nil
	}
	signatures := c.Functions[name]
	if len(signatures) == 0 || signatures[0].ReturnType.Category == sqlmodel.TypeCategoryUnknown {
		return nil
	}
	result := signatures[0].ReturnType
	for _, signature := range signatures[1:] {
		if signature.ReturnType.Category != result.Category || signature.ReturnType.EngineName != result.EngineName {
			return nil
		}
	}
	return &result
}

// TypeCatalogue holds a dialect's built-in type definitions.
type TypeCatalogue struct {
	// Types maps normalised type names to their SQLType definitions.
	Types map[string]sqlmodel.SQLType
}

// FunctionResolution is the result of a dialect's own function resolution, returned by
// dialect.FunctionResolverPort.ResolveFunctionCall. It lets a dialect type
// context-dependent or polymorphic functions that the standard overload resolution cannot
// match.
type FunctionResolution struct {
	// preparation describes any context-dependent input and result types.
	preparation FunctionPreparation

	// ReturnType is the resolved return type.
	ReturnType sqlmodel.SQLType

	// NullingArgument is the zero-based position of the argument whose NULL makes the result
	// NULL, read only when NullableBehaviour is
	// sqlmodel.FunctionNullableNullWhenArgumentNull.
	NullingArgument int

	// NullableBehaviour describes how the function handles NULL arguments.
	NullableBehaviour sqlmodel.FunctionNullableBehaviour

	// DataAccess describes whether the function may modify data.
	DataAccess sqlmodel.FunctionDataAccess

	// IsAggregate indicates whether the function is an aggregate.
	IsAggregate bool

	// ReturnsSet indicates whether a set of rows is returned.
	ReturnsSet bool

	// ElementsKnown reports whether ReturnType determines nullability for array elements,
	// list elements and map values. When true, generated code follows that nullability, and
	// false uses the default pointer representation for elements the engine can store as
	// NULL.
	ElementsKnown bool
}

// PreparedArgument is an operand of a call the server prepares.
type PreparedArgument struct {
	// Type is the type of the operand before this call supplies a context.
	Type sqlmodel.SQLType

	// Open reports an operand whose untyped placeholders can receive this call's type.
	Open bool

	// NullLiteral distinguishes SQL NULL from a placeholder without a type.
	NullLiteral bool
}

// PreparedCall contains the result and input types determined by preparing a call.
type PreparedCall struct {
	// Inputs holds the types offered to open operands, in argument order.
	Inputs []sqlmodel.SQLType

	// Result is the SQL result type.
	Result sqlmodel.SQLType

	// Open reports that the call can pass an enclosing expectation to its open operands.
	Open bool
}

// FunctionPreparation computes the input and result domains for a resolved function from
// its arguments and its initial result type.
type FunctionPreparation func([]PreparedArgument, sqlmodel.SQLType) PreparedCall

// PrepareWith selects how preparing the resolved function determines its inputs and
// result.
//
// Takes preparation (FunctionPreparation) which computes those domains.
func (resolution *FunctionResolution) PrepareWith(preparation FunctionPreparation) {
	resolution.preparation = preparation
}

// Preparation returns the selected function's prepared type rule.
//
// Returns FunctionPreparation which is nil for a function whose signature suffices.
func (resolution *FunctionResolution) Preparation() FunctionPreparation {
	return resolution.preparation
}
