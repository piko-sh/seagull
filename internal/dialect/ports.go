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

// ConcurrentQueryPort declares that independent queries can use a dialect at the same
// time. A dialect without this port receives its calls in source order.
type ConcurrentQueryPort interface {
	// ConcurrentQueryAnalysis reports whether separate statements can be analysed
	// concurrently.
	//
	// Returns bool which reports whether separate queries may run concurrently.
	ConcurrentQueryAnalysis() bool
}

// ParserPort parses SQL into statements, replays DDL into catalogue mutations and
// analyses queries into the analyser's neutral intermediate form.
type ParserPort interface {
	// ParseStatements parses a SQL string into a sequence of parsed statements using the
	// dialect's native parser.
	//
	// Takes sql (string) which is the raw SQL text to parse.
	//
	// Returns []ast.ParsedStatement which contains the parsed AST nodes.
	// Returns error when the SQL contains syntax errors, or when the context was cancelled
	// before parsing.
	ParseStatements(ctx context.Context, sql string) ([]ast.ParsedStatement, error)

	// ApplyDDL interprets a parsed DDL statement and returns the mutation it applies to the
	// schema catalogue. Non-DDL statements (DML) are ignored and return a nil mutation
	// without error.
	//
	// Takes types (DDLTypeLookup) which reads declarations visible at this statement, or nil
	// when interpreting a standalone statement. The lookup is borrowed for this call.
	// Takes statement (ast.ParsedStatement) which is a parsed SQL statement from
	// ParseStatements.
	//
	// Returns *ast.SchemaChange which describes the schema change, or nil if the statement
	// is not DDL.
	// Returns error when the DDL is malformed or references non-existent objects, or when
	// the context was cancelled before dispatch.
	ApplyDDL(ctx context.Context, types DDLTypeLookup, statement ast.ParsedStatement) (*ast.SchemaChange, error)

	// AnalyseQuery analyses a DML query against the catalogue, producing a raw analysis
	// result with output columns, parameter references, and scope information. The analyser
	// performs further type resolution and nullability propagation on this result.
	//
	// Takes catalogue (*sqlmodel.Catalogue) which is the current schema state.
	// Takes statement (ast.ParsedStatement) which is the query to analyse.
	//
	// Returns *ast.RawQueryAnalysis which contains unresolved column and parameter
	// references for the analyser to type-check.
	// Returns error when the query references non-existent tables or has structural errors,
	// or when the context was cancelled before analysis.
	AnalyseQuery(ctx context.Context, catalogue *sqlmodel.Catalogue, statement ast.ParsedStatement) (*ast.RawQueryAnalysis, error)
}

// TypeNormaliserPort turns a dialect's type names into structured SQL types. It is the
// part of a dialect that live-database introspection needs.
type TypeNormaliserPort interface {
	// NormaliseTypeName converts a dialect-specific type name and optional modifiers
	// (precision, scale, length) into a structured SQLType.
	//
	// The result carries the structural attributes of its category, which the analyser and
	// the Go mapping read instead of the name, as follows:
	//   - Width, and Unsigned for an integer.
	//   - Width for a float.
	//   - Temporal, and TimeZone where it applies, for a temporal type.
	//   - Network for a network type.
	//   - Monetary for a money type.
	//
	// EngineName is kept for display and as the key of a per-engine type override.
	//
	// Takes name (string) which is the dialect-native type name (e.g. "varchar", "numeric",
	// "int8").
	// Takes modifiers (...int) which are optional type parameters such as precision, scale,
	// or length.
	//
	// Returns sqlmodel.SQLType which is the structured type representation.
	NormaliseTypeName(name string, modifiers ...int) sqlmodel.SQLType
}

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
// is for a result that is NULL when an operand is NULL, FunctionNullableNeverNull for one
// that is never NULL, and FunctionNullableCalledOnNull for one that may be NULL whatever
// its operands, such as an extraction that finds nothing.
type OperatorTyperPort interface {
	// BinaryResult types a binary operator applied to two operands.
	//
	// Takes operator (string) which is the operator as the dialect's parser spells it.
	// Takes left (sqlmodel.SQLType) which is the left operand's type.
	// Takes right (sqlmodel.SQLType) which is the right operand's type.
	//
	// Returns sqlmodel.SQLType which is the result's type.
	// Returns sqlmodel.FunctionNullableBehaviour which says when the result is NULL.
	// Returns bool which is false to leave the operator to the structural default.
	BinaryResult(operator string, left, right sqlmodel.SQLType) (sqlmodel.SQLType, sqlmodel.FunctionNullableBehaviour, bool)

	// UnaryResult types a prefix operator applied to one operand.
	//
	// Takes operator (string) which is the operator as the dialect's parser spells it.
	// Takes operand (sqlmodel.SQLType) which is the operand's type.
	//
	// Returns sqlmodel.SQLType which is the result's type.
	// Returns sqlmodel.FunctionNullableBehaviour which says when the result is NULL.
	// Returns bool which is false to leave the operator to the structural default.
	UnaryResult(operator string, operand sqlmodel.SQLType) (sqlmodel.SQLType, sqlmodel.FunctionNullableBehaviour, bool)
}

// TypeSystemPort provides type normalisation, promotion, implicit casting, operator
// typing and the dialect's core types. The type and function resolvers depend on this
// narrow interface rather than the whole DialectPort.
type TypeSystemPort interface {
	TypeNormaliserPort

	OperatorTyperPort

	// CoreTypes returns the dialect's types for the values the analyser types itself.
	//
	// Returns CoreTypes which holds the types, each built with the dialect's normaliser.
	CoreTypes() CoreTypes

	// PromoteType selects the wider type when both operands share the same category but
	// differ in precision or width (e.g. a 16-bit and a 64-bit integer promote to the 64-bit
	// integer).
	//
	// Takes left (sqlmodel.SQLType) which is the first operand type.
	// Takes right (sqlmodel.SQLType) which is the second operand type.
	//
	// Returns sqlmodel.SQLType which is the promoted type.
	PromoteType(left sqlmodel.SQLType, right sqlmodel.SQLType) sqlmodel.SQLType

	// CanImplicitCast reports whether a value of the source type can be implicitly cast to
	// the target type according to the dialect's casting rules. Both types are whole, so a
	// dialect can rule on width and signedness as well as on category.
	//
	// Takes from (sqlmodel.SQLType) which is the source type.
	// Takes to (sqlmodel.SQLType) which is the target type.
	//
	// Returns bool which is true if the implicit cast is allowed.
	CanImplicitCast(from sqlmodel.SQLType, to sqlmodel.SQLType) bool
}

// BuiltinsPort provides the dialect's built-in functions, types and table-valued
// functions.
type BuiltinsPort interface {
	// BuiltinFunctions returns the dialect's catalogue of built-in functions with their
	// signatures, overloads, return types, and nullability behaviour.
	//
	// Returns *ast.FunctionCatalogue which maps function names to their overloaded
	// signatures.
	BuiltinFunctions() *ast.FunctionCatalogue

	// BuiltinTypes returns the dialect's catalogue of built-in SQL types, mapping
	// dialect-specific type names to structured SQLType values.
	//
	// Returns *ast.TypeCatalogue which maps type names to SQLType.
	BuiltinTypes() *ast.TypeCatalogue

	// TableValuedFunctionColumns returns the output column schema for a known table-valued
	// function (e.g. json_each, generate_series), or nil if the function is not recognised.
	//
	// Takes functionName (string) which is the table-valued function to look up.
	//
	// Returns []ast.ScopedColumn which holds the output columns, or nil for unknown
	// functions.
	TableValuedFunctionColumns(functionName string) []ast.ScopedColumn
}

// DialectPort defines how a dialect replays migrations and analyses queries. Optional
// interfaces extend the analyser with engine-specific rules.
//
// Context-aware entry points recover parser panics as errors matching seagull.ErrPanic.
// Seagull also recovers panics at analysis, replay and pipeline boundaries, reports Q070
// and logs the stack once. Direct calls outside these boundaries rely on the method's own
// recovery.
type DialectPort interface {
	ParserPort

	TypeSystemPort

	BuiltinsPort

	// Info describes the dialect.
	//
	// Returns Info which holds the dialect's identity, syntax and capabilities.
	Info() Info
}

// DDLTypeLookup supplies represented type identities while a migration is replayed. The
// dialect identifies a system schema that is implicitly first when omitted.
type DDLTypeLookup interface {
	// VisibleDDLType finds the named type visible at this point of the replay.
	//
	// Takes schema (string) which is the type's schema qualifier, or empty.
	// Takes name (string) which is the type's name.
	// Takes implicitSchema (string) which is searched first for an unqualified name, or
	// empty.
	//
	// Returns sqlmodel.SQLType which is the type found, or the zero value.
	// Returns bool which is true when a type was found.
	VisibleDDLType(schema, name, implicitSchema string) (sqlmodel.SQLType, bool)
}

// TableFunctionResult describes the fields and the optional declared type of a function
// used as a FROM item. A nil Columns slice means the result shape is unknown.
type TableFunctionResult struct {
	// RowType identifies a composite result. An empty type name denotes an anonymous record.
	RowType *sqlmodel.SQLType

	// Columns are the fields a projection of the function can read.
	Columns []ast.ScopedColumn
}

// FunctionOverloadSelector chooses a catalogue signature for the written arguments of a
// FROM call, or returns nil when no single signature matches.
type FunctionOverloadSelector func() *sqlmodel.Function

// CatalogueFunctionResolverPort is an optional interface for resolving user-defined
// functions returning composite or set-of types from the catalogue.
type CatalogueFunctionResolverPort interface {
	// TableValuedFunctionFromCatalogue resolves the output columns of a user-defined
	// table-valued function by looking up its signature and return type in the catalogue.
	//
	// Takes catalogue (*sqlmodel.Catalogue) which is the schema to look the function up in.
	// Takes functionName (string) which is the table-valued function to resolve.
	// Takes selectOverload (FunctionOverloadSelector) which chooses among overloaded
	// declarations when available.
	//
	// Returns TableFunctionResult which describes the row, with nil columns when the
	// function is not found or its return type cannot be expanded into columns.
	// Returns error when resolving the function failed, such as when the context was
	// cancelled or the dialect recovered a panic. The caller treats the function as giving
	// no columns.
	TableValuedFunctionFromCatalogue(
		ctx context.Context,
		catalogue *sqlmodel.Catalogue,
		functionName string,
		selectOverload FunctionOverloadSelector,
	) (TableFunctionResult, error)
}

// TableValuedFunctionTyperPort types table-valued functions whose columns depend on their
// arguments, such as a function returning a row of the composite type its first argument
// has, whose fields the catalogue defines.
//
// The analyser consults the interface before the name-only built-in column catalogue.
type TableValuedFunctionTyperPort interface {
	// TypedTableValuedFunction returns the columns a call of a table-valued function gives,
	// typed from its arguments.
	//
	// Takes catalogue (*sqlmodel.Catalogue) which holds the schema the query runs against,
	// such as the composite types and tables an argument's type may name. The argument may
	// be nil.
	// Takes functionName (string) which is the function's name as the reference writes it,
	// lower-cased and optionally schema-qualified.
	// Takes argumentTypes ([]sqlmodel.SQLType) which holds the types of the call's arguments
	// in order. An argument whose type is not known, such as a parameter nothing types, has
	// the unknown category.
	//
	// Returns TableFunctionResult which holds the row and columns. Nil columns leave the
	// call to BuiltinsPort.TableValuedFunctionColumns.
	TypedTableValuedFunction(
		catalogue *sqlmodel.Catalogue,
		functionName string,
		argumentTypes []sqlmodel.SQLType,
	) TableFunctionResult
}

// ElementNullabilityPort describes dialects that allow NULL inside collections regardless
// of the declared element type.
//
// The generator uses pointers for those elements unless configuration declares them
// non-null.
type ElementNullabilityPort interface {
	// HoldsNullElements reports whether a value of a type can hold NULL among its elements
	// or its map values.
	//
	// Takes sqlType (sqlmodel.SQLType) which is an array, list or map type, or any other
	// type, for which it reports false.
	//
	// Returns bool which is true when the engine can hold NULL there.
	HoldsNullElements(sqlType sqlmodel.SQLType) bool
}

// FunctionResolverPort is an optional interface that dialects implement to handle
// context-dependent or polymorphic function resolution that the standard overload
// resolution cannot match, such as ARRAY_AGG, whose return type depends on the argument
// types.
type FunctionResolverPort interface {
	// ResolveFunctionCall types calls the catalogue cannot resolve because the name,
	// matching overload or return type is unknown. The dialect may use argument types and
	// catalogue context, and calls with a known return type are never passed here.
	//
	// Takes catalogue (*sqlmodel.Catalogue) which is the schema context.
	// Takes name (string) which is the function name.
	// Takes schema (string) which is the function schema, if specified.
	// Takes argumentTypes ([]sqlmodel.SQLType) which are the resolved argument types.
	//
	// Returns *ast.FunctionResolution which is the resolved function call.
	// Returns error when the function cannot be resolved, the context was cancelled or the
	// dialect recovered a panic.
	ResolveFunctionCall(
		ctx context.Context,
		catalogue *sqlmodel.Catalogue,
		name string,
		schema string,
		argumentTypes []sqlmodel.SQLType,
	) (*ast.FunctionResolution, error)
}

// PredicateTyperPort is an optional interface for a dialect whose predicates do not all
// return CoreTypes.Boolean, such as a comparison or pattern match, an IS NULL, IN,
// BETWEEN or EXISTS test, and the logical operators AND and OR.
//
// The analyser asks it for every predicate it types, and keeps the core boolean where it
// declines, NULL when an operand the predicate reads may be, except for an IS NULL or
// EXISTS test and a comparison Info.OperatorFeatures lists as a NULL test.
type PredicateTyperPort interface {
	// PredicateResult types a predicate from the types of its operands.
	//
	// Takes predicate (ast.Expression) which is the predicate, an *ast.ComparisonExpression,
	// *ast.IsNullExpression, *ast.InListExpression, *ast.BetweenExpression,
	// *ast.ExistsExpression or *ast.LogicalOpExpression.
	// Takes operands ([]sqlmodel.SQLType) which holds the types of the predicate's operands
	// in order. These are Left and Right of a comparison, the Inner of an IS NULL test, the
	// Inner and then each of the Values of an IN list, the Inner, Low and High of a BETWEEN,
	// none for EXISTS, and the Operands of a logical operator.
	//
	// Returns sqlmodel.SQLType which is the result's type.
	// Returns sqlmodel.FunctionNullableBehaviour which says when the result is NULL, read
	// over the operands in the same order, so FunctionNullableNullWhenArgumentNull makes it
	// NULL when the first operand is.
	// Returns bool which is false to leave the predicate to the core boolean.
	PredicateResult(predicate ast.Expression, operands []sqlmodel.SQLType) (sqlmodel.SQLType, sqlmodel.FunctionNullableBehaviour, bool)
}

// RowValueTyperPort lets a dialect type a relation referenced as a value.
//
// The analyser uses it when the name resolves to a relation rather than a visible column.
type RowValueTyperPort interface {
	// RowValueType types the current row of a relation a query names as a value.
	//
	// Takes relation (RowRelation) which describes the relation.
	//
	// Returns sqlmodel.SQLType which is the row's type, and whose Nullable flag says whether
	// the row may be NULL, as it may on the nullable side of an outer join where the engine
	// gives no row there, or where a single value a function produces may be.
	RowValueType(relation RowRelation) sqlmodel.SQLType
}

// ArrayTyperPort names the array type a dialect gives values of one type held in an
// array, as the array a parameter of id = ANY($1) binds, whose elements the comparison
// compares with id.
//
// The analyser uses it to type a parameter a comparison quantified with ANY, ALL or SOME
// reads the elements of. A dialect without it leaves such a parameter untyped.
type ArrayTyperPort interface {
	// ArrayOf returns the array type whose elements have a type.
	//
	// Takes element (sqlmodel.SQLType) which is the elements' type.
	//
	// Returns sqlmodel.SQLType which is the array type.
	ArrayOf(element sqlmodel.SQLType) sqlmodel.SQLType
}

// SpreadingCallPort describes a dialect with a call that, as an item of a select list,
// spreads a tuple into one column per element, as ClickHouse untuple does.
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

// KeywordValuePort describes a dialect where a bare keyword such as CURRENT_DATE reads a
// column of that name when the FROM clause of its own query has one, and otherwise the
// value the keyword gives, never a column of an enclosing query, as DuckDB reads them.
type KeywordValuePort interface {
	// KeywordValue types the value a bare keyword gives where no column takes its name.
	//
	// Takes name (string) which is the name, in any case.
	//
	// Returns sqlmodel.SQLType which is the value's type.
	// Returns bool which is false for a name that is no such keyword.
	KeywordValue(name string) (sqlmodel.SQLType, bool)
}

// ArrayJoinTyperPort types the element an ARRAY JOIN unfolds a value into where the value
// is not a plain array, such as a ClickHouse Map, which an ARRAY JOIN unfolds into one
// Tuple(keys K, values V) per entry.
//
// The analyser uses it for every ARRAY JOIN source, the entry's alias and a column
// unfolded in place alike. Without it, or where it reports false, a typed array gives its
// element and any other value its own type.
type ArrayJoinTyperPort interface {
	// ArrayJoinElement types each element an ARRAY JOIN unfolds a value of a type into.
	//
	// Takes source (sqlmodel.SQLType) which is the type of the value unfolded.
	//
	// Returns sqlmodel.SQLType which is the element's type, and whose Nullable flag says
	// whether the element may be NULL.
	// Returns bool which is false to leave the source to the analyser's default.
	ArrayJoinElement(source sqlmodel.SQLType) (sqlmodel.SQLType, bool)
}

// ResultCheckerPort identifies result types that a dialect's drivers cannot read.
//
// The analyser reports refused columns before generating code, placing each diagnostic at
// its output item.
type ResultCheckerPort interface {
	// UnreadableResult reports why the dialect's drivers cannot read a value of a type and
	// how to write the query so they can.
	//
	// Takes sqlType (sqlmodel.SQLType) which is the type of a column a query returns.
	//
	// Returns ResultProblem which says why and how.
	// Returns bool which is false for a type the drivers read.
	UnreadableResult(sqlType sqlmodel.SQLType) (ResultProblem, bool)
}

// UntypedArgumentPort is implemented by an engine that chooses a placeholder's type when
// a function's overloads take different types at its position.
type UntypedArgumentPort interface {
	// UntypedArgumentType chooses the type of an untyped argument from the types the
	// applicable overloads declare at its position.
	//
	// Takes candidates ([]sqlmodel.SQLType) which holds the declared types, in overload
	// order, more than one of them different.
	//
	// Returns sqlmodel.SQLType which is the chosen type.
	// Returns bool which is false when the engine cannot choose, leaving the argument
	// untyped.
	UntypedArgumentType(candidates []sqlmodel.SQLType) (sqlmodel.SQLType, bool)
}

// ArgumentCoercerPort describes conversions allowed specifically for function arguments.
//
// It is consulted after CanImplicitCast rejects an argument, without changing the common
// type of expressions. The analyser also consults it for an explicit conversion, such as
// CAST(x AS DATE), of a value CanImplicitCast does not convert. Where the coercion of an
// argument of the value's type to a parameter of the target type may be NULL, so may the
// conversion.
type ArgumentCoercerPort interface {
	// CoerceArgument reports whether the engine converts an argument to a function parameter
	// of another type, and how.
	//
	// Takes argument (CallArgument) which is the value the call passes, holding its type and
	// whether the query writes it as a literal.
	// Takes parameter (sqlmodel.SQLType) which is the type the function's parameter
	// declares.
	//
	// Returns ArgumentCoercion which says how the engine converts the argument.
	// Returns bool which is false when the engine does not convert it.
	CoerceArgument(argument CallArgument, parameter sqlmodel.SQLType) (ArgumentCoercion, bool)
}

// ArgumentRefuserPort is implemented by an engine that refuses some function arguments
// that the parameter's category or CanImplicitCast would accept, as PostgreSQL refuses a
// bigint where a function declares an integer.
type ArgumentRefuserPort interface {
	// RefusesArgument reports whether the engine refuses an argument for a parameter.
	//
	// Takes argument (CallArgument) which is the value the call passes.
	// Takes parameter (sqlmodel.SQLType) which is the type the parameter declares.
	//
	// Returns bool which is true when the engine refuses the argument.
	RefusesArgument(argument CallArgument, parameter sqlmodel.SQLType) bool
}

// ObjectKind names a kind of schema object that holds a name, for ObjectNamesPort.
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
	// RefusesTakenName reports whether the engine refuses to create an object of one kind
	// under a name an object of another kind holds.
	//
	// Takes created (ObjectKind) which is the kind of the object created.
	// Takes held (ObjectKind) which is the kind of the object holding the name.
	//
	// Returns bool which is true when the engine refuses the statement.
	RefusesTakenName(created, held ObjectKind) bool
}

// QueryTableTypesPort is implemented by a dialect whose CREATE TABLE ... AS SELECT
// declares each column with a type of its own rather than the query's result type, as
// SQLite declares the name of a copied column's affinity and no type for any other
// expression.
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

// ExtensionLoaderPort is an optional interface for providing function definitions for SQL
// extensions (e.g. CREATE EXTENSION pgcrypto).
type ExtensionLoaderPort interface {
	// LoadExtensionFunctions returns function signatures provided by the named extension.
	//
	// Takes name (string) which is the extension to load functions from.
	//
	// Returns []*sqlmodel.Function which are the extension's function signatures, and nil
	// when the extension is unknown.
	LoadExtensionFunctions(name string) []*sqlmodel.Function
}

// OperatorRequirement says what an engine needs before it has an operator between
// operands of two types. The zero value is an operator the engine has built in.
type OperatorRequirement struct {
	// Extension names the extension that adds the operator, such as pg_trgm, or is empty
	// when the engine has it without one.
	Extension string

	// Missing is true when the engine has no such operator, with or without an extension.
	Missing bool
}

// OperatorRequirementPort is an optional interface for a dialect whose engine has some
// operators only with an extension, or not at all, for some operand types.
//
// PostgreSQL's pg_trgm similarity operators between texts are one example. The analyser
// warns of such an operator, with Q005, where the schema lacks the extension.
type OperatorRequirementPort interface {
	// RequiresOperands reports whether the engine has an operator only for some operand
	// types or only with an extension, so the analyser types its operands and asks
	// OperatorRequirement.
	//
	// Takes operator (string) which is the operator as the dialect's parser spells it.
	//
	// Returns bool which is true when the operator's requirement depends on its operands.
	RequiresOperands(operator string) bool

	// OperatorRequirement says what the engine needs to have an operator between operands of
	// two types.
	//
	// Takes operator (string) which is the operator as the dialect's parser spells it.
	// Takes left (sqlmodel.SQLType) which is the left operand's type.
	// Takes right (sqlmodel.SQLType) which is the right operand's type.
	//
	// Returns OperatorRequirement which is the zero value for an operator the engine has
	// built in.
	OperatorRequirement(operator string, left, right sqlmodel.SQLType) OperatorRequirement
}
