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

package dialectkit

import "seagull.sh/seagull/internal/dialect/ast"

// ReadSortList walks a bounded list using the dialect's expression parser. The expression
// parser and cursor must share their position in the same token stream.
//
// Takes comma (K) which separates sort keys.
// Takes key (func() ast.Expression) which consumes one dialect expression.
// Takes allowUsing (bool) which enables a PostgreSQL sort operator after a key.
// Takes record (func(ast.Expression, int, int, int)) which receives the parsed key and
// the token positions of its start, modifier start and end. Nil skips recording.
//
// Returns error at the first unconsumed token following a sort key.
func (c *Cursor[K]) ReadSortList(comma K, key func() ast.Expression, allowUsing bool, record func(ast.Expression, int, int, int)) error {
	for !c.AtEnd() {
		before := c.Position
		expression := key()
		for c.MatchKeyword("COLLATE") && !c.AtEnd() {
			c.Advance()
		}
		modifiers := c.Position
		c.SkipSortModifiers(allowUsing)
		if record != nil {
			record(expression, before, modifiers, c.Position)
		}
		if c.Current().Kind != comma || c.Position == before {
			break
		}
		c.Advance()
	}
	if !c.AtEnd() {
		return NewParseError(c.Current(), "expected ',' or the end of the ORDER BY list")
	}
	return nil
}

// SkipSortModifiers consumes the direction and NULLS placement of a sort key.
//
// Takes allowUsing (bool) which enables a PostgreSQL operator in place of ASC or DESC.
func (c *Cursor[K]) SkipSortModifiers(allowUsing bool) {
	if !c.MatchKeyword("ASC") && !c.MatchKeyword("DESC") && allowUsing && c.MatchKeyword("USING") {
		c.Advance()
	}
	if c.MatchKeyword("NULLS") && !c.MatchKeyword("FIRST") {
		c.MatchKeyword("LAST")
	}
}
