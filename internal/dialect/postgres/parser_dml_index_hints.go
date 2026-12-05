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

package postgres

import (
	"slices"
	"strings"

	"seagull.sh/seagull/internal/dialect/ast"
)

const (
	// indexHintClause names a CockroachDB index hint in the Q076 message.
	indexHintClause = "index hint"

	// indexHintMarker is the operator that opens a CockroachDB index hint after a table
	// name.
	indexHintMarker = "@"
)

// indexHintNamingWords lists the brace hint words whose value names an index.
var indexHintNamingWords = []string{"FORCE_INDEX", "FORCE_ZIGZAG", "FORCE_INVERTED_INDEX"}

// queryDetail is what the dialect records about a query beyond the neutral analysis. It
// holds the query's CockroachDB index hints, which a check compares with the tables'
// indexes.
type queryDetail struct {
	// indexHints are the query's index hints.
	indexHints []ast.IndexHint
}

// EngineDetail marks queryDetail as the dialect's detail.
func (*queryDetail) EngineDetail() {}

// IndexHints returns the query's index hints.
//
// Returns []ast.IndexHint which holds them in the order the query writes them.
func (detail *queryDetail) IndexHints() []ast.IndexHint {
	return detail.indexHints
}

// parseIndexHint consumes a CockroachDB index hint after a table name, where the dialect
// reads CockroachDB's clauses @name, @[id] or @{...}, recording the indexes it names.
//
// Takes table (ast.TableReference) which is the table the hint follows.
//
// Returns error when the hint is malformed.
func (p *parser) parseIndexHint(table ast.TableReference) error {
	if !p.CockroachDBClauses || p.Current().Kind != tokenOperator || p.Current().Value != indexHintMarker {
		return nil
	}
	p.Advance()
	switch {
	case p.Current().Kind == tokenIdentifier:
		p.recordIndexHint(table, p.Advance().Value)
		return nil
	case p.Current().Kind == tokenLeftBracket:
		return p.skipIndexID()
	case p.isHintBrace("{"):
		return p.parseIndexHintOptions(table)
	default:
		return p.syntaxError("expected an index name, [id] or {...} after @")
	}
}

// parseIndexHintOptions consumes the braced options of an index hint, such as
// {FORCE_INDEX=by_email,ASC} or {NO_FULL_SCAN}, recording the indexes they name.
//
// Takes table (ast.TableReference) which is the table the hint follows.
//
// Returns error when the options are malformed or unclosed.
func (p *parser) parseIndexHintOptions(table ast.TableReference) error {
	p.Advance()
	for {
		if p.Current().Kind != tokenIdentifier {
			return p.syntaxError("expected an index hint option")
		}
		word := strings.ToUpper(p.Advance().Value)
		if p.Current().Kind == tokenOperator && p.Current().Value == "=" {
			p.Advance()
			if err := p.parseIndexHintValue(table, slices.Contains(indexHintNamingWords, word)); err != nil {
				return err
			}
		}
		if p.isHintBrace("}") {
			p.Advance()
			return nil
		}
		if p.Current().Kind != tokenComma {
			return p.syntaxError("expected , or } in the index hint")
		}
		p.Advance()
	}
}

// parseIndexHintValue consumes the value of an index hint option, an index name or [id],
// recording a name when the option names an index.
//
// Takes table (ast.TableReference) which is the table the hint follows.
// Takes names (bool) which is true when the option's value names an index.
//
// Returns error when the value is missing.
func (p *parser) parseIndexHintValue(table ast.TableReference, names bool) error {
	switch {
	case p.Current().Kind == tokenLeftBracket:
		return p.skipIndexID()
	case p.Current().Kind == tokenIdentifier:
		name := p.Advance().Value
		if names {
			p.recordIndexHint(table, name)
		}
		return nil
	default:
		return p.syntaxError("expected an index name or [id]")
	}
}

// skipIndexID consumes an index named by its numeric ID, such as [2].
//
// Returns error when the ID or the closing bracket is missing.
func (p *parser) skipIndexID() error {
	p.Advance()
	if p.Current().Kind != tokenNumber {
		return p.syntaxError("expected an index ID")
	}
	p.Advance()
	if p.Current().Kind != tokenRightBracket {
		return p.syntaxError("expected ] after the index ID")
	}
	p.Advance()
	return nil
}

// isHintBrace reports whether the current token is the brace given.
//
// Takes brace (string) which is { or }.
//
// Returns bool which is true when the current token is that brace.
func (p *parser) isHintBrace(brace string) bool {
	return p.Current().Kind == tokenOperator && p.Current().Value == brace
}

// recordIndexHint records an index a hint names, for the check that the table has it.
//
// Takes table (ast.TableReference) which is the table the hint follows.
// Takes name (string) which is the index's name.
func (p *parser) recordIndexHint(table ast.TableReference, name string) {
	if p.indexHints == nil {
		return
	}
	*p.indexHints = append(*p.indexHints, ast.IndexHint{Query: nil, Clause: indexHintClause, Table: table,
		Names: []string{name}, CommonTablesRefused: false, ViewsIgnored: true})
}

// indexHintMarkers returns the offsets of the @ tokens that open an index hint, which are
// no foreign placeholders.
//
// Takes tokens ([]token) which is the statement's token stream.
// Takes reads (bool) which is true when the dialect reads index hints.
//
// Returns map[int]struct{} which holds the start offset of each such token.
func indexHintMarkers(tokens []token, reads bool) map[int]struct{} {
	if !reads {
		return nil
	}
	markers := make(map[int]struct{})
	for index := 1; index < len(tokens); index++ {
		current, previous := tokens[index], tokens[index-1]
		if current.Kind == tokenOperator && current.Value == indexHintMarker && previous.Kind == tokenIdentifier &&
			previous.End == current.Start {
			markers[current.Start] = struct{}{}
		}
	}
	return markers
}
