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

package sqlite

import (
	"fmt"
	"slices"
	"strings"

	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/dialect/dialectkit"
	"seagull.sh/seagull/internal/sqlmodel"
)

// valuesOperandKinds are the kinds of the literal and parameter tokens, two of which
// never stand side by side in a value, as in (1 'x').
var valuesOperandKinds = []tokenKind{tokenNumber, tokenString, tokenBlobLiteral, tokenQuestionMark, tokenNumberedParameter, tokenNamedParameter}

// conflictTargetColumnSuffixes lists the words that may follow the column of an ON
// CONFLICT target item.
var conflictTargetColumnSuffixes = []string{keywordCOLLATE, "ASC", "DESC"}

// insertRows is what the rows of an INSERT must fit: the table it writes, the columns it
// lists and the number of values each row holds.
type insertRows struct {
	// tableName is the table the INSERT writes, which scopes the columns of its values.
	tableName string

	// columnNames lists the target columns the statement names, in order.
	columnNames []string

	// width is the number of values each row must hold, or negative when the dialect leaves
	// it unchecked.
	width int

	// listed records that the statement writes a column list.
	listed bool
}

// catalogueTable finds the table a reference names in the catalogue the statement runs
// against.
//
// Takes reference (ast.TableReference) which names the table.
//
// Returns *sqlmodel.Table which is the table, or nil when there is no catalogue or it
// does not hold the table.
func (p *parser) catalogueTable(reference ast.TableReference) *sqlmodel.Table {
	if p.columnNames == nil || p.columnNames.catalogue == nil || reference.Name == "" {
		return nil
	}
	return p.columnNames.catalogue.LookupTable(reference.Schema, reference.Name)
}

// newInsertRows describes what the rows of an INSERT must fit.
//
// An INSERT that lists no columns gives each row as many values as the table has columns,
// which SQLite checks before it runs the statement. The rows of one that lists columns
// are left to the insert shape check, which reports a row of the wrong width as Q064.
//
// Takes target (ast.TableReference) which is the table the INSERT writes.
// Takes columnNames ([]string) which are the columns the statement lists.
// Takes listed (bool) which records that the statement writes a column list.
//
// Returns insertRows which describes the rows, whose width is negative when the statement
// lists columns or the table is unknown, virtual or has generated columns.
func (p *parser) newInsertRows(target ast.TableReference, columnNames []string, listed bool) insertRows {
	rows := insertRows{tableName: target.Name, columnNames: columnNames, width: -1, listed: listed}
	table := p.catalogueTable(target)
	if listed || table == nil || table.IsVirtual {
		return rows
	}
	width := 0
	for index := range table.Columns {
		switch {
		case table.Columns[index].Hidden:
		case table.Columns[index].IsGenerated:
			return rows
		default:
			width++
		}
	}
	rows.width = width
	return rows
}

// checkValuesRow records a syntax error unless the parenthesised VALUES row between open
// and closing has a value between every pair of commas, no two literals or parameters
// side by side, and as many values as the INSERT's rows hold.
//
// Takes open (int) which is the index of the row's opening parenthesis.
// Takes closing (int) which is the index of its closing parenthesis.
// Takes rows (insertRows) which is what the row must fit.
func (p *parser) checkValuesRow(open, closing int, rows insertRows) {
	shape := dialectkit.ValuesRowShape[tokenKind]{Operands: valuesOperandKinds, Width: rows.width, EmptyRow: false}
	if rowError := dialectkit.ValuesRowError(p.Tokens, open, closing, valuesRowTokens, shape); rowError != nil {
		p.recordSyntaxError(rowError)
	}
}

// parseDefaultValues parses the DEFAULT VALUES source of an INSERT.
//
// SQLite refuses it after a column list, since it gives no values for the listed columns,
// and before an upsert clause.
//
// Takes rows (insertRows) which is what the rows of the INSERT must fit.
//
// Returns error when VALUES does not follow DEFAULT, the INSERT lists columns, or an ON
// CONFLICT clause follows.
func (p *parser) parseDefaultValues(rows insertRows) error {
	defaultToken := p.Advance()
	if _, err := p.ExpectKeyword(keywordVALUES); err != nil {
		p.recordSyntaxError(err)
		return err
	}
	var sourceError error
	switch {
	case rows.listed:
		sourceError = dialectkit.NewParseError(defaultToken, fmt.Sprintf("DEFAULT VALUES gives 0 values for the %d columns the INSERT lists", len(rows.columnNames)))
	case p.IsKeyword(keywordON):
		sourceError = dialectkit.NewParseError(p.Current(), "SQLite takes no ON CONFLICT clause after DEFAULT VALUES")
	default:
		return nil
	}
	p.recordSyntaxError(sourceError)
	return sourceError
}

// parseInsertQuery parses the SELECT an INSERT writes.
//
// It refuses a SELECT without a column list whose width differs from the table's, and an
// upsert clause straight after the last source of the SELECT's FROM clause, which SQLite
// reads as that source's join constraint unless a WHERE clause comes between.
//
// Takes rows (insertRows) which is what the rows of the INSERT must fit.
//
// Returns *ast.RawQueryAnalysis which is the analysed SELECT.
// Returns error when the SELECT fails to parse.
func (p *parser) parseInsertQuery(rows insertRows) (*ast.RawQueryAnalysis, error) {
	start := p.Position
	p.insertTargetTable = rows.tableName
	p.insertTargetColumns = rows.columnNames
	selected, err := p.analyseSelect()
	if err != nil {
		return selected, err
	}
	p.checkInsertQueryWidth(selected, rows, p.tokenAt(start))
	if p.IsKeyword(keywordON) && p.endsInUnconstrainedSource(start, p.Position) {
		p.recordSyntaxError(dialectkit.NewParseError(p.Current(),
			"SQLite reads this ON as the join constraint of the last source in the FROM clause; write WHERE true before ON CONFLICT"))
	}
	return selected, nil
}

// checkInsertQueryWidth records a syntax error when an INSERT that lists no columns
// writes a SELECT whose width differs from the table's.
//
// A SELECT with a star is left alone, and a column list is checked against the SELECT
// after analysis.
//
// Takes selected (*ast.RawQueryAnalysis) which is the analysed SELECT, or nil.
// Takes rows (insertRows) which is what the rows of the INSERT must fit.
// Takes at (token) which is the first token of the SELECT.
func (p *parser) checkInsertQueryWidth(selected *ast.RawQueryAnalysis, rows insertRows, at token) {
	if selected == nil || rows.width < 0 || len(selected.OutputColumns) == 0 {
		return
	}
	if slices.ContainsFunc(selected.OutputColumns, dialectkit.IsStarColumn) {
		return
	}
	if width := len(selected.OutputColumns); width != rows.width {
		p.recordSyntaxError(dialectkit.NewParseError(at, fmt.Sprintf("table %s has %d columns but the SELECT gives %d values", rows.tableName, rows.width, width)))
	}
}

// endsInUnconstrainedSource reports whether the query between start and end ends in a
// FROM clause whose last source has no ON or USING constraint, so that an ON after it
// continues that source.
//
// Takes start (int) which is the index of the query's first token.
// Takes end (int) which is the index past its last token.
//
// Returns bool which is true when the last source is open to a join constraint.
func (p *parser) endsInUnconstrainedSource(start, end int) bool {
	depth := 0
	inFrom, open := false, false
	for index := start; index < end && index < len(p.Tokens); index++ {
		current := p.Tokens[index]
		switch current.Kind {
		case tokenLeftParen:
			depth++
		case tokenRightParen:
			depth--
		default:
			if depth == 0 {
				inFrom, open = fromClauseState(current, inFrom, open)
			}
		}
	}
	return open
}

// warnUnknownConflictTargets warns of each column the parenthesised ON CONFLICT target at
// the cursor names that the table the INSERT writes lacks, which SQLite refuses as no
// such column.
//
// Takes target (ast.TableReference) which is the table the INSERT writes.
func (p *parser) warnUnknownConflictTargets(target ast.TableReference) {
	table := p.catalogueTable(target)
	if table == nil || p.Current().Kind != tokenLeftParen {
		return
	}
	depth := 0
	for index := p.Position; index < len(p.Tokens); index++ {
		kind := p.Tokens[index].Kind
		switch kind {
		case tokenLeftParen:
			depth++
		case tokenRightParen:
			depth--
		default:
		}
		if depth == 0 {
			return
		}
		if depth == 1 && (kind == tokenLeftParen || kind == tokenComma) {
			p.warnUnknownConflictColumn(table, index+1)
		}
	}
}

// warnUnknownConflictColumn warns when the ON CONFLICT target item starting at index is a
// bare column the table lacks.
//
// Takes table (*sqlmodel.Table) which is the table the INSERT writes.
// Takes index (int) which is the index of the item's first token.
func (p *parser) warnUnknownConflictColumn(table *sqlmodel.Table, index int) {
	name := p.tokenAt(index)
	if name.Kind != tokenIdentifier || !endsConflictTargetColumn(p.tokenAt(index+1)) {
		return
	}
	if p.columnNames.catalogue.FindColumn(table.Schema, table.Name, name.Value) != nil {
		return
	}
	if slices.ContainsFunc(rowIDAliases, func(alias string) bool { return strings.EqualFold(alias, name.Value) }) {
		return
	}
	p.warn(name, fmt.Sprintf("unknown column %q in table %q", name.Value, table.Name))
}

// checkAssignment records a syntax error unless the SET assignment between start and end
// names one column, then =, then one expression.
//
// A row assignment, (a, b) = ..., is left to the scan that read it.
//
// Takes start (int) which is the index of the assignment's first token.
// Takes end (int) which is the index past its last token.
func (p *parser) checkAssignment(start, end int) {
	equals := p.assignmentOperator(start, end)
	if equals < 0 {
		p.recordSyntaxError(dialectkit.NewParseError(p.tokenAt(start), "expected column = value"))
		return
	}
	if p.Tokens[start].Kind == tokenLeftParen {
		return
	}
	if targetError := p.assignmentTargetError(start, equals); targetError != nil {
		p.recordSyntaxError(targetError)
		return
	}
	p.checkAssignedValue(equals+1, end)
}

// assignmentTargetError checks the column a SET assignment names, which is one name,
// qualified or not.
//
// Takes start (int) which is the index of the assignment's first token.
// Takes equals (int) which is the index of its =.
//
// Returns *dialectkit.ParseError which locates the first token out of place, or nil.
func (p *parser) assignmentTargetError(start, equals int) *dialectkit.ParseError {
	for index := start; index < equals; index++ {
		expected := tokenIdentifier
		if (index-start)%2 == 1 {
			expected = tokenDot
		}
		if p.Tokens[index].Kind != expected {
			return dialectkit.NewParseError(p.Tokens[index], "expected the column the assignment sets")
		}
	}
	if equals == start || p.Tokens[equals-1].Kind != tokenIdentifier {
		return dialectkit.NewParseError(p.Tokens[equals], "expected the column the assignment sets")
	}
	return nil
}

// checkAssignedValue records a syntax error unless the tokens between start and end are
// one expression.
//
// Takes start (int) which is the index of the value's first token.
// Takes end (int) which is the index past its last token.
func (p *parser) checkAssignedValue(start, end int) {
	if start >= end {
		p.recordSyntaxError(dialectkit.NewParseError(p.tokenAt(start), "expected the value the assignment sets"))
		return
	}
	scratch := p.newChildParser(p.Tokens[start:end:end])
	scratch.skipSubqueries = true
	scratch.parseExpression()
	switch {
	case scratch.syntaxError != nil:
		p.recordSyntaxError(scratch.syntaxError)
	case !scratch.AtEnd():
		p.recordSyntaxError(dialectkit.NewParseError(scratch.Current(), "expected an operator, a comma or the end of the assignment"))
	default:
	}
}

// parseWriteTarget parses the table an UPDATE or DELETE writes, its alias, which SQLite
// accepts only after AS, and any index hint after it.
//
// Returns tableName (string) which is the table's name without its schema.
// Returns tableAlias (string) which is the alias, or empty when none is written.
func (p *parser) parseWriteTarget() (tableName string, tableAlias string) {
	if p.Current().Kind != tokenIdentifier {
		return "", ""
	}
	tableName, tableAlias, err := p.parseInsertTargetName()
	if err != nil {
		p.recordSyntaxError(err)
		return tableName, tableAlias
	}
	p.parseIndexHint(ast.TableReference{Schema: "", Name: tableName, Alias: tableAlias})
	return tableName, tableAlias
}

// fromClauseState follows a token outside every parenthesis of a query, saying whether it
// is in a FROM clause and whether that clause's last source still takes a join
// constraint.
//
// Takes current (token) which is the token.
// Takes inFrom (bool) which says whether the tokens before it are in a FROM clause.
// Takes open (bool) which says whether the last source before it takes a constraint.
//
// Returns stillInFrom (bool) which says whether the token leaves the query in a FROM
// clause.
// Returns stillOpen (bool) which says whether the last source then takes a constraint.
func fromClauseState(current token, inFrom, open bool) (stillInFrom, stillOpen bool) {
	if current.Kind == tokenComma {
		return inFrom, inFrom
	}
	switch current.Keyword(tokenIdentifier) {
	case keywordFROM, keywordJOIN:
		return true, true
	case keywordON, "USING":
		return inFrom, false
	case keywordSELECT, keywordWHERE, keywordGROUP, keywordHAVING, "WINDOW", keywordORDER, keywordLIMIT, keywordVALUES:
		return false, false
	default:
		return inFrom, open
	}
}

// endsConflictTargetColumn reports whether a token ends a bare column of an ON CONFLICT
// target: the comma or parenthesis after it, or the COLLATE or sort order it may take.
//
// Takes next (token) which is the token after the column's name.
//
// Returns bool which is true when the name stands alone as the item's column.
func endsConflictTargetColumn(next token) bool {
	if next.Kind == tokenComma || next.Kind == tokenRightParen {
		return true
	}
	return slices.Contains(conflictTargetColumnSuffixes, next.Keyword(tokenIdentifier))
}
