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

package clickhouse

import (
	"fmt"
	"slices"
	"strings"

	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/dialect/dialectkit"
	"seagull.sh/seagull/internal/sqlmodel"
)

const (
	// messageMapLiteralOutsideValues is the syntax error at the brace of a map literal
	// outside the rows of an INSERT ... VALUES, where ClickHouse reads '{' only as a
	// placeholder.
	messageMapLiteralOutsideValues = "a map literal {key: value} is read only in the rows of INSERT ... VALUES; " +
		"elsewhere ClickHouse reads '{' as a {name:Type} placeholder, so write map(key, value, ...) instead"

	// messageUnmatchedBrace is the syntax error at a '}' that closes no map literal.
	messageUnmatchedBrace = "unexpected '}'"

	// messagePlaceholderInMapLiteral is the syntax error at a placeholder inside a map
	// literal, which ClickHouse reads as data and does not substitute.
	messagePlaceholderInMapLiteral = "ClickHouse reads a map literal {key: value} as data and substitutes no placeholder inside it: " +
		"write map(key, value, ...) around it, or bind the whole map as one {name:Map(K, V)} placeholder"
)

// insertRowsWords lists the words that start what an INSERT inserts after its SETTINGS.
var insertRowsWords = []string{"VALUES", kwFormat, "SELECT", kwWith, "FROM"}

// valuesRowOperands lists the kinds of token that hold one whole value in a VALUES row,
// two of which cannot stand side by side, as in (1 'x').
var valuesRowOperands = []tokenKind{tokenNumber, tokenString, tokenClickHouseParam}

// rowBounds locates a parenthesised row by the indices of its parentheses.
type rowBounds struct {
	// open is the index of the row's opening parenthesis.
	open int

	// closing is the index of its closing parenthesis.
	closing int
}

// analyseInsert parses an INSERT statement.
//
// The ClickHouse INSERT has this shape.
//
//	INSERT INTO [db.]table [(col1, col2, ...)] {VALUES (...) | SELECT ...
//	    | FORMAT format_name data | FUNCTION ...}
//
// The analysis captures the target table, optional column list, and any SELECT body.
// FORMAT-driven inserts (CSV, JSONEachRow, etc.) are accepted but the body data is
// discarded. A RETURNING clause, which ClickHouse does not have, is recorded so the
// analyser reports it.
//
// Returns *ast.RawQueryAnalysis which is the analysed INSERT statement.
// Returns error when the statement is malformed or the parse depth limit is exceeded.
func (p *parser) analyseInsert() (*ast.RawQueryAnalysis, error) {
	if p.analysisDepth >= p.maxParseDepth {
		return nil, p.depthError()
	}
	p.analysisDepth++
	defer func() { p.analysisDepth-- }()

	analysis, err := p.analyseInsertHeader()
	if err != nil {
		return nil, err
	}
	if err := p.analyseInsertBody(analysis); err != nil {
		return nil, err
	}
	p.parseInsertTail(analysis)
	if p.analysisDepth == 1 && p.firstParameterTypeError != nil {
		return analysis, p.firstParameterTypeError
	}
	return analysis, nil
}

// analyseInsertHeader consumes the "INSERT INTO [db.]table [(cols)]" prefix and returns
// the initialised analysis with the target table and any column list populated.
//
// A parenthesis that opens a query, as in INSERT INTO t (SELECT ...), is the INSERT's
// rows rather than a column list, so it is left for the body.
//
// Returns *ast.RawQueryAnalysis which is the analysis with the header populated.
// Returns error when the prefix is malformed.
func (p *parser) analyseInsertHeader() (*ast.RawQueryAnalysis, error) {
	analysis := &ast.RawQueryAnalysis{}

	if p.MatchKeyword(kwWith) {
		if err := p.parseCTEList(analysis); err != nil {
			return nil, err
		}
	}

	if _, err := p.ExpectKeyword("INSERT"); err != nil {
		return nil, err
	}
	if !p.MatchKeyword("INTO") {
		return nil, dialectkit.NewParseError(p.Current(), "expected INTO after INSERT")
	}
	if p.IsKeyword("FUNCTION") {
		return nil, dialectkit.NewParseError(p.Current(), "INSERT INTO FUNCTION is not supported: name the table the rows are written to")
	}
	p.MatchKeyword("TABLE")

	database, name, nameErr := p.parseDatabaseQualifiedName()
	if nameErr != nil {
		return nil, nameErr
	}

	analysis.InsertTable = name
	analysis.InsertTarget = ast.TableReference{Schema: database, Name: name, Alias: ""}
	analysis.FromTables = []ast.TableReference{{
		Schema: database,
		Name:   name,
		Alias:  "",
	}}

	if p.Current().Kind == tokenLeftParen && !p.startsSubquery(1) {
		columns, err := p.parseInsertTargetColumns()
		if err != nil {
			return nil, err
		}
		analysis.InsertColumns = columns
	}
	return analysis, nil
}

// parseInsertTargetColumns reads the column list after an INSERT's table, which
// ClickHouse lets end in a comma, and the (*) list that names every column.
//
// Returns []string which is the named columns, or nil for (*).
// Returns error when the list is empty, two commas meet, or the list is left open.
func (p *parser) parseInsertTargetColumns() ([]string, error) {
	if p.PeekAt(1).Kind == tokenStar && p.PeekAt(2).Kind == tokenRightParen {
		p.Advance()
		p.Advance()
		p.Advance()
		return nil, nil
	}
	opening := p.Advance()
	var columns []string
	for {
		name, err := p.parseIdentifierOrKeyword()
		if err != nil {
			return nil, err
		}
		columns = append(columns, name)
		if p.Current().Kind == tokenComma {
			p.Advance()
		}
		if p.Current().Kind == tokenRightParen {
			p.Advance()
			return columns, nil
		}
		if p.AtEnd() {
			return nil, dialectkit.NewParseError(opening, "unmatched parenthesis")
		}
		if p.Tokens[p.Position-1].Kind != tokenComma {
			return nil, dialectkit.NewParseError(p.Current(), "expected ',' or ')' in column list")
		}
	}
}

// analyseInsertBody dispatches on the keyword after the target list (VALUES, FORMAT,
// SELECT or WITH) and populates the analysis with any nested SELECT columns or with the
// captured parameter references for VALUES and opaque-body forms.
//
// Takes analysis (*ast.RawQueryAnalysis) which receives the parsed body details.
//
// Returns error when the nested SELECT body is malformed.
func (p *parser) analyseInsertBody(analysis *ast.RawQueryAnalysis) error {
	if p.MatchKeyword(kwSettings) {
		p.parseInsertSettings(analysis)
	}
	switch {
	case p.MatchKeyword("VALUES"):
		start := p.Position
		p.insertData = start
		rowsEnd := topLevelKeywordIndex(p.Tokens, start, kwReturning)
		if rowsEnd < 0 {
			rowsEnd = len(p.Tokens)
		}
		if err := p.checkValuesRows(start, rowsEnd); err != nil {
			return err
		}
		p.markValuesPlaceholders(start, rowsEnd, analysis.InsertTable, analysis.InsertColumns)
		p.collectClickHouseParametersUntilReturning(analysis, sqlmodel.ParameterContextAssignment)
		p.recordValuesRows(analysis, start, p.Position)
	case p.MatchKeyword("FORMAT"):
		return p.analyseInsertFormat()
	case p.IsKeyword("SELECT") || p.IsKeyword("WITH") || p.startsSubquery(1):
		nested, err := p.analyseInsertQuery()
		if err != nil {
			return err
		}

		analysis.ParameterReferences = append(analysis.ParameterReferences, nested.ParameterReferences...)
		analysis.InsertSelect = nested
	case p.IsKeyword("FROM") && p.Peek().IsKeyword(tokenIdentifier, "INFILE"):
		p.consumeRemainder()
	default:
		return dialectkit.NewParseError(p.Current(), "expected VALUES, FORMAT, SELECT, WITH, SETTINGS or FROM INFILE")
	}
	return nil
}

// analyseInsertFormat reads the format name after an INSERT's FORMAT and the data after
// it, checking the rows of the Values format as the VALUES rows are checked and leaving
// any other format's data unread.
//
// Returns error when no format name follows FORMAT or the Values rows are malformed.
func (p *parser) analyseInsertFormat() error {
	if p.Current().Kind != tokenIdentifier || p.Current().Quoted {
		return dialectkit.NewParseError(p.Current(), "expected a format name after FORMAT")
	}
	p.insertData = p.Position
	name := p.Advance()
	if strings.EqualFold(name.Value, "Values") {
		if err := p.checkValuesRows(p.Position, len(p.Tokens)); err != nil {
			return err
		}
	}
	p.consumeRemainder()
	return nil
}

// parseInsertTail reads the RETURNING clause and the SETTINGS clause that may follow an
// INSERT's rows or query, refusing a SETTINGS keyword that names no setting.
//
// Takes analysis (*ast.RawQueryAnalysis) which receives the RETURNING clause and any
// placeholders.
func (p *parser) parseInsertTail(analysis *ast.RawQueryAnalysis) {
	p.parseReturningIfPresent(analysis)
	if !p.MatchKeyword(kwSettings) {
		return
	}
	if p.AtEnd() || p.Current().Kind == tokenSemicolon {
		p.recordSyntaxError(dialectkit.NewParseError(p.Current(), "expected a setting after SETTINGS"))
	}
	p.parseSettingsClause(analysis)
}

// parseInsertSettings reads the SETTINGS list an INSERT may give before its rows, `name =
// value, ...`, registering any placeholder in a value and stopping at the rows.
//
// Takes analysis (*ast.RawQueryAnalysis) which receives any placeholders.
func (p *parser) parseInsertSettings(analysis *ast.RawQueryAnalysis) {
	depth := 0
	for !p.AtEnd() {
		current := p.Current()
		if depth == 0 && p.startsInsertRows() {
			return
		}
		if current.Kind == tokenClickHouseParam {
			p.registerClickHouseParameter(analysis, current, sqlmodel.ParameterContextComparison)
		}
		depth = nestingAfter(current, depth)
		p.Advance()
	}
}

// startsInsertRows reports whether the current token starts what an INSERT inserts: its
// VALUES or FORMAT rows, its query, or FROM INFILE.
//
// Returns bool which is true when the rows start here.
func (p *parser) startsInsertRows() bool {
	if p.Current().Kind == tokenLeftParen {
		return p.startsSubquery(1)
	}
	return slices.Contains(insertRowsWords, p.Current().Keyword(tokenIdentifier))
}

// checkValuesRows checks the rows after VALUES as ClickHouse's Values format reads them:
// parenthesised rows, each optionally followed by one comma, and nothing else.
//
// No rows at all is accepted, as a driver sends them separately.
//
// Takes start (int) which indexes the first token after VALUES.
// Takes end (int) which indexes the token after the rows.
//
// Returns error when a row is left open, two commas meet, or anything but a row follows.
func (p *parser) checkValuesRows(start, end int) error {
	afterRow := false
	for index := start; index < end; index++ {
		current := p.Tokens[index]
		switch {
		case current.Kind == tokenSemicolon || current.Kind == tokenEOF:
			return nil
		case current.Kind == tokenLeftParen:
			closing := closingParenthesis(p.Tokens[index:end])
			if closing < 0 {
				return dialectkit.NewParseError(current, "unmatched parenthesis")
			}
			p.valuesRows = append(p.valuesRows, rowBounds{open: index, closing: index + closing})
			index += closing
			afterRow = true
		case current.Kind == tokenComma && afterRow:
			afterRow = false
		default:
			return dialectkit.NewParseError(current, "expected a parenthesised row of values")
		}
	}
	return nil
}

// checkInsertShape checks the width and form of what an INSERT inserts.
//
// Each Values row must hold a value between every pair of commas, no two literals or
// placeholders side by side, and a value for every column the statement fills. The query
// an INSERT without a column list inserts must give as many columns as the table has.
//
// Takes catalogue (*sqlmodel.Catalogue) which holds the target table, or is nil.
// Takes analysis (*ast.RawQueryAnalysis) which is the analysed INSERT.
//
// Returns error which is a dialectkit.ParseError at the first malformed row, or the
// mismatched width of the inserted query, or nil. A row's width against a written column
// list is left to the analyser, which reports it as Q064.
func (p *parser) checkInsertShape(catalogue *sqlmodel.Catalogue, analysis *ast.RawQueryAnalysis) error {
	if analysis == nil || analysis.InsertTable == "" {
		return nil
	}
	width := insertWidth(catalogue, analysis)
	rowWidth := width
	if len(analysis.InsertColumns) > 0 {
		rowWidth = -1
	}
	shape := dialectkit.ValuesRowShape[tokenKind]{Operands: valuesRowOperands, Width: rowWidth, EmptyRow: false}
	for _, row := range p.valuesRows {
		if rowErr := dialectkit.ValuesRowError(p.Tokens, row.open, row.closing, valuesRowTokens, shape); rowErr != nil {
			return rowErr
		}
	}
	if len(analysis.InsertColumns) > 0 || width < 0 {
		return nil
	}
	if columns, known := insertedQueryWidth(analysis.InsertSelect); known && columns != width {
		return dialectkit.NewParseError(p.Tokens[0], fmt.Sprintf("the query of the INSERT and table %s differ in width: %d columns against %d",
			analysis.InsertTable, columns, width))
	}
	return nil
}

// analyseInsertQuery analyses the query an INSERT inserts, bare or in parentheses as in
// INSERT INTO t (SELECT ...), consuming the parentheses around it.
//
// Returns *ast.RawQueryAnalysis which is the query's analysis.
// Returns error when the query is malformed or a parenthesis is left open.
func (p *parser) analyseInsertQuery() (*ast.RawQueryAnalysis, error) {
	opened := 0
	for p.startsSubquery(1) {
		p.Advance()
		opened++
	}
	nested, err := p.analyseSelect()
	if err != nil {
		return nil, err
	}
	for range opened {
		if p.Current().Kind != tokenRightParen {
			return nil, dialectkit.NewParseError(p.Current(), "expected ')' to close the inserted query")
		}
		p.Advance()
	}
	return nested, nil
}

// parseInsertColumnList reads a parenthesised list of column names, such as the one on
// "INSERT INTO t (col1, col2, ...) ...", and a CTE's or a derived table's column list.
//
// Returns []string which is the parsed column names in declaration order.
// Returns error when the list is missing a delimiter or closing parenthesis.
func (p *parser) parseInsertColumnList() ([]string, error) {
	if p.Current().Kind != tokenLeftParen {
		return nil, dialectkit.NewParseError(p.Current(), "expected '('")
	}
	p.Advance()
	var columns []string
	for {
		name, err := p.parseIdentifierOrKeyword()
		if err != nil {
			return nil, err
		}
		columns = append(columns, name)
		switch p.Current().Kind {
		case tokenComma:
			p.Advance()
		case tokenRightParen:
			p.Advance()
			return columns, nil
		default:
			return nil, dialectkit.NewParseError(p.Current(), "expected ',' or ')' in column list")
		}
	}
}

// misplacedBrace rejects map literals and placeholders where ClickHouse cannot parse
// them.
//
// It permits map literals only in INSERT data and refuses placeholders inside them.
//
// Returns error which is a dialectkit.ParseError at the brace or placeholder, or nil when
// there is none.
func (p *parser) misplacedBrace() error {
	depth := 0
	for index, current := range p.Tokens {
		inData := p.insertData >= 0 && index >= p.insertData
		switch {
		case current.Kind == tokenLeftBrace && !inData:
			return dialectkit.NewParseError(current, messageMapLiteralOutsideValues)
		case current.Kind == tokenRightBrace && !inData:
			return dialectkit.NewParseError(current, messageUnmatchedBrace)
		case current.Kind == tokenClickHouseParam && depth > 0:
			return dialectkit.NewParseError(current, messagePlaceholderInMapLiteral)
		}
		depth = braceDepthAfter(current, depth)
	}
	return nil
}

// braceDepthAfter returns the nesting depth of map-literal braces after a token, never
// going below zero.
//
// Takes candidate (token) which is the token under inspection.
// Takes depth (int) which is the depth before the token.
//
// Returns int which is the depth after the token.
func braceDepthAfter(candidate token, depth int) int {
	switch candidate.Kind {
	case tokenLeftBrace:
		return depth + 1
	case tokenRightBrace:
		return max(depth-1, 0)
	default:
		return depth
	}
}

// insertWidth counts the columns an INSERT fills: those its column list names, or,
// without one, the columns of the target table that an INSERT writes when the catalogue
// holds it.
//
// Takes catalogue (*sqlmodel.Catalogue) which holds the target table, or is nil.
// Takes analysis (*ast.RawQueryAnalysis) which is the analysed INSERT.
//
// Returns int which is the count, or -1 when it is not known.
func insertWidth(catalogue *sqlmodel.Catalogue, analysis *ast.RawQueryAnalysis) int {
	if len(analysis.InsertColumns) > 0 {
		return len(analysis.InsertColumns)
	}
	if catalogue == nil {
		return -1
	}
	table := catalogue.LookupTable(analysis.InsertTarget.Schema, analysis.InsertTarget.Name)
	if table == nil {
		return -1
	}
	return len(insertedColumns(catalogue, table, nil))
}

// insertedQueryWidth counts the columns the query an INSERT inserts gives, when no item
// of its select list spreads into several columns.
//
// Takes inserted (*ast.RawQueryAnalysis) which is the query, or nil.
//
// Returns int which is the count.
// Returns bool which is false when there is no query or its width is not plain to see.
func insertedQueryWidth(inserted *ast.RawQueryAnalysis) (int, bool) {
	if inserted == nil || len(inserted.OutputColumns) == 0 {
		return 0, false
	}
	for _, column := range inserted.OutputColumns {
		if column.IsStar || column.Expression == nil || untuples(column.Expression) {
			return 0, false
		}
	}
	return len(inserted.OutputColumns), true
}

// untuples reports whether an expression is a call of untuple, which spreads a tuple into
// several columns.
//
// Takes expression (ast.Expression) which is the select list item.
//
// Returns bool which is true for an untuple call.
func untuples(expression ast.Expression) bool {
	call, isCall := expression.(*ast.FunctionCallExpression)
	if !isCall || call == nil {
		return false
	}
	return strings.EqualFold(call.FunctionName, functionUntuple)
}
