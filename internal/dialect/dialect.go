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
	"slices"

	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/sqlmodel"
)

// Info describes a dialect's identity, its comment and parameter syntax, the expressions
// it supports and the optional statement features it offers.
//
// Info is a struct rather than a set of methods so new fields can be added without
// changing every dialect.
//
// The Info a dialect returns belongs to the caller, which may keep or change it. An
// implementation builds a fresh value on each call and never hands out a slice or map it
// keeps at package level or in the dialect itself. Clone copies one.
type Info struct {
	// NativeJSONSetting names the query setting to enable for native JSON result columns. An
	// empty name means the dialect's wire format needs no such setting.
	NativeJSONSetting string

	// SchemaRules is how the engine names the constraints and indexes a migration leaves
	// unnamed, which a later statement can drop by that name.
	SchemaRules SchemaRules

	// RowIDAliases lists the names of the implicit row identifier column every ordinary
	// table has without declaring it, matched as identifiers, or nothing when the dialect
	// has no such column. CoreTypes.RowID is its type.
	RowIDAliases []string

	// SystemColumns lists implicit columns common to every table and excluded from star
	// expansion.
	SystemColumns []string

	// SchemaSearchPath lists the schemas searched for unqualified names, in order.
	//
	// New objects use the first existing schema, or the first entry if none exists.
	SchemaSearchPath []string

	// Facts is what generated code and the tools around the generator read about the
	// dialect, held once here.
	Facts

	// DDL describes how the engine applies changes to its schema.
	DDL DDLRules

	// Expressions is the set of expression kinds the dialect supports, and the analyser
	// reports any other kind as unsupported.
	Expressions ast.ExpressionFeature

	// ServerVersion selects the release used to parse and type SQL, using the dialect
	// default when server_version is unset.
	ServerVersion ServerVersion

	// ServerVersions is the supported release range for this engine or flavour.
	ServerVersions ServerVersionRange

	// RecursiveTypeSteps is how many rounds the engine widens a recursive CTE's column types
	// for, as ClickHouse 26.5 does under recursive_cte_max_steps_in_type_inference. Zero
	// keeps the anchor's types.
	//
	// Each round takes the common type of the types so far and the recursive member's types
	// over them.
	RecursiveTypeSteps int

	// SelectAliases lists clauses that can refer to select-list aliases. Including
	// ClauseSelectList also lets later select items reference earlier ones.
	SelectAliases ast.Clause

	// SelectAliasOperands lists clauses of SelectAliases that allow aliases inside
	// expressions, letting compared parameters take the aliased type. Visible columns take
	// precedence over same-name aliases, and the empty default leaves these aliases
	// unresolved and their parameters untyped.
	SelectAliasOperands ast.Clause

	// BareSelectAliases lists the clauses of SelectAliases where an alias may stand only as
	// a whole item, as PostgreSQL reads ORDER BY total but refuses ORDER BY total + 1.
	BareSelectAliases ast.Clause

	// AsyncMutations reports whether the dialect has mutations that complete asynchronously
	// on the server, such as ClickHouse ALTER UPDATE, and so supports the asyncexec query
	// command.
	AsyncMutations bool

	// ScalarFunctionsInFrom permits scalar calls in FROM as one-row, one-column relations,
	// with the call's type and nullability and the function or alias as the column name. It
	// excludes aggregate and set-returning calls, and false requires a table-valued
	// function.
	ScalarFunctionsInFrom bool

	// UngroupedColumns is how the engine treats a column a query reads outside every
	// aggregate when the query aggregates without a GROUP BY clause, as in SELECT name,
	// count(*) FROM items, which gives one row however many rows it reads. The zero value,
	// UngroupedColumnsNullable, types such a column nullable.
	UngroupedColumns UngroupedColumnRule

	// ViewsFollowTheirTables refreshes view columns after changes to tables or views, so
	// star projections reflect new columns and current types. False fixes the columns when
	// the view is created.
	ViewsFollowTheirTables bool

	// ComputedTemporalAsText types a date or timestamp a query computes, rather than reads
	// straight from a column, as the dialect's text type.
	//
	// It suits an engine whose drivers convert a value to a time only when the result column
	// is a table column declared with a temporal type, and otherwise return the value as it
	// is stored.
	ComputedTemporalAsText bool

	// ColumnLists describes which CTE and alias column lists of another length than their
	// relation the engine takes.
	ColumnLists ColumnListSyntax

	// ViewsOnRename is what renaming a table, or moving it to another schema, does to the
	// views that read it. The zero value, ViewsFollow, keeps them reading the table.
	ViewsOnRename ViewDependencyRule

	// ViewsOnDrop is what dropping a table does to the views that read it. The zero value
	// breaks them, as ViewsBreak does.
	ViewsOnDrop ViewDependencyRule

	// QueryTablesKeepNotNull reports whether CREATE TABLE AS preserves proven
	// non-nullability.
	QueryTablesKeepNotNull bool

	// FunctionOverloads reports an engine where CREATE FUNCTION under a name a function of
	// other argument types holds adds an overload, as PostgreSQL does. Other engines refuse
	// any second function of a name without OR REPLACE.
	FunctionOverloads bool

	// DuplicateUniqueRefused reports an engine that refuses a UNIQUE constraint over the
	// columns of one the table has, as DuckDB does.
	DuplicateUniqueRefused bool

	// SelectAliasesShadowColumns reports an engine where a select-list alias takes
	// precedence over a column of the same name in the clauses SelectAliases lists, as
	// ClickHouse does under its default prefer_column_name_to_alias = 0. Qualified
	// references and references within the item defining an alias still read columns.
	SelectAliasesShadowColumns bool

	// ForwardSelectAliases reports an engine where a select item may name the alias of a
	// later item of the same select list, as ClickHouse resolves SELECT x + 1 AS y, id AS x.
	ForwardSelectAliases bool

	// TableNameQualifiers reports an engine where a qualifier may name a table by its own
	// name though the FROM clause gives it an alias, as ClickHouse resolves SELECT t.a FROM
	// t AS x. An alias in any enclosing scope still takes precedence.
	TableNameQualifiers bool

	// NullableCorrelatedSubqueries reports an engine whose scalar subquery is nullable
	// whenever it reads a column of an enclosing query, as ClickHouse 26.8 types one
	// Nullable and returns NULL for a row it matches nothing for, even from count().
	NullableCorrelatedSubqueries bool

	// CoalesceTypedUpToNonNullable reports an engine that types COALESCE only by its
	// arguments up to the first that cannot be NULL, as ClickHouse does.
	CoalesceTypedUpToNonNullable bool
}

const (
	// UngroupedColumnsNullable is an engine that returns the query's one row, reading such a
	// column from one of the rows the query read, or NULL when it read none, so the analyser
	// types the column nullable.
	UngroupedColumnsNullable UngroupedColumnRule = iota

	// UngroupedColumnsWarned is an engine whose mode decides. It rejects the query in its
	// default mode and otherwise returns the row as UngroupedColumnsNullable describes, so
	// the analyser warns and types the column nullable.
	UngroupedColumnsWarned

	// UngroupedColumnsRejected is an engine that rejects the query, so the analyser reports
	// an error.
	UngroupedColumnsRejected
)

// ViewDependencyRule is what renaming or dropping a table does to the views that read it,
// as Info.ViewsOnRename and Info.ViewsOnDrop declare it.
type ViewDependencyRule uint8

const (
	// ViewsFollow is an engine whose views keep reading a renamed table, binding it by
	// identity as PostgreSQL does or rewriting their definitions as SQLite does. A view
	// cannot follow a dropped table, so on a drop it is as ViewsBreak.
	ViewsFollow ViewDependencyRule = iota

	// ViewsRefuse is an engine that refuses to rename or drop a table a view reads, as
	// CockroachDB refuses both and PostgreSQL refuses a drop without CASCADE.
	ViewsRefuse

	// ViewsBreak is an engine whose views name the tables they read, so a view reading a
	// renamed or dropped table fails until a relation of the name exists again, as MySQL,
	// MariaDB, ClickHouse and DuckDB do, and SQLite does after a drop.
	ViewsBreak
)

// Clone returns a copy of the Info that shares no slice or map with it, so either can be
// changed without changing the other. The lexical rules' callbacks are shared, as a
// function cannot be copied.
//
// Returns Info which is the copy, with a nil slice or map left nil, or the zero Info for
// a nil receiver.
func (info *Info) Clone() Info {
	if info == nil {
		return Info{}
	}
	clone := *info
	clone.Facts = info.Facts.Clone()
	clone.RowIDAliases = slices.Clone(info.RowIDAliases)
	clone.SystemColumns = slices.Clone(info.SystemColumns)
	clone.SchemaSearchPath = slices.Clone(info.SchemaSearchPath)
	return clone
}

// UngroupedColumnRule is how an engine treats a column a query reads outside every
// aggregate when the query aggregates without a GROUP BY clause, as Info.UngroupedColumns
// declares it.
type UngroupedColumnRule uint8

// CoreTypes names the dialect's own types for the values the analyser types itself rather
// than reading them from a column or a function signature. A dialect builds each with its
// own normaliser, so the analyser never invents an engine's type name.
type CoreTypes struct {
	// Boolean is the type of a comparison, an IS NULL, IN, BETWEEN or EXISTS test, and a
	// logical operator, unless the dialect types them itself as a PredicateTyperPort. An IS
	// NULL or EXISTS test is never NULL, and any other is NULL when an operand it reads may
	// be.
	Boolean sqlmodel.SQLType

	// Text is the dialect's general character string type.
	Text sqlmodel.SQLType

	// Count is the type of a row count, as COUNT(*) returns it.
	Count sqlmodel.SQLType

	// JSON is the dialect's JSON document type, or a type of the unknown category when the
	// dialect has none.
	JSON sqlmodel.SQLType

	// RowCount is the type of a parameter bound to LIMIT or OFFSET.
	RowCount sqlmodel.SQLType

	// RowID is the type of the implicit row identifier column Info.RowIDAliases names. It is
	// read only when the dialect lists aliases.
	RowID sqlmodel.SQLType

	// Void describes a function result that carries no value. Queries returning only this
	// type have no output to read.
	Void sqlmodel.SQLType
}

// RowRelation is a relation of a query that the query names where a value is expected, as
// RowValueTyperPort types it.
type RowRelation struct {
	// FunctionResultType identifies the declared row type of a single table function. Its
	// fields can also be projected individually through Columns.
	FunctionResultType *sqlmodel.SQLType

	// Name is the name of the table or view the relation reads, or empty for a relation the
	// catalogue does not hold, such as a derived table, a common table expression or a table
	// function.
	Name string

	// Schema is the schema of that table or view, or empty.
	Schema string

	// Columns holds the relation's columns in order, with the nullability the query gives
	// them.
	Columns []ast.ScopedColumn

	// Function reports a relation a table-valued function produces.
	Function bool

	// OuterJoined reports a relation on the nullable side of an outer join, which has no row
	// of its own where the join matched nothing.
	OuterJoined bool
}

// ResultProblem is why a dialect's drivers cannot read a value a query returns, as a
// ResultCheckerPort reports it.
type ResultProblem struct {
	// Reason says why the drivers cannot read the value, in the dialect's terms, such as
	// that the driver cannot read a STRUCT whose fields have no names.
	Reason string

	// Suggestion says how to write the query so the drivers can read the value, such as
	// naming the struct's fields.
	Suggestion string
}

// CallArgument is an argument of a function call as an ArgumentCoercerPort sees it.
type CallArgument struct {
	// Type is the argument's type, as the dialect types the expression the call passes.
	Type sqlmodel.SQLType

	// Literal marks an argument written directly as a SQL literal. Dialects may use this to
	// infer its type from a function parameter.
	Literal bool

	// Constant marks an argument written as a literal or as arithmetic on literals, such as
	// -1 or 2 * 3, which CockroachDB types from the parameter.
	Constant bool
}

// ArgumentCoercion is how an engine converts a function's argument to the type of its
// parameter, as an ArgumentCoercerPort reports it.
type ArgumentCoercion struct {
	// MayBeNull reports that the engine gives NULL for an argument it cannot convert, such
	// as a string that holds no date, rather than failing the statement, so a call with an
	// argument converted this way may be NULL whatever its arguments.
	MayBeNull bool

	// Untyped reports that the argument has no type of its own until the call binds, as a
	// DuckDB string literal has none. A call whose tied overloads declare different types at
	// such an argument is ambiguous, and the engine refuses it.
	Untyped bool
}
