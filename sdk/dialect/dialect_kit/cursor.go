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

package dialect_kit

import (
	"seagull.sh/seagull/internal/dialect/dialectkit"
)

type (
	// Cursor walks a token stream for a hand-written parser.
	//
	// It knows only two of the dialect's kinds. These are WordKind, the kind keywords are
	// matched against, and EndKind, the kind of the end-of-input token. Keyword matching
	// ignores case and never matches a delimited identifier, so a column named "order" stays
	// a column. The fields are exported so a parser that embeds a Cursor can save and
	// restore Position to backtrack, or index Tokens directly.
	Cursor[K comparable] = dialectkit.Cursor[K]
)

// NewCursor returns a Cursor at the start of tokens.
//
// Takes tokens ([]Token[K]) which is the stream to walk.
// Takes wordKind (K) which is the kind keyword matching applies to.
// Takes endKind (K) which is the kind of the end-of-input token.
//
// Returns Cursor[K] which is positioned on the first token.
func NewCursor[K comparable](tokens []Token[K], wordKind K, endKind K) Cursor[K] {
	return dialectkit.NewCursor(tokens, wordKind, endKind)
}
