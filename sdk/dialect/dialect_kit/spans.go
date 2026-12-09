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
	"seagull.sh/seagull/sdk/dialect"
	"seagull.sh/seagull/sdk/dialect/dialect_ast"
)

type (
	// PlaceholderTokens tells PlaceholderSpans how a dialect classifies the tokens it needs.
	PlaceholderTokens[K comparable] = dialectkit.PlaceholderTokens[K]
)

// TokenSpan returns the span from the first byte of one token to the last byte of
// another, as offsets from a statement's first byte.
//
// Takes first (Token[K]) which is the token the span starts at.
// Takes last (Token[K]) which is the token the span ends with.
// Takes statementStart (int) which is the offset of the statement's first byte in the
// text the tokens were read from.
//
// Returns dialect_ast.Span which covers both tokens and everything between them.
func TokenSpan[K comparable](first Token[K], last Token[K], statementStart int) dialect_ast.Span {
	return dialectkit.TokenSpan(first, last, statementStart)
}

// TokenRangeSpan returns the span from the first byte of the token at first to the last
// byte of the token before end, as offsets into the text the tokens were read from.
//
// Takes tokens ([]Token[K]) which are the statement's tokens.
// Takes first (int) which is the index of the first token.
// Takes end (int) which is one past the index of the last token.
//
// Returns dialect_ast.Span which covers the tokens, or is zero for an empty range.
func TokenRangeSpan[K comparable](tokens []Token[K], first int, end int) dialect_ast.Span {
	return dialectkit.TokenRangeSpan(tokens, first, end)
}

// PlaceholderSpans locates a statement's placeholders using the dialect's forms.
//
// Offsets are relative to the statement's first byte. A placeholder used alone in an IN
// list also records the list and operator spans.
//
// Takes tokens ([]Token[K]) which are the statement's significant tokens in order, every
// nested query's included.
// Takes kinds (PlaceholderTokens[K]) which classifies the tokens.
// Takes placeholders (dialect.Placeholders) which describes the dialect's forms.
// Takes statementStart (int) which is the offset of the statement's first byte in the
// text the tokens were read from.
//
// Returns []dialect_ast.PlaceholderSpan which holds one span per placeholder, in source
// order.
func PlaceholderSpans[K comparable](tokens []Token[K], kinds PlaceholderTokens[K], placeholders dialect.Placeholders, statementStart int) []dialect_ast.PlaceholderSpan {
	return dialectkit.PlaceholderSpans(tokens, kinds, placeholders, statementStart)
}

// TerminatorSpan locates the terminator that ends a statement. That is the text after the
// statement's last token, past any whitespace and comments, when it opens with the rules'
// terminator.
//
// Takes rules (Rules) which are the dialect's lexical rules.
// Takes source (string) which is the text the statement was read from.
// Takes statementStart (int) which is the offset of the statement's first byte in source.
// Takes statementEnd (int) which is the offset one past the statement's last byte.
//
// Returns dialect_ast.Span which covers the terminator as offsets from the statement's
// first byte, or is zero when no terminator follows.
func TerminatorSpan(rules Rules, source string, statementStart int, statementEnd int) dialect_ast.Span {
	return dialectkit.TerminatorSpan(rules, source, statementStart, statementEnd)
}
