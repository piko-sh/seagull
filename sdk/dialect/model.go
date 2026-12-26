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
	"seagull.sh/seagull/internal/sqlmodel"
)

const (
	// IdentifierFoldingNone keeps an unquoted identifier exactly as written.
	IdentifierFoldingNone = sqlmodel.IdentifierFoldingNone

	// IdentifierFoldingLower folds an unquoted identifier to lower case.
	IdentifierFoldingLower = sqlmodel.IdentifierFoldingLower

	// IdentifierFoldingUpper folds an unquoted identifier to upper case.
	IdentifierFoldingUpper = sqlmodel.IdentifierFoldingUpper

	// ParameterDirectiveNone marks parameters inferred without a sgl.param declaration and
	// directive specs whose roles declare no parameter.
	ParameterDirectiveNone = sqlmodel.ParameterDirectiveNone

	// ParameterDirectiveParam defines a standard query parameter.
	ParameterDirectiveParam = sqlmodel.ParameterDirectiveParam

	// ParameterDirectiveSortable defines a sortable input (dynamic ORDER BY) declared with
	// the standalone sgl.sortable directive. It does not bind a placeholder.
	ParameterDirectiveSortable = sqlmodel.ParameterDirectiveSortable

	// TableRowType is an implicit type owned by a table.
	TableRowType = sqlmodel.TableRowType

	// ViewRowType is an implicit type owned by an ordinary view.
	ViewRowType = sqlmodel.ViewRowType

	// MaterializedViewRowType is an implicit type owned by a materialised view.
	MaterializedViewRowType = sqlmodel.MaterializedViewRowType

	// RowQuantifierNone is a SELECT with no quantifier.
	RowQuantifierNone = sqlmodel.RowQuantifierNone

	// RowQuantifierAll is SELECT ALL, which keeps duplicate rows as no quantifier does.
	RowQuantifierAll = sqlmodel.RowQuantifierAll

	// RowQuantifierDistinct is SELECT DISTINCT, which compares every result column.
	RowQuantifierDistinct = sqlmodel.RowQuantifierDistinct

	// RowQuantifierDistinctOn is SELECT DISTINCT ON (...), which keeps one row for each
	// value of its keys, picked by the query's order.
	RowQuantifierDistinctOn = sqlmodel.RowQuantifierDistinctOn

	// SegmentText is SQL text, written as Text holds it.
	SegmentText = sqlmodel.SegmentText

	// SegmentParameter is one placeholder occurrence of the parameter at index Parameter of
	// AnalysedQuery.Parameters.
	//
	// TypeText is the type a typed placeholder form carries, as the query writes it, such as
	// UInt64 in {id:UInt64}, and is empty for a form without a type. A renderer writes the
	// placeholder in the form the code executes.
	SegmentParameter = sqlmodel.SegmentParameter

	// SegmentList represents a slice parameter used as an IN or NOT IN list. The renderer
	// chooses expanded placeholders or the dialect's array form.
	SegmentList = sqlmodel.SegmentList

	// SegmentListNullTest represents IS NULL or IS NOT NULL applied to a slice parameter.
	//
	// The generated predicate treats only a nil slice as NULL. An empty non-nil slice counts
	// as a value.
	SegmentListNullTest = sqlmodel.SegmentListNullTest

	// SegmentColumn represents a top-level output item and its expression.
	//
	// Renderers can wrap the expression while preserving its output alias.
	SegmentColumn = sqlmodel.SegmentColumn

	// SegmentStar represents a star output item and the columns used to expand it. AsWritten
	// preserves the original star unless one of its columns needs wrapping.
	SegmentStar = sqlmodel.SegmentStar

	// SegmentFilter is the WHERE condition a dynamic query or a runtime builder adds
	// predicates to.
	//
	// When Present, Children are the condition alone, the WHERE keyword preceding the
	// segment as text. Otherwise the segment has no children and marks where a WHERE clause
	// goes. Code inserting one writes its own leading space.
	SegmentFilter = sqlmodel.SegmentFilter

	// SegmentOrderBy is the ORDER BY clause, its keywords and modifiers included, as
	// Children when Present. Otherwise it has no children and marks where the clause goes.
	SegmentOrderBy = sqlmodel.SegmentOrderBy

	// SegmentPagination is the LIMIT, OFFSET and FETCH clauses as written, keywords
	// included, as Children when Present. Otherwise it has no children and marks where they
	// go.
	SegmentPagination = sqlmodel.SegmentPagination

	// SegmentValuesRow is the single row of an INSERT ... VALUES with exactly one row, from
	// its opening parenthesis through its closing one, as Children.
	SegmentValuesRow = sqlmodel.SegmentValuesRow

	// SegmentWrap wraps its child query in parentheses as a derived table.
	//
	// Text supplies the following alias clause, including its leading space and any column
	// names.
	SegmentWrap = sqlmodel.SegmentWrap

	// SegmentNativeJSON carries an optional output setting in Text. A driver reading a
	// native JSON result writes it here, after any runtime edits and before any FORMAT.
	SegmentNativeJSON = sqlmodel.SegmentNativeJSON

	// TemporalKindNone marks a type that is not temporal.
	TemporalKindNone = sqlmodel.TemporalKindNone

	// NetworkKindNone marks a type that is not a network value.
	NetworkKindNone = sqlmodel.NetworkKindNone

	// NetworkKindAddress is a single IP address with no prefix length. SQLType.Width gives
	// the IP version the SQL type contains, 32 for IPv4 only, 128 for IPv6 with IPv4
	// included as IPv4-mapped, and zero for a type that does not say.
	NetworkKindAddress = sqlmodel.NetworkKindAddress

	// NetworkKindPrefix is an IP address or network together with a prefix length.
	NetworkKindPrefix = sqlmodel.NetworkKindPrefix

	// NetworkKindHardware is a hardware (MAC) address.
	NetworkKindHardware = sqlmodel.NetworkKindHardware

	// QueryCommandOne reads the first row. A zero-row result is an error unless the query
	// sets Optional, which adds a boolean result indicating whether a row was found.
	QueryCommandOne = sqlmodel.QueryCommandOne

	// QueryCommandMany returns a slice of rows.
	QueryCommandMany = sqlmodel.QueryCommandMany

	// QueryCommandExec executes without returning rows.
	QueryCommandExec = sqlmodel.QueryCommandExec

	// QueryCommandExecResult returns the driver's execution result.
	QueryCommandExecResult = sqlmodel.QueryCommandExecResult

	// QueryCommandExecRows returns the affected row count.
	QueryCommandExecRows = sqlmodel.QueryCommandExecRows

	// QueryCommandBatch executes using the driver's batch strategy.
	QueryCommandBatch = sqlmodel.QueryCommandBatch

	// QueryCommandStream returns an iterator over rows.
	QueryCommandStream = sqlmodel.QueryCommandStream

	// QueryCommandCopyFrom uses the driver's bulk-insert strategy, such as PostgreSQL COPY.
	QueryCommandCopyFrom = sqlmodel.QueryCommandCopyFrom

	// QueryCommandAsyncExec submits a statement that the server completes asynchronously.
	//
	// The generated method reports submission errors. It does not wait for the mutation or
	// return an affected row count. Analysis rejects this command when the dialect disables
	// asynchronous mutations.
	QueryCommandAsyncExec = sqlmodel.QueryCommandAsyncExec

	// MaxArrayDimensions caps the array dimensions Seagull follows on a type, both the
	// dimensions Column.ValueType wraps and the [] suffixes of a type override. It bounds
	// the recursion over array types so a hostile schema or override cannot exhaust the
	// stack or memory.
	MaxArrayDimensions = sqlmodel.MaxArrayDimensions

	// GeneratedKindNone indicates the column is not generated.
	GeneratedKindNone = sqlmodel.GeneratedKindNone

	// GeneratedKindVirtual indicates a VIRTUAL generated column (computed on read, not
	// physically stored). This is the default in SQLite.
	GeneratedKindVirtual = sqlmodel.GeneratedKindVirtual

	// GeneratedKindStored indicates a STORED generated column (computed on write and
	// physically stored).
	GeneratedKindStored = sqlmodel.GeneratedKindStored

	// DataAccessUnknown means the function's data access is not declared. Treated
	// conservatively as potentially modifying data.
	DataAccessUnknown = sqlmodel.DataAccessUnknown

	// DataAccessReadOnly means the function does not modify data. It is IMMUTABLE or STABLE
	// in PostgreSQL, and NO SQL or READS SQL DATA in MySQL.
	DataAccessReadOnly = sqlmodel.DataAccessReadOnly

	// DataAccessModifiesData means the function may modify data. It is VOLATILE (the
	// default) in PostgreSQL, and MODIFIES SQL DATA in MySQL.
	DataAccessModifiesData = sqlmodel.DataAccessModifiesData

	// FunctionNullableCalledOnNull means the function is called even when arguments are
	// NULL. The result nullability depends on the function.
	FunctionNullableCalledOnNull = sqlmodel.FunctionNullableCalledOnNull

	// FunctionNullableReturnsNullOnNull means NULL is returned when any argument is NULL
	// (SQL STRICT / RETURNS NULL ON NULL INPUT).
	FunctionNullableReturnsNullOnNull = sqlmodel.FunctionNullableReturnsNullOnNull

	// FunctionNullableNeverNull means the function never returns NULL regardless of input
	// (e.g. COUNT).
	FunctionNullableNeverNull = sqlmodel.FunctionNullableNeverNull

	// FunctionNullableNullWhenArgumentNull means the called function returns NULL only when
	// the argument at Function.NullingArgument is NULL, and never because of any other
	// argument, as with a separator argument that decides the whole result.
	FunctionNullableNullWhenArgumentNull = sqlmodel.FunctionNullableNullWhenArgumentNull

	// FunctionNullableNullWithoutArgument marks a call nullable when the argument at
	// Function.NullingArgument is omitted or any supplied argument is NULL.
	FunctionNullableNullWithoutArgument = sqlmodel.FunctionNullableNullWithoutArgument

	// FunctionNullableNoValues marks an aggregate whose result is non-null as soon as one
	// input value is non-null.
	FunctionNullableNoValues = sqlmodel.FunctionNullableNoValues

	// FunctionNullableNoFiniteValues marks an aggregate that also admits NULL when its
	// inputs contain incompatible infinities, as SQLite AVG does.
	FunctionNullableNoFiniteValues = sqlmodel.FunctionNullableNoFiniteValues

	// ViewOrdinary is a view the engine computes each time a query reads it.
	ViewOrdinary = sqlmodel.ViewOrdinary

	// ViewMaterialized is a materialised view, which stores its rows.
	ViewMaterialized = sqlmodel.ViewMaterialized

	// ConstraintPrimaryKey is a PRIMARY KEY constraint.
	ConstraintPrimaryKey = sqlmodel.ConstraintPrimaryKey

	// ConstraintForeignKey is a FOREIGN KEY constraint.
	ConstraintForeignKey = sqlmodel.ConstraintForeignKey

	// ConstraintUnique is a UNIQUE constraint.
	ConstraintUnique = sqlmodel.ConstraintUnique

	// ConstraintCheck is a CHECK constraint.
	ConstraintCheck = sqlmodel.ConstraintCheck

	// ConstraintNotNull is a NOT NULL constraint.
	ConstraintNotNull = sqlmodel.ConstraintNotNull

	// ParameterContextComparison indicates a parameter in a comparison expression.
	ParameterContextComparison = sqlmodel.ParameterContextComparison

	// ParameterContextAssignment indicates a parameter in a SET assignment.
	ParameterContextAssignment = sqlmodel.ParameterContextAssignment

	// ParameterContextFunctionArgument indicates a parameter as a function argument.
	ParameterContextFunctionArgument = sqlmodel.ParameterContextFunctionArgument

	// ParameterContextCast indicates a parameter inside a CAST expression.
	ParameterContextCast = sqlmodel.ParameterContextCast

	// ParameterContextInList indicates a parameter in an IN list.
	ParameterContextInList = sqlmodel.ParameterContextInList

	// ParameterContextBetween indicates a parameter in a BETWEEN expression.
	ParameterContextBetween = sqlmodel.ParameterContextBetween

	// ParameterContextLimit indicates a parameter in a LIMIT clause.
	ParameterContextLimit = sqlmodel.ParameterContextLimit

	// ParameterContextOffset indicates a parameter in an OFFSET clause.
	ParameterContextOffset = sqlmodel.ParameterContextOffset

	// ParameterContextLike indicates a parameter inside a LIKE / ILIKE / GLOB / REGEXP
	// pattern expression. The associated ColumnReference (when set) names the column on the
	// left of the pattern operator.
	//
	// The parameter itself always carries a string pattern, so the analyser types it as text
	// regardless of the column's type.
	ParameterContextLike = sqlmodel.ParameterContextLike

	// ParameterContextUnknown indicates a parameter in an unrecognised context.
	ParameterContextUnknown = sqlmodel.ParameterContextUnknown
)

type (
	// ColumnOverride describes configured declarations and nullability for one SQL column.
	ColumnOverride = sqlmodel.ColumnOverride

	// IdentifierFolding is how a dialect changes the letter case of an identifier written
	// without quotes. A quoted identifier is never folded.
	IdentifierFolding = sqlmodel.IdentifierFolding

	// IdentifierCase describes how a dialect treats the letter case of identifiers, meaning
	// how it folds an unquoted one, and whether names then match regardless of case.
	//
	// A dialect's parser applies the folding to the identifiers it reads, using whether each
	// was quoted, so the names that reach the analyser are already canonical. The analyser
	// keys the catalogue and compares names through Key, so it compares exactly in a
	// case-sensitive dialect and ignores case in a case-insensitive one. Names that arrive
	// from outside SQL, such as a configured search path or a column override, are folded
	// with Fold first, as if written unquoted.
	IdentifierCase = sqlmodel.IdentifierCase

	// RowTypeRelations lists the represented relation kinds that own a type of the same
	// name. Zero leaves relation-owned types unclassified.
	RowTypeRelations = sqlmodel.RowTypeRelations

	// StarColumn is one output column a star stands for.
	StarColumn = sqlmodel.StarColumn

	// NetworkKind says which kind of network value a type in the network category holds. The
	// zero value, NetworkKindNone, marks a type outside the category.
	NetworkKind = sqlmodel.NetworkKind

	// StructField describes a single named field within a STRUCT type.
	StructField = sqlmodel.StructField

	// UnionMember describes a single tagged member within a UNION type.
	UnionMember = sqlmodel.UnionMember

	// FunctionOption sets an optional attribute of a function built by NewFunction.
	FunctionOption = sqlmodel.FunctionOption

	// FunctionDataAccess describes whether a function may modify database state.
	FunctionDataAccess = sqlmodel.FunctionDataAccess

	// FunctionArgument describes a single function parameter.
	FunctionArgument = sqlmodel.FunctionArgument

	// ArgumentReading is how a function's body reads an argument declared without a type.
	ArgumentReading = sqlmodel.ArgumentReading

	// FunctionNullableBehaviour describes how a function handles NULL inputs.
	FunctionNullableBehaviour = sqlmodel.FunctionNullableBehaviour

	// View represents a database view.
	View = sqlmodel.View

	// ViewKind says what kind of view a View is.
	ViewKind = sqlmodel.ViewKind

	// Enum represents a user-defined enum type.
	Enum = sqlmodel.Enum

	// CompositeType represents a user-defined composite type.
	CompositeType = sqlmodel.CompositeType

	// Domain is a named type declared over a base type, such as CREATE DOMAIN email AS text
	// NOT NULL. A column of a domain's type takes the base type, and cannot hold NULL when
	// the domain is NOT NULL, as a live database describes it.
	Domain = sqlmodel.Domain

	// Sequence represents a database sequence.
	Sequence = sqlmodel.Sequence

	// Index represents a database index.
	Index = sqlmodel.Index

	// Constraint represents a database constraint.
	Constraint = sqlmodel.Constraint

	// ConstraintKind identifies the type of constraint.
	ConstraintKind = sqlmodel.ConstraintKind

	// Function describes a SQL function as the catalogue records it, with its name,
	// arguments, return type and behaviour. A built-in function and one a migration creates
	// share this form, but a migration's parsed function body stays with the dialect's
	// definition of it and never reaches the catalogue.
	Function = sqlmodel.Function

	// ParameterContext describes where a parameter appears in a query.
	ParameterContext = sqlmodel.ParameterContext
)

// NewIntegerType returns an integer type of the given width and signedness, named as the
// engine spells it.
//
// Takes engineName (string) which is the engine's name for the type.
// Takes width (int) which is the size of the type in bits.
// Takes unsigned (bool) which is true for a type that holds no negative values.
//
// Returns SQLType which is the integer type.
func NewIntegerType(engineName string, width int, unsigned bool) SQLType {
	return sqlmodel.NewIntegerType(engineName, width, unsigned)
}

// NewFloatType returns a floating-point type of the given width, named as the engine
// spells it.
//
// Takes engineName (string) which is the engine's name for the type.
// Takes width (int) which is the size of the type in bits, such as 32 or 64.
//
// Returns SQLType which is the floating-point type.
func NewFloatType(engineName string, width int) SQLType {
	return sqlmodel.NewFloatType(engineName, width)
}

// NewTemporalType returns a temporal type of the given kind, named as the engine spells
// it.
//
// Takes engineName (string) which is the engine's name for the type.
// Takes kind (TemporalKind) which says whether it is a date, a time, a timestamp or an
// interval.
// Takes timeZone (bool) which is true for a zone-aware time or timestamp.
//
// Returns SQLType which is the temporal type.
func NewTemporalType(engineName string, kind TemporalKind, timeZone bool) SQLType {
	return sqlmodel.NewTemporalType(engineName, kind, timeZone)
}

// NewNetworkType returns a network type of the given kind, named as the engine spells it.
//
// Takes engineName (string) which is the engine's name for the type.
// Takes kind (NetworkKind) which says whether it is an address, a prefix or a hardware
// address.
//
// Returns SQLType which is the network type.
func NewNetworkType(engineName string, kind NetworkKind) SQLType {
	return sqlmodel.NewNetworkType(engineName, kind)
}

// TypeTooDeep checks element, key, field and member types against the depth limit.
//
// Takes sqlType (*SQLType) which is the type, and nil is never too deep.
//
// Returns bool which is true when a nested type reaches MaxTypeDepth, counting the outer
// type at depth zero.
func TypeTooDeep(sqlType *SQLType) bool {
	return sqlmodel.TypeTooDeep(sqlType)
}

// HoldsJSON looks for a JSON type within the depth limit, including in array elements,
// map keys and values, and struct fields.
//
// Takes sqlType (*SQLType) which is the type to inspect, and nil holds no JSON.
//
// Returns bool which is true when a JSON type is found before MaxTypeDepth.
func HoldsJSON(sqlType *SQLType) bool {
	return sqlmodel.HoldsJSON(sqlType)
}

// NewFunction builds a SQL function signature and applies options in order.
//
// Takes arguments ([]FunctionArgument) which is the retained argument slice, or nil for
// no arguments.
// Takes returnType (SQLType) which specifies the result type.
// Takes nullableBehaviour (FunctionNullableBehaviour) which says when the result is NULL.
// Takes options (...FunctionOption) which set any further attributes.
//
// Returns *Function which is the configured function.
func NewFunction(arguments []FunctionArgument, returnType SQLType, nullableBehaviour FunctionNullableBehaviour, options ...FunctionOption) *Function {
	return sqlmodel.NewFunction(arguments, returnType, nullableBehaviour, options...)
}

// WithFunctionName names a function.
//
// Takes name (string) which is the function's name.
//
// Returns FunctionOption which sets the name.
func WithFunctionName(name string) FunctionOption {
	return sqlmodel.WithFunctionName(name)
}

// WithReturnTypeFromArgument makes a function's result take the type of one of its
// arguments, as a polymorphic function's does.
//
// Takes position (int) which is the one-based position of the argument.
//
// Returns FunctionOption which sets ReturnTypeFromArgument.
func WithReturnTypeFromArgument(position int) FunctionOption {
	return sqlmodel.WithReturnTypeFromArgument(position)
}

// WithAggregate marks a function as an aggregate function.
//
// Returns FunctionOption which sets IsAggregate.
func WithAggregate() FunctionOption {
	return sqlmodel.WithAggregate()
}

// WithVariadic marks a function as variadic, accepting at least minArguments arguments.
//
// Takes minArguments (int) which is the fewest arguments a call may pass.
//
// Returns FunctionOption which sets IsVariadic and MinArguments.
func WithVariadic(minArguments int) FunctionOption {
	return sqlmodel.WithVariadic(minArguments)
}

// WithNullingArgument makes a function NULL only when the argument at a position is NULL,
// whatever its other arguments, by setting its NullableBehaviour to
// FunctionNullableNullWhenArgumentNull.
//
// Takes position (int) which is the zero-based position of the deciding argument.
//
// Returns FunctionOption which sets NullableBehaviour and NullingArgument.
func WithNullingArgument(position int) FunctionOption {
	return sqlmodel.WithNullingArgument(position)
}

// WithMinArguments sets the fewest arguments a call to a non-variadic function may pass,
// for functions whose trailing arguments are optional.
//
// Takes minArguments (int) which is the fewest arguments a call may pass.
//
// Returns FunctionOption which sets MinArguments.
func WithMinArguments(minArguments int) FunctionOption {
	return sqlmodel.WithMinArguments(minArguments)
}

// WithReturnsSet marks a function as returning a set of rows.
//
// Returns FunctionOption which sets ReturnsSet.
func WithReturnsSet() FunctionOption {
	return sqlmodel.WithReturnsSet()
}
