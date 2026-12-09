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

package dialect_ast

import (
	"seagull.sh/seagull/internal/dialect/ast"
)

const (
	// ConflictActionUnrecorded is the zero value, meaning the dialect did not record whether
	// the statement handles conflicts, so nothing may be assumed either way.
	ConflictActionUnrecorded = ast.ConflictActionUnrecorded

	// ConflictActionNone marks a statement without a conflict clause.
	ConflictActionNone = ast.ConflictActionNone

	// ConflictActionDoNothing marks an INSERT that skips a conflicting row, as ON CONFLICT
	// DO NOTHING does, so a RETURNING clause returns no row for it.
	ConflictActionDoNothing = ast.ConflictActionDoNothing

	// ConflictActionDoUpdate marks an INSERT that updates the existing row instead, as ON
	// CONFLICT DO UPDATE does.
	ConflictActionDoUpdate = ast.ConflictActionDoUpdate

	// CompoundUnion is the UNION operator (removes duplicates).
	CompoundUnion = ast.CompoundUnion

	// CompoundUnionAll is the UNION ALL operator (keeps duplicates).
	CompoundUnionAll = ast.CompoundUnionAll

	// CompoundIntersect is the INTERSECT operator.
	CompoundIntersect = ast.CompoundIntersect

	// CompoundExcept is the EXCEPT operator.
	CompoundExcept = ast.CompoundExcept

	// JoinColumnsLead puts the merged columns first, in the order the USING clause lists
	// them or, for a NATURAL join, the order the left side has them, followed by the other
	// columns of the left side and then of the right side, as standard SQL does.
	JoinColumnsLead = ast.JoinColumnsLead

	// JoinColumnsInPlace keeps each merged column where the left side has it and drops it
	// from the right side.
	JoinColumnsInPlace = ast.JoinColumnsInPlace
)

type (
	// GroupingSets describes a GROUP BY whose grouping modifier, such as ROLLUP, CUBE,
	// GROUPING SETS or MySQL's WITH ROLLUP, groups different rows of the result by different
	// sets of its keys, so a subtotal row groups by fewer keys than a detail row, and a
	// grand total row by none.
	GroupingSets = ast.GroupingSets

	// RawQueryAnalysis is the dialect's initial analysis of a query before the analyser
	// applies type resolution and nullability propagation.
	RawQueryAnalysis = ast.RawQueryAnalysis

	// ConflictAction identifies what an INSERT does with a row that conflicts with an
	// existing one.
	ConflictAction = ast.ConflictAction

	// RawArrayJoinClause is an unresolved ClickHouse ARRAY JOIN entry.
	//
	// Each entry unfolds a source whose value is an array into one row per element, and
	// names the element by its alias. An entry whose alias is the name of the column it
	// unfolds, as an entry without an alias is, unfolds the column in place. Within the
	// query the column names its element, a star lists the element where it lists the
	// column, and the columns ElementPrefix extends the entry to unfold with it. An entry
	// with another alias leaves its source as it is and adds the alias, which names the
	// element without being part of the row a star lists.
	//
	// ClickHouse accepts both bare column references and arbitrary array-producing
	// expressions as the source. SourceColumn carries the bare-column form, SourceExpression
	// carries the textual body for the expression form such as literal arrays or
	// arrayMap(...) results, and Source carries either as an expression the analyser types.
	RawArrayJoinClause = ast.RawArrayJoinClause

	// CompoundOperator identifies a compound query operator.
	CompoundOperator = ast.CompoundOperator

	// Warning is what a dialect reports when a statement it analyses holds SQL the engine
	// runs but reads other than the statement appears to mean.
	Warning = ast.Warning

	// RawCompoundBranch holds a single branch of a compound query with its operator and
	// unresolved query analysis.
	RawCompoundBranch = ast.RawCompoundBranch

	// RawDerivedTableReference holds an unresolved subquery in a FROM clause. The analyser
	// resolves the inner query's output columns and registers them as a derived table in the
	// query's scope.
	RawDerivedTableReference = ast.RawDerivedTableReference

	// TVFColumnDefinition holds a column name and optional type name from an AS alias(col1
	// type1, col2 type2) clause on a table-valued function.
	TVFColumnDefinition = ast.TVFColumnDefinition

	// RawTableValuedFunctionReference holds an unresolved table-valued function call in a
	// FROM clause (e.g. json_each, generate_series).
	RawTableValuedFunctionReference = ast.RawTableValuedFunctionReference

	// TableFunctionCall is one of the function calls whose columns a table reference reads
	// together, as in ROWS FROM (f(...), g(...)).
	TableFunctionCall = ast.TableFunctionCall

	// RawOutputColumn is an unresolved output column from the dialect.
	RawOutputColumn = ast.RawOutputColumn

	// RawParameterReference is an unresolved parameter reference from the engine.
	RawParameterReference = ast.RawParameterReference

	// ColumnReference identifies a specific column in a specific table.
	ColumnReference = ast.ColumnReference

	// TableReference identifies a table in the FROM clause.
	TableReference = ast.TableReference

	// JoinClause describes a JOIN in the query.
	JoinClause = ast.JoinClause

	// JoinColumnPlacement says where a column that a USING clause or a NATURAL join merges
	// appears in the joined row an unqualified star expands to.
	JoinColumnPlacement = ast.JoinColumnPlacement

	// JoinUsing describes the columns a join with a USING clause, or a NATURAL join, merges,
	// where each appears once in the joined row and can be named without a qualifier.
	JoinUsing = ast.JoinUsing

	// RawCTEDefinition is an unresolved CTE from the dialect.
	RawCTEDefinition = ast.RawCTEDefinition

	// ScopedColumn is a column within a scoped table, carrying its resolved type and
	// JOIN-adjusted nullability.
	ScopedColumn = ast.ScopedColumn

	// EngineDetail holds engine-specific statement data that the analyser leaves untouched.
	EngineDetail = ast.EngineDetail

	// FullTextSearch is a full-text search over a list of columns, such as MySQL's MATCH
	// (title, body) AGAINST (...), which the engine runs only through a full-text index of
	// exactly those columns.
	FullTextSearch = ast.FullTextSearch

	// FullTextSearcher is the detail of a dialect that records its queries' full-text
	// searches.
	FullTextSearcher = ast.FullTextSearcher

	// IndexHint is a hint that names indexes of the table it follows, such as MySQL's USE
	// INDEX (by_email) or SQLite's INDEXED BY by_email. The engine refuses the query when
	// the table has no index of a name the hint gives.
	IndexHint = ast.IndexHint

	// IndexHinter is the detail of a dialect that records its queries' index hints.
	IndexHinter = ast.IndexHinter
)
