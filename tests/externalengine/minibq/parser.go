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

package minibq

import (
	"strings"

	"seagull.sh/seagull/sdk/dialect/dialect_kit"
)

const (
	// symbolOpen opens a list.
	symbolOpen = "("

	// symbolClose closes a list.
	symbolClose = ")"

	// symbolComma separates the items of a list.
	symbolComma = ","

	// symbolEquals compares a column with a parameter.
	symbolEquals = "="
)

// columnDefinition is one column of a CREATE TABLE.
type columnDefinition struct {
	// name is the column's name.
	name string

	// typeName is the column's type as written.
	typeName string

	// notNull reports a column declared NOT NULL.
	notNull bool
}

// createTable is a parsed CREATE TABLE.
type createTable struct {
	// table names the table created.
	table string

	// columns holds the columns in declaration order.
	columns []columnDefinition
}

// selection is a parsed SELECT.
type selection struct {
	// where is the WHERE clause's comparison, or nil when there is none.
	where *comparison

	// table is the table read.
	table string

	// columns holds the columns of the select list, in order.
	columns []token

	// projection covers the select list.
	projection [2]int

	// from covers the FROM clause.
	from [2]int

	// whereClause covers the WHERE clause, from its keyword.
	whereClause [2]int
}

// comparison is a column compared with a parameter.
type comparison struct {
	// column is the column compared.
	column token

	// parameter is the parameter it is compared with.
	parameter token
}

// insertion is a parsed INSERT.
type insertion struct {
	// table is the table written.
	table string

	// columns names the columns written, in order.
	columns []string

	// values holds the parameter written for each column, in order.
	values []token

	// row covers the VALUES row from its opening parenthesis.
	row [2]int
}

// statement is one parsed minibq statement, the dialect's own node behind a
// dialect_ast.ParsedStatement.
type statement struct {
	// creation is set for a CREATE TABLE.
	creation *createTable

	// selection is set for a SELECT.
	selection *selection

	// insertion is set for an INSERT.
	insertion *insertion

	// source is the whole script.
	source string

	// tokens holds the statement's tokens.
	tokens []token
}

// parser reads one statement's tokens.
type parser struct {
	// cursor walks the tokens.
	cursor dialect_kit.Cursor[tokenKind]
}

// IsParsedStatement marks statement as a dialect's parsed node.
func (*statement) IsParsedStatement() {}

// parse reads one statement.
//
// Returns *statement which holds the statement read, without its source.
// Returns error when the tokens are not a statement of the grammar.
func (p *parser) parse() (*statement, error) {
	parsed := &statement{creation: nil, selection: nil, insertion: nil, source: "", tokens: p.cursor.Tokens}
	keyword, err := p.cursor.ExpectKeyword("CREATE", "SELECT", "INSERT")
	if err != nil {
		return nil, err
	}
	switch strings.ToUpper(keyword.Value) {
	case "CREATE":
		parsed.creation, err = p.parseCreateTable()
	case "SELECT":
		parsed.selection, err = p.parseSelect(keyword)
	default:
		parsed.insertion, err = p.parseInsert()
	}
	if err != nil {
		return nil, err
	}
	if err := p.cursor.RequireEnd(); err != nil {
		return nil, err
	}
	return parsed, nil
}

// parseCreateTable reads a CREATE TABLE after its first keyword.
//
// Returns *createTable which is the statement.
// Returns error when the statement is malformed.
func (p *parser) parseCreateTable() (*createTable, error) {
	if _, err := p.cursor.ExpectKeyword("TABLE"); err != nil {
		return nil, err
	}
	table, err := p.name()
	if err != nil {
		return nil, err
	}
	created := &createTable{table: table.Value, columns: nil}
	err = p.list(func() error {
		column, err := p.parseColumn()
		created.columns = append(created.columns, column)
		return err
	})
	return created, err
}

// parseColumn reads one column definition.
//
// Returns columnDefinition which is the column.
// Returns error when the definition is malformed.
func (p *parser) parseColumn() (columnDefinition, error) {
	name, err := p.name()
	if err != nil {
		return columnDefinition{}, err
	}
	typeName, err := p.name()
	if err != nil {
		return columnDefinition{}, err
	}
	notNull := p.cursor.MatchKeyword("NOT")
	if notNull {
		if _, err := p.cursor.ExpectKeyword("NULL"); err != nil {
			return columnDefinition{}, err
		}
	}
	return columnDefinition{name: name.Value, typeName: typeName.Value, notNull: notNull}, nil
}

// parseSelect reads a SELECT after its keyword.
//
// Takes keyword (token) which is the SELECT keyword.
//
// Returns *selection which is the statement.
// Returns error when the statement is malformed.
func (p *parser) parseSelect(keyword token) (*selection, error) {
	selected := &selection{where: nil, table: "", columns: nil, projection: [2]int{}, from: [2]int{}, whereClause: [2]int{}}
	selected.projection[0] = keyword.End
	for {
		column, err := p.name()
		if err != nil {
			return nil, err
		}
		selected.columns = append(selected.columns, column)
		if p.cursor.Current().Value != symbolComma {
			break
		}
		p.cursor.Advance()
	}
	selected.projection[1] = selected.columns[len(selected.columns)-1].End
	from, err := p.cursor.ExpectKeyword("FROM")
	if err != nil {
		return nil, err
	}
	table, err := p.name()
	if err != nil {
		return nil, err
	}
	selected.table = table.Value
	selected.from = [2]int{from.Start, table.End}
	if !p.cursor.IsKeyword("WHERE") {
		return selected, nil
	}
	where := p.cursor.Advance()
	selected.where, err = p.parseComparison()
	if err != nil {
		return nil, err
	}
	selected.whereClause = [2]int{where.Start, selected.where.parameter.End}
	return selected, nil
}

// parseComparison reads a column compared with a parameter.
//
// Returns *comparison which is the comparison.
// Returns error when the comparison is malformed.
func (p *parser) parseComparison() (*comparison, error) {
	column, err := p.name()
	if err != nil {
		return nil, err
	}
	if err := p.symbol(symbolEquals); err != nil {
		return nil, err
	}
	parameter, err := p.parameter()
	if err != nil {
		return nil, err
	}
	return &comparison{column: column, parameter: parameter}, nil
}

// parseInsert reads an INSERT after its keyword.
//
// Returns *insertion which is the statement.
// Returns error when the statement is malformed.
func (p *parser) parseInsert() (*insertion, error) {
	if _, err := p.cursor.ExpectKeyword("INTO"); err != nil {
		return nil, err
	}
	table, err := p.name()
	if err != nil {
		return nil, err
	}
	inserted := &insertion{table: table.Value, columns: nil, values: nil, row: [2]int{}}
	err = p.list(func() error {
		column, err := p.name()
		inserted.columns = append(inserted.columns, column.Value)
		return err
	})
	if err != nil {
		return nil, err
	}
	if _, err := p.cursor.ExpectKeyword("VALUES"); err != nil {
		return nil, err
	}
	inserted.row[0] = p.cursor.Current().Start
	err = p.list(func() error {
		value, err := p.parameter()
		inserted.values = append(inserted.values, value)
		return err
	})
	if err != nil {
		return nil, err
	}
	inserted.row[1] = inserted.values[len(inserted.values)-1].End + len(symbolClose)
	if len(inserted.values) != len(inserted.columns) {
		return nil, dialect_kit.NewParseError(p.cursor.Current(), "the VALUES row must give one parameter per column")
	}
	return inserted, nil
}

// list reads a parenthesised list whose items item reads.
//
// Takes item (func() error) which reads one item.
//
// Returns error when the list is malformed.
func (p *parser) list(item func() error) error {
	if err := p.symbol(symbolOpen); err != nil {
		return err
	}
	for {
		if err := item(); err != nil {
			return err
		}
		if p.cursor.Current().Value != symbolComma {
			return p.symbol(symbolClose)
		}
		p.cursor.Advance()
	}
}

// name reads a bare or delimited name.
//
// Returns token which is the name.
// Returns error when the current token is no name.
func (p *parser) name() (token, error) {
	current := p.cursor.Current()
	if current.Kind != kindWord && current.Kind != kindQuoted {
		return token{}, dialect_kit.NewParseError(current, "expected a name")
	}
	return p.cursor.Advance(), nil
}

// parameter reads a parameter.
//
// Returns token which is the parameter.
// Returns error when the current token is no parameter.
func (p *parser) parameter() (token, error) {
	current := p.cursor.Current()
	if current.Kind != kindParameter {
		return token{}, dialect_kit.NewParseError(current, "expected a parameter written @name")
	}
	return p.cursor.Advance(), nil
}

// symbol reads one punctuation character.
//
// Takes text (string) which is the character expected.
//
// Returns error when the current token is another.
func (p *parser) symbol(text string) error {
	current := p.cursor.Current()
	if current.Kind != kindSymbol || current.Value != text {
		return dialect_kit.NewParseError(current, "expected "+text)
	}
	p.cursor.Advance()
	return nil
}
