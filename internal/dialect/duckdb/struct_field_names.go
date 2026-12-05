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

package duckdb

import "seagull.sh/seagull/internal/dialect/dialectkit"

// refuseReservedFieldNames records a syntax error for an unquoted reserved word naming a
// field of a STRUCT or UNION in a type a query writes, such as STRUCT(at INT), as the
// engine refuses it there as it does in a column's type.
//
// Takes start (int) which is the position of the opening parenthesis.
// Takes end (int) which is the position after the closing one.
func (p *parser) refuseReservedFieldNames(start, end int) {
	var namedFields []bool
	expectName := false
	for index := start; index < end && index < len(p.Tokens); index++ {
		token := p.Tokens[index]
		switch token.Kind {
		case tokenLeftParen:
			named := index > 0 && (p.Tokens[index-1].IsKeyword(tokenIdentifier, "STRUCT") || p.Tokens[index-1].IsKeyword(tokenIdentifier, "UNION"))
			namedFields = append(namedFields, named)
			expectName = named
			continue
		case tokenRightParen:
			if len(namedFields) > 0 {
				namedFields = namedFields[:len(namedFields)-1]
			}
		case tokenComma:
			expectName = len(namedFields) > 0 && namedFields[len(namedFields)-1]
			continue
		default:
			if word := token.Keyword(tokenIdentifier); expectName && p.reservedNames.RefusesColumn(word) {
				p.recordSyntaxError(dialectkit.NewParseError(token, dialectkit.ReservedNameMessage(word, "field")))
				return
			}
		}
		expectName = false
	}
}

// refuseReservedCastFieldNames applies refuseReservedFieldNames to every STRUCT or UNION
// type a conversion in the rest of the statement names, written after :: or after AS in
// CAST. INSERT values and UPDATE assignments are scanned rather than parsed, so their
// conversions are checked here.
func (p *parser) refuseReservedCastFieldNames() {
	for index := max(p.Position, 1); index+1 < len(p.Tokens); index++ {
		token := p.Tokens[index]
		if !token.IsKeyword(tokenIdentifier, "STRUCT") && !token.IsKeyword(tokenIdentifier, "UNION") {
			continue
		}
		previous := p.Tokens[index-1]
		if p.Tokens[index+1].Kind != tokenLeftParen || (previous.Kind != tokenCast && !previous.IsKeyword(tokenIdentifier, "AS")) {
			continue
		}
		p.refuseReservedFieldNames(index+1, p.closingParenIndex(index+1)+1)
	}
}

// closingParenIndex finds the parenthesis that closes the one at start.
//
// Takes start (int) which is the index of an opening parenthesis.
//
// Returns int which is the index of its closing parenthesis, or the token count when the
// statement ends first.
func (p *parser) closingParenIndex(start int) int {
	depth := 0
	end := start
	for ; end < len(p.Tokens); end++ {
		switch p.Tokens[end].Kind {
		case tokenLeftParen:
			depth++
		case tokenRightParen:
			depth--
		default:
		}
		if depth == 0 {
			break
		}
	}
	return end
}
