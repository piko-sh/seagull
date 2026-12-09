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

package minibq

import (
	"strings"
	"unicode/utf8"

	"seagull.sh/seagull/sdk/dialect/dialect_kit"
)

// tokenKind classifies a token of a statement.
type tokenKind uint8

const (
	// kindEnd marks the end of a statement's tokens.
	kindEnd tokenKind = iota

	// kindWord is a bare word, a keyword or a name.
	kindWord

	// kindQuoted is a name delimited with backticks.
	kindQuoted

	// kindParameter is a parameter written @name.
	kindParameter

	// kindLiteral is a number or a quoted string.
	kindLiteral

	// kindSymbol is one of the punctuation characters the grammar reads.
	kindSymbol
)

const (
	// parameterSigil opens a parameter.
	parameterSigil = "@"

	// lineCommentPrefix opens a line comment.
	lineCommentPrefix = "--"

	// symbols lists the punctuation characters a statement may hold.
	symbols = "(),=*;"
)

// token is one token of a statement.
type token = dialect_kit.Token[tokenKind]

var (
	// lexicalRules holds the settings used to split and tokenise minibq scripts.
	lexicalRules = newLexicalRules()
)

// newLexicalRules builds the lexical rules.
//
// Returns dialect_kit.Rules which describe the dialect's text.
func newLexicalRules() dialect_kit.Rules {
	rules := dialect_kit.Rules{}
	rules.Terminator = dialect_kit.DefaultTerminator
	rules.Quotes.SingleQuoteEscape = dialect_kit.EscapeDoubled
	rules.Quotes.DoubleQuote = dialect_kit.DoubleQuoteString
	rules.Quotes.Backticks = true
	rules.Parameters.NamedSigils = parameterSigil
	return rules
}

// tokenise returns the tokeniser of one statement of a script.
//
// Takes input (string) which is the whole script.
// Takes start (int) which is the offset of the statement's first byte.
// Takes end (int) which is the offset one past its last byte.
//
// Returns func() (token, error) which reads the next token, then an end token forever.
func tokenise(input string, start, end int) func() (token, error) {
	position := start
	return func() (token, error) {
		next, err := dialect_kit.SkipWhitespaceAndComments(lexicalRules.Comments, input, position)
		if err != nil {
			return token{}, err
		}
		position = min(next, end)
		if position >= end {
			return token{Kind: kindEnd, Value: "", Raw: "", Start: end, End: end, Quoted: false}, nil
		}
		read, err := readToken(input[:end], position)
		if err != nil {
			return token{}, err
		}
		position = read.End
		return read, nil
	}
}

// readToken reads the token that starts at a position, decoding the script as UTF-8.
//
// Takes input (string) which is the script up to the end of the statement.
// Takes position (int) which is where the token starts.
//
// Returns token which is the token read.
// Returns error when no token starts there.
func readToken(input string, position int) (token, error) {
	character, width := utf8.DecodeRuneInString(input[position:])
	switch {
	case character == '`':
		return readDelimited(input, position, '`', kindQuoted)
	case character == '\'' || character == '"':
		return readDelimited(input, position, input[position], kindLiteral)
	case strings.HasPrefix(input[position:], parameterSigil):
		word := readWord(input, position+len(parameterSigil))
		return newToken(input, kindParameter, input[position+len(parameterSigil):word], position, word), nil
	case dialect_kit.IsIdentStart(character):
		word := readWord(input, position)
		return newToken(input, kindWord, input[position:word], position, word), nil
	case dialect_kit.IsDigit(input[position]):
		word := readWord(input, position)
		return newToken(input, kindLiteral, input[position:word], position, word), nil
	case character < utf8.RuneSelf && strings.ContainsRune(symbols, character):
		return newToken(input, kindSymbol, input[position:position+width], position, position+width), nil
	default:
		return token{}, dialect_kit.ParseErrorAt(input, position, position+width, "unexpected character")
	}
}

// readDelimited reads a name or a string up to its closing delimiter, where a doubled
// delimiter stands for one.
//
// Takes input (string) which is the script up to the end of the statement.
// Takes position (int) which is the byte offset of the opening delimiter.
// Takes delimiter (byte) which opens and closes the text.
// Takes kind (tokenKind) which classifies the token.
//
// Returns token which holds the text without its delimiters.
// Returns error when the text is never closed.
func readDelimited(input string, position int, delimiter byte, kind tokenKind) (token, error) {
	for cursor := position + 1; cursor < len(input); {
		closing := strings.IndexByte(input[cursor:], delimiter)
		if closing < 0 {
			break
		}
		cursor += closing + 1
		if cursor < len(input) && input[cursor] == delimiter {
			cursor++
			continue
		}
		single := string(delimiter)
		read := newToken(input, kind, strings.ReplaceAll(input[position+1:cursor-1], single+single, single), position, cursor)
		read.Quoted = kind == kindQuoted
		return read, nil
	}
	return token{}, dialect_kit.ParseErrorAt(input, position, len(input), "unterminated text")
}

// readWord returns the offset just past the identifier characters that start at a
// position, decoding the script as UTF-8.
//
// Takes input (string) which is the text.
// Takes position (int) which is where the word starts.
//
// Returns int which is where the word ends.
func readWord(input string, position int) int {
	for position < len(input) {
		character, width := utf8.DecodeRuneInString(input[position:])
		if !dialect_kit.IsIdentPart(character) {
			break
		}
		position += width
	}
	return position
}

// newToken builds a token over a range of the script.
//
// Takes input (string) which is the script.
// Takes kind (tokenKind) which classifies the token.
// Takes value (string) which is the token's decoded text.
// Takes start (int) which is the offset of its first byte.
// Takes end (int) which is the offset one past its last byte.
//
// Returns token which is the token.
func newToken(input string, kind tokenKind, value string, start, end int) token {
	return token{Kind: kind, Value: value, Raw: input[start:end], Start: start, End: end, Quoted: false}
}
