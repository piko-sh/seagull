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
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/dialect/dialectkit"
	"seagull.sh/seagull/internal/sqlmodel"
)

// afterIndexExpression is how far past an INDEX keyword the token after a one-word index
// expression lies, past the keyword, the index's name and the expression.
const afterIndexExpression = 3

// checkConstraint records a CHECK constraint by name, as the catalogue keeps no
// expression.
//
// Takes name (string) which is the constraint's name.
//
// Returns *sqlmodel.Constraint which is the constraint.
func checkConstraint(name string) *sqlmodel.Constraint {
	return &sqlmodel.Constraint{Name: name, Kind: sqlmodel.ConstraintCheck, ForeignTable: "", Columns: nil, ForeignColumns: nil,
		Origin: sqlmodel.MigrationOrigin{}}
}

// checkSecondaryDeclaration rejects malformed secondary declarations.
//
// It accepts INDEX name expression TYPE type, CONSTRAINT name CHECK or ASSUME expression,
// and PROJECTION name (query). It also rejects a column named with one of these keywords
// when the engine would reject it.
//
// Returns error when the entry does not have its declaration's shape.
func (p *parser) checkSecondaryDeclaration() error {
	keyword := p.Current().Keyword(tokenIdentifier)
	name, after := p.Peek(), p.PeekAt(2)
	if name.Kind != tokenIdentifier {
		return dialectkit.NewParseError(name, "expected a name after "+keyword)
	}
	switch keyword {
	case "CONSTRAINT":
		if !after.IsKeyword(tokenIdentifier, "CHECK") && !after.IsKeyword(tokenIdentifier, "ASSUME") {
			return dialectkit.NewParseError(after, "expected CHECK or ASSUME after the constraint's name")
		}
	case "PROJECTION":
		if after.Kind != tokenLeftParen {
			return dialectkit.NewParseError(after, "expected the projection's query in parentheses")
		}
	default:
		if !p.entryHolds("TYPE") {
			return dialectkit.NewParseError(after, "expected an expression and TYPE after the index's name")
		}
		if after.IsKeyword(tokenIdentifier, "TYPE") && !p.PeekAt(afterIndexExpression).IsKeyword(tokenIdentifier, "TYPE") {
			return dialectkit.NewParseError(after, "expected the index's expression before TYPE")
		}
	}
	return nil
}

// secondaryDeclarationPart returns the mutation that adds a CREATE TABLE's data-skipping
// index, projection or ASSUME constraint to the table, so the catalogue keeps its name,
// and consumes the declaration. A CHECK constraint is returned as a constraint instead.
//
// Takes ifNotExists (bool) which is true when the CREATE TABLE said IF NOT EXISTS, so the
// parts of a table that exists already are left as they are.
//
// Returns *ast.SchemaChange which adds the part, its table named by the caller, or nil
// for a CHECK constraint.
// Returns *sqlmodel.Constraint which is a CHECK constraint, or nil.
// Returns error when the declaration's name cannot be read.
func (p *parser) secondaryDeclarationPart(ifNotExists bool) (*ast.SchemaChange, *sqlmodel.Constraint, error) {
	keyword := p.Current().Keyword(tokenIdentifier)
	p.Advance()
	name, err := p.parseIdentifierOrKeyword()
	if err != nil {
		return nil, nil, err
	}
	switch {
	case keyword == "CONSTRAINT" && p.IsKeyword("CHECK"):
		p.skipUntilCommaOrCloseParen()
		return nil, checkConstraint(name), nil
	case keyword == "CONSTRAINT":
		p.skipUntilCommaOrCloseParen()
		assumed := ast.NewSchemaChange(&ast.AddConstraint{
			AlterTableTarget: ast.AlterTable("", ""),
			ConstraintName:   name,
			IfNotExists:      ifNotExists,
			FromDefinition:   true,
			Check:            "",
			Constraints:      nil,
			PrimaryKey:       nil,
			ReadingClauses:   nil,
			IndexScope:       ast.IndexNamesInSchema,
		})
		return assumed, nil, nil
	}
	start := p.Position
	p.skipUntilCommaOrCloseParen()
	part := ast.AddedTablePart{
		Name:             name,
		IfNotExists:      ifNotExists,
		Reads:            p.columnsReadBetween(start, p.Position),
		AlterTableTarget: ast.AlterTableTarget{},
	}
	if keyword == "PROJECTION" {
		return ast.NewSchemaChange(&ast.AddProjection{AddedTablePart: part, Query: ""}), nil, nil
	}
	return ast.NewSchemaChange(&ast.AddSkippingIndex{AddedTablePart: part, Expression: "", Type: "", Granularity: ""}), nil, nil
}

// partClauseWords are the words of a data-skipping index or projection that never name a
// column.
var partClauseWords = map[string]bool{
	"AND": true, "AS": true, "ASC": true, "BY": true, "CASE": true, "DESC": true, "DISTINCT": true, "ELSE": true,
	"END": true, "FALSE": true, "GRANULARITY": true, "GROUP": true, "IN": true, "INTERVAL": true, "IS": true,
	"LIKE": true, "NOT": true, "NULL": true, "OR": true, "ORDER": true, "SELECT": true, "THEN": true,
	"TRUE": true, "TYPE": true, "WHEN": true, "WHERE": true, "WITH": true,
}

// columnsReadBetween lists the names a data-skipping index or projection may read as
// columns, from its tokens up to a TYPE clause. A name a call, an AS or a dot comes with
// is left out.
//
// Takes start (int) which is the position of the part's first token after its name.
// Takes end (int) which is the position past its last token.
//
// Returns []string which holds the names.
func (p *parser) columnsReadBetween(start, end int) []string {
	var names []string
	for index := start; index < end; index++ {
		current := p.Tokens[index]
		if current.IsKeyword(tokenIdentifier, keywordType) && !current.Quoted {
			break
		}
		switch {
		case current.Kind != tokenIdentifier, !current.Quoted && partClauseWords[current.Keyword(tokenIdentifier)]:
			continue
		case index+1 < end && p.Tokens[index+1].Kind == tokenLeftParen:
			continue
		case index > start && (p.Tokens[index-1].Kind == tokenDot || p.Tokens[index-1].IsKeyword(tokenIdentifier, "AS")):
			continue
		}
		names = append(names, current.Value)
	}
	return names
}

// entryHolds reports whether the current CREATE TABLE entry holds a keyword outside
// parentheses before the comma or closing parenthesis that ends it.
//
// Takes keyword (string) which is the keyword.
//
// Returns bool which is true when the entry holds it.
func (p *parser) entryHolds(keyword string) bool {
	depth := 0
	for index := p.Position; index < len(p.Tokens); index++ {
		current := p.Tokens[index]
		switch {
		case current.Kind == tokenLeftParen:
			depth++
		case current.Kind == tokenRightParen && depth == 0, current.Kind == tokenComma && depth == 0:
			return false
		case current.Kind == tokenRightParen:
			depth--
		case depth == 0 && current.IsKeyword(tokenIdentifier, keyword):
			return true
		}
	}
	return false
}
