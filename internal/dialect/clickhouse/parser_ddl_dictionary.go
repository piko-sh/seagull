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
	"strings"

	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/dialect/dialectkit"
	"seagull.sh/seagull/internal/sqlmodel"
)

// parseCreateDictionary parses a ClickHouse dictionary declaration.
//
// Returns *ast.SchemaChange which describes the dictionary, its columns and its storage
// clauses.
// Returns error when a clause is malformed.
func (p *parser) parseCreateDictionary() (*ast.SchemaChange, error) {
	if _, err := p.ExpectKeyword(keywordCreate); err != nil {
		return nil, err
	}
	p.skipCreatePrefixesInParser()
	if _, err := p.ExpectKeyword(keywordDictionary); err != nil {
		return nil, err
	}
	ifNotExists, err := p.MatchIfNotExists()
	if err != nil {
		return nil, err
	}

	database, name, err := p.parseDatabaseQualifiedName()
	if err != nil {
		return nil, err
	}
	mutation := &ast.CreateDictionary{
		Dictionary:  sqlmodel.TableName{Schema: database, Name: name},
		Cluster:     p.matchOnCluster(),
		IfNotExists: ifNotExists,
		Source:      "",
		Layout:      "",
		Lifetime:    "",
		Range:       "",
		Settings:    "",
		Comment:     "",
		Columns:     nil,
		PrimaryKey:  nil,
	}

	if p.Current().Kind == tokenLeftParen {
		columns, columnErr := p.parseDictionaryColumnList()
		if columnErr != nil {
			return nil, columnErr
		}
		mutation.Columns = columns
	}

	for {
		handled, clauseErr := p.parseSingleDictionaryClause(mutation)
		if clauseErr != nil {
			return nil, clauseErr
		}
		if !handled {
			break
		}
	}
	return ast.NewSchemaChange(mutation), nil
}

// parseDictionaryColumnList reads the parenthesised column list of a CREATE DICTIONARY
// body. Each entry is read with parseClickHouseColumn, retaining the same column metadata
// and accepting the same modifiers as that helper.
//
// Returns []sqlmodel.Column which are the captured dictionary columns.
// Returns error when the list is not parenthesised or a column is malformed.
func (p *parser) parseDictionaryColumnList() ([]sqlmodel.Column, error) {
	if p.Current().Kind != tokenLeftParen {
		return nil, dialectkit.NewParseError(p.Current(), "expected '('")
	}
	p.Advance()
	var columns []sqlmodel.Column
	for {
		if p.Current().Kind == tokenRightParen {
			p.Advance()
			return columns, nil
		}
		column, err := p.parseClickHouseColumn()
		if err != nil {
			return nil, err
		}
		columns = append(columns, column)
		switch p.Current().Kind {
		case tokenComma:
			p.Advance()
			continue
		case tokenRightParen:
			p.Advance()
			return columns, nil
		default:
			return nil, dialectkit.NewParseError(p.Current(), "expected ',' or ')' in dictionary columns")
		}
	}
}

// parseSingleDictionaryClause reads one trailing CREATE DICTIONARY clause.
//
// Takes mutation (*ast.CreateDictionary) which receives the dictionary's parsed clause.
//
// Returns bool which is true when a clause was consumed and false when the outer loop
// should stop.
// Returns error when a clause body is malformed.
func (p *parser) parseSingleDictionaryClause(mutation *ast.CreateDictionary) (bool, error) {
	if p.IsKeyword("PRIMARY") {
		return p.captureDictionaryPrimaryKey(mutation)
	}
	if p.MatchKeyword("SOURCE") {
		return p.captureNamedDictionaryClause(&mutation.Source)
	}
	if p.MatchKeyword("LAYOUT") {
		return p.captureNamedDictionaryClause(&mutation.Layout)
	}
	if p.MatchKeyword("LIFETIME") {
		return p.captureDictionaryLifetimeClause(mutation)
	}
	if p.MatchKeyword("RANGE") {
		return p.captureParenthesisedDictionaryClause(&mutation.Range)
	}
	if p.MatchKeyword("SETTINGS") {
		return p.captureDictionarySettingsClause(mutation)
	}
	if p.MatchKeyword(keywordComment) {
		p.captureDictionaryCommentClause(mutation)
		return true, nil
	}
	return false, nil
}

// captureNamedDictionaryClause stores a SOURCE or LAYOUT body after its keyword.
//
// Takes clause (*string) which receives the reconstructed clause body.
//
// Returns bool which is true when the clause was consumed.
// Returns error when the named paren body is malformed.
func (p *parser) captureNamedDictionaryClause(clause *string) (bool, error) {
	body, err := p.captureNamedParenBody()
	if err != nil {
		return false, err
	}
	*clause = body
	return true, nil
}

// captureDictionaryLifetimeClause stores the parsed dictionary lifetime.
//
// Takes mutation (*ast.CreateDictionary) which receives the captured lifetime value.
//
// Returns bool which is true when the clause was consumed.
// Returns error when the LIFETIME body is malformed.
func (p *parser) captureDictionaryLifetimeClause(mutation *ast.CreateDictionary) (bool, error) {
	seconds, err := p.captureDictionaryLifetime()
	if err != nil {
		return false, err
	}
	mutation.Lifetime = seconds
	return true, nil
}

// captureParenthesisedDictionaryClause stores the parenthesized body of RANGE or
// SETTINGS.
//
// Takes clause (*string) which receives the reconstructed clause body.
//
// Returns bool which is true when the clause was consumed.
// Returns error when the parenthesised body is malformed.
func (p *parser) captureParenthesisedDictionaryClause(clause *string) (bool, error) {
	body, err := p.captureParenthesisedBodyAsText()
	if err != nil {
		return false, err
	}
	*clause = body
	return true, nil
}

// captureDictionarySettingsClause handles the SETTINGS clause body. Unlike
// captureParenthesisedDictionaryClause it tolerates the settings-keyword form without a
// body (where the cursor is left past the keyword without a leading paren).
//
// Takes mutation (*ast.CreateDictionary) which receives the captured settings body.
//
// Returns bool which is true when the clause was consumed.
// Returns error when the settings body is malformed.
func (p *parser) captureDictionarySettingsClause(mutation *ast.CreateDictionary) (bool, error) {
	if p.Current().Kind != tokenLeftParen {
		return true, nil
	}
	body, err := p.captureParenthesisedBodyAsText()
	if err != nil {
		return false, err
	}
	mutation.Settings = body
	return true, nil
}

// captureDictionaryCommentClause stores a trailing dictionary comment when a string
// literal follows COMMENT.
//
// Takes mutation (*ast.CreateDictionary) which receives the captured comment text.
func (p *parser) captureDictionaryCommentClause(mutation *ast.CreateDictionary) {
	if p.Current().Kind == tokenString {
		mutation.Comment = p.Current().Value
		p.Advance()
	}
}

// captureDictionaryPrimaryKey records the columns in a dictionary's PRIMARY KEY clause.
//
// Takes mutation (*ast.CreateDictionary) which receives the captured primary key columns.
//
// Returns bool which is true when the clause was consumed.
// Returns error when the key list is malformed.
func (p *parser) captureDictionaryPrimaryKey(mutation *ast.CreateDictionary) (bool, error) {
	saved := p.Position
	p.Advance()
	if !p.MatchKeyword("KEY") {
		p.Position = saved
		return false, nil
	}
	keys, err := p.parseDictionaryPrimaryKeyList()
	if err != nil {
		return false, err
	}
	mutation.PrimaryKey = keys
	return true, nil
}

// parseDictionaryPrimaryKeyList reads the column list after a `PRIMARY KEY` keyword
// inside a CREATE DICTIONARY body. Both the parenthesised `PRIMARY KEY (a, b)` and the
// bare `PRIMARY KEY a` forms are accepted.
//
// Returns []string which are the primary key column names.
// Returns error when an identifier or closing punctuation is missing.
func (p *parser) parseDictionaryPrimaryKeyList() ([]string, error) {
	if p.Current().Kind != tokenLeftParen {
		name, err := p.parseIdentifierOrKeyword()
		if err != nil {
			return nil, err
		}
		return []string{name}, nil
	}
	p.Advance()
	var keys []string
	for {
		name, err := p.parseIdentifierOrKeyword()
		if err != nil {
			return nil, err
		}
		keys = append(keys, name)
		if p.Current().Kind == tokenComma {
			p.Advance()
			continue
		}
		if p.Current().Kind == tokenRightParen {
			p.Advance()
			return keys, nil
		}
		return nil, dialectkit.NewParseError(p.Current(), "expected ',' or ')' in PRIMARY KEY")
	}
}

// captureNamedParenBody reads a `name(body)` construct (used by SOURCE / LAYOUT clauses)
// and returns the reconstructed text "name(body_text)". Whitespace and token quoting
// follow the capture helpers rather than the original source.
//
// Returns string which is the reconstructed "name(body)" text.
// Returns error when the opening paren, name, or closing paren is missing.
func (p *parser) captureNamedParenBody() (string, error) {
	if p.Current().Kind != tokenLeftParen {
		return "", dialectkit.NewParseError(p.Current(), "expected '('")
	}
	p.Advance()
	if p.Current().Kind != tokenIdentifier {
		return "", dialectkit.NewParseError(p.Current(), "expected name identifier")
	}
	name := p.Current().Value
	p.Advance()
	body := ""
	if p.Current().Kind == tokenLeftParen {
		captured, err := p.captureParenthesisedBodyAsText()
		if err != nil {
			return "", err
		}
		body = captured
	}
	if p.Current().Kind != tokenRightParen {
		return "", dialectkit.NewParseError(p.Current(), "expected ')'")
	}
	p.Advance()
	return name + "(" + body + ")", nil
}

// captureParenthesisedBodyAsText reads a balanced parenthesised body (cursor on the
// leading `(`) and returns the inner source text without the outer parens.
//
// Nested parens are retained while whitespace and token quoting are reconstructed. The
// dictionary clause helpers use it for SOURCE/LAYOUT/RANGE/SETTINGS bodies.
//
// Returns string which is the inner body text without the outer parens.
// Returns error when the parentheses are unbalanced.
func (p *parser) captureParenthesisedBodyAsText() (string, error) {
	if p.Current().Kind != tokenLeftParen {
		return "", dialectkit.NewParseError(p.Current(), "expected '('")
	}
	opening := p.Advance()
	var builder strings.Builder
	depth := 1
	for !p.AtEnd() && depth > 0 {
		current := p.Current()
		newDepth, finished := emitCaptureToken(&builder, current, depth)
		depth = newDepth
		if finished {
			p.Advance()
			return builder.String(), nil
		}
		p.Advance()
	}
	return "", dialectkit.NewParseError(opening, messageUnmatchedParenthesis)
}

// captureDictionaryLifetime reads the LIFETIME clause body.
//
// ClickHouse accepts the single-integer form LIFETIME(seconds) and the refresh window
// form LIFETIME(MIN n MAX m) in seconds. The returned string is either the literal
// seconds value or the formatted "MIN n MAX m" pair, depending on which form the source
// used.
//
// Returns string which is the captured lifetime value.
// Returns error when the LIFETIME parentheses or contents are malformed.
func (p *parser) captureDictionaryLifetime() (string, error) {
	if p.Current().Kind != tokenLeftParen {
		return "", dialectkit.NewParseError(p.Current(), "expected '(' after LIFETIME")
	}
	p.Advance()
	var minValue, maxValue, single string
	for !p.AtEnd() && p.Current().Kind != tokenRightParen {
		switch {
		case p.MatchKeyword("MIN"):
			value, err := p.captureLifetimeNumber()
			if err != nil {
				return "", err
			}
			minValue = value
		case p.MatchKeyword("MAX"):
			value, err := p.captureLifetimeNumber()
			if err != nil {
				return "", err
			}
			maxValue = value
		case p.Current().Kind == tokenNumber:
			single = p.Current().Value
			p.Advance()
		default:
			p.Advance()
		}
	}
	if p.Current().Kind != tokenRightParen {
		return "", dialectkit.NewParseError(p.Current(), "expected ')' to close LIFETIME")
	}
	p.Advance()
	return formatLifetimeValue(minValue, maxValue, single), nil
}

// captureLifetimeNumber reads a single numeric literal used as the MIN or MAX bound of a
// LIFETIME clause.
//
// Returns string which is the literal number text.
// Returns error when the cursor is not on a number.
func (p *parser) captureLifetimeNumber() (string, error) {
	if p.Current().Kind != tokenNumber {
		return "", dialectkit.NewParseError(p.Current(), "expected integer")
	}
	value := p.Current().Value
	p.Advance()
	return value, nil
}

// formatLifetimeValue formats the supplied MIN and MAX bounds, or the single lifetime
// when both bounds are absent.
//
// Takes minValue (string) which is the captured MIN lifetime bound, or empty when absent.
// Takes maxValue (string) which is the captured MAX lifetime bound, or empty when absent.
// Takes single (string) which is the lifetime value used when no MIN or MAX bounds are
// present.
//
// Returns string which contains the LIFETIME body.
func formatLifetimeValue(minValue, maxValue, single string) string {
	if minValue == "" && maxValue == "" {
		return single
	}
	parts := make([]string, 0, 2)
	if minValue != "" {
		parts = append(parts, "MIN "+minValue)
	}
	if maxValue != "" {
		parts = append(parts, "MAX "+maxValue)
	}
	return strings.Join(parts, " ")
}
