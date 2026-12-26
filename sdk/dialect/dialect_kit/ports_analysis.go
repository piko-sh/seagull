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

type (
	// PredicateTyperPort overrides the analyser's default boolean type for predicates.
	//
	// When the port declines, the analyser uses CoreTypes.Boolean and derives nullability
	// from the operands. IS NULL, EXISTS and comparisons marked as null tests always return
	// a non-null result. Quantified comparisons can yield NULL even when their operands
	// cannot.
	PredicateTyperPort = dialectport.PredicateTyperPort

	// RowValueTyperPort types a relation used as a value when no visible column matches.
	RowValueTyperPort = dialectport.RowValueTyperPort

	// ArrayTyperPort derives an array type from its element type.
	//
	// A dialect needs this port to infer an array parameter's type from a comparison with
	// ANY, ALL or SOME.
	ArrayTyperPort = dialectport.ArrayTyperPort

	// SpreadingCallPort identifies calls that spread a tuple into one column per element.
	SpreadingCallPort = dialectport.SpreadingCallPort

	// KeywordValuePort types the fallback value of a bare keyword such as CURRENT_DATE.
	//
	// A matching column in the same query takes precedence. Columns in enclosing queries
	// cannot shadow the keyword.
	KeywordValuePort = dialectport.KeywordValuePort

	// ArrayJoinTyperPort overrides the element type of an ARRAY JOIN source.
	//
	// By default, the analyser uses the element type of a typed array and the source type
	// otherwise.
	ArrayJoinTyperPort = dialectport.ArrayJoinTyperPort

	// ResultCheckerPort identifies result types that the dialect's drivers cannot read.
	ResultCheckerPort = dialectport.ResultCheckerPort

	// UntypedArgumentPort chooses a placeholder's type when matching overloads disagree.
	UntypedArgumentPort = dialectport.UntypedArgumentPort

	// ArgumentCoercerPort describes conversions specific to function arguments.
	//
	// The analyser checks these conversions when CanImplicitCast rejects an argument. The
	// conversion leaves the common type of expressions unchanged. The analyser also uses the
	// conversion's nullability when an explicit cast fails the same implicit cast check.
	ArgumentCoercerPort = dialectport.ArgumentCoercerPort

	// ArgumentRefuserPort rejects function arguments that ordinary type checks would accept.
	ArgumentRefuserPort = dialectport.ArgumentRefuserPort

	// ObjectKind identifies a schema object category for name conflict checks.
	ObjectKind = dialectport.ObjectKind

	// ObjectNamesPort checks for name conflicts between different object kinds in a schema.
	ObjectNamesPort = dialectport.ObjectNamesPort

	// QueryTableTypesPort sets declared column types for CREATE TABLE AS SELECT.
	//
	// SQLite uses the affinity of a copied column and leaves other expressions without a
	// declared type.
	QueryTableTypesPort = dialectport.QueryTableTypesPort

	// ExtensionLoaderPort supplies function signatures for SQL extensions.
	ExtensionLoaderPort = dialectport.ExtensionLoaderPort

	// OperatorRequirement describes an operator's availability for a pair of operand types.
	//
	// The zero value means the operator is built in.
	OperatorRequirement = dialectport.OperatorRequirement

	// OperatorRequirementPort checks whether an operator supports its operand types.
	//
	// The analyser reports Q005 when the schema lacks a required extension.
	OperatorRequirementPort = dialectport.OperatorRequirementPort

	// ArgumentReadingPort shows how a function's body reads the arguments it declares
	// without a type, so a placeholder passed to one takes the type the body gives it.
	ArgumentReadingPort = dialectport.ArgumentReadingPort
)
