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

// parseReferenceClauses parses the MATCH and ON DELETE / ON UPDATE clauses of a foreign
// key.
//
// Returns error when a clause is malformed.
func (p *parser) parseReferenceClauses() error {
	for {
		switch {
		case p.MatchKeyword("MATCH"):
			if _, err := p.requireIdentifierOrKeyword(); err != nil {
				return err
			}
		case p.IsKeyword(keywordON) && p.Peek().IsKeyword(tokenIdentifier, "DELETE"),
			p.IsKeyword(keywordON) && p.Peek().IsKeyword(tokenIdentifier, "UPDATE"):
			p.Advance()
			p.Advance()
			if err := p.parseReferentialAction(); err != nil {
				return err
			}
		default:
			return nil
		}
	}
}

// parseReferentialAction parses the action of an ON DELETE or ON UPDATE clause, one of
// CASCADE, RESTRICT, NO ACTION, or SET NULL or SET DEFAULT with an optional column list.
//
// Returns error when the action is missing or malformed.
func (p *parser) parseReferentialAction() error {
	switch {
	case p.MatchKeyword(keywordCASCADE), p.MatchKeyword(keywordRESTRICT):
		return nil
	case p.MatchKeyword("NO"):
		return p.requireKeyword("ACTION")
	case p.MatchKeyword(keywordSET):
		if err := p.requireKeyword(keywordNULL, keywordDEFAULT); err != nil {
			return err
		}
		if p.Current().Kind == tokenLeftParen {
			return p.requireSkipParenthesised()
		}
		return nil
	default:
		return p.syntaxError("expected a referential action")
	}
}
