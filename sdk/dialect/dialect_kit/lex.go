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
	"context"

	"seagull.sh/seagull/internal/dialect/dialectkit"
)

type (
	// LexedStatement is one statement of a script, with where the engine's lexical rules
	// place it and the tokens the dialect's tokeniser read from it.
	LexedStatement[K comparable] = dialectkit.LexedStatement[K]

	// StatementTokeniser creates a reader for the tokens of one statement.
	//
	// Token positions are byte offsets into the script. LexStatements stops reading at the
	// end token, a tokeniser error or the first token beyond the budget.
	//
	// Takes input (string) which is the whole script.
	// Takes start (int) which is the byte offset of the statement's first byte.
	// Takes end (int) which is the byte offset one past its last byte.
	//
	// Returns func() (Token[K], error) which reads the next token, reports end of input with
	// the end token, or returns a lexical error.
	StatementTokeniser[K comparable] = dialectkit.StatementTokeniser[K]
)

// LexStatements splits and tokenises a script using the migration runner's boundaries.
//
// Empty statements are skipped. A statement over budget keeps its first maxTokens tokens
// and is marked OverBudget. Splitting errors take precedence over cancellation.
//
// Takes rules (Rules) which are the engine's lexical rules.
// Takes sql (string) which is the script.
// Takes tokenise (StatementTokeniser[K]) which reads one statement's tokens.
// Takes endKind (K) which is the kind of the end-of-input token, which is dropped.
// Takes maxTokens (int) which is the per-statement token budget, and a value below 1
// selects DefaultMaxTokensPerStatement.
//
// Returns []LexedStatement[K] which holds the statements in source order.
// Returns error when the script cannot be split, cancellation is detected before reading
// a statement, or the tokeniser rejects a statement.
func LexStatements[K comparable](ctx context.Context, rules Rules, sql string, tokenise StatementTokeniser[K], endKind K, maxTokens int) ([]LexedStatement[K], error) {
	return dialectkit.LexStatements(ctx, rules, sql, tokenise, endKind, maxTokens)
}
