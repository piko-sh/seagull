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
	"strings"

	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/dialect/dialectkit"
	"seagull.sh/seagull/internal/sqlmodel"
)

// mapLiteralMismatch formats an INSERT diagnostic for a map key or value incompatible
// with its column type.
const mapLiteralMismatch = "ClickHouse reads a map literal in INSERT ... VALUES as data, and this key or value of column %s " +
	"is no literal of its type %s; write a literal of that type, or map(key, value, ...) to have it converted"

// checkMapLiterals rejects INSERT map literals whose keys or values cannot be read as the
// target column's types.
//
// Takes catalogue (*sqlmodel.Catalogue) which holds the target table, or nil.
// Takes analysis (*ast.RawQueryAnalysis) which names the target table and columns.
//
// Returns error which is a dialectkit.ParseError at the first mismatch, or nil.
func (p *parser) checkMapLiterals(catalogue *sqlmodel.Catalogue, analysis *ast.RawQueryAnalysis) error {
	if catalogue == nil || analysis == nil || p.insertData < 0 || analysis.InsertSelect != nil {
		return nil
	}
	table := catalogue.LookupTable(analysis.InsertTarget.Schema, analysis.InsertTarget.Name)
	if table == nil {
		return nil
	}
	columns := insertedColumns(catalogue, table, analysis.InsertColumns)
	for _, cells := range p.valuesRowCells() {
		for cell, start := range cells {
			if cell >= len(columns) || columns[cell] == nil || start >= len(p.Tokens) || p.Tokens[start].Kind != tokenLeftBrace {
				continue
			}
			mapType := columns[cell].ValueType()
			if _, err := p.checkLiteral(start, &mapType, columns[cell].Name); err != nil {
				return err
			}
		}
	}
	return nil
}

// valuesRowCells lists, for each row of an INSERT's VALUES, the position of each cell's
// first token. The rows end at the first word outside them, such as SETTINGS.
//
// Returns [][]int which holds each row's cell positions.
func (p *parser) valuesRowCells() [][]int {
	var rows [][]int
	depth := 0
	for index := p.insertData; index < len(p.Tokens); index++ {
		current := p.Tokens[index]
		switch current.Kind {
		case tokenLeftParen, tokenLeftBracket, tokenLeftBrace:
			if depth == 0 {
				rows = append(rows, []int{index + 1})
			}
			depth++
		case tokenRightParen, tokenRightBracket, tokenRightBrace:
			depth--
		case tokenComma:
			if depth == 1 && len(rows) > 0 {
				rows[len(rows)-1] = append(rows[len(rows)-1], index+1)
			}
		case tokenIdentifier:
			if depth == 0 {
				return rows
			}
		default:
		}
	}
	return rows
}

// insertedColumns lists, in order, the columns an INSERT's values go to, either those its
// column list names or every column of the table a SELECT * reads.
//
// Takes catalogue (*sqlmodel.Catalogue) which compares names.
// Takes table (*sqlmodel.Table) which is the target table.
// Takes named ([]string) which is the INSERT's column list, or empty.
//
// Returns []*sqlmodel.Column which holds each column, nil where the table has none of the
// name.
func insertedColumns(catalogue *sqlmodel.Catalogue, table *sqlmodel.Table, named []string) []*sqlmodel.Column {
	var columns []*sqlmodel.Column
	if len(named) == 0 {
		for index := range table.Columns {
			if !table.Columns[index].Hidden {
				columns = append(columns, &table.Columns[index])
			}
		}
		return columns
	}
	for _, name := range named {
		var found *sqlmodel.Column
		for index := range table.Columns {
			if catalogue.Identifiers.Equal(table.Columns[index].Name, name) {
				found = &table.Columns[index]
				break
			}
		}
		columns = append(columns, found)
	}
	return columns
}

// checkLiteral checks the literal at a position against the type ClickHouse parses it as,
// looking into a map literal's keys and values and the elements of arrays and tuples
// inside it. NULL is taken for any type, as ClickHouse writes the type's default.
//
// Takes index (int) which is the position of the literal's first token.
// Takes sqlType (*sqlmodel.SQLType) which is the type, or nil for any.
// Takes column (string) which names the column, for the message.
//
// Returns int which is the position after the literal.
// Returns error which is a dialectkit.ParseError at the first mismatch.
func (p *parser) checkLiteral(index int, sqlType *sqlmodel.SQLType, column string) (int, error) {
	current := p.Tokens[index]
	switch {
	case current.IsKeyword(tokenIdentifier, keywordNull) && !current.Quoted:
		return index + 1, nil
	case current.Kind == tokenLeftBrace:
		return p.checkMapLiteral(index, sqlType, column)
	case current.Kind == tokenLeftBracket:
		return p.checkElements(index, tokenRightBracket, func(int) *sqlmodel.SQLType { return elementOf(sqlType) }, column)
	case current.Kind == tokenLeftParen:
		return p.checkElements(index, tokenRightParen, func(position int) *sqlmodel.SQLType { return fieldOf(sqlType, position) }, column)
	}
	end := index + 1
	if current.Kind == tokenOperator && (current.Value == "-" || current.Value == "+") && end < len(p.Tokens) &&
		(p.Tokens[end].Kind == tokenNumber || isValueWord(p.Tokens[end])) {
		current = p.Tokens[end]
		end++
	}
	if !literalFits(current, sqlType) {
		return 0, dialectkit.NewParseError(p.Tokens[index], literalMismatch(sqlType, column))
	}
	return end, nil
}

// checkMapLiteral checks each key and value of a map literal.
//
// Takes index (int) which is the position of its opening brace.
// Takes sqlType (*sqlmodel.SQLType) which is the map's type, or nil for any.
// Takes column (string) which names the column, for the message.
//
// Returns int which is the position after the closing brace.
// Returns error which is a dialectkit.ParseError at the first mismatch.
func (p *parser) checkMapLiteral(index int, sqlType *sqlmodel.SQLType, column string) (int, error) {
	var key, value *sqlmodel.SQLType
	if sqlType != nil && sqlType.Category == sqlmodel.TypeCategoryMap {
		key, value = sqlType.KeyType, sqlType.ElementType
	}
	position := index + 1
	for position < len(p.Tokens) && p.Tokens[position].Kind != tokenRightBrace {
		next, err := p.checkLiteral(position, key, column)
		if err != nil {
			return 0, err
		}
		if next >= len(p.Tokens) || p.Tokens[next].Value != ":" {
			return 0, dialectkit.NewParseError(p.Tokens[min(next, len(p.Tokens)-1)], literalMismatch(key, column))
		}
		next, err = p.checkLiteral(next+1, value, column)
		if err != nil {
			return 0, err
		}
		position = next
		if position < len(p.Tokens) && p.Tokens[position].Kind == tokenComma {
			position++
		}
	}
	return position + 1, nil
}

// checkElements checks each element of an array or tuple literal.
//
// Takes index (int) which is the position of its opening bracket or parenthesis.
// Takes closing (tokenKind) which is the kind of its closing token.
// Takes typeAt (func(int) *sqlmodel.SQLType) which gives the type of the element at a
// position, or nil for any.
// Takes column (string) which names the column, for the message.
//
// Returns int which is the position after the closing token.
// Returns error which is a dialectkit.ParseError at the first mismatch.
func (p *parser) checkElements(index int, closing tokenKind, typeAt func(int) *sqlmodel.SQLType, column string) (int, error) {
	position, element := index+1, 0
	for position < len(p.Tokens) && p.Tokens[position].Kind != closing {
		next, err := p.checkLiteral(position, typeAt(element), column)
		if err != nil {
			return 0, err
		}
		position, element = next, element+1
		if position < len(p.Tokens) && p.Tokens[position].Kind == tokenComma {
			position++
		}
	}
	return position + 1, nil
}

// literalFits reports whether a literal token is one ClickHouse parses as a value of a
// type, meaning a number for a numeric type, with no fraction or exponent for an integer,
// and a string for a text type. Other types are not judged.
//
// Takes literal (token) which is the token.
// Takes sqlType (*sqlmodel.SQLType) which is the type, or nil for any.
//
// Returns bool which is false for a literal the type cannot hold or a token that is no
// literal.
func literalFits(literal token, sqlType *sqlmodel.SQLType) bool {
	if isValueWord(literal) {
		return true
	}
	if literal.Kind != tokenNumber && literal.Kind != tokenString {
		return false
	}
	if sqlType == nil {
		return true
	}
	switch sqlType.Category {
	case sqlmodel.TypeCategoryInteger:
		return literal.Kind == tokenNumber && !strings.ContainsAny(literal.Value, ".eE") || strings.HasPrefix(literal.Value, "0x")
	case sqlmodel.TypeCategoryFloat, sqlmodel.TypeCategoryDecimal:
		return literal.Kind == tokenNumber
	case sqlmodel.TypeCategoryText:
		return literal.Kind == tokenString
	default:
		return true
	}
}

// isValueWord reports whether a token is a word ClickHouse reads as a value, such as
// true, inf or null, which is not judged against the type.
//
// Takes literal (token) which is the token.
//
// Returns bool which is true for such a word.
func isValueWord(literal token) bool {
	return literal.Kind == tokenIdentifier && !literal.Quoted && isLiteralWord(literal.Value)
}

// literalMismatch words the error for a literal a type cannot hold.
//
// Takes sqlType (*sqlmodel.SQLType) which is the type, or nil.
// Takes column (string) which names the column.
//
// Returns string which is the message.
func literalMismatch(sqlType *sqlmodel.SQLType, column string) string {
	name := "of the map"
	if sqlType != nil && sqlType.EngineName != "" {
		name = sqlType.EngineName
	}
	return fmt.Sprintf(mapLiteralMismatch, column, name)
}

// elementOf returns an array type's element type, or nil for any other type.
//
// Takes sqlType (*sqlmodel.SQLType) which is the type, or nil.
//
// Returns *sqlmodel.SQLType which is the element type, or nil.
func elementOf(sqlType *sqlmodel.SQLType) *sqlmodel.SQLType {
	if sqlType == nil || sqlType.Category != sqlmodel.TypeCategoryArray {
		return nil
	}
	return sqlType.ElementType
}

// fieldOf returns the type of a tuple's element at a position, or nil for any other type.
//
// Takes sqlType (*sqlmodel.SQLType) which is the type, or nil.
// Takes position (int) which is the element's position.
//
// Returns *sqlmodel.SQLType which is the element's type, or nil.
func fieldOf(sqlType *sqlmodel.SQLType, position int) *sqlmodel.SQLType {
	if sqlType == nil || sqlType.Category != sqlmodel.TypeCategoryStruct || position >= len(sqlType.StructFields) {
		return nil
	}
	return &sqlType.StructFields[position].SQLType
}
