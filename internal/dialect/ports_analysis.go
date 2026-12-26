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

import (
	"context"

	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/sqlmodel"
)

// PredicateTyperPort overrides the analyser's default boolean type for predicates.
//
// When the port declines, the analyser uses CoreTypes.Boolean and derives nullability
// from the operands. IS NULL, EXISTS and comparisons marked as null tests always return a
// non-null result. Quantified comparisons can yield NULL even when their operands cannot.
type PredicateTyperPort interface {
	// PredicateResult types a predicate from its operands.
	//
	// The operand types follow SQL order. EXISTS has no operands. An IN list starts with the
	// tested expression, followed by each list value.
	//
	// Takes predicate (ast.Expression) which is a comparison, IS NULL, IN, BETWEEN, EXISTS
	// or logical expression.
	// Takes operands ([]sqlmodel.SQLType) which holds the resolved operand types.
	//
	// Returns sqlmodel.SQLType which is the result type.
	// Returns sqlmodel.FunctionNullableBehaviour which determines result nullability in
	// operand order, with FunctionNullableNullWhenArgumentNull testing the first operand.
	// Returns bool which reports whether the port supplied a result type.
	PredicateResult(predicate ast.Expression, operands []sqlmodel.SQLType) (sqlmodel.SQLType, sqlmodel.FunctionNullableBehaviour, bool)
}

// RowValueTyperPort types a relation used as a value when no visible column matches.
type RowValueTyperPort interface {
	// RowValueType types the current row of a relation a query names as a value.
	//
	// Takes relation (RowRelation) which describes the relation.
	//
	// Returns sqlmodel.SQLType which gives the row type and whether the value can be NULL,
	// as on the nullable side of an outer join.
	RowValueType(relation RowRelation) sqlmodel.SQLType
}

// ArrayTyperPort derives an array type from its element type.
//
// A dialect needs this port to infer an array parameter's type from a comparison with
// ANY, ALL or SOME.
type ArrayTyperPort interface {
	// ArrayOf derives an array type from its element type.
	//
	// Takes element (sqlmodel.SQLType) which is the elements' type.
	//
	// Returns sqlmodel.SQLType which is the array type.
	ArrayOf(element sqlmodel.SQLType) sqlmodel.SQLType
}

// SpreadingCallPort identifies calls that spread a tuple into one column per element.
type SpreadingCallPort interface {
	// SpreadArgument returns the tuple an item spreads.
	//
	// Takes expression (ast.Expression) which is the item's expression.
	//
	// Returns ast.Expression which is the tuple spread.
	// Returns bool which is false for an item that spreads nothing.
	SpreadArgument(expression ast.Expression) (ast.Expression, bool)

	// SpreadNames names the columns a tuple spreads into.
	//
	// Takes alias (string) which is the item's alias, or empty.
	// Takes tuple (sqlmodel.SQLType) which is the tuple's type.
	//
	// Returns []string which holds a name per element.
	SpreadNames(alias string, tuple sqlmodel.SQLType) []string
}

// KeywordValuePort types the fallback value of a bare keyword such as CURRENT_DATE.
//
// A matching column in the same query takes precedence. Columns in enclosing queries
// cannot shadow the keyword.
type KeywordValuePort interface {
	// KeywordValue types the value a bare keyword gives where no column takes its name.
	//
	// Takes name (string) which is the name, in any case.
	//
	// Returns sqlmodel.SQLType which is the value's type.
	// Returns bool which is false for a name that is no such keyword.
	KeywordValue(name string) (sqlmodel.SQLType, bool)
}

// ArrayJoinTyperPort overrides the element type of an ARRAY JOIN source.
//
// By default, the analyser uses the element type of a typed array and the source type
// otherwise.
type ArrayJoinTyperPort interface {
	// ArrayJoinElement types the elements produced by an ARRAY JOIN.
	//
	// Takes source (sqlmodel.SQLType) which is the type of the value unfolded.
	//
	// Returns sqlmodel.SQLType which is the element's type, and whose Nullable flag says
	// whether the element may be NULL.
	// Returns bool which is false to leave the source to the analyser's default.
	ArrayJoinElement(source sqlmodel.SQLType) (sqlmodel.SQLType, bool)
}

// ResultCheckerPort identifies result types that the dialect's drivers cannot read.
type ResultCheckerPort interface {
	// UnreadableResult explains an unsupported result type and how to rewrite the query.
	//
	// Takes sqlType (sqlmodel.SQLType) which is the type of a column a query returns.
	//
	// Returns ResultProblem which describes the limitation and how to avoid it.
	// Returns bool which is false for a type the drivers read.
	UnreadableResult(sqlType sqlmodel.SQLType) (ResultProblem, bool)
}

// UntypedArgumentPort chooses a placeholder's type when matching overloads disagree.
type UntypedArgumentPort interface {
	// UntypedArgumentType chooses the type of an untyped argument from the types the
	// applicable overloads declare at its position.
	//
	// Takes candidates ([]sqlmodel.SQLType) which holds candidate types in overload order.
	//
	// Returns sqlmodel.SQLType which is the chosen type.
	// Returns bool which is false when the engine cannot choose, leaving the argument
	// untyped.
	UntypedArgumentType(candidates []sqlmodel.SQLType) (sqlmodel.SQLType, bool)
}

// ArgumentCoercerPort describes conversions specific to function arguments.
//
// The analyser checks these conversions when CanImplicitCast rejects an argument. The
// conversion leaves the common type of expressions unchanged. The analyser also uses the
// conversion's nullability when an explicit cast fails the same implicit cast check.
type ArgumentCoercerPort interface {
	// CoerceArgument describes the conversion from an argument to the parameter type.
	//
	// Takes argument (CallArgument) which describes the value supplied by the call.
	// Takes parameter (sqlmodel.SQLType) which is the parameter's declared type.
	//
	// Returns ArgumentCoercion which says how the engine converts the argument.
	// Returns bool which is false when the engine does not convert it.
	CoerceArgument(argument CallArgument, parameter sqlmodel.SQLType) (ArgumentCoercion, bool)
}

// ArgumentRefuserPort rejects function arguments that ordinary type checks would accept.
type ArgumentRefuserPort interface {
	// RefusesArgument reports whether the engine refuses an argument for a parameter.
	//
	// Takes argument (CallArgument) which is the value the call passes.
	// Takes parameter (sqlmodel.SQLType) which is the type the parameter declares.
	//
	// Returns bool which is true when the engine refuses the argument.
	RefusesArgument(argument CallArgument, parameter sqlmodel.SQLType) bool
}

// ObjectKind identifies a schema object category for name conflict checks.
type ObjectKind int

const (
	// ObjectTable is a table.
	ObjectTable ObjectKind = iota

	// ObjectView is a view or a materialised view.
	ObjectView

	// ObjectSequence is a sequence.
	ObjectSequence

	// ObjectType is an enum, a composite type or a domain.
	ObjectType
)

// ObjectNamesPort checks for name conflicts between different object kinds in a schema.
type ObjectNamesPort interface {
	// RefusesTakenName checks whether two kinds of object can share a name in a schema.
	//
	// Takes created (ObjectKind) which is the kind of the object created.
	// Takes held (ObjectKind) which is the kind of the object holding the name.
	//
	// Returns bool which is true when the engine refuses the statement.
	RefusesTakenName(created, held ObjectKind) bool
}

// QueryTableTypesPort sets declared column types for CREATE TABLE AS SELECT.
//
// SQLite uses the affinity of a copied column and leaves other expressions without a
// declared type.
type QueryTableTypesPort interface {
	// QueryTableColumnType returns the type the engine declares for a column of a table
	// created from a query.
	//
	// Takes source (*sqlmodel.Column) which is the column the query copies unchanged, or nil
	// when the column is any other expression.
	//
	// Returns sqlmodel.SQLType which is the declared type.
	QueryTableColumnType(source *sqlmodel.Column) sqlmodel.SQLType
}

// ExtensionLoaderPort supplies function signatures for SQL extensions.
type ExtensionLoaderPort interface {
	// LoadExtensionFunctions returns function signatures provided by the named extension.
	//
	// Takes name (string) which is the extension to load functions from.
	//
	// Returns []*sqlmodel.Function which holds the signatures and is nil for an unknown
	// extension.
	LoadExtensionFunctions(name string) []*sqlmodel.Function
}

// OperatorRequirement describes an operator's availability for a pair of operand types.
//
// The zero value means the operator is built in.
type OperatorRequirement struct {
	// Extension names the extension that adds the operator, such as pg_trgm, or is empty
	// when the engine has it without one.
	Extension string

	// Missing is true when the engine has no such operator, with or without an extension.
	Missing bool
}

// OperatorRequirementPort checks whether an operator supports its operand types.
//
// The analyser reports Q005 when the schema lacks a required extension.
type OperatorRequirementPort interface {
	// RequiresOperands reports whether to check an operator's requirements by operand type.
	//
	// Takes operator (string) which is the operator as the dialect's parser spells it.
	//
	// Returns bool which is true when the operator's requirement depends on its operands.
	RequiresOperands(operator string) bool

	// OperatorRequirement checks an operator for a pair of operand types.
	//
	// Takes operator (string) which is the operator as the dialect's parser spells it.
	// Takes left (sqlmodel.SQLType) which is the left operand's type.
	// Takes right (sqlmodel.SQLType) which is the right operand's type.
	//
	// Returns OperatorRequirement which is the zero value for an operator the engine has
	// built in.
	OperatorRequirement(operator string, left, right sqlmodel.SQLType) OperatorRequirement
}

// ArgumentReadingPort shows how a function's body reads the arguments it declares without
// a type, so a placeholder passed to one takes the type the body gives it.
type ArgumentReadingPort interface {
	// ArgumentReadingQuery returns the query a function runs, with a numbered placeholder
	// where it reads an untyped argument. The placeholder's number is the argument's
	// one-based position.
	//
	// Takes function (*sqlmodel.Function) which is the function. The method does not change
	// it.
	//
	// Returns string which is the query.
	// Returns bool which is false when the function runs no query or reads no untyped
	// argument.
	ArgumentReadingQuery(ctx context.Context, function *sqlmodel.Function) (string, bool)
}
