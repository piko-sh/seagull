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

var (
	// ErrParseDepth reports nesting beyond the dialect's parse depth limit and wraps the
	// generator's limit error.
	ErrParseDepth = dialectkit.ErrParseDepth

	// ErrTokenBudget reports a statement beyond its token budget and wraps the generator's
	// limit error.
	ErrTokenBudget = dialectkit.ErrTokenBudget

	// ErrWalkBudget reports a parser that exceeds its token traversal budget and wraps the
	// generator's limit error.
	ErrWalkBudget = dialectkit.ErrWalkBudget
)

type (
	// ParseError describes a syntax error at a token in a statement.
	//
	// It wraps the parse sentinel for errors.Is. The generator uses the token's location to
	// report the file's line and column.
	ParseError = dialectkit.ParseError
)

// NewParseError returns a ParseError at token.
//
// Takes token (Token[K]) which is the token the error is at, and an empty Raw text marks
// end of input.
// Takes message (string) which says what was wrong.
//
// Returns *ParseError which locates the error.
func NewParseError[K comparable](token Token[K], message string) *ParseError {
	return dialectkit.NewParseError(token, message)
}

// TokenBudgetExceeded wraps ErrTokenBudget when lexing stops before counting all tokens.
//
// Takes limit (int) which is the per-statement budget.
//
// Returns error which names the budget.
func TokenBudgetExceeded(limit int) error {
	return dialectkit.TokenBudgetExceeded(limit)
}

// DepthError reports nesting beyond the parse depth limit, wrapping ErrParseDepth.
//
// Takes limit (int) which is the depth limit that was exceeded.
//
// Returns error which names the limit.
func DepthError(limit int) error {
	return dialectkit.DepthError(limit)
}

// ParseErrorAt creates a syntax error for a location the tokeniser cannot read.
//
// The span is bounded by the source and adjusted to whole characters. A location at the
// text's end identifies end of input.
//
// Takes source (string) which is the text the tokeniser reads.
// Takes start (int) which is the start byte offset of the invalid text.
// Takes end (int) which is the exclusive end byte offset of the invalid text.
// Takes message (string) which describes the error.
//
// Returns *ParseError which locates the error.
func ParseErrorAt(source string, start int, end int, message string) *ParseError {
	return dialectkit.ParseErrorAt(source, start, end, message)
}

// Recover turns a panic in a dialect entry point into the error the entry point returns.
//
// Call recover directly in a deferred function and pass its result to Recover.
//
//	defer func() {
//		Recover(ctx, "postgres: analyse query", recover(), &analysis, &err)
//	}()
//
// On a panic, Recover zeros the result if provided. A cursor interrupt writes its own
// error without logging. Other panics are logged once with the stack and write an error
// matching seagull.ErrPanic. A nil recovered value leaves both destinations unchanged.
//
// Takes operation (string) which names what was running.
// Takes recovered (any) which is the value recover returned, nil when nothing panicked.
// Takes result (*T) which is the entry point's named result, or nil when it has none
// besides its error.
// Takes err (*error) which points to the entry point's named error result. Recover panics
// with recovered if err is nil and a panic occurred.
func Recover[T any](ctx context.Context, operation string, recovered any, result *T, err *error) {
	dialectkit.Recover(ctx, operation, recovered, result, err)
}
