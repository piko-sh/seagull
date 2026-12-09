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

	// PredicateTyperPort is an optional interface for a dialect whose predicates do not all
	// return CoreTypes.Boolean, such as a comparison or pattern match, an IS NULL, IN,
	// BETWEEN or EXISTS test, and the logical operators AND and OR.
	//
	// The analyser asks it for every predicate it types, and keeps the core boolean where it
	// declines, NULL when an operand the predicate reads may be, except for an IS NULL or
	// EXISTS test and a comparison Info.OperatorFeatures lists as a NULL test.
	PredicateTyperPort = dialectport.PredicateTyperPort

	// RowValueTyperPort lets a dialect type a relation referenced as a value.
	//
	// The analyser uses it when the name resolves to a relation rather than a visible
	// column.
	RowValueTyperPort = dialectport.RowValueTyperPort

	// ArrayTyperPort names the array type a dialect gives values of one type held in an
	// array, as the array a parameter of id = ANY($1) binds, whose elements the comparison
	// compares with id.
	//
	// The analyser uses it to type a parameter a comparison quantified with ANY, ALL or SOME
	// reads the elements of. A dialect without it leaves such a parameter untyped.
	ArrayTyperPort = dialectport.ArrayTyperPort

	// SpreadingCallPort describes a dialect with a call that, as an item of a select list,
	// spreads a tuple into one column per element, as ClickHouse untuple does.
	SpreadingCallPort = dialectport.SpreadingCallPort

	// KeywordValuePort describes a dialect where a bare keyword such as CURRENT_DATE reads a
	// column of that name when the FROM clause of its own query has one, and otherwise the
	// value the keyword gives, never a column of an enclosing query, as DuckDB reads them.
	KeywordValuePort = dialectport.KeywordValuePort

	// ArrayJoinTyperPort types the element an ARRAY JOIN unfolds a value into where the
	// value is not a plain array, such as a ClickHouse Map, which an ARRAY JOIN unfolds into
	// one Tuple(keys K, values V) per entry.
	//
	// The analyser uses it for every ARRAY JOIN source, the entry's alias and a column
	// unfolded in place alike. Without it, or where it reports false, a typed array gives
	// its element and any other value its own type.
	ArrayJoinTyperPort = dialectport.ArrayJoinTyperPort

	// ResultCheckerPort identifies result types that a dialect's drivers cannot read.
	//
	// The analyser reports refused columns before generating code, placing each diagnostic
	// at its output item.
	ResultCheckerPort = dialectport.ResultCheckerPort

	// UntypedArgumentPort is implemented by an engine that chooses a placeholder's type when
	// a function's overloads take different types at its position.
	UntypedArgumentPort = dialectport.UntypedArgumentPort

	// ArgumentCoercerPort describes conversions allowed specifically for function arguments.
	//
	// It is consulted after CanImplicitCast rejects an argument, without changing the common
	// type of expressions. The analyser also consults it for an explicit conversion, such as
	// CAST(x AS DATE), of a value CanImplicitCast does not convert. Where the coercion of an
	// argument of the value's type to a parameter of the target type may be NULL, so may the
	// conversion.
	ArgumentCoercerPort = dialectport.ArgumentCoercerPort

	// ArgumentRefuserPort is implemented by an engine that refuses some function arguments
	// that the parameter's category or CanImplicitCast would accept, as PostgreSQL refuses a
	// bigint where a function declares an integer.
	ArgumentRefuserPort = dialectport.ArgumentRefuserPort

	// ObjectKind names a kind of schema object that holds a name, for ObjectNamesPort.
	ObjectKind = dialectport.ObjectKind

	// ObjectNamesPort checks for name conflicts between different object kinds in a schema.
	ObjectNamesPort = dialectport.ObjectNamesPort

	// QueryTableTypesPort is implemented by a dialect whose CREATE TABLE ... AS SELECT
	// declares each column with a type of its own rather than the query's result type, as
	// SQLite declares the name of a copied column's affinity and no type for any other
	// expression.
	QueryTableTypesPort = dialectport.QueryTableTypesPort

	// ExtensionLoaderPort is an optional interface for providing function definitions for
	// SQL extensions (e.g. CREATE EXTENSION pgcrypto).
	ExtensionLoaderPort = dialectport.ExtensionLoaderPort

	// OperatorRequirement says what an engine needs before it has an operator between
	// operands of two types. The zero value is an operator the engine has built in.
	OperatorRequirement = dialectport.OperatorRequirement

	// OperatorRequirementPort is an optional interface for a dialect whose engine has some
	// operators only with an extension, or not at all, for some operand types.
	//
	// PostgreSQL's pg_trgm similarity operators between texts are one example. The analyser
	// warns of such an operator, with Q005, where the schema lacks the extension.
	OperatorRequirementPort = dialectport.OperatorRequirementPort
)
