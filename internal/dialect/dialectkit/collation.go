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

// BeforeCollation finds the last operand token before any trailing COLLATE clauses.
//
// Collation names may be quoted or qualified. A quoted COLLATE is an identifier.
//
// Takes cursor (*Cursor[K]) which supplies the statement and its interrupt guard.
// Takes end (int) which is the index of the last token before a comparison operator.
// Takes word (K) which identifies keyword tokens.
// Takes literal (K) which supplies the candidate literal.
// Takes dot (K) which identifies a name separator.
//
// Returns int which is end when the operand carries no suffix.
func BeforeCollation[K comparable](cursor *Cursor[K], end int, word, literal, dot K) int {
	kindAt := func(index int) K { return cursor.PeekAt(index - cursor.Position).Kind }
	isName := func(index int) bool { kind := kindAt(index); return kind == word || kind == literal }
	for end >= 0 && end < len(cursor.Tokens) && isName(end) {
		first := end
		for first >= 2 && kindAt(first-1) == dot && isName(first-2) {
			first -= 2
		}
		if first < 2 || !cursor.PeekAt(first-1-cursor.Position).IsKeyword(word, "COLLATE") {
			break
		}
		end = first - 2
	}
	return end
}
