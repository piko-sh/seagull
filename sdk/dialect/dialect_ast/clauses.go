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
	// ClauseWhere is a WHERE clause, or a filter an engine applies like one before grouping,
	// such as ClickHouse's PREWHERE.
	ClauseWhere = ast.ClauseWhere

	// ClauseJoinCondition is the ON condition of a join.
	ClauseJoinCondition = ast.ClauseJoinCondition

	// ClauseGroupBy is a GROUP BY clause.
	ClauseGroupBy = ast.ClauseGroupBy

	// ClauseHaving is a HAVING clause.
	ClauseHaving = ast.ClauseHaving

	// ClauseRowShaping is a clause an engine applies to the rows after HAVING, such as
	// QUALIFY or ClickHouse's LIMIT n BY.
	ClauseRowShaping = ast.ClauseRowShaping

	// ClauseOrderBy is an ORDER BY clause.
	ClauseOrderBy = ast.ClauseOrderBy

	// ClauseSetTarget is a column an UPDATE's SET clause assigns.
	ClauseSetTarget = ast.ClauseSetTarget

	// ClauseSetValue is a value an UPDATE's SET clause assigns.
	ClauseSetValue = ast.ClauseSetValue

	// ClauseSelectList identifies select-list alias references to earlier items. Dialects
	// use it in Info.SelectAliases, and clause expressions never use it.
	ClauseSelectList = ast.ClauseSelectList

	// ClauseInsertValue is a value of a row of an INSERT's VALUES list, recorded in the
	// order the rows and their values are written.
	ClauseInsertValue = ast.ClauseInsertValue
)

type (
	// Clause identifies one or more statement clauses where expressions or aliases occur.
	//
	// The zero value is an empty set.
	Clause = ast.Clause

	// ClauseExpression records an expression outside a statement's select list.
	//
	// The analyser uses it to validate clause references and locate unknown columns or
	// functions.
	ClauseExpression = ast.ClauseExpression
)
