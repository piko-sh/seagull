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

import "slices"

// signKeywords lists the words every dialect reserves that an operand follows, so none of
// them is a column when it stands before a plus or minus sign.
var signKeywords = map[string]struct{}{
	"SELECT": {}, "WHERE": {}, "AND": {}, "OR": {}, "NOT": {}, "ON": {}, "LIMIT": {}, "WHEN": {}, "THEN": {},
	"ELSE": {}, "CASE": {}, "IN": {}, "IS": {}, "LIKE": {}, "HAVING": {}, "ALL": {}, "DISTINCT": {}, "FROM": {}, "TO": {},
}

// signLeads maps a word that may also name a column to the words that make it a keyword
// when one of them stands before it.
var signLeads = map[string][]string{
	"BY":    {"ORDER", "GROUP", "PARTITION"},
	"FIRST": {"FETCH"},
	"NEXT":  {"FETCH"},
}

// SignFollowsKeyword reports whether the operator at a position is a sign, as in LIMIT
// +$1 and WHERE -$1 < x, because the word before it is a keyword and not a column.
//
// BETWEEN names a column in some dialects, so it counts as a keyword only when an operand
// or NOT stands before it.
//
// Takes cursor (*Cursor[K]) which holds the statement's tokens. SignFollowsKeyword does
// not change it.
// Takes operator (int) which is the operator's token index.
// Takes word (K) which is the dialect's kind for words.
// Takes reserved (...string) which holds upper-cased words the dialect also reserves.
//
// Returns bool which is true for a sign after a keyword.
func SignFollowsKeyword[K comparable](cursor *Cursor[K], operator int, word K, reserved ...string) bool {
	if operator < 1 || operator > len(cursor.Tokens) {
		return false
	}
	keyword := cursor.Tokens[operator-1].Keyword(word)
	if keyword == "" {
		return false
	}
	if OpensOperand(keyword) || slices.Contains(reserved, keyword) {
		return true
	}
	if operator < 2 {
		return false
	}
	before := &cursor.Tokens[operator-2]
	if leads, contextual := signLeads[keyword]; contextual {
		return slices.Contains(leads, before.Keyword(word))
	}
	if keyword != "BETWEEN" {
		return false
	}
	if before.Kind != word {
		return before.Value == ")"
	}
	return !OpensOperand(before.Keyword(word)) || before.IsKeyword(word, "NOT")
}

// OpensOperand reports whether a word is one every dialect reserves that an operand
// follows, such as SELECT, AND or LIMIT.
//
// Takes keyword (string) which is the upper-cased word.
//
// Returns bool which is true for such a word.
func OpensOperand(keyword string) bool {
	_, opens := signKeywords[keyword]
	return opens
}
