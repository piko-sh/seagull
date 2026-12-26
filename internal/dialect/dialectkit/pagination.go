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

import (
	"strconv"

	"seagull.sh/seagull/internal/dialect/ast"
)

const (
	// offsetKeyword begins the portion of pagination that skips rows.
	offsetKeyword = "OFFSET"

	// plusSign is the operator that adds, and as a prefix, keeps a number as it is.
	plusSign = "+"
)

// PaginationEffect records what a parsed LIMIT or OFFSET does to a first input row.
type PaginationEffect uint8

const (
	// PaginationAbsent means the query has no pagination clause.
	PaginationAbsent PaginationEffect = iota

	// PaginationMaySkip marks a row bound that can discard the first input row.
	PaginationMaySkip

	// PaginationKeepsFirst marks literal pagination that keeps a first row if present.
	PaginationKeepsFirst
)

// Pagination records the effect of the parsed clause and its literal row count, when
// known.
type Pagination struct {
	// LiteralLimit bounds the number of rows the clause returns. Nil denotes an unknown
	// count.
	LiteralLimit *uint64

	// Parameter covers the sole placeholder supplying the count, in token source offsets.
	Parameter ast.Span

	// Effect describes what the clause does to the first input row.
	Effect PaginationEffect
}

// ReadPagination classifies the effect of a parsed pagination clause on the first row and
// result count.
//
// Unrecognised expressions supply no bound, but a placeholder under a plus sign or with a
// literal zero added is still the count, since authors write LIMIT ?1 + 0 to keep SQLite
// from preparing the statement again for each value. In a comma-separated LIMIT, the
// first operand is the offset.
//
// Takes tokens ([]Token[K]) which holds the complete clause including its keyword.
// Takes word (K) which identifies keyword tokens.
// Takes number (K) which identifies numeric tokens.
// Takes comma (K) which identifies the offset separator.
// Takes isParameter (func(Token[K]) bool) which recognises a complete source placeholder.
//
// Returns Pagination which holds the first-row effect and any literal upper bound.
func ReadPagination[K comparable](tokens []Token[K], word, number, comma K, isParameter func(Token[K]) bool) Pagination {
	result := Pagination{Effect: firstRowEffect(tokens, word, number, comma), LiteralLimit: nil, Parameter: ast.Span{}}
	count := limitCount(withoutNeutralSigns(tokens, number, isParameter), word, number, comma, isParameter)
	if count != nil {
		if isParameter(*count) {
			result.Parameter = ast.Span{Start: count.Start, End: count.End}
		} else {
			result.LiteralLimit = unsignedLiteral(*count, number)
		}
	}
	return result
}

// CountsByParameter reports whether the value after a clause's keyword is a placeholder,
// alone or with a plus sign or a literal zero that leaves its number as it is.
//
// Takes tokens ([]Token[K]) which holds the token before the value and the value.
// CountsByParameter does not change them.
// Takes number (K) which identifies numeric tokens.
// Takes isParameter (func(Token[K]) bool) which recognises bind parameters.
//
// Returns bool which is true for such a value.
func CountsByParameter[K comparable](tokens []Token[K], number K, isParameter func(Token[K]) bool) bool {
	value := withoutNeutralSigns(tokens, number, isParameter)
	return len(value) == 2 && isParameter(value[1])
}

// withoutNeutralSigns drops the plus sign before a placeholder and the `+ 0` after one,
// neither of which changes the number.
//
// Takes tokens ([]Token[K]) which holds the clause tokens in source order.
// withoutNeutralSigns does not change them.
// Takes number (K) which identifies numeric tokens.
// Takes isParameter (func(Token[K]) bool) which recognises bind parameters.
//
// Returns []Token[K] which holds the remaining tokens.
func withoutNeutralSigns[K comparable](tokens []Token[K], number K, isParameter func(Token[K]) bool) []Token[K] {
	kept := make([]Token[K], 0, len(tokens))
	for index := 0; index < len(tokens); index++ {
		signed := tokens[index].Value == plusSign && !tokens[index].Quoted && index+1 < len(tokens)
		switch {
		case !signed || index == 0:
			kept = append(kept, tokens[index])
		case isParameter(tokens[index-1]) && tokens[index+1].Kind == number && tokens[index+1].Value == "0":
			index++
		case isParameter(tokens[index+1]) && tokens[index-1].Kind != number && !isParameter(tokens[index-1]):
		default:
			kept = append(kept, tokens[index])
		}
	}
	return kept
}

// limitCount returns the whole LIMIT or FETCH count token. Expressions, percentages, WITH
// TIES and per-group limits cannot establish an upper bound.
//
// Takes tokens ([]Token[K]) which holds the clause tokens in source order.
// Takes word (K) which identifies keyword tokens.
// Takes number (K) which identifies numeric tokens.
// Takes comma (K) which identifies the offset separator.
// Takes isParameter (func(Token[K]) bool) which recognises bind parameters.
//
// Returns *Token[K] which points to the count, or nil for an unsupported form.
func limitCount[K comparable](tokens []Token[K], word, number, comma K, isParameter func(Token[K]) bool) *Token[K] {
	if len(tokens) < 2 {
		return nil
	}
	simple := func(token Token[K]) bool { return token.Kind == number || isParameter(token) }
	if tokens[0].IsKeyword(word, offsetKeyword) {
		if !simple(tokens[1]) {
			return nil
		}
		tokens = tokens[2:]
		if len(tokens) > 0 && rowsOnly(tokens[:1], word) {
			tokens = tokens[1:]
		}
	}
	if len(tokens) < 2 {
		return nil
	}
	if tokens[0].IsKeyword(word, "FETCH") {
		return fetchCount(tokens[1:], word, number)
	}
	if !tokens[0].IsKeyword(word, "LIMIT") {
		return nil
	}
	tail := tokens[2:]
	switch {
	case len(tail) == 0:
		return &tokens[1]
	case len(tail) == 2 && tail[0].Kind == comma && simple(tokens[1]):
		return &tail[1]
	case len(tail) >= 2 && tail[0].IsKeyword(word, offsetKeyword) && simple(tail[1]) && rowsOnly(tail[2:], word):
		return &tokens[1]
	default:
		return nil
	}
}

// fetchCount reads FIRST or NEXT, an optional count, and ROW or ROWS ONLY.
//
// Takes tokens ([]Token[K]) which holds the clause tokens in source order.
// Takes word (K) which identifies keyword tokens.
// Takes number (K) which identifies numeric tokens.
//
// Returns *Token[K] which points to the count, or nil for an unsupported form.
func fetchCount[K comparable](tokens []Token[K], word, number K) *Token[K] {
	const implicitCountTokens = 3
	if len(tokens) < implicitCountTokens || !tokens[len(tokens)-1].IsKeyword(word, "ONLY") || !rowsOnly(tokens[len(tokens)-2:len(tokens)-1], word) ||
		!tokens[0].IsKeyword(word, "FIRST") && !tokens[0].IsKeyword(word, "NEXT") {
		return nil
	}
	switch len(tokens) {
	case implicitCountTokens:
		return &Token[K]{Kind: number, Value: "1", Raw: "", Start: 0, End: 0, Quoted: false}
	case implicitCountTokens + 1:
		return &tokens[1]
	default:
		return nil
	}
}

// unsignedLiteral returns the value of a nonnegative decimal integer token.
//
// Takes token (Token[K]) which holds the candidate integer.
// Takes number (K) which identifies numeric tokens.
//
// Returns *uint64 which is nil for a non-integer or a value outside uint64.
func unsignedLiteral[K comparable](token Token[K], number K) *uint64 {
	if token.Kind != number {
		return nil
	}
	value, err := strconv.ParseUint(token.Value, 10, 64)
	if err != nil {
		return nil
	}
	return &value
}

// firstRowEffect classifies whether pagination can discard a first input row.
//
// Takes tokens ([]Token[K]) which holds the clause tokens in source order.
// Takes word (K) which identifies keyword tokens.
// Takes number (K) which identifies numeric tokens.
// Takes comma (K) which identifies the offset separator.
//
// Returns PaginationEffect which describes whether pagination can discard the first row.
func firstRowEffect[K comparable](tokens []Token[K], word, number, comma K) PaginationEffect {
	if len(tokens) < 2 {
		return PaginationMaySkip
	}
	first, tail := tokens[1], tokens[2:]
	if tokens[0].IsKeyword(word, offsetKeyword) {
		if literalCount(first, number, true) && (rowsOnly(tail, word) ||
			len(tail) == 2 && tail[0].IsKeyword(word, "LIMIT") && literalCount(tail[1], number, false)) {
			return PaginationKeepsFirst
		}
		return PaginationMaySkip
	}
	if tokens[0].IsKeyword(word, "LIMIT") && limitKeepsFirst(first, tail, word, number, comma) {
		return PaginationKeepsFirst
	}
	return PaginationMaySkip
}

// limitKeepsFirst reports whether a parsed LIMIT value and the tokens following it retain
// the first row, including the offset-first comma grammar.
//
// Takes first (Token[K]) which is the first token after LIMIT.
// Takes tail ([]Token[K]) which holds the remaining tokens of the clause.
// Takes word (K) which identifies keyword tokens.
// Takes number (K) which identifies numeric tokens.
// Takes comma (K) which identifies the offset separator.
//
// Returns bool which is true when the first row is retained.
func limitKeepsFirst[K comparable](first Token[K], tail []Token[K], word, number, comma K) bool {
	if len(tail) == 2 && tail[0].Kind == comma {
		return literalCount(first, number, true) && literalCount(tail[1], number, false)
	}
	if !literalCount(first, number, false) && !first.IsKeyword(word, "ALL") {
		return false
	}
	return len(tail) == 0 || len(tail) >= 2 && tail[0].IsKeyword(word, offsetKeyword) &&
		literalCount(tail[1], number, true) && rowsOnly(tail[2:], word)
}

// rowsOnly reports whether a clause ends or has only an optional ROW or ROWS word.
//
// Takes tail ([]Token[K]) which holds the remaining tokens.
// Takes word (K) which is the word token kind.
//
// Returns bool which is true when the clause ends here.
func rowsOnly[K comparable](tail []Token[K], word K) bool {
	return len(tail) == 0 || len(tail) == 1 && (tail[0].IsKeyword(word, "ROW") || tail[0].IsKeyword(word, "ROWS"))
}

// literalCount matches a decimal integer literal of the required magnitude.
//
// Takes token (Token[K]) which is the candidate literal.
// Takes number (K) which is the dialect's number token kind.
// Takes zero (bool) which asks for zero, or for a positive count when false.
//
// Returns bool which reports the match.
func literalCount[K comparable](token Token[K], number K, zero bool) bool {
	value, err := strconv.ParseUint(token.Value, 10, 64)
	return token.Kind == number && err == nil && (value == 0) == zero
}
