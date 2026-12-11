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
	"seagull.sh/seagull/internal/sqllex"
)

const (
	// DefaultTerminator is the statement terminator used when Rules.Terminator is empty.
	DefaultTerminator = sqllex.DefaultTerminator

	// KindWhitespace marks whitespace or a byte order mark at the start of input.
	KindWhitespace = sqllex.KindWhitespace

	// KindComment includes the delimiters of a line or block comment and stops before a line
	// comment's terminating line break.
	KindComment = sqllex.KindComment

	// KindWord is an unquoted identifier or keyword.
	KindWord = sqllex.KindWord

	// KindQuotedIdentifier is a delimited identifier, including its quotes.
	KindQuotedIdentifier = sqllex.KindQuotedIdentifier

	// KindString is a string literal, including any prefix and its quotes or dollar tags.
	KindString = sqllex.KindString

	// KindNumber is a numeric literal.
	KindNumber = sqllex.KindNumber

	// KindParameter is a bind-parameter placeholder, including its sigil or braces.
	KindParameter = sqllex.KindParameter

	// KindPunctuation covers one unmatched character or a doubled sigil such as ::.
	KindPunctuation = sqllex.KindPunctuation

	// KindExecutableComment marks a server-executed block comment, with its delimiters, as a
	// significant token.
	KindExecutableComment = sqllex.KindExecutableComment

	// EscapeDoubled is the default mode and escapes a closing quote by doubling it.
	EscapeDoubled = sqllex.EscapeDoubled

	// EscapeBackslash makes a backslash escape the byte after it, so \' does not close the
	// token. A doubled quote closes the token and opens a new one.
	EscapeBackslash = sqllex.EscapeBackslash

	// EscapeDoubledOrBackslash accepts both forms, a doubled quote and a backslash escape.
	EscapeDoubledOrBackslash = sqllex.EscapeDoubledOrBackslash

	// DoubleQuoteIdentifier is the default meaning of double quotes and reads an identifier.
	DoubleQuoteIdentifier = sqllex.DoubleQuoteIdentifier

	// DoubleQuoteString reads "..." as a string literal.
	DoubleQuoteString = sqllex.DoubleQuoteString
)

var (
	// ErrMalformed matches any LexicalError through errors.Is.
	ErrMalformed = sqllex.ErrMalformed

	// ErrUnterminatedString reports a string literal whose closing quote is missing.
	ErrUnterminatedString = sqllex.ErrUnterminatedString

	// ErrUnterminatedQuotedIdentifier reports a quoted identifier whose closing quote or
	// bracket is missing.
	ErrUnterminatedQuotedIdentifier = sqllex.ErrUnterminatedQuotedIdentifier

	// ErrUnterminatedComment reports a block comment whose closing */ is missing.
	ErrUnterminatedComment = sqllex.ErrUnterminatedComment

	// ErrUnterminatedDollarQuote reports a dollar-quoted string whose closing tag is
	// missing.
	ErrUnterminatedDollarQuote = sqllex.ErrUnterminatedDollarQuote
)

type (
	// TokenKind classifies a SQL token as a word, string or another lexical kind.
	TokenKind = sqllex.Kind

	// LexicalToken holds the original SQL text for a token and its half-open byte range.
	LexicalToken = sqllex.Token

	// LexicalError identifies a malformed SQL construct and its starting position.
	//
	// Lines and columns start at one, and columns count runes. The error matches both
	// ErrMalformed and the specific sentinel, such as ErrUnterminatedString.
	LexicalError = sqllex.Error

	// Scanner reads SQL tokens under an engine's lexical rules.
	//
	// Next and NextSignificant advance the scanner. When either returns false, check Err to
	// distinguish a lexical error from the end of input.
	//
	// Copying a scanner gives the copy its own position for lookahead. Use each scanner from
	// one goroutine at a time.
	Scanner = sqllex.Scanner

	// EscapeMode says how a quote character is written inside a quoted token.
	EscapeMode = sqllex.EscapeMode

	// DoubleQuoteMeaning says what text inside double quotes is.
	DoubleQuoteMeaning = sqllex.DoubleQuoteMeaning

	// ProceduralBlockFunc decides whether a statement can hold a procedural body whose BEGIN
	// ... END block keeps statement terminators inside the statement.
	//
	// The splitter calls it when it meets the word BEGIN after the statement has already
	// started, passing the statement's leading unquoted words in upper case, up to (and not
	// including) that BEGIN and at most LeadingWordLimit of them. For a BEGIN that starts
	// the statement it passes BEGIN and up to two words after it, so a block such as
	// MariaDB's BEGIN NOT ATOMIC can be told from a transaction's BEGIN. When it returns
	// true, the BEGIN opens a block. Terminators stay inside the statement until the
	// matching END, CASE ... END expressions inside the block are balanced, and END IF, END
	// LOOP, END WHILE and END REPEAT close inner constructs without closing the block. When
	// it returns false the BEGIN is an ordinary word, such as a column named begin. The
	// slice is reused between calls, so the function must not keep it. A panic in the
	// function stops the split, and Split returns it as an error wrapping a *CallbackError.
	//
	// Takes leadingWords ([]string) which holds the upper-cased words before the BEGIN.
	//
	// Returns bool which is true when the BEGIN opens a procedural block.
	ProceduralBlockFunc = sqllex.ProceduralBlockFunc

	// StatementPredicate decides a property of one statement from its significant tokens,
	// which are its words, quoted identifiers, strings, numbers, parameters, punctuation and
	// executable comments, without whitespace or ordinary comments. A panic in the predicate
	// is returned by RequiresNoTransaction as an error wrapping a *CallbackError.
	//
	// Takes tokens ([]LexicalToken) which holds the statement's significant tokens in order.
	//
	// Returns bool which is true when the statement has the property.
	StatementPredicate = sqllex.StatementPredicate

	// Rules sets the lexical syntax used to scan and split an engine's SQL.
	//
	// The zero value describes standard SQL, which has '...' strings with doubled quotes,
	// "..." quoted identifiers, -- and non-nesting /* */ comments, no parameter sigils, and
	// ";" as the terminator with no procedural blocks.
	//
	// Read the Lexical field of a dialect's Info to use its rules, for example
	// dialect_engine_postgres.New().Info().Lexical.
	Rules = sqllex.Rules

	// QuoteRules describes the quoted forms an engine accepts.
	QuoteRules = sqllex.QuoteRules

	// CommentRules describes the comment forms an engine accepts. Every engine accepts --
	// line comments and /* */ block comments, and these rules refine them.
	CommentRules = sqllex.CommentRules

	// ParameterRules describes the bind-parameter placeholders an engine accepts. A
	// placeholder is scanned as one KindParameter token.
	ParameterRules = sqllex.ParameterRules
)

// CloneRules copies a set of lexical rules, including its list of braced literal words.
//
// Takes rules (Rules) which supplies the lexical settings and callbacks.
//
// Returns Rules whose slice can be changed independently of the original.
func CloneRules(rules Rules) Rules {
	return sqllex.CloneRules(rules)
}

// NewScanner creates a scanner that reads SQL tokens on demand.
//
// The scanner shares rules.Parameters.BracedLiteralWords. Keep the slice unchanged while
// the scanner uses it.
//
// Takes rules (Rules) which defines the SQL dialect's lexical syntax.
// Takes input (string) which is the SQL text to scan.
//
// Returns *Scanner which starts at the first byte of input.
func NewScanner(rules Rules, input string) *Scanner {
	return sqllex.NewScanner(rules, input)
}

// ScanTokens reads every token in the SQL input, including whitespace and comments.
//
// Takes rules (Rules) which defines the SQL dialect's lexical syntax.
// Takes input (string) which is the SQL text to scan.
//
// Returns []LexicalToken which covers input in source order, or is nil for empty or
// malformed input.
// Returns error which is a *LexicalError for the first unterminated construct.
func ScanTokens(rules Rules, input string) ([]LexicalToken, error) {
	return sqllex.Tokens(rules, input)
}
