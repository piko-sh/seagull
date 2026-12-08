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

package mysql

import (
	"fmt"
	"slices"

	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/dialect/dialectkit"
)

// missingAliasMessage refuses an AS that no alias follows.
const missingAliasMessage = "expected an alias after AS"

// valueOperandKinds lists the kinds of the number and parameter tokens, two of which
// never stand side by side in a value.
//
// Strings are left out, since adjacent strings concatenate.
var valueOperandKinds = []tokenKind{tokenNumber, tokenQuestionMark, tokenNamedParameter}

// insertTarget is the table an INSERT writes and the columns it lists.
type insertTarget struct {
	// table is the name of the table the INSERT writes.
	table string

	// columns lists the target columns the statement names, or nil when it names none.
	columns []string

	// width is the number of values each inserted row must give.
	//
	// It is the length of a column list naming columns, else the number of columns the
	// catalogue gives the table, or negative when the catalogue does not know them.
	width int

	// listed is true when the statement writes a column list, even an empty one.
	listed bool
}

// parseInsertTarget parses the optional column list after the table an INSERT writes.
//
// A parenthesis that opens a query, as in INSERT INTO t (SELECT ...), is the INSERT's
// rows, not a column list. An alias for the table is refused, as neither MySQL nor
// MariaDB takes one.
//
// Takes schema (string) which qualifies the table, or is empty.
// Takes tableName (string) which is the table's name.
//
// Returns insertTarget which is the table and its column list.
// Returns error when the table has an alias or the column list is malformed.
func (p *parser) parseInsertTarget(schema, tableName string) (insertTarget, error) {
	if p.IsKeyword(keywordAS) {
		return insertTarget{}, p.syntaxErrorAt("an INSERT takes no alias for the table it writes")
	}
	if p.Current().Kind != tokenLeftParen || p.isSubqueryStart() {
		return insertTarget{columns: nil, table: tableName, width: p.tableWidth(schema, tableName), listed: false}, nil
	}
	columns, err := p.parseColumnList()
	if err != nil {
		return insertTarget{}, err
	}
	width := len(columns)
	if width == 0 {
		width = p.tableWidth(schema, tableName)
	}
	return insertTarget{columns: columns, table: tableName, width: width, listed: true}, nil
}

// tableWidth counts the columns an INSERT that lists none writes, every column the table
// declares but a hidden one, such as an INVISIBLE column.
//
// Takes schema (string) which qualifies the table, or is empty.
// Takes name (string) which is the table's name.
//
// Returns int which is the count, or -1 when the catalogue does not know every column of
// the table.
func (p *parser) tableWidth(schema, name string) int {
	table := p.catalogue.LookupTable(schema, name)
	if table == nil || table.ColumnsReason != "" {
		return -1
	}
	width := 0
	for index := range table.Columns {
		if !table.Columns[index].Hidden {
			width++
		}
	}
	return width
}

// analyseInsertQuery analyses the query that gives an INSERT's rows, so its projection
// binds to the target columns, and refuses it when it gives a number of columns the
// target cannot take.
//
// Takes target (insertTarget) which is the target table and its column list.
//
// Returns *ast.RawQueryAnalysis which is the query's analysis.
// Returns error when the query fails to parse or gives the wrong number of columns.
func (p *parser) analyseInsertQuery(target insertTarget) (*ast.RawQueryAnalysis, error) {
	start := p.Current()
	p.insertProjectionTable = target.table
	p.insertProjectionColumns = target.columns
	p.insertProjectionIndex = 0
	analysis, err := p.analyseSelect()
	p.insertProjectionTable = ""
	p.insertProjectionColumns = nil
	if err != nil {
		return analysis, err
	}
	if widthError := insertQueryWidthError(analysis, target, start); widthError != nil {
		p.recordSyntaxError(widthError)
		return nil, widthError
	}
	return analysis, nil
}

// checkValuesRow refuses a VALUES row with a missing value or two values side by side.
//
// A row for an INSERT that names no columns, writing no list or an empty one, must also
// give as many values as the table has columns, or none, since an empty row is a row of
// defaults. A row for a list naming columns is left to the INSERT shape check, which
// reports its width.
//
// Takes open (int) which is the index of the row's opening parenthesis.
// Takes closing (int) which is the index of its closing parenthesis.
// Takes target (insertTarget) which is the target table and its column list.
//
// Returns error which is the recorded dialectkit.ParseError, or nil for a well-formed
// row.
func (p *parser) checkValuesRow(open, closing int, target insertTarget) error {
	width := target.width
	if closing == open+1 || len(target.columns) > 0 {
		width = -1
	}
	shape := dialectkit.ValuesRowShape[tokenKind]{Operands: valueOperandKinds, Width: width, EmptyRow: true}
	if rowError := dialectkit.ValuesRowError(p.Tokens, open, closing, valuesRowTokens, shape); rowError != nil {
		p.recordSyntaxError(rowError)
		return rowError
	}
	if rowError := p.adjacentStringError(open, closing); rowError != nil {
		p.recordSyntaxError(rowError)
		return rowError
	}
	return nil
}

// adjacentStringError finds a string beside a number or parameter outside parentheses in
// a VALUES row, as in (1 'x'), which no operator joins.
//
// Takes open (int) which is the index of the row's opening parenthesis.
// Takes closing (int) which is the index of its closing parenthesis.
//
// Returns *dialectkit.ParseError which is at the second of the two, or nil.
func (p *parser) adjacentStringError(open, closing int) *dialectkit.ParseError {
	depth := 0
	for index := open + 1; index < closing; index++ {
		current := p.Tokens[index]
		if current.Kind == tokenLeftParen {
			depth++
		}
		if current.Kind == tokenRightParen {
			depth--
		}
		if depth == 0 && index > open+1 && mixesStringAndOperand(p.Tokens[index-1].Kind, current.Kind) {
			return dialectkit.NewParseError(current, "expected an operator or a comma before "+current.Raw)
		}
	}
	return nil
}

// parseInsertSetClause parses the assignments of INSERT ... SET, which name the columns
// themselves, so a column list before SET is refused.
//
// Takes target (insertTarget) which is the target table and its column list.
//
// Returns error when a column list precedes SET or the assignments are malformed.
func (p *parser) parseInsertSetClause(target insertTarget) error {
	if target.listed {
		return p.syntaxErrorAt("INSERT ... SET names its columns in its assignments and takes no column list")
	}
	p.Advance()
	p.suppressClauses = true
	defer func() { p.suppressClauses = false }()
	return p.parseInsertAssignments(target.table)
}

// parseInsertAssignments parses the column = value assignments of INSERT ... SET or ON
// DUPLICATE KEY UPDATE, refusing an empty list, a row-valued assignment, a column that no
// = follows and a value followed by words that continue no expression.
//
// Takes tableName (string) which is the default table for unqualified column references.
//
// Returns error which is the recorded syntax error, or nil.
func (p *parser) parseInsertAssignments(tableName string) error {
	for {
		if p.Current().Kind == tokenLeftParen {
			return p.syntaxErrorAt("MySQL assigns one column at a time; write each as column = value")
		}
		if p.Current().Kind != tokenIdentifier {
			return p.syntaxErrorAt("expected an assignment, column = value")
		}
		if err := p.requireAssignmentOperator(); err != nil {
			return err
		}
		valueStart := p.parseSingleColumnSetClause(tableName)
		if err := p.checkAssignedValue(valueStart, p.Position); err != nil {
			return err
		}
		if p.Current().Kind != tokenComma {
			return nil
		}
		p.Advance()
	}
}

// checkAssignedValue refuses the value of an assignment unless its tokens are exactly one
// expression.
//
// Takes start (int) which is the index of the value's first token.
// Takes end (int) which is one past the index of its last token.
//
// Returns error which is the recorded syntax error, or nil.
func (p *parser) checkAssignedValue(start, end int) error {
	if start >= end {
		return p.syntaxErrorAt("expected a value to assign")
	}
	scratch := p.newChildParser(p.Tokens[start:end:end])
	scratch.skipSubqueries = true
	scratch.parseExpression()
	if scratch.syntaxError != nil {
		p.recordSyntaxError(scratch.syntaxError)
		return scratch.syntaxError
	}
	if !scratch.AtEnd() {
		err := dialectkit.NewParseError(scratch.Current(), "unexpected "+scratch.Current().Raw+" after the assigned value")
		p.recordSyntaxError(err)
		return err
	}
	return nil
}

// requireAssignmentOperator refuses an assignment whose column, plain or qualified, no =
// or := follows, as in v z = 1.
//
// Returns error which is the recorded syntax error at the token after the column, or nil.
func (p *parser) requireAssignmentOperator() error {
	index := p.Position + 1
	if index+1 < len(p.Tokens) && p.Tokens[index].Kind == tokenDot {
		index += 2
	}
	if index < len(p.Tokens) && p.Tokens[index].Kind == tokenOperator &&
		(p.Tokens[index].Value == "=" || p.Tokens[index].Value == ":=") {
		return nil
	}
	err := dialectkit.NewParseError(p.Tokens[min(index, len(p.Tokens)-1)], "expected = after the assigned column")
	p.recordSyntaxError(err)
	return err
}

// valuesInSubqueryError refuses VALUES(column) inside a subquery of ON DUPLICATE KEY
// UPDATE, which MariaDB reads only outside subqueries.
//
// Takes start (int) which is the index of the first assignment's first token.
// Takes end (int) which is one past the index of the last assignment's last token.
//
// Returns error which is the recorded syntax error at the VALUES, or nil.
func (p *parser) valuesInSubqueryError(start, end int) error {
	for index := start; index < end; index++ {
		if p.Tokens[index].Kind != tokenLeftParen || !p.opensQueryAt(index) {
			continue
		}
		closing := p.matchingRightParen(index)
		if closing < 0 {
			return nil
		}
		for inner := index + 1; inner < closing; inner++ {
			if p.Tokens[inner].IsKeyword(tokenIdentifier, keywordVALUES) && p.Tokens[inner+1].Kind == tokenLeftParen {
				err := dialectkit.NewParseError(p.Tokens[inner], "this dialect takes VALUES(column) in ON DUPLICATE KEY UPDATE "+
					"only outside a subquery")
				p.recordSyntaxError(err)
				return err
			}
		}
		index = closing
	}
	return nil
}

// insertQueryWidthError refuses a query giving an INSERT the wrong number of columns.
//
// An INSERT that names no columns, writing no list or an empty one, takes a query as wide
// as its table. A query whose width depends on a star is left alone, and a list naming
// columns is left to the INSERT shape check.
//
// Takes query (*ast.RawQueryAnalysis) which is the query's analysis.
// Takes target (insertTarget) which is the target table and its column list.
// Takes start (token) which is the query's first token.
//
// Returns error which is a dialectkit.ParseError at the query, or nil.
func insertQueryWidthError(query *ast.RawQueryAnalysis, target insertTarget, start token) error {
	switch {
	case query == nil || target.width < 0 || len(target.columns) > 0:
		return nil
	case len(query.OutputColumns) == 0 || slices.ContainsFunc(query.OutputColumns, dialectkit.IsStarColumn):
		return nil
	case len(query.OutputColumns) != target.width:
		return dialectkit.NewParseError(start, fmt.Sprintf("the query gives %d columns for the %d columns of table %s",
			len(query.OutputColumns), target.width, target.table))
	}
	return nil
}

// mixesStringAndOperand reports whether two neighbouring tokens are a string and a number
// or parameter, in either order.
//
// Takes previous (tokenKind) which is the first token's kind.
// Takes current (tokenKind) which is the second token's kind.
//
// Returns bool which is true for a string beside a number or parameter.
func mixesStringAndOperand(previous, current tokenKind) bool {
	return (previous == tokenString && slices.Contains(valueOperandKinds, current)) ||
		(current == tokenString && slices.Contains(valueOperandKinds, previous))
}
