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

// SkipWhitespaceAndComments advances past a run of whitespace and SQL comments starting
// at position, honouring the dialect's comment rules. It stops at the first byte that is
// neither whitespace nor part of a comment.
//
// Takes rules (CommentRules) which are the dialect's comment rules, the ones its lexical
// rules declare.
// Takes input (string) which is the source being scanned.
// Takes position (int) which is the byte offset to begin scanning from.
//
// Returns int which is the byte offset of the first non-whitespace, non-comment byte (or
// the length of input when the remainder is whitespace and comments).
// Returns error when a block comment is opened but never closed before end of input.
func SkipWhitespaceAndComments(rules CommentRules, input string, position int) (int, error) {
	return dialectkit.SkipWhitespaceAndComments(rules, input, position)
}
