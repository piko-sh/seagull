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

package dialect_kit

import (
	dialectport "seagull.sh/seagull/internal/dialect"
)

const (
	// ObjectTable is a table.
	ObjectTable = dialectport.ObjectTable

	// ObjectView is a view or a materialised view.
	ObjectView = dialectport.ObjectView

	// ObjectSequence is a sequence.
	ObjectSequence = dialectport.ObjectSequence

	// ObjectType is an enum, a composite type or a domain.
	ObjectType = dialectport.ObjectType
)

type (
	// ConcurrentQueryPort declares that independent queries can use a dialect at the same
	// time. A dialect without this port receives its calls in source order.
	ConcurrentQueryPort = dialectport.ConcurrentQueryPort

	// ParserPort parses SQL into statements, replays DDL into catalogue mutations and
	// analyses queries into the analyser's neutral intermediate form.
	ParserPort = dialectport.ParserPort

	// TypeNormaliserPort turns a dialect's type names into structured SQL types. It is the
	// part of a dialect that live-database introspection needs.
	TypeNormaliserPort = dialectport.TypeNormaliserPort

	// OperatorTyperPort types the results of a dialect's operators.
	//
	// Each method reports ok as false for an operator it leaves to the analyser's structural
	// default. A binary operator over two values of one category promotes them through
	// PromoteType and CanImplicitCast, a unary operator keeps its operand's type, and either
	// is NULL when an operand is NULL. A dialect answers for every operator whose result
	// differs, such as a division that always yields an exact decimal or a JSON extraction
	// whose type depends on the value it reads.
	//
	// The nullability result uses the function vocabulary. FunctionNullableReturnsNullOnNull
	// is for a result that is NULL when an operand is NULL, FunctionNullableNeverNull for
	// one that is never NULL, and FunctionNullableCalledOnNull for one that may be NULL
	// whatever its operands, such as an extraction that finds nothing.
	OperatorTyperPort = dialectport.OperatorTyperPort

	// TypeSystemPort provides the dialect's core types and rules for type normalisation,
	// promotion, implicit casts and operators.
	TypeSystemPort = dialectport.TypeSystemPort

	// BuiltinsPort provides the dialect's built-in functions, types and table-valued
	// functions.
	BuiltinsPort = dialectport.BuiltinsPort

	// DialectPort defines how a dialect replays migrations and analyses queries. Optional
	// interfaces extend the analyser with engine-specific rules.
	//
	// Context-aware entry points recover parser panics as errors matching seagull.ErrPanic.
	// Seagull also recovers panics at analysis, replay and pipeline boundaries, reports Q070
	// and logs the stack once. Direct calls outside these boundaries rely on the method's
	// own recovery.
	DialectPort = dialectport.DialectPort

	// DDLTypeLookup supplies represented type identities while a migration is replayed. The
	// dialect identifies a system schema that is implicitly first when omitted.
	DDLTypeLookup = dialectport.DDLTypeLookup

	// TableFunctionResult describes the fields and the optional declared type of a function
	// used as a FROM item. A nil Columns slice means the result shape is unknown.
	TableFunctionResult = dialectport.TableFunctionResult

	// FunctionOverloadSelector chooses a catalogue signature for the written arguments of a
	// FROM call, or returns nil when no single signature matches.
	FunctionOverloadSelector = dialectport.FunctionOverloadSelector

	// CatalogueFunctionResolverPort is an optional interface for resolving user-defined
	// functions returning composite or set-of types from the catalogue.
	CatalogueFunctionResolverPort = dialectport.CatalogueFunctionResolverPort

	// TableValuedFunctionTyperPort types table-valued functions whose columns depend on
	// their arguments, such as a function returning a row of the composite type its first
	// argument has, whose fields the catalogue defines.
	//
	// The analyser consults the interface before the name-only built-in column catalogue.
	TableValuedFunctionTyperPort = dialectport.TableValuedFunctionTyperPort

	// ElementNullabilityPort describes dialects that allow NULL inside collections
	// regardless of the declared element type.
	//
	// The generator uses pointers for those elements unless configuration declares them
	// non-null.
	ElementNullabilityPort = dialectport.ElementNullabilityPort

	// FunctionResolverPort is an optional interface that dialects implement to handle
	// context-dependent or polymorphic function resolution that the standard overload
	// resolution cannot match, such as ARRAY_AGG, whose return type depends on the argument
	// types.
	FunctionResolverPort = dialectport.FunctionResolverPort
)
