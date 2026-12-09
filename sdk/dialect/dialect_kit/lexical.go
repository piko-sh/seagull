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

type (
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
	// Takes tokens ([]Token) which holds the statement's significant tokens in order.
	//
	// Returns bool which is true when the statement has the property.
	StatementPredicate = sqllex.StatementPredicate

	// Rules sets the lexical syntax used to scan and split an engine's SQL.
	//
	// The zero value describes standard SQL, which has '...' strings with doubled quotes,
	// "..." quoted identifiers, -- and non-nesting /* */ comments, no parameter sigils, and
	// ";" as the terminator with no procedural blocks.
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
