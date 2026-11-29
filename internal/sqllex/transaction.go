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

package sqllex

import (
	"fmt"
)

const (
	// leadingTransactionTokens is how many leading tokens, terminators aside,
	// ControlsTransaction reads.
	leadingTransactionTokens = 2
)

var (
	// transactionModeWords are the words that may follow BEGIN or END when the statement
	// opens or ends a transaction rather than a procedural block.
	transactionModeWords = map[string]struct{}{
		"TRANSACTION": {}, "WORK": {}, "DEFERRED": {}, "IMMEDIATE": {}, "EXCLUSIVE": {}, "ISOLATION": {}, "READ": {},
	}

	// transactionVerbs are the words that, opening a statement, always control a
	// transaction.
	transactionVerbs = map[string]struct{}{
		"COMMIT": {}, "ROLLBACK": {}, "SAVEPOINT": {}, "RELEASE": {}, "ABORT": {},
	}
)

// RequiresNoTransaction reports whether any statement of a script cannot run inside a
// transaction, by applying the rules' RequiresNoTransaction predicate to each statement's
// significant tokens.
//
// Strings, quoted identifiers and executable comments reach the predicate as whole
// tokens, and their contents are not scanned as words. Ordinary comments and whitespace
// are omitted. A panic in the predicate, or in the rules' ProceduralBlock callback while
// the script is split, stops the check and is returned as an error.
//
// Takes rules (Rules) which describes the engine's lexical rules.
// Takes text (string) which is the script.
//
// Returns bool which is true when a statement matches the predicate, and false when none
// does or the rules have no predicate.
// Returns error which is an *Error when the script cannot be split, or wraps a
// *CallbackError, and so ErrRulesCallback, when a rules callback panics.
func RequiresNoTransaction(rules Rules, text string) (bool, error) {
	predicate := rules.RequiresNoTransaction
	if predicate == nil {
		return false, nil
	}
	statements, err := Split(rules, text)
	if err != nil {
		return false, err
	}
	for index := range statements {
		statement := &statements[index]
		tokens := SignificantTokens(rules, statement.Text)
		required, callbackErr := callPredicate(requiresNoTransactionCallback, func() bool { return predicate(tokens) })
		if callbackErr != nil {
			return false, fmt.Errorf("checking the statement at line %d, column %d (byte %d): %w",
				statement.Line, statement.Column, statement.Start, callbackErr)
		}
		if required {
			return true, nil
		}
	}
	return false, nil
}

// SignificantTokens returns the tokens of text that are not whitespace or ordinary
// comments, stopping quietly at the first lexical error. Executable comments are kept.
//
// Takes rules (Rules) which describes the engine's lexical rules.
// Takes text (string) which is the SQL text, such as one statement's Text.
//
// Returns []Token which holds the significant tokens read before the end of the text or
// the first lexical error.
func SignificantTokens(rules Rules, text string) []Token {
	scanner := NewScanner(rules, text)
	var tokens []Token
	for {
		token, ok := scanner.NextSignificant()
		if !ok {
			return tokens
		}
		tokens = append(tokens, token)
	}
}

// StatementTokens holds the significant tokens for each statement in a file. All
// classification passes share its statement boundaries.
type StatementTokens [][]Token

// statementClassification keeps statement-relative tokens for the migration runner.
type statementClassification struct {
	// statements holds tokens for completed statements.
	statements StatementTokens

	// current accumulates tokens for the current statement.
	current []Token

	// partial reports whether a token crosses a custom delimiter.
	partial bool
}

// SplitWithTokens splits the script and collects the significant tokens from the same
// scan. Each token's byte offsets are relative to its statement text.
//
// Takes rules (Rules) which supplies the dialect's lexical rules.
// Takes text (string) which contains the SQL script.
//
// Returns []Statement which lists the split statements.
// Returns StatementTokens which holds statement-relative significant tokens.
// Returns error which reports a failure to split the script.
func SplitWithTokens(rules Rules, text string) ([]Statement, StatementTokens, error) {
	splitter := newSplitter(rules, text)
	var classification statementClassification
	splitter.classification = &classification
	result, err := splitter.run()
	if err != nil {
		return nil, nil, err
	}
	return result.statements, classification.statements, nil
}

// TokeniseStatements scans each statement returned by a backend splitter, retaining the
// offsets relative to that statement expected by backend predicates.
//
// Takes rules (Rules) which supplies the dialect's lexical rules.
// Takes statements ([]string) which contains the SQL text of each statement.
//
// Returns StatementTokens which holds the significant tokens of each statement with
// statement-relative offsets.
func TokeniseStatements(rules Rules, statements []string) StatementTokens {
	result := make(StatementTokens, len(statements))
	for i, statement := range statements {
		result[i] = SignificantTokens(rules, statement)
	}
	return result
}

// First returns the index of the first matching statement, or -1.
//
// Takes predicate (StatementPredicate) which tests a statement's significant tokens.
//
// Returns int which is the zero-based index of the first match, or -1 for no match or a
// nil predicate.
func (statements StatementTokens) First(predicate StatementPredicate) int {
	if predicate != nil {
		for i, tokens := range statements {
			if predicate(tokens) {
				return i
			}
		}
	}
	return -1
}

// ControlsTransaction reports whether a statement opens, ends or rolls back a
// transaction, such as BEGIN, START TRANSACTION, COMMIT, END, ROLLBACK or SAVEPOINT. A
// migration must not write one itself, as the runner already runs it in a transaction and
// a COMMIT inside would end that transaction early.
//
// BEGIN and END count only alone or followed by a transaction mode, so a procedural block
// such as BEGIN NOT ATOMIC ... END does not.
//
// Takes tokens ([]Token) which are the statement's significant tokens.
//
// Returns bool which is true for a transaction-control statement.
func ControlsTransaction(tokens []Token) bool {
	leading := leadingStatementTokens(tokens)
	first, second := tokenWord(leading, 0), tokenWord(leading, 1)
	if _, verb := transactionVerbs[first]; verb {
		return true
	}
	switch first {
	case "START":
		return second == "TRANSACTION"
	case "BEGIN", "END":
		if len(leading) == 1 {
			return true
		}
		_, mode := transactionModeWords[second]
		return mode
	default:
		return false
	}
}

// leadingStatementTokens returns the first tokens of a statement that are not statement
// terminators, at most leadingTransactionTokens of them.
//
// Takes tokens ([]Token) which are the statement's significant tokens.
//
// Returns []Token which holds the leading tokens.
func leadingStatementTokens(tokens []Token) []Token {
	leading := make([]Token, 0, leadingTransactionTokens)
	for _, token := range tokens {
		if token.Kind == KindPunctuation && token.Raw == ";" {
			continue
		}
		leading = append(leading, token)
		if len(leading) == leadingTransactionTokens {
			break
		}
	}
	return leading
}

// tokenWord returns the upper-cased word at a position of tokens.
//
// Takes tokens ([]Token) which are the tokens.
// Takes position (int) which is the token's index.
//
// Returns string which is the word, or empty when there is no token there or it is not a
// word.
func tokenWord(tokens []Token, position int) string {
	if position >= len(tokens) || tokens[position].Kind != KindWord {
		return ""
	}
	return upperWord(tokens[position].Raw)
}
