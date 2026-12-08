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
	"fmt"
	"slices"
)

// ValuesRowShape says what a VALUES row must look like.
type ValuesRowShape[K comparable] struct {
	// Operands lists the kinds of literal and parameter tokens, two of which can never stand
	// side by side in a value, as in (1 'x').
	Operands []K

	// Width is the number of values the row must hold, or negative when any number will do,
	// as when the INSERT names no columns.
	Width int

	// EmptyRow allows a row with no values, which MySQL and MariaDB read as a row of
	// defaults.
	EmptyRow bool
}

// ValuesRowError checks the shape of one parenthesised VALUES row.
//
// Every value between the row's commas must be present, no two operands may stand side by
// side outside parentheses, the row may be empty only when the shape allows it, and it
// must hold as many values as the shape's width.
//
// Takes tokens ([]Token[K]) which are the statement's tokens.
// Takes open (int) which is the index of the row's opening parenthesis.
// Takes closing (int) which is the index of its closing parenthesis.
// Takes kinds (ListTokens[K]) which classifies the tokens.
// Takes shape (ValuesRowShape[K]) which says what the row must look like.
//
// Returns *ParseError which locates the first problem, or nil for a well-formed row.
func ValuesRowError[K comparable](tokens []Token[K], open, closing int, kinds ListTokens[K], shape ValuesRowShape[K]) *ParseError {
	if open < 0 || closing <= open || closing >= len(tokens) {
		return nil
	}
	if closing == open+1 {
		if shape.EmptyRow && shape.Width <= 0 {
			return nil
		}
		return NewParseError(tokens[closing], "expected a value in the VALUES row")
	}
	values, problem := countRowValues(tokens, open, closing, kinds, shape.Operands)
	if problem != nil {
		return problem
	}
	if shape.Width >= 0 && values != shape.Width {
		return NewParseError(tokens[open], fmt.Sprintf("the VALUES row holds %d values for %d columns", values, shape.Width))
	}
	return nil
}

// countRowValues counts the values of a non-empty VALUES row, stopping at the first
// missing value or pair of operands side by side.
//
// Takes tokens ([]Token[K]) which are the statement's tokens.
// Takes open (int) which is the index of the row's opening parenthesis.
// Takes closing (int) which is the index of its closing parenthesis.
// Takes kinds (ListTokens[K]) which classifies the tokens.
// Takes operands ([]K) which lists the kinds of literal and parameter tokens.
//
// Returns int which is the number of values.
// Returns *ParseError which locates the first problem, or nil.
func countRowValues[K comparable](tokens []Token[K], open, closing int, kinds ListTokens[K], operands []K) (int, *ParseError) {
	values := 0
	depth := 0
	itemStart := open + 1
	for index := open + 1; index <= closing; index++ {
		kind := tokens[index].Kind
		if depth == 0 && index > itemStart && slices.Contains(operands, kind) && slices.Contains(operands, tokens[index-1].Kind) {
			return values, NewParseError(tokens[index], "expected an operator or a comma before "+tokens[index].Raw)
		}
		depth = listDepth(depth, kind, kinds, index < closing)
		if (depth != 0 || kind != kinds.Comma) && index != closing {
			continue
		}
		if index == itemStart {
			return values, NewParseError(tokens[index], "expected a value before "+tokens[index].Raw)
		}
		values++
		itemStart = index + 1
	}
	return values, nil
}

// listDepth tracks the nesting depth of a list after one token.
//
// Takes depth (int) which is the depth before the token.
// Takes kind (K) which is the token's kind.
// Takes kinds (ListTokens[K]) which classifies the tokens.
// Takes inside (bool) which is false for the list's own closing parenthesis.
//
// Returns int which is the depth after the token.
func listDepth[K comparable](depth int, kind K, kinds ListTokens[K], inside bool) int {
	switch {
	case slices.Contains(kinds.Openers, kind):
		return depth + 1
	case slices.Contains(kinds.Closers, kind) && inside:
		return depth - 1
	default:
		return depth
	}
}
