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

package fuzzaccept

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"seagull.sh/seagull/internal/testkit/engineprofile"
)

const (
	// tokenWord is an identifier or keyword, quoted or not.
	tokenWord tokenKind = iota

	// tokenNumber is a numeric literal.
	tokenNumber

	// tokenString is a quoted string literal.
	tokenString

	// tokenPlaceholder is a parameter, spelled for the engine when the statement renders.
	tokenPlaceholder

	// tokenPunctuation is an operator or a punctuation mark.
	tokenPunctuation
)

const (
	// integerMarker marks an integer parameter in a seed template.
	integerMarker = "?i"

	// textMarker marks a text parameter in a seed template.
	textMarker = "?s"
)

// pairedOperators lists the two-character operators that tokenise as one.
var pairedOperators = []string{"<>", ">=", "<=", "!=", "::", "||"}

// tokenKind classifies a token.
type tokenKind int

// token is one lexical unit of a statement.
type token struct {
	// text is the token's source spelling, or empty for a placeholder.
	text string

	// kind classifies the token.
	kind tokenKind

	// spaced reports whitespace before the token.
	spaced bool

	// textual marks a placeholder that binds text rather than an integer.
	textual bool
}

// is reports whether a token is the given keyword or mark, ignoring case.
//
// Takes text (string) which is the keyword or mark.
//
// Returns bool which is true on a match.
func (t token) is(text string) bool {
	return strings.EqualFold(t.text, text) && t.kind != tokenString && t.kind != tokenPlaceholder
}

// tokenise splits a statement or seed template into tokens.
//
// Takes source (string) which is the text.
//
// Returns []token which holds the tokens in order.
func tokenise(source string) []token {
	var tokens []token
	spaced := false
	for index := 0; index < len(source); {
		if isSpace(source[index]) {
			spaced = true
			index++
			continue
		}
		next, end := scanToken(source, index)
		next.spaced = spaced && len(tokens) > 0
		tokens = append(tokens, next)
		spaced = false
		index = end
	}
	return tokens
}

// scanToken reads the token that starts at an offset.
//
// Takes source (string) which is the text.
// Takes start (int) which is the token's first byte.
//
// Returns token which is the token, without its spacing; a character no other rule takes
// is one punctuation token, however many bytes its UTF-8 encoding spans.
// Returns int which is the offset after it.
func scanToken(source string, start int) (token, int) {
	character := source[start]
	switch {
	case character == '\'':
		end := scanQuoted(source, start, '\'')
		return token{text: source[start:end], kind: tokenString, spaced: false, textual: false}, end
	case character == '"' || character == '`':
		end := scanQuoted(source, start, character)
		return word(source[start:end]), end
	case strings.HasPrefix(source[start:], integerMarker) || strings.HasPrefix(source[start:], textMarker):
		return token{text: "", kind: tokenPlaceholder, spaced: false, textual: source[start+1] == 's'}, start + len(integerMarker)
	case isWordStart(character):
		end := scanWhile(source, start, isWordPart)
		return word(source[start:end]), end
	case isDigit(character):
		end := scanWhile(source, start, func(next byte) bool { return isDigit(next) || next == '.' })
		return token{text: source[start:end], kind: tokenNumber, spaced: false, textual: false}, end
	}
	for _, operator := range pairedOperators {
		if strings.HasPrefix(source[start:], operator) {
			return punctuation(operator, false), start + len(operator)
		}
	}
	_, width := utf8.DecodeRuneInString(source[start:])
	return punctuation(source[start:start+width], false), start + width
}

// scanQuoted finds the end of a quoted string or identifier, where a doubled quote
// escapes itself.
//
// Takes source (string) which is the text.
// Takes start (int) which is the opening quote.
// Takes quote (byte) which is the quote character.
//
// Returns int which is the offset after the closing quote, or the end of the text.
func scanQuoted(source string, start int, quote byte) int {
	for index := start + 1; index < len(source); index++ {
		if source[index] != quote {
			continue
		}
		if index+1 < len(source) && source[index+1] == quote {
			index++
			continue
		}
		return index + 1
	}
	return len(source)
}

// scanWhile finds the end of a run of matching bytes.
//
// Takes source (string) which is the text.
// Takes start (int) which is the run's first byte.
// Takes matches (func(byte) bool) which accepts the run's bytes.
//
// Returns int which is the offset after the run.
func scanWhile(source string, start int, matches func(byte) bool) int {
	end := start
	for end < len(source) && matches(source[end]) {
		end++
	}
	return end
}

// isSpace reports whether a byte is whitespace.
//
// Takes character (byte) which is the byte.
//
// Returns bool which is true for whitespace.
func isSpace(character byte) bool {
	return character == ' ' || character == '\t' || character == '\n' || character == '\r'
}

// isDigit reports whether a byte is a decimal digit.
//
// Takes character (byte) which is the byte.
//
// Returns bool which is true for a digit.
func isDigit(character byte) bool {
	return character >= '0' && character <= '9'
}

// isWordStart reports whether a byte starts an identifier or keyword.
//
// Takes character (byte) which is the byte.
//
// Returns bool which is true for a letter or underscore.
func isWordStart(character byte) bool {
	return character == '_' || (character >= 'a' && character <= 'z') || (character >= 'A' && character <= 'Z')
}

// isWordPart reports whether a byte continues an identifier or keyword.
//
// Takes character (byte) which is the byte.
//
// Returns bool which is true for a letter, digit or underscore.
func isWordPart(character byte) bool {
	return isWordStart(character) || isDigit(character)
}

// render spells tokens as a statement, numbering the placeholders for the engine in order
// of appearance.
//
// Takes engine (string) which selects the placeholder spelling.
// Takes tokens ([]token) which are the tokens.
//
// Returns string which is the statement.
func render(engine string, tokens []token) string {
	var builder strings.Builder
	number := 0
	for index, next := range tokens {
		if index > 0 && (next.spaced || (joins(tokens[index-1]) && joins(next))) {
			builder.WriteByte(' ')
		}
		if next.kind == tokenPlaceholder {
			number++
			builder.WriteString(placeholder(engine, number, next.textual))
			continue
		}
		builder.WriteString(next.text)
	}
	return builder.String()
}

// joins reports whether a token would run into a neighbouring one of its kind without a
// space between them.
//
// Takes next (token) which is the token.
//
// Returns bool which is false for punctuation.
func joins(next token) bool {
	return next.kind != tokenPunctuation
}

// placeholder spells one parameter for an engine.
//
// Takes engine (string) which names the engine.
// Takes number (int) which is the parameter's position, counted from one.
// Takes textual (bool) which selects a text rather than an integer parameter.
//
// Returns string which is the native placeholder.
func placeholder(engine string, number int, textual bool) string {
	switch {
	case engine == engineprofile.ClickHouse && textual:
		return "{p" + strconv.Itoa(number) + ":String}"
	case engine == engineprofile.ClickHouse:
		return "{p" + strconv.Itoa(number) + ":Int64}"
	case engineprofile.InFamily(engine, engineprofile.Postgres):
		return "$" + strconv.Itoa(number)
	default:
		return "?"
	}
}

// word makes a spaced word token.
//
// Takes text (string) which is the word.
//
// Returns token which holds it.
func word(text string) token {
	return token{text: text, kind: tokenWord, spaced: true, textual: false}
}

// punctuation makes a punctuation token.
//
// Takes text (string) which is the mark.
// Takes spaced (bool) which reports whitespace before it.
//
// Returns token which holds it.
func punctuation(text string, spaced bool) token {
	return token{text: text, kind: tokenPunctuation, spaced: spaced, textual: false}
}
